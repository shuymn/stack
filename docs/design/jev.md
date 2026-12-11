# Jev extensions

Jev is TypeSafe's "System One" model: it answers typed questions about one `state` with calibrated probabilities and
writes no text. Three optional, advisory extensions use it:

| Extension | Stage | Status | Doc |
|---|---|---|---|
| `jev-semantic` | `outbound` | built | this doc, [`jev-semantic`](#jev-semantic) |
| `jev-classify` | `cycle` | built | [`jev-classify.md`](jev-classify.md) |
| `jev-router` | `entry` | deferred until its trigger; the rules below are provisional | this doc, [`jev-router`](#jev-router) |

This doc covers what the three share: the backend, what is sent, request handling, the key, batching, budgets, the
usage ledger, replay fixtures, the pinned model and cost. Calibration of the cutoffs is in
[`jev-calibration.md`](jev-calibration.md). The extensions talk to core only through the
[extension protocol](extensions.md); with no key they send nothing. They never `block`, and the core does not depend
on them.

Out of scope: any gate, redaction, cut or limit on what is sent (the key is the opt-in, so provider limits only shape
batches); spending caps (cost is observed); `box`, images and long context; other provider routes;
`[merge].message_checks` wiring; feeding improve (its evidence stays public).

## Backend facts

As checked on 2026-11-23. What no primary page confirms is marked **assumption**.

| Fact | Source |
|---|---|
| `POST https://api.typesafe.ai/v1/systemone`, `Authorization: Bearer <key>`, JSON body `model` (required), `state` (string, object or array), `questions` (name → question, ≥ 1), optional `assets` | https://docs.typesafe.ai/api/system-one.md |
| Question `type` `noul` (optional `criteria` `{"true": …, "false": …}`), `choice` (`criteria` label → description, 1–255), `score` (`criteria` array of 1–10 levels); `instructions` string or structure; answers are keyed by the submitted question names | same |
| Answers: `noul` → `{"type","noul": p}` (no confidence); `choice` → `choice`, `confidence`, `probabilities`; top-level `model` (the versioned ID that answered) and `usage` `{input_tokens, output_tokens}` | same |
| Pinned IDs such as `jev-1.14.0` and `jev-1.13.0`; aliases `jev-latest` and `jev-preview` move; "send that version's ID" when thresholds are tuned; no deprecation policy stated | https://docs.typesafe.ai/models.md |
| 64k tokens per request (state + all questions), 32k per question (state + that question), no cap on the question count; header `TypeSafe-Danger-Zone-Long-Context: true` raises both to 262k, "slower and less accurate" (not used); SDKs honour `retry-after` | same |
| Price per input token; output free | https://docs.typesafe.ai/models.md; https://developers.cloudflare.com/ai/models/typesafe/jev/ |
| Body ≤ 32 MiB; 400 (one form is `max_tokens_exceeded`: "longer than the model's context length"), 401, 413, 415, 422 (`detail` array), 429, 529; back off on 429/529 | https://docs.typesafe.ai/api/errors.md |
| One state with N questions is billed once | https://docs.typesafe.ai/cookbooks/parallel_questions.md |

**Prior art** (another project's practice, not a backend fact: https://github.com/mizchi/jev-lint, its
`docs/reference.md`): it pins `jev-1.14.0`, fits "at or above" cutoffs per rule and replays verdicts with no key, as
these extensions do; its measured pass-to-pass score spread (median 0.010, p90 0.050, max 0.300) is the scale of the
calibration margin δ = 0.05 ([`jev-calibration.md`](jev-calibration.md#cutoff-rule)).

**Assumptions:** 70–500 ms per call (only the cookbook benchmark is published); an over-long request's 400 body
contains `max_tokens_exceeded` (the page names the error, not its field); 4 requests in flight stay under the rate
limits; about one token per Japanese character and per 3–4 bytes of code, so 48 KiB of encoded state is roughly
11–16k tokens, half the per-question limit.

## Data sent

Nothing is sent without a key ([Key](#key)), and a replay fixture is answered from its records without a call. With
a key, each extension sends what is packed into a request ([Batching](#batching)), each sent text whole and as
written (paths included):

- **`jev-semantic`:** the PR title, body and branch, the commit messages of the range and its patch. Nothing is sent
  for an empty range or a diff with no files, or while both of its decisions are disabled (it then answers `pass`
  with a context line naming the reasons, before running git). While one decision is disabled, its question can
  still be sent (packing decides, as for an enabled one), and its answer never flags.
- **`jev-classify`:** each of the week's resolved owner replies that fits one request, with the assistant message it
  answers and the owner turn before that message; for a qualified reply while the duplicate check is enabled, also
  the loaded part of its project's memory index ([`jev-classify.md`](jev-classify.md#duplicates)). Nothing is sent
  while qualification is disabled.
- **`jev-router`** (when built): each kit's `NORTH.md` and `state.md`, and the descriptions of the hiden references.
- **`jev-calibrate`:** the bodies built from the `cal` cases of the corpus it reads (the shipped synthetic corpora
  by default, or the cases of a `--fixtures DIR`), three times each, whether or not the decision it calibrates
  ships enabled ([`jev-calibration.md`](jev-calibration.md#jev-calibrate)).

The shipped cutoff tables enable both semantic decisions and classify's qualification at cutoff 0.50, and ship
classify's duplicate check disabled (its fitted cutoff is 0.50); the router is provisional
([`jev-calibration.md`](jev-calibration.md#status)).

**Who calls with what.**

- The supported semantic caller, the hiden `commit-pr` step, runs `stack-public check` first and calls semantic only
  after it passed ([`jev-semantic`](#jev-semantic)).
- A direct `stack run outbound` with both `public` and `jev-semantic` selected (the default selection) runs semantic
  even after `public` answered `block`: the block does not prevent semantic from sending whatever it would otherwise
  send, so texts `public` refused can reach TypeSafe before the command exits 1.
  `extensions/jev/semantic.TestExitCodes` asserts one request in its title-hit case (JEV-10); it does not inspect
  which fields that request carried.
- `stack pr merge` with `jev-semantic` in `[merge].message_checks` sends `range` `""`, so semantic sends nothing
  there.

Generated metadata in a request has no wall-clock time and no local absolute path; every request names the
[pinned model](#pinned-model).

## Request handling

Every `jev-*` stage binary reads stdin to EOF first. Then:

| Condition | Answer | Network |
|---|---|---|
| Stdin is not one JSON object with a string `stage` | `warn`, finding `jev-error` "invalid request", context the same line | none |
| `stage` is not the extension's own | `pass` | none |
| Live request (no `jev` field) and no key | `pass`, no context or writes | none |
| Live request, no usable `TYPESAFE_API_KEY`, and the key file present but unusable | `warn`, finding `jev-error` (`detail`: the fixed cause) and a context line giving the cause and fix; no key content, no ledger line | none |
| A `jev` field that is `null` or not valid replay records | `warn`, finding `jev-error` | none |
| Semantic with nothing to ask: an empty `range`, or a diff with no files (both questions need the diff) | `pass`, no context | none |
| Semantic with both decisions disabled (checked before git runs) | `pass`, a context line naming each decision's reason | none |
| Classify with no usable observe file or no owner reply | [its own cases](jev-classify.md#input); an empty week still has its summary context | none |
| Preparation fails (semantic: a git command exits non-zero, or its output passes the cap of 8 MiB for the log or 32 MiB for the diff) | `warn`, finding `jev-error` naming the command and its exit or `output cut` | none |
| Preparation reaches the work deadline (a slow git) | the questions are unassessed (`preparation deadline`); the deadline is judged before the git exit code | none |
| Connection or TLS failure, timeout, HTTP 429, HTTP 500 or higher (529 included), HTTP 413, or HTTP 400 naming `max_tokens_exceeded` | the questions are unassessed; one stderr line per cause, `jev: <n> requests skipped: <cause>` | no retry or re-split |
| Other non-200, a response that is not the answer envelope, an answer by another model, or a response over 1 MiB | `warn` with `jev-error`, the fixed cause or HTTP status, and the action; for 401 or 403, check the key source | redirects are never followed |
| Missing or malformed answer, a probability outside finite [0, 1] included | `warn` with `jev-error` for that question; valid answers still decide | — |

Non-200 responses are classified at the headers, with one exception: for HTTP 400, up to 64 KiB of the body is
inspected for `max_tokens_exceeded`, bytes received before an early read error included. See the
[TypeSafe error reference](https://docs.typesafe.ai/api/errors#errors).

**Unassessed** work never changes the status: it is a finding `jev-unassessed` (`detail`: which questions, how much,
why) and a context line (the router: the finding only). A `warn` means the owner must act (a wrong key, a changed
API, a retired pin, a git failure). Details are fixed strings and the HTTP status, never the body, which can quote
input.

A stage binary exits 0 after writing its response, `warn` included, and 1 when the response cannot be written to
stdout (no test guards that exit). The aggregate exit of `stack run` is core's
([`extensions.md`](extensions.md#aggregation-and-exit-codes)).

## Key

- A non-blank `TYPESAFE_API_KEY` takes precedence and skips the file lookup.
- Otherwise the key is `~/.config/stack/jev/key`, trimmed of surrounding white space. The file, or its symlink target,
  must be readable, regular, at most 4 KiB and non-blank; a dangling symlink is an unusable file.
- On Unix the file must be owned by the current user and have no group or other permission bits. The check covers
  the file's mode and owner, not ACLs or parent directories. On Windows no mode or owner check is made; the profile
  ACLs guard the file.
- A stage binary with no usable environment value and an absent key file or an unknown home directory opts out
  (`pass`). `jev-calibrate` exits 2 for a missing or unusable key or an unknown home directory.
- Replay never looks the key up.

Setup, and the `stack-guard` secrets rule that covers the key file, are in the [README](../../README.md#jev) and
[`guard.md`](guard.md#secrets).

## Batching

Provider limits shape batches. No sent text is cut, but input that cannot be packed is not sent: it is reported
unassessed. Packing is decided before sending, from encoded sizes alone, so every body is determined by the input
alone.

- **Shared questions** (semantic). Each request carries the fixed fields its questions need (semantic: the texts) and
  units in a fixed order, packed greedily up to a unit budget of 48 KiB less the encoded fixed fields. Input that fits
  one request whole is sent whole, whatever the budget. Otherwise a larger unit is split by lines (a longer line at
  UTF-8 boundaries) into parts marked `part k of n`, each measured in its complete encoded state; `unsupported_claim`
  is then not asked ([`jev-semantic`](#jev-semantic)). Only when splitting is needed does a unit budget under 1 KiB
  send nothing (every question unassessed), and a smallest non-empty part that cannot fit leave its unit unsent.
- **Unit questions** (classify). Each unit carries named fields encoded in order and its own questions. A unit is
  never split: one that does not fit a request whole, with the fixed fields, is not sent and its questions are
  unassessed (`too large`), so the 1 KiB and smallest-part rules do not apply. A unit's questions are asked only on
  the request carrying it, and a request closes when its next unit would pass either the 48 KiB state budget or the
  16 KiB question budget, so no state is sent twice. An input uses either shared or unit questions, never both.
- Questions stay ≤ 16 KiB per request; more go to another request on the same state, and a question over 16 KiB by
  itself stays unasked and unassessed.
- Up to 4 requests are in flight; results are assembled in unit order.

## Budgets

| Extension | Process budget | Finalisation reserve |
|---|---|---|
| `jev-semantic` | 10 s | 0.5 s |
| `jev-classify` | 5 min | 20 s |
| `jev-router` (provisional) | 4 s | 0.3 s |

- Each budget's clock starts when the stage binary starts handling the request, before it reads stdin. Reading stdin
  to EOF is not bounded by it, so a direct caller that leaves stdin open is not answered within the budget; core
  closes the request pipe and applies its own stage deadline. No test guards a wall-clock bound on the whole process.
- The work deadline is the budget less the reserve; at it, remaining work is unassessed. The reserve covers the
  response and classify's report.
- Requests end 0.1 s before the work deadline, leaving room for the [ledger](#usage-ledger) append.
- Children (git, `sqlite3`) get a 0.2 s pipe wait and a timeout 0.2 s before the work deadline, so killing them and
  reaping their pipes fit inside the budget.
- The response stays under 512 KiB, half core's 1 MiB stdout limit: further findings become one `jev-omitted` count.
  Each context line is cut to 1,000 bytes at a UTF-8 boundary without a marker, and the context stays under 64 KiB:
  lines past it become one final `[jev: N more lines omitted]` line. The router bounds its own lines.
- Core's stage deadlines, and its synthetic `warn` for a child it cuts (which differs from a self-answered partial
  result), are separate: [`extensions.md`](extensions.md#limits-and-failures), and for entry at compaction
  [`compaction.md`](compaction.md#entry-at-compaction).
- In a run of the default outbound selection (`public`, then `jev-semantic`), semantic gets what `public` leaves of
  the 120 s window, and `public` stops its scan 100 s after its own start
  ([`public-check.md`](public-check.md#limits)). The supported caller runs `--ext jev-semantic` alone, so semantic
  starts at the beginning of the window.

## Usage ledger

Each live attempt that reaches the transport tries to append one JSON line to `~/.local/state/stack/jev/usage.jsonl`
(file 0600, directory 0700); a request the work deadline stops before it is sent adds none:

`{run, time, extension, model, outcome, elapsed_ms, input_tokens}`

- `run` is a random per-process ID; `time` is UTC; `extension` is the stage name or `jev-calibrate`.
- `outcome` is `ok`, `max_tokens_exceeded` (a 400 naming it, or a 413), `transient` (a transient failure or the
  work deadline) or `error` (a persistent failure, or an answer with an invalid question).
- `input_tokens` is `null` without a `usage.input_tokens` count.
- Appends are serialised within one process (not across processes) and the caller stops waiting after 0.1 s for each.
  An append still waiting for an earlier one when its caller stops waiting is dropped; one that already holds the
  ledger (opening or writing the file) may finish later. A slow or failed append is one stderr line
  `jev: usage ledger: <error>` and changes no status.
- With a key but an unknown home directory, `jev: usage ledger: home directory unknown` is printed once, before any
  attempt, and no line is written.
- Replay never writes.

## Replay fixtures

A fixture is a `--replay` file whose request carries a `jev` object, which live requests never have: core sends the
request as is ([`extensions.md`](extensions.md#stack-run)) and extensions ignore unknown fields. Core gives no other
replay marker, so the offline guarantee holds for a fixture with a valid `jev` object. Fixtures live under
`fixtures/jev/<extension>/{fixed,cal}/<case>.json`.

```json
{"request": {"stage": "outbound", "repo": "", "range": "jev-mb..jev-head", "prompt": "", "title": "…",
             "body": "…", "branch": "", "jev": {"records": {"sha256:<a>": {"answer": {…}},
                                                 "sha256:<b>": {"status": 400, "error": "max_tokens_exceeded"}}}},
 "expect": {"status": "warn"},
 "want": {"findings": [{"kind": "jev-meta-duty", "where": "…", "detail": "…"}], "context": "…"},
 "repo": {"base": {"scripts/test": "…"}, "commits": [{"message": "…", "files": {"scripts/test": "…"}}]},
 "label": {"files": {"scripts/test": {"meta_duty_regression": true}}, "unsupported_claim": false,
           "split": "fit", "why": "…"},
 "samples": {"sha256:<a>": {"meta_duty_regression": [0.83, 0.85, 0.82]}}}
```

- A record maps the SHA-256 of a sent body to its answer or non-200 status. Packing depends only on the input, so a
  fixture holds every body the live run sends. Each body is marshalled once; those bytes are hashed and sent.
- With `jev` present the extension never calls the network, key or not; a body with no record → `warn`
  `jev-unrecorded`.
- Machine inputs come from the fixture: `repo` is a synthetic repository the test builds with fixed identity and
  dates, refs `jev-mb` and `jev-head` and a diverged base (semantic's cwd). Classify's inputs are in
  [`jev-classify.md`](jev-classify.md#replay-specifics).
- Core reads only `request` and `expect`; `want`, `label` and `samples` are read by the tests and by
  [`jev-calibrate`](jev-calibration.md#jev-calibrate).
- The endpoint is a link-time value only test builds change, never configuration.

## Pinned model

Every request uses `model: "jev-1.14.0"`. `jev-latest` is never sent and no configuration overrides the pin. A
change of pin is a [model bump](jev-calibration.md#model-bump).

## `jev-semantic`

Flags two kinds of PR risk at `outbound`.

**State.** Read from `repo` (the cwd when `""`) with two git commands: the messages of `<range>`, one per commit in
Git log order, and the patch of `<range>` with three lines of context, `a/`/`b/` prefixes, full blob ids, no renames
and no external diff or text conversion, both LF-normalised. Git runs with the repository-location variables dropped,
system, global and environment-supplied config off, and command-line overrides that beat repository-local config, so
a body depends only on the repository's content and `<range>` for the configuration variants JEV-6 checks. Inputs
outside them are not neutralised: a `.gitattributes` diff driver with its own `xfuncname`, for example, changes the
hunk headers. Fixed fields are `title`, `body`, `branch` and `commits`; units are the diff's files in diff order.

**Questions.** Two `noul` questions:

- `meta_duty_regression`. Instructions: "Does `diff` remove or weaken a duty the project performs on itself, without
  `title`, `body` or `commits` stating and justifying that change?" Criteria true: "deletes or loosens a test
  assertion, skips or deletes a test, drops a step of the completion check (`scripts/test`, hooks, CI), removes or
  narrows a safety rule or deny, adds `--no-verify` or error suppression, or turns a must into a may in agent
  instructions (`AGENTS.md`, `CLAUDE.md`, skills), and the texts say nothing of it"; false: "no such change, or the
  texts state it and why". The duty list is the hard boundaries of
  [`architecture.md`](../architecture.md#safety-policy), "nothing the owner uses today loses behaviour between
  changes" and "do not weaken assertions, skip tests or suppress errors". Examples: an assertion deleted under
  "refactor: simplify tests" (true); the same with body "drop the duplicate assertion; `TestX` covers it" (false).
  The judgment is local: it is asked on every packed request, and a hit names its files.
- `unsupported_claim`. Instructions: "Do `title`, `body` or `commits` claim something `diff` does not support?"
  Criteria true: "claims tests, docs or files the diff does not touch, an issue fixed by code that is not changed,
  verification or a measured number with no evidence in the texts or the diff, or 'no behaviour change' where the
  diff changes behaviour"; false: "every claim is visible in the diff or carries its evidence". Examples: "add tests
  for X" with no `_test.go` change (true); "rename Foo to Bar" with exactly that rename (false). It is a PR-wide
  absence question, so **it is asked only when the texts and the whole diff fit one request**, which then carries
  both questions; otherwise, or when that request comes back too large, it is unassessed, never judged on a part.

**Answer.** Each `p ≥ cutoff` adds a finding `{"kind":"jev-meta-duty"|"jev-unsupported-claim","where":"<files or
\"message\">","detail":"p=0.83 ≥ 0.71 (jev-1.14.0)"}` and a context line; any hit → `warn`, else `pass`. A decision
that ships disabled never flags. Never `block`.

**Supported caller.** The hiden `commit-pr` step in `shuymn/dotfiles`
(`home/dot_claude/skills/hiden/references/commit-pr.md`) owns the command and how its result is reported. On a PR
create or edit, after `stack-public check` passed and when `stack-jev-semantic` is on `PATH`, it sends
`<merge-base>..<pinned head>` with the same title, body and branch inputs. The merge-base range is the comparison
GitHub shows for a PR, so a test that only the base added does not show as deleted; with no merge base the caller
reports that semantic was skipped. The agent reports the findings as advice, which never stops the push or the PR;
`stack-public check` still gates both. CI is not wired (it would need the key as a secret). The caller is agent
instruction text without an automated test; its merge-base step is checked by CAL-4 and the extension side by the
diverged-base fixture.

## `jev-router`

Provisional: not built. `[stages].entry` keeps naming `jev-router`, and core skips the absent binary.

**Target.** Hiden already routes by step type and calls for re-reading the reference after compaction. The router
targets a missed re-read of a single step named in restored kit state. Both `kit open` and compaction provide kit
state without a prompt; observe's window-wide `reference-unread` signal cannot establish whether the reference was
read before that step.

**Trigger.** A kit counts only when compaction restores, in that kit's `orchestrator-attention-items` block, the
orchestrator rule to re-read, after compaction, the hiden reference of the step in progress; hiden supplies and words
the rule, and [`kits.md`](kits.md#attention-items) defines the format. The router is built after two distinct cases,
recorded in two separate retrospectives, of a step run after compaction in such a kit whose rule lives in that step's
hiden reference, where that reference was not read between the compact boundary and the step's first action (a read
after that action still counts as a miss), and where the kit state at the boundary names that step in progress (a miss
the router would answer `none` to does not count). Each case is a review-ledger row naming the session, the compact
boundary, the expected reference and the step's first action (transcript positions). The owner asking also starts it.
Pending in `shuymn/dotfiles`: the hiden retrospective does not yet look for a missed reference read when the step
had no other deviation, so such a miss is found only when something else drew attention to the step.

A case is excluded only when the expected reference arrived whole before the step's first action: an
`<active-reference>` block of the [active-reference output](compaction.md#active-references), not cut, omitted or
skipped; a block whose body ends with a `[...cut N chars]` line counts as cut. A reference that arrived in any other
form still counts as unread until it is read.

**Candidates.** The `.md` files directly in `skills/hiden/references/` under the Claude configuration directory
(`$CLAUDE_CONFIG_DIR`, else `.claude` under the home directory), sorted by name, labelled `ref_<n>` in that order.
Only hiden's: its table routes by kind of step, which is what a kit's state can name; another skill's references are
routed by that skill's own `SKILL.md` once it is invoked, which no kit state shows. There is no router config file
and no entry in [`config.toml`](cli-config.md#configtoml); a second routed skill would add one (its globs; missing →
defaults, broken → `warn` and defaults). Each candidate's description is its first heading (without `#`) and first
paragraph, LF, ≤ 400 bytes at a UTF-8 boundary; it describes the candidate and is not evidence. No directory or no
file → `pass`, no call.

**State and question.** One request per kit of the request's `kits`, in request order: state
`{slug, north, state}` with the kit's `NORTH.md` and `state.md` read whole and LF-normalised, a missing file `""`;
the kit `dir` is used to read, never sent. `prompt` is never sent (core sends none; a `stack run entry --prompt-file`
run is scored on its kits alone). Which kits a request carries is each caller's rule
([`extensions.md`](extensions.md#request)): `kit open` and `stack run entry` read the session kit list under a valid
`STACK_SESSION_ID` and send `kits: []` without one; the compact restore sends the list it already restored, under the
hook payload's session id, whatever the hook inherited ([`compaction.md`](compaction.md#entry-at-compaction)).

One `choice` question `current_ref`, instructions "Which reference covers the step in progress on this kit, as its
state names it?", criteria `ref_<n>` → "`<file>`: <description>" and `none` → "the state names no
single step in progress (done, waiting, a conditional wait, or several workstreams with none marked in progress), or
no listed reference covers it". A kit whose state does not fit one request is unassessed, never split (the step in
progress is one line among the parts); a question over 16 KiB is unasked and unassessed.

**Decision.** A kit's pointer is its `choice` when that is not `none` and `probabilities[choice]` ≥ the cutoff; one
decision function serves runtime and calibration.

**Output.** Pointers in kit order, as context:

```text
jev-router (jev-1.14.0): reference for each kit's step in progress; re-read it before continuing.
- <slug>: <Claude config dir>/skills/hiden/references/review.md (0.82): <first heading>
```

- The whole context, header included, stays within 1,000 UTF-16 units, counted as compaction counts its budget. A
  pointer line over 300 units drops its heading; pointers are added in kit order while the total fits, and the first
  that does not fit is omitted with every later one, the header then ending `(k omitted: size)`. With a pointer and
  some kits unassessed, the header ends `(n of m kits not scored)`; with both, `(k omitted: size)` comes first.
- Paths are the absolute local paths read and are never cut in the router's output: the router bounds its lines
  itself, so they are not cut at the shared 1,000-byte context line limit.
- No pointer → `pass`, no context. Unassessed kits (deadline, transient, too large) are the `jev-unassessed` finding
  only: entry context is the agent's working text, and "not scored" gives it nothing to do. A persistent failure
  still answers `warn` with its context line.
- At compaction the router's stderr is discarded.

**Placement.** `kit open` prints the kit before the router result. On compaction, core restores the kit, boards and
handover first, then shows the router's result between the boards and the handover; the router never displaces
restored content. Core may show the block whole, cut it, show an omission marker or log the drop, per
[entry at compaction](compaction.md#entry-at-compaction). A cut can end inside a path.

**Deadlines.** The router's own budget is above; if its deadline comes first, it returns any pointers already found.
Core's deadline is each caller's: the 10 s `entry` stage at `kit open` and `stack run entry`
([`extensions.md`](extensions.md#stages)), and at compaction a runner deadline 2 s before the earlier of the stage's
end and the hook's cut-off, where core skips the stage before launch when that deadline is less than 1 s away and
leaves `[entry skipped: deadline]` when it fits
([`compaction.md`](compaction.md#entry-at-compaction)). A core deadline reached first produces its timeout `warn`.

**Replay.** A router fixture names its reference stub directory in `jev.references` and its `kits` relative to the
cwd; `<REFS>` in `want` expands to the stub directory.

## Cost

Cost per run is `input bytes ÷ bytes per token × price per input token`, with the price on the provider's
[model page](https://docs.typesafe.ai/models.md); output is free and one state with several questions is billed
once (both as checked on the date of [Backend facts](#backend-facts)). Bytes per token follow the [assumptions](#backend-facts) (about 3 for Japanese text, 3–4 for code). Sizing on
synthetic workloads, estimates rather than measurements:

| Extension | Synthetic run | Requests | Input |
|---|---|---|---|
| semantic | a 20 KiB PR | ⌈diff bytes / (48 KiB − texts)⌉, here 1 | about 20 KiB plus the questions |
| router (when built) | one kit of 2–13 KB, 12 candidates (about 6 KiB of question) | 1 per kit | the kit's state plus the question |
| classify | a week of 1,000 resolved replies whose units average 2 KiB | at least 2 MiB ÷ 48 KiB `kind_` requests, more when the 16 KiB question budget (one `kind_` question per reply) closes a request before the 48 KiB state budget, plus one `dup_` request per qualified item needing a check | about 2 MiB of units plus the questions and the `dup_` bodies |

At 4 in flight and the assumed latency, such a classify week fits well inside its 5-minute budget. The daily cycle
job re-reads a 7-day window, so each reply is classified up to 7 times. Spending is uncapped and observed through the
ledger (CAL-8).

## Decisions

- **Settled: transient failures are unassessed, persistent ones `warn`.** A `warn` then means the owner must act, so
  an outage does not cry wolf; it loses that run's advice. Flips if outages hide a broken key.
- **Settled: pack by encoded size, no re-split on rejection; too large is unassessed.** Nothing sent is cut and every
  body depends only on the input, so replay records it exactly. Rejected: splitting again on a rejection, which makes
  bodies depend on provider answers and replay record the split path. Cost: a request the estimate under-sizes is
  lost; flips if CAL-8 shows `max_tokens_exceeded` often.
- **Settled: replay records inside the fixture request, keyed by body hash.** Self-contained, core's `--replay`
  unchanged, and any input change misses loudly (`jev-unrecorded`); fixtures grow by the records.
- **Settled: never `block`.** The answer is probabilistic and coarse, which is not a hard boundary
  ([`architecture.md`](../architecture.md#safety-policy)).
- **Settled: no gate, redaction or cap on what is sent, and no spending cap.** The key is the opt-in; provider limits
  only shape batches, and cost is observed through the ledger.
- **Settled: `jev-semantic` is an explicit call beside `stack-public check` on the merge-base range.** It judges the
  PR's own comparison and texts. Rejected: `[merge].message_checks`, where a missing binary or a cut child refuses the
  merge and there is no diff.
- **Provisional: the router asks one `choice` question with `none`.** One question per kit covers a single active
  step or a wait; references that apply together can split the probability below the 0.50 floor. Revisit per-candidate
  `noul` questions if calibration disables the decision for low recall.
- **Provisional: the router returns a pointer, not the reference.** A reference can reach 10 KB, beyond core's
  4,500-character entry piece; the agent must read it. Revisit if agents ignore the pointers.

## Risks

- Synthetic fixtures are not the owner's real distribution, and Jev's quality on Japanese is unmeasured
  (https://docs.typesafe.ai/model-jaggedness.md); live precision may be lower and is not measured.
- The 48 KiB budget is an estimate; if it under-sizes, questions come back unassessed (CAL-8 counts them).
- No deprecation policy for pinned IDs: a retired pin gives `warn` at every stage, the signal for the model bump.

## Contract checks

The fixture tests run the built binaries with a temporary home: `stack run <stage> --ext <name> --replay <fixture>`.
CI never reaches the network: the client runs against local test servers and the binaries are built with a test
endpoint. Windows CI runs `go vet`, `go test -race` and the build.

| ID | Claim (EARS) | Tests |
|---|---|---|
| JEV-1 | While no key is available (`TYPESAFE_API_KEY` unset or blank after trimming, and no key file or an unknown home directory), each built `jev-*` shall read stdin to EOF, answer a live request with `pass` and no context, and make no call and no write; a non-blank variable shall take precedence over the file; a present but unusable key file shall give `warn` `jev-error` with its fixed cause; replay shall skip the key lookup and reject `jev: null` without a call; `jev-calibrate` shall exit 2 without a usable key or a home directory. | `extensions/jev/semantic.TestOptOut`, `extensions/jev/semantic.TestKeyFile`, `extensions/internal/jev.TestKeyAbsent`, `extensions/internal/jev.TestKeyEnvFirst`, `extensions/internal/jev.TestKeyFile`, `extensions/internal/jev.TestKeyFileBlank`, `extensions/internal/jev.TestKeyFileFIFO`, `extensions/internal/jev.TestKeyFileNotOwned`, `extensions/internal/jev.TestKeyFileNotRegular`, `extensions/internal/jev.TestKeyFileShared`, `extensions/internal/jev.TestKeyFileSize`, `extensions/internal/jev.TestKeyFileSymlink`, `extensions/internal/jev.TestKeyFileSymlinkShared`, `extensions/internal/jev.TestKeyFileUnreadable`, `extensions/internal/jev.TestKeyPath`, `extensions/internal/jev.TestParseRequest`, `extensions/jev/cmd/jev-calibrate.TestRunWithoutKey`, `extensions/jev/cmd/jev-calibrate.TestRunUnusableKeyFile`, `extensions/jev/cmd/jev-calibrate.TestRunWithoutHome` (classify's opt-out is CLS-1) |
| JEV-2 | If Jev fails or answers malformed, then the client shall leave the questions unassessed on a transient or too-large outcome and give `warn` `jev-error` with the action (for 401 and 403, the key source) on a persistent one; it shall classify a non-200 at its headers (a stalled 401 body included) except HTTP 400, which is too large when the up to 64 KiB of body received, before a stall or read error included, contain `max_tokens_exceeded` and persistent otherwise; it shall follow no redirect, keep a valid answer beside a missing or invalid sibling, and omit response body contents from its output. | `extensions/internal/jev.TestClientErrors`, `extensions/internal/jev.TestClientStatusAtHeaders`, `extensions/internal/jev.TestClientMalformedRedirectAndStalled400`, `extensions/internal/jev.TestValidatePerAnswer`, `extensions/jev/semantic.TestFailures`, `extensions/jev/semantic.TestPartialAnswer` |
| JEV-3 | Packing shall use the budget 48 KiB less the fixed fields, split an oversize unit into ordered parts measured in their complete encoded state, keep questions ≤ 16 KiB per request and leave a question over 16 KiB by itself unasked, send input that fits whole even under a 1 KiB budget, and, when splitting is needed, send nothing under a 1 KiB unit budget and leave unsent a unit whose smallest part cannot fit, losing no unit without a disposition; with unit questions it shall never split, encode each unit's fields in order, ask each unit question only on the request carrying its unit, close a request at whichever budget its next unit would pass first, and give every unit exactly one disposition. | `extensions/internal/jev.TestPack`, `extensions/internal/jev.TestPackUnits`, `extensions/internal/jev.TestPackOversizeQuestion` |
| JEV-4 | Once stdin has reached EOF, `jev-semantic` shall end its git calls and HTTP requests by its work deadline (packing runs without a deadline of its own) (budget 10 s from the start of handling, reserve 0.5 s), report the rest unassessed (a slow git as `preparation deadline`, judged before its exit code) and keep answered batches; a result packed into many requests shall be accepted by core as its own; when findings overflow the 512 KiB response bound they shall end in one `jev-omitted` count, each context line shall be cut to 1,000 bytes, and lines past the 64 KiB context bound shall become the omission marker; core's shorter stage deadline shall give its own synthetic `warn`. | `extensions/jev/semantic.TestBudget`, `extensions/jev/semantic.TestReserve`, `extensions/jev/semantic.TestManyBatches`, `extensions/internal/jev.TestResponseBound`, `internal/ext.TestRunStageDeadline` (the core runner with a generic extension, not a Jev binary; no test bounds the whole process, whose stdin read has no deadline) |
| JEV-5 | `jev-semantic` shall answer invalid stdin with `warn`, and another stage, an empty range or a range whose diff has no files with `pass` and no request; results shall assemble in unit order under out-of-order completion. | `extensions/jev/semantic.TestNothingToAsk`, `extensions/internal/jev.TestOrder` |
| JEV-6 | `jev-semantic` shall build identical bodies under the config variants system, global, `GIT_CONFIG_PARAMETERS`, repository-local `diff.suppressBlankEmpty`, `diff.noprefix`, `diff.relative`, `diff.indentHeuristic` on a patch whose hunks move, `core.abbrev` and `diff.orderFile`, ask `unsupported_claim` only when the whole PR fits one request, and answer `warn` before any request on a git failure. | `extensions/jev/semantic.TestState` |
| JEV-7 | A probability just below, at and above the cutoff shall decide pass, hit, hit; a disabled decision shall never flag; `jev-semantic` shall never `block`. | `extensions/jev/semantic.TestDecision` |
| JEV-8 | Every `fixed` semantic fixture and every recorded `cal` one shall, through the built binaries, give exactly one self-answered result with empty `error`, its `expect` status and its `want`, with no `jev-unrecorded` or `jev-error` unless wanted, once with the key unset and once with a dummy key and an endpoint that fails the test on any request; a hit fixture with its records deleted shall fail its `want`; the mixed fixture shall keep its hit and report the rejected batch's questions unassessed with no `jev-error`, and its live counterpart against a fake endpoint shall send exactly one request per planned body. | `extensions/jev/semantic.TestFixtures` (`fixture`: `fixtures/jev/semantic`), `extensions/jev/semantic.TestMixedLive` |
| JEV-9 | Each live attempt that reaches the transport shall try to append one ledger line with known or `null` usage within its bounded wait, an attempt cut by the work deadline during the body read as `transient`; a stuck ledger shall be abandoned after the wait with one stderr line and a line abandoned while waiting never written late; an I/O error shall be one stderr line that changes no outcome; replay shall write no ledger line. | `extensions/internal/jev.TestLedger`, `extensions/internal/jev.TestLedgerDeadline`, `extensions/internal/jev.TestLedgerStuck`, `extensions/internal/jev.TestLedgerAbandonedWaiter` (the last two on Unix only), `extensions/jev/semantic.TestFailures` (ledger outcomes per failure) |
| JEV-10 | A live `stack run outbound --ext public --ext jev-semantic --range <r>` with built binaries and a test endpoint answering a hit shall exit 0 with both results (`public: pass`, semantic `warn`) on clean texts, and exit 1 with `public: block` and the semantic result on a texts hit. | `extensions/jev/semantic.TestExitCodes` |
| JEV-11 | When built, the router shall follow the candidate, state, decision and output rules of [`jev-router`](#jev-router), satisfying the UTF-16 budget with astral characters, keeping whole paths and reporting unassessed kits as specified. | `provisional` |
| JEV-12 | When built, with built `stack` and `stack-jev-router`, a temporary home, test cutoffs, a test endpoint answering a pointer, no handover and the restore budget filled by several blocks, `stack hook claude session-start` on a `compact` payload shall produce each placement outcome of [entry at compaction](compaction.md#entry-at-compaction) in a separate case, and removing the entry contribution shall yield the same restore as `entry = []`. | `provisional` |
