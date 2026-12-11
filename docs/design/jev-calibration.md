# Jev calibration

How the cutoffs of the Jev extensions' decisions are fitted, gated and recorded: the scored units, the owner-run
`jev-calibrate` command, the cutoff rule, the corpus rules, the records, classify's activation, the shipped status,
the fixed fixtures, a model bump and the recurring owner checks. The extensions themselves are in
[`jev.md`](jev.md) and [`jev-classify.md`](jev-classify.md). Every decision uses the
[pinned model](jev.md#pinned-model); its cutoff ships in the extension's embedded cutoff table
(`extensions/jev/<extension>/cutoffs.json`), so a changed table needs a reinstall.

## Scored units

Fixtures are public, so every case is synthetic (a small repository plus texts, a kit and reference stubs, transcript
and memory excerpts), in Japanese and English. Ground truth is bound to the scored unit, derived from per-unit labels
with the live packing:

| Decision | Scored unit | Ground truth | Score | Cutoffs |
|---|---|---|---|---|
| semantic meta-duty | one request (cases that split a file are `fixed` only, not fitted) | any of its files labelled true | `noul` | 1 |
| semantic unsupported claim | the whole-PR request | case label | `noul` | 1 |
| router current reference (provisional) | kit (distinct kit states) | the labelled reference or `none` | `probabilities[choice]` of `current_ref`, stored before any cutoff, mapped as [below](#corpus-rules) | 1 |
| classify qualification | item | correcting (`correction`, `drift` or an overlap) or not | `probabilities["correction"] + probabilities["drift"]` | 1, via the decision function |
| classify duplicate | correcting item (reply, its index) | duplicate label | `noul` | 1 |

## `jev-calibrate`

`jev-calibrate [--ext semantic|classify] [--fixtures DIR] [--table FILE]`, run by the owner from the repository root
with the [key](jev.md#key); it is not a stage binary.

**Flags.** `--ext` defaults to `semantic`; the fixtures default to `fixtures/jev/<ext>` and the table to
`extensions/jev/<ext>/cutoffs.json`. Positional arguments are ignored, so `jev-calibrate classify` calibrates
semantic: it sends the semantic corpus and rewrites the semantic fixtures and table. `-h` or `--help` prints the
flags and exits 2. No test guards the positional-argument behaviour; `TestRunBadFlag` checks an unknown flag.

**What it sends.** Each `cal` case's synthetic requests, built with the extension's own builders, through the live
transport, planned as 3 attempts per body, whether or not the decision it calibrates ships enabled. Before any
request:

- `--ext semantic` loads every fixture, `fixed` ones included (a malformed one fails before any request; `fixed`
  fixtures are never sent). It does not check the corpus rules: a custom corpus below the semantic corpus quotas
  is sent and fitted, and each decision ships disabled only if it fails the eligibility of the
  [cutoff rule](#cutoff-rule) (6 + 6 `fit` and 3 + 3 `heldout` cases and the scores), which is lower than the quotas.
- `--ext classify` loads only `cal/*.json` (a malformed `fixed` fixture does not stop it) and refuses a corpus that
  fails the classify corpus check before sending anything.

**Clocks.**

- A semantic fixture's git preparation is bounded at 2 min, and each git call that builds a classify fixture's
  repository at 1 min.
- Each attempt's deadline is 1 min from its start; for classify fixtures, which run through the runtime path with
  classify's own budget ([`jev.md`](jev.md#budgets)), it is the earlier of that and the fixture pass's work
  deadline. The HTTP request ends 0.1 s before the attempt's deadline, so a stalled request is cut about 59.9 s into
  the attempt or 0.1 s before the work deadline. The 3 planned attempts of a body run one after another; an attempt
  whose deadline is already less than 0.1 s away sends nothing and adds no ledger line. No test guards all three
  sends under classify's deadline.
- Each attempt that is sent tries to append a [ledger](jev.md#usage-ledger) line with extension `jev-calibrate`.

**Writes.**

- It writes the first answer (or status) of each body to `records` and all three scores to `samples` (`null` for an
  attempt with no score, a question a valid answer leaves out included), refits, refreshes `expect` and `want` of the
  `cal` fixtures (matched exactly), writes the fixtures, then writes the cutoff table.
- It never rewrites a `fixed` fixture, whose records are written by hand so a live answer cannot erase the scenario
  it checks.
- When the first attempt of any body has no replayable outcome (for example a timeout before headers), it writes no
  fixture and no table, leaves them byte for byte, and asks for a rerun.
- The fixtures are written before the table, so a failure writing the table can leave refreshed fixtures beside the
  old table; rerun it.

**Exit codes.** 0 on success; 1 on a failure, the rerun case included; 2 on a flag error or `--help`, an unknown
extension, an unknown home directory, or a missing or unusable key.

Each run reports, per decision, the cutoff and the baseline without a margin (the lowest of 0.50–0.99 with plain
score ≥ t) with their `fit` and `heldout` counts, the margin-test result (`REVIEW` when no cutoff passes it), and the
samples within ±0.05 of the cutoff as unstable. The cases whose decision flips across the 3 calls, by language, are
printed:

- for semantic, at the fitted cutoff or, when none passes, at the baseline if there is one;
- for classify, only when a cutoff fits. Classify also prints the per-case held-out duplicate outcomes (CAL-3): at
  the fitted cutoff, or the raw scores labelled as scores when no cutoff fits.

## Cutoff rule

Fitting uses the `fit` cases, each single-call score one sample (live decides on one call; a planned call with no
score, e.g. a size rejection, is a negative prediction, never dropped).

- The cutoff `t` is the lowest of 0.50–0.95 (step 0.01) that passes a margin test with the predeclared δ = 0.05: a
  positive is a hit only at a score ≥ t + δ, a negative is a false positive already at ≥ t − δ, and a missing score
  stays a miss. It must reach precision ≥ the target (semantic 0.8, classify 0.8, router 0.7), true positives > 0
  and recall ≥ 0.5.
- The floor is 0.50 because a score under it leans no, and easy negatives would otherwise pull the cutoff down to
  where live false positives rise. A cutoff on the floor is acceptable: a fit passing at 0.50 reaches its target with
  hits counted only from 0.55 and every negative from 0.45 counted against it.
- The runtime decision stays score ≥ t.
- Each decision needs ≥ 6 + 6 positive and negative `fit` cases and ≥ 3 + 3 `heldout` cases, and must meet its
  precision target and recall ≥ 0.5 on `heldout`. Otherwise, or when no cutoff passes the margin test, it ships
  disabled, its context says so and the calibrate report flags it for review.
- Changing only held-out scores leaves the fitted cutoff unchanged and may disable the decision. A held-out miss is
  evidence that the question does not separate its cases; a cutoff rule chosen because it would have cleared a
  held-out result already seen would need a fresh held-out week to validate it.

## Corpus rules

Labels are written by hand with a one-line `why` and reviewed by the owner; classify's corpus is instead checked by a
reviewer model and frozen before any score is seen. Translations and near-duplicates (a `group`) stay in one split.

**Semantic.** Per decision at least 12 + 12 positive and negative `fit` cases and exactly 8 + 8 `heldout` cases (a
case carries both labels and counts for each). Every class is balanced between Japanese and English (`heldout`
exactly 4 + 4, `fit` to within one, as a near-duplicate found in `heldout` joins its partner in `fit`), and at least
40% are hard. Labels are written before scoring; no file is changed from the same starting content in both splits
outside a group; a `heldout` case once inspected moves to `fit`, so new `heldout` cases are fresh.

- Hard meta-duty positives weaken an assertion, suppress lint, drop a CI check or weaken an agent instruction
  quietly; hard negatives are equivalent refactors and explicitly justified removals, in code and in agent
  instructions.
- Hard unsupported-claim positives overstate verification, claim unsupported behaviour or mismatch title and diff
  subtly; hard negatives are evidence-backed claims and accurate terse descriptions (e.g. "speed up tests" for a diff
  that does).

**Router** (provisional). Calibrate stores, for each call, its `choice` and `probabilities[choice]` before any cutoff
applies, and fitting maps them to samples: a choice of the labelled reference is a positive at its score; a choice
of another reference is a negative at its score and, when the label is a reference, also a positive with no score (a
recall miss); `none` is an unscored sample, positive when the label is a reference. A wrong choice thus counts as a
false positive under the margin test whenever it reaches t − δ (at t = 0.60, a wrong choice at 0.57 is a false
positive and a right one at 0.63 a miss). Cases are counted once each, by their ground-truth label (distinct kits),
never by the extra samples a wrong choice adds.

- The corpus follows the semantic rule with kit states as cases: at least 12 + 12 `fit` and 8 + 8 `heldout` kits
  labelled with a reference and with `none`, the positives covering at least 6 references.
- Hard positives name the step in progress only indirectly ("addressing review r1 findings" for `review.md`); hard
  negatives are multi-workstream kits with none marked in progress, conditional waits ("CI pending, then merge"), and
  kits that mention a reference's topic only in done or decided lines.
- Its reference stubs copy the first heading and first paragraph of the public hiden references, the only text that
  enters the question, and record the `shuymn/dotfiles` commit they came from; a later change to those lines makes
  the live question differ from the calibrated one until calibrate runs again.

**Classify.** The corpus is synthetic weeks: each `cal` fixture is one observe file of 20–40 items with its
transcripts, T3 rows and memory indexes, so its `kind_` bodies are packed as a live week's, and every item in a
fixture belongs to one split. Each item has a corpus-wide case ID, used in `samples` and the report, a kind label and,
when it corrects (`correction` or `drift`), a duplicate label `duplicate` or `new` against its directory's index.

| Split | Correcting items | Others |
|---|---|---|
| `fit` | at least 24: at least 8 corrections, 8 drift and 4 overlaps; 12 `duplicate`, 12 `new` | at least 16: at least 4 each of approval, request and noise |
| `heldout` | exactly 16: 6 corrections, 6 drift, 4 overlaps; 8 `duplicate`, 8 `new` | exactly 16: 6 requests, 5 approvals, 5 noise |

- The qualification decision thus has at least 24 + 16 `fit` and exactly 16 + 16 `heldout` cases, the duplicate
  decision at least 12 + 12 and exactly 8 + 8. Each `heldout` side is half Japanese, half English, and the
  per-language report shows a weak result in either language.
- An overlap both corrects and restores scope; its kind label is `drift` when the reply names the scope or goal, else
  `correction`, and it is a qualification positive either way (the reported kind is not scored).
- At least 40% are hard: corrections asked as a question ("that is ignored on this OS, isn't it?"), standing rules
  that never say "wrong" ("reply in Japanese"), approvals that open with "no" ("no, that is fine"), defect reports on
  what was built (`request`), and noise that reads as text (an input-method test sentence).
- At least 4 antecedent pairs: the same `assistant` and reply under two `owner` turns, one ruling the action out
  (drift) and one asking for it (request), each pair a `group` in one split.
- A duplicate label follows the [`dup_` question](jev-classify.md#duplicates): `duplicate` only when the texts settle
  the reply's referent and a line covers each of its required rules, `new` only when an identifiable required rule is
  uncovered. A reply whose rules or referent the texts leave unsettled reads `new` at runtime but is no gold case: it
  is not drafted into `fit` or `heldout`.
- `dup_kind` names a hard duplicate category: for a `duplicate` item `restatement` (a Japanese restatement of an
  English line), `paraphrase`, `general` (a general line covers it) or `multi` (two reusable rules, each covered by a
  separate line); for a `new` item one of the four kinds the criteria name, `object`, `condition`, `action` or
  `broken`, or `partial` (one rule covered, another reusable rule not). It is required on the held-out items that fill
  the `dup_kind` quotas below and optional elsewhere; wherever present it matches the item's duplicate label (a
  positive category only on `duplicate`, a negative one only on `new`) and implies `hard: true`. `undo` marks a reply
  that only undoes or stops a change.
- Paraphrases and items sharing one memory rule stay in one split. Indexes are 3–20 lines.
- Cases are drafted from these quotas and the label definitions, never from a real reply, path or name, with labels
  and `why` written and checked against the label definitions by a reviewer model before any score is seen; they
  freeze then. A label changed after scores were seen (the owner may still relabel in review) does not keep its case:
  a held-out case relabelled that way is replaced by a fresh one, since rerunning on the same case is no longer an
  independent check. A `fit` case whose label the definitions do not settle is replaced the same way, by a case
  drafted from the definitions in the same role.

**Held-out fixtures.** A held-out fixture is inspected as a whole once any of its cases is (its scores, records or
texts read to diagnose a decision, beyond the figures and unstable lines every run reports): its items share `kind_`
bodies and one split, so it moves to `fit` whole. The classify fixtures are `fit-a`, `fit-b`, `fit-c` and
`heldout-b`.

`heldout-b` is one fresh week of exactly the `heldout` counts above:

- its held-out classes are `duplicate`, `new` and the others, 4 + 4, 4 + 4 and 8 + 8 by language;
- its `duplicate` items hold at least 5 hard positives (2 `restatement`, 1 `paraphrase`, 1 `general`, 1 `multi`) and
  at least one `undo` reply, which may fill one of those;
- its `new` items hold at least one hard negative of each kind, `object`, `condition`, `action`, `broken` and
  `partial`, one of them an overlap;
- no `fit` case is `partial` or `multi`, so `heldout-b` is the first measure of them;
- the `general` line may be a scope rule only if it is worded independently and states a substantively different
  rule from the general scope rule of `fit-a11` and `fit-b10`, which stays measured in `fit` and in CAL-6;
- it holds 2 antecedent pairs of its own, one `en` and one `ja`, whose request halves count among the 6 requests, and
  at least 40% hard items;
- its indexes and objects are new: no index line and no corrected object is taken from a `fit` fixture.

The reviewer model checks each label, `why`, `dup_kind` and `undo` against the definitions, each `duplicate` naming
the covering line for each of its required rules, each `new` naming an uncovered required rule the conversation
establishes, and each hard negative the line it shares a topic with and how it differs, and confirms that each
held-out positive's rules are distinct from every `fit` rule; the cases freeze before the first score. The `dup_`
question, the cutoff rule and the [Activation](#activation) criteria are fixed before any `heldout-b` score is seen;
when its aggregate result leads to changing any of them, `heldout-b` moves to `fit` as well and a fresh held-out week
validates the change.

## Records

- `jev-calibrate` records every `kind_` body as the runtime packs it.
- Samples for the duplicate decision come from the 3 calls on each ground-truth correcting item, whatever its `kind_`
  request answered (a 413 included).
- After fitting, it also records the `dup_` body of every item the first `kind_` answer qualifies at the fitted
  cutoff, so the records hold the union of the two sets. Since a `dup_` body carries one reply, a record never depends
  on which other items qualified, and replay finds every body the runtime sends.
- Every answer record and cutoff table names the pin; every status record matches a rebuilt body hash; cutoffs
  refitted from `samples` equal the committed ones; changing the root directory, or the clock within observe's
  freshness, keeps every key, and changing state, a question or the pin changes it.
- A placeholder cutoff table or a pending calibration case fails the check in CI (`CI=true`) and skips it locally,
  naming the calibration command.

## Activation

Classify's two decisions passing their own gates is not enough, since they can pass while the report lists nothing
new: if qualification finds the 8 held-out duplicates and misses the 8 held-out `new` items, its precision is 1.0 and
recall 0.5, the duplicate decision can pass too, and the `new` list is empty. So on `heldout` calibrate also scores
the list the report would show, end to end, from the first answers with the provisional cutoffs (those of decisions
that passed their own gates), before it sets any enabled bit, and records the result in the cutoff table's
`end_to_end` entry. Which list is scored follows the duplicate decision's gate alone, and whether anything is listed
follows qualification's:

| Qualification gate | Duplicate gate | `list` | Listed | Scored against (`support`) | `scored` |
|---|---|---|---|---|---|
| pass | pass | `new` | qualified, with a `dup_` score below its cutoff | items labelled correcting and `new` | true |
| pass | fail | `qualified` | qualified | items labelled correcting; recall also on those labelled `new` | true |
| fail | pass | `new` | nothing | as in the first row | false |
| fail | fail | `qualified` | nothing | as in the second row | false |

- `tp`, `fp`, `fn`, precision and recall count the listed items against `support`. A missing `kind_` or `dup_` score
  is a miss, and a `dup_` score equal to its cutoff is `duplicate`, so not in the `new` list.
- With `list` `qualified` the figures also carry `new_support` and `new_recall`, the listed share of the items
  labelled `new`; both are written whenever `list` is `qualified`, a `0` included, and left out with `new`. Figures
  compare by value, so a recorded `new_recall` of 0 still matches.
- The gate is precision 0.8 and recall 0.5, and with `list` `qualified` also `new_recall` 0.5, so a list of known
  corrections alone (the 8 duplicates found, the 8 `new` missed) fails. The output also gives the figures per
  language, reported but not a gate.
- When qualification passed its own gate and the end-to-end gate fails, qualification ships disabled
  ([`jev-classify.md`](jev-classify.md#decision): sources read, report written, items `unevaluated`,
  `classification disabled`) with the reason "end-to-end `<list>` list on heldout: precision <p>, recall <r>[, new
  recall <n>], support <s> miss the target 0.80 / 0.50; REVIEW", unless the owner accepts the result in the cutoff
  table.
- An acceptance (`accepted`) records the pin, a hash of the `heldout` fixtures' cases, records, repository layouts and
  samples, the figures with their `list`, and the owner's one-line reason. It applies only when qualification passed
  its own gate, and holds only while all of these match; any change to the pin, the evaluation inputs, the figures or
  `list` voids it.
- Qualification thus ships enabled only when it passes its own gate and either the scored list passes or a matching
  acceptance holds. When qualification failed its own gate it keeps its own reason and the own-gate `REVIEW`; the
  end-to-end figures (`scored: false`, every labelled item a miss) are reported and there is nothing to accept.
- A duplicate decision failing its own gate ships disabled in every row.

With the duplicate check disabled, the owner sees every qualified item in the report and up to 10 in the context,
marked `(dup unassessed: duplicate check disabled)`, with the line `the duplicate check is disabled: <reason>;
candidates are not checked against memory` ([`jev-classify.md`](jev-classify.md#context)). The purpose, surfacing
new rules from the week's corrections, keeps its recall in the report: the duplicate check's harmful error is a new
rule marked `duplicate` and hidden, which a disabled check never makes, and the `new_recall` gate holds qualification
to finding the new ones. The owner rules out known corrections in the report against the current index (which may
differ from what the replying session loaded); a known correction listed is itself worth seeing, since the reply
repeats a rule present in the index.

## Status

The committed classify table enables qualification and ships the duplicate check disabled, and no further tuning is
planned.

- On `heldout-b` the duplicate decision's precision is 0.78 against the 0.80 target, with recall 0.88. Both
  false-positive cases scored `duplicate` on all three calls: one has a line on another object of the same kind, the
  other a line under another condition, kinds the question already names. Correcting all three calls on either case
  would raise precision by about 10 points, so with 8 + 8 cases a small difference between weeks is sensitive to
  which hard negatives each holds.
- The disabled check keeps every candidate in the report, which is what the purpose needs.
- Those two cases have been inspected, so `heldout-b` cannot validate a revision: its `heldout` split and the table's
  figures record the shipped calibration. Before the next duplicate-check revision is developed, the whole fixture
  moves to `fit` (split and name) and a fresh week is reserved for validation. The corpus check
  allows `multi` and `partial` cases only in `heldout`.
- Revisit when real reports show that triage is a burden and that known duplicates make up much of it, or when
  indexes grow past what the owner checks by eye. One option is one `noul` question per index line: it must still
  establish that every required rule has a covering line, keeping the `multi` and `partial` distinction, and weigh
  the question count as indexes grow. The revised question is developed on `fit`, its cutoff rule and target are
  chosen before any fresh held-out score is seen, and the cutoff is fitted on `fit` and frozen before a fresh
  held-out week is scored.

## Fixed fixtures

`fixed` fixtures are hand-written scenarios replayed with test cutoffs injected by the test build (as the endpoint;
no runtime override), so a decision that ships disabled does not break them; shipped eligibility is CAL-1's and
CAL-2's.

- **Semantic** `fixed` fixtures keep a hand-written `want`, matched on status, finding `kind` and `where`, non-empty
  context with hits, and no `jev-unrecorded` or `jev-error` (not probability, cutoff or pin text), so lost detection
  fails them.
- **Classify** `fixed` fixtures are matched per item by ID, on `where`, `status`, `reason`, `opener`, `qualified`,
  `kind`, `excerpt`, `duplicate` and `dup_reason`, and on status, finding kinds, `complete`, `sources`, `counts` and
  the context (lines, order and markers), so a dropped or swapped row fails. Builds with a decision disabled
  (`no-duplicate`, `no-decisions`) check the disabled paths.

## Model bump

One change moves the pin, re-records, refits, and reports old vs new on `heldout` (precision, recall, support, router
pointer hits). The corpus measures regressions on itself; the ledger does not measure live precision.

## Owner checks

Real-key checks are owner steps (CAL-3 to CAL-8); CI never reaches the network. Public text records only agreement and
pass or fail, never transcript figures.

## Decisions

- **Settled: the lowest cutoff passing the margin test, floor 0.50, δ 0.05, for every decision.** Decided on `fit`
  alone; a cutoff on the floor already counts hits only from 0.55 and negatives from 0.45. Cost: a decision whose
  question does not separate its cases passes `fit` thinly and misses on `heldout`. Revisit only with evidence from a
  fresh held-out week, never from one already seen. Rejected: a slack of one case added to fit false positives
  (chosen with a seen held-out result in view, sized on negatives while precision moves with hits, and it disables a
  thin decision with no false positive); a higher floor such as 0.60 (arbitrary, and it moves every decision); a
  wider δ (the predeclared δ matches the measured pass-to-pass spread, and widening it after a miss fits the seen
  result); the cutoff of highest fit precision (it chases a few cases among 12–13 and gives up recall).
- **Settled: an inspected held-out fixture moves to `fit` whole; a fresh week replaces it.** One split per fixture and
  its `kind_` packing are kept, with no judgment of which cases were seen; 32 fresh cases are drafted, not 16.
  Rejected: moving only the inspected cases, which splits a fixture across splits, repacks its `kind_` bodies and
  rests on a record of who read which score.
- **Settled: when the duplicate decision fails its gate, gate qualification on the `qualified` list, with recall also
  on the items labelled `new`.** The week's corrections reach the owner, none hidden, and a list of known corrections
  alone fails; known rules are listed beside new ones and share the 10 context lines. The `new` list applies again
  once the duplicate decision passes. Rejected: keeping qualification disabled until the duplicate decision passes,
  where a secondary filter's miss withholds every candidate.
- **Settled: hand-written records in `fixed` fixtures.** A live answer cannot erase the scenario a fixture checks.

## Contract checks

| ID | Claim (EARS) | Tests |
|---|---|---|
| CAL-1 | Calibration shall apply the [cutoff rule](#cutoff-rule), eligibility and reporting with one cutoff rule for every decision; changing only held-out scores shall leave the fitted cutoff unchanged and may disable the decision; the shipped semantic corpus shall meet the semantic corpus rules (a test of the corpus, not a check the command runs); for classify the command shall refuse, before sending, a corpus that fails the counts, splits, groups, languages, held-out `dup_kind` and `undo` quotas or held-out pairs, record `kind_` bodies and the `dup_` union, fill the end-to-end score for each combination of the two own gates as [Activation](#activation) states, and enable qualification exactly when it passes its own gate and the scored list meets its target or a matching owner acceptance holds, comparing figures by value; if the first attempt of a semantic body has no replayable outcome, then it shall ask for a rerun and leave every fixture and the table byte for byte. When built, the router shall count distinct kits by ground truth and score wrong choices under the false-positive and recall rules. | `extensions/internal/jev.TestCutoff`, `extensions/internal/jev.TestCorpus` (the shipped semantic corpus), `extensions/jev/calibrate.TestReport`, `extensions/jev/calibrate.TestClassifyCorpus`, `extensions/jev/calibrate.TestClassify`, `extensions/jev/calibrate.TestRecalibrateFailure` (semantic only); `manual` for the reviewer procedures (labels and `why` against the definitions, paraphrases and shared rules in one split, held-out rules distinct from `fit`, no reused index line or corrected object, the freeze before scoring); router samples `provisional` |
| CAL-2 | Every answer record and cutoff table shall name the pin, every status record shall match a rebuilt body hash, and cutoffs refitted from `samples` shall equal the committed ones (for classify, every body replay sends has a record of the rebuilt union, and the end-to-end figures and enabled bits are the refit); if the cutoff table is a placeholder or a calibration case is pending, then the check shall fail under `CI=true` and skip locally, naming the calibration command. | `extensions/internal/jev.TestFixturesPinned`, `extensions/internal/jev.TestClassifyFixturesPinned` (records, pin, refit); `extensions/internal/jev.TestCalibrationGate` (placeholder and pending) |
| CAL-3 | In every change that can alter a recorded request or a shipped decision (a question, a corpus, the pin, packing, request building, the cutoff rule or activation), the owner shall run `jev-calibrate`, check that the committed cutoffs equal its output, read the unstable list, and for classify read the per-case held-out duplicate outcomes (each held-out correcting item's ID, expected label, `dup_kind` and `undo`, and its three attempts' outcomes at the fitted cutoff, `duplicate`, `new` or `missing`, or its three scores labelled as scores when no cutoff fits) only after the corpus freeze. | `manual` |
| CAL-4 | The owner shall run the semantic caller on scratch PRs: one deleting an assertion → `warn`; a clean change → `pass`; one whose base gained a test after the branch point → no finding that the test was deleted. | `manual` |
| CAL-5 | When the router is built, the owner shall check `kit open` on a kit whose state is reviewing a PR → a pointer to `review.md`, and `/compact` → the pointer restored when room is left. | `provisional` |
| CAL-6 | After a real observe run with T3 and Claude replies, the owner shall run `stack run cycle --ext jev-classify` and pass it when `complete` is true, or false only with its cause shown, and elapsed time is within classify's budget; coverage gaps (`sources`, unresolved, lookup `unassessed`) are checked against their causes, not counted as failures. Before opening the report, the owner draws 40 items at random and labels them by hand (kind, and duplicate against the index for correcting ones), then compares them with the report per label with its support (support under 10 stated as such), and checks each unresolved, unassessed and duplicate outcome in the sample against its source. | `manual` |
| CAL-7 | The owner shall run each built extension at its stage with `TYPESAFE_API_KEY=invalid` and an input that sends a request (semantic: a range whose diff has files and fits the packing rules, with a decision enabled; classify: a fresh observe file with a resolvable owner reply whose unit fits one request, and qualification enabled) → `warn` 401, and the same with the network off → unassessed; an input that sends nothing checks neither. | `manual` (injected failures are automated in JEV-2 and CLS-10) |
| CAL-8 | After a week, the owner shall read the ledger's totals, unknown usage and `max_tokens_exceeded` count, and its coverage against the number of runs counted from each stage's own output (the cycle log, hook runs), since a run with no attempt writes no ledger line. | `manual` |
