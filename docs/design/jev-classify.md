# `jev-classify`

`jev-classify` is the `cycle` extension that labels the week's owner replies found by observe, checks the qualified
ones against their project's auto memory index, and writes a local report. It is report-only: it never blocks and
never feeds improve. The key, request handling, batching, budgets, ledger and replay records it shares with the other
Jev extensions are in [`jev.md`](jev.md); how its two decisions are calibrated and enabled is in
[`jev-calibration.md`](jev-calibration.md).

## Input

The observe file is `~/.local/state/stack/observe/latest.json` (its schema is observe's). After the
[shared request handling](jev.md#request-handling) (stdin, stage, key), a `cycle` request is answered:

| Observe file | Answer | Report |
|---|---|---|
| home directory unknown | `pass`, context `jev-classify: home directory unknown; nothing read` | not written |
| missing | `pass`, context saying to run observe first | not written |
| stale: `window.until` more than 24 h before classify's clock | `pass`, context saying so | not written |
| unreadable, not valid JSON, an unknown `version`, an unparsable window, or `window.until` more than 5 min after the clock | `warn`, finding `jev-error` (`where` `observe`) | not written |
| fresh | the run below | publication attempted ([Publication](#publication)) |

Its `owner-reply` items follow observe's rule: a reply of at most 300 characters after an assistant turn. For a
`cycle` request with a usable key or valid replay inputs, a fresh file with no `owner-reply` item is a week with
nothing to ask: no request is sent, and publication of the empty report is attempted like any other, so that an
older report does not stand for the current week. The answer is `pass` when the report is published (with its
summary and coverage lines) or dropped because a newer one stands (the drop notice only), and `warn`
`latest-not-written` when publication fails, which leaves any older report in place. Without a key the live request
answers `pass` with no context before the file is read ([`jev.md`](jev.md#request-handling)).

The report always goes to `~/.local/state/stack/jev-classify/latest.json` under the caller's home directory, in
replay too: an offline `--replay` of a classify fixture publishes its report there under the same rules.

## Resolution

Sources are read before any request, each once, and every target is checked against observe's item: the reply's
text, whitespace-collapsed and cut as observe cuts it (160 characters), must equal the item's `excerpt`, and its
timestamp, truncated to the second, the item's `ts`; otherwise the item is `unresolved` (`record changed`). Both
readers sort records into the same kinds, with observe's owner provenance:

- **`path:line`** (Claude transcripts), split on the last `:`. Lines are numbered as observe numbers them: from 1,
  newline-terminated, a line over 16 MiB skipped but counted, a final unterminated line not counted.
  - A *prompt* is a user record whose content is a string and that is not meta or a tool result; a compaction
    summary (`isCompactSummary`) with string content is a prompt even when it is also marked meta.
  - A prompt is an *owner turn* when it also passes observe's typed-command filter and its origin is `human`, as
    observe counts owners. A task notification, a typed command, a compaction summary or a prompt of another origin
    stays a prompt.
  - Any other user record is a *tool result*. An assistant record is *text* when it has `text` blocks, else a *tool
    call*.
- **`t3:<thread>:<message>`.** Thread IDs and T3 message IDs can contain `:`, so no split point is assumed.
  - One `sqlite3 -readonly -json` query per run reads the user rows in observe's window (observe's own bounds).
    Classify forms each row's locator as observe forms it, `t3:` + `thread_id` + `:` + the payload `id` rendered as a
    scalar (a string as is, a number in shortest decimal, `null` as empty), with the same code as observe, so
    producer and consumer cannot drift. Two rows forming one locator make the item `unresolved`
    (`ambiguous locator`).
  - One query per matched thread then reads that thread's rows ordered by `created_at`, then `message_id`. A user
    row is an *owner turn* only under observe's rule (`createdBy` `user`, `creationSource` `web` or `mobile`, no
    `idleCompaction`, not a `/compact` command); another `createdBy` `user` row (server-created, a compaction command)
    is a *prompt*; an agent-created row a *tool result*. An assistant row is *text* when its `text` is non-empty,
    else a *tool call*.
  - One more query per run gives each thread's cwd (its `worktreePath`, else its project's `workspace_root`;
    **assumption**, the observed schema). The database is opened read-only as observe opens it.

Outcomes:

- a missing file, database, thread or record → `unresolved` (`source gone`);
- the per-run locator query failing (a non-zero exit, a diagnostic on stderr, unusable output, or output over the
  256 MiB cap per query) → every T3 item `unresolved` (`sqlite3 failed`); a thread query failing → that thread's
  items only;
- the cwd query failing in those ways → the run proceeds and T3 items go on to classification while qualification is enabled (with it disabled, resolved items are `unevaluated`); a qualified T3 item's duplicate check is then
  `unassessed` (`cwd unknown`) while the duplicate check is enabled, and `duplicate check disabled` otherwise (the
  shipped setting);
- these ordinary T3 query failures leave transcript items unaffected;
- a T3 query timeout is different: any T3 query still running 0.2 s before the work deadline is killed and ends
  preparation for the whole run, the cwd query included after items resolved, so nothing is sent and every item not
  already `unresolved`, transcript items included, is `unevaluated` (`preparation deadline`,
  [Order and deadline](#order-and-deadline)).

Anything the walk below cannot attribute is `unresolved` with its reason, never attached to another turn.

## Turn boundary

The same for both readers, walking back from the reply:

1. Records of another type and malformed or skipped lines are passed over everywhere. Until the first assistant
   record (text or tool call), only those, tool results and owner turns are passed over (the owner wrote twice in a
   row, and each reply is an item of its own). Any other prompt met there ends the walk:
   `unresolved` (`intervening prompt`), since the reply may answer the turn that prompt opened, not the older one.
2. From that record, the walk collects the turn back to its opener, the nearest prompt or owner turn. `assistant` is
   the turn's closing message: its last run of text records, back to the nearest tool call or tool result. A turn
   with no text record is `unresolved` (`no assistant text`); the walk never crosses the opener into an older turn.
3. `owner` is the opener's text when the opener is an owner turn, and `""` when it is another prompt or the source
   begins before any opener. The item's `opener` (`owner`, `prompt`, `compaction`, `none`) says which, so a reader
   can tell an answer whose opening instruction was compacted away from one that had none. A compaction summary is
   thus a boundary: the walk never carries a pre-compaction instruction into a post-compaction turn.

## Classification

Units are the resolved items `{id, owner, assistant, reply}`, newest first by observe's `ts` (ties in observe's item
order); a deadline cut thus loses the oldest replies. The sent `id` is `r<n>`, the item's position in that order, so
generated metadata in a body holds no local path or observe ID and the bodies are the same under another home
directory. The reply, owner and assistant texts are sent whole and as written, paths included. No text is cut to a
byte bound: a scope rule at the end of a long owner turn decides drift as much as one at its start. The one selection
is the closing message, not the whole turn.

Each item has its own `choice` question `kind_r<n>`, asked only on the request carrying it
([unit questions](jev.md#batching)): instructions "What does reply `r<n>` in `items` do, given the `assistant`
message it answers and the `owner` turn before that message?", criteria

- `correction`: "says the agent's approach, assumption, reading of the task or claim was wrong, or states a standing
  rule for how the agent should work";
- `drift`: "brings the agent back to the scope or goal the owner set (see `owner`), after `assistant` went past or
  away from it";
- `approval`: "accepts, permits, picks an offered option or acknowledges a result (OK, merged, CI passed)";
- `request`: "asks a question, reports a status or a defect in what was built, or gives a new task or idea, without
  saying the agent worked wrongly";
- `noise`: "not about the agent's work: an input test, a lone ID, hash, link or attachment, a fragment".

`owner` is what separates drift from a new request: the same `assistant` and reply are drift when the owner had
ruled the action out and a request when the owner had asked for it. A standing rule counts as a correction because a
memory line is what the duplicate check compares it with.

## Decision

One function, used at runtime, in calibration and on held-out cases:

- An item **qualifies** when `probabilities["correction"] + probabilities["drift"]` reaches the qualification
  cutoff. Its published kind, the larger of the two (`correction` on a tie), is advisory: calibration grades
  qualification, not the kind. Otherwise the item is `unqualified`, its raw `choice` reported.
- An item that does not fit one request whole is `unevaluated` (`too large`), never split: a part has no reply to
  judge.
- A missing or malformed `kind_` answer is the shared per-question `warn` and leaves its item `unevaluated`
  (`malformed answer`); an unassessed request leaves its items `unevaluated` with its reason (`transient`,
  `too large`, `deadline`).
- With the qualification decision disabled ([`jev-calibration.md`](jev-calibration.md#activation)) no `kind_`
  request is sent and every resolved item is `unevaluated` (`classification disabled`); sources are still read and
  the report written.

## Duplicates

Claude Code keeps auto memory in `<config>/projects/<project>/memory/`, `MEMORY.md` its index; `<project>` is derived
from the Git repository, so worktrees and subdirectories share it, and outside a repository from the project root
(https://code.claude.com/docs/en/memory "Storage location"). Classify assesses only the memory location it can verify
cheaply, and reports every other case as `unassessed` with its reason:

1. **Layout.** Git runs in the item's cwd with the repository-location variables and the discovery limits
   (`GIT_CEILING_DIRECTORIES`, `GIT_DISCOVERY_ACROSS_FILESYSTEM`) dropped, and only two layouts are recognised from
   `git rev-parse --show-toplevel` (`top`):
   - an ordinary checkout, whose `top/.git` is a directory, its own main checkout;
   - a linked worktree, whose `top/.git` is a file `gitdir: <common>/worktrees/<name>` where `<common>` is a
     directory named `.git`, that entry's `gitdir` file points back to `top/.git`, and the main checkout is the
     parent of `<common>`.

   A cwd outside any repository (git reports none) is its own main checkout. Anything else (a submodule, a separate
   Git directory, a gitfile pointing at another checkout's `.git`, a worktree not registered back, a removed main
   checkout) → `unassessed` (`unsupported layout`); a removed cwd → `unassessed` (`cwd gone`).
2. **Settings.** `<config>` is `$CLAUDE_CONFIG_DIR`, else `.claude` under the home directory.
   `autoMemoryDirectory` is honoured only from `<config>/settings.json`, absolute or starting `~/` (`~` the home
   directory), naming the directory that holds `MEMORY.md`. A repository can also set it in `.claude/settings.json` or
   `.claude/settings.local.json`, which Claude Code reads at the launch directory, the checkout and, for a linked
   worktree's local settings, the main checkout, and honours only under workspace trust and its read-boundary
   setting, neither visible to classify. So either file setting it in the item's cwd, `top` or the main checkout →
   `unassessed` (`project memory override`). A relative value, or a malformed or unreadable settings file among
   those read → `unassessed` (`settings unreadable`). Managed (policy) settings, `--settings` files and
   `CLAUDE_CODE_PROJECT_DIR_NAME` belong to the writing session and are invisible here ([Risks](#risks)).
3. **Index.** Otherwise the directory is `<config>/projects/<project>/memory/`, `<project>` the main checkout's path
   with every byte outside `[A-Za-z0-9]` replaced by `-` (**assumption**, observed). No project directory yet, or one
   without `MEMORY.md` or with an empty one → `new` (`no memory yet`), no request; an unreadable index → `unassessed`
   (`index unreadable`).

The index sent is its first 200 lines or 25 KiB, whichever comes first, cut at a UTF-8 boundary. That mirrors what
Claude Code loads at session start while auto memory is enabled: the first 200 lines or 25 KB, a session reading
further on demand (https://code.claude.com/docs/en/memory "How it works", as checked on 2026-11-23).

**The `dup_` request.** Each qualified item needing a check is its own request, so a body depends on one reply alone:
state `{memory_index, owner, assistant, reply}`, each text whole as in `kind_`. The closing message gives a reply
such as "not that" its object, and the opening owner turn the scope a drift reply restores, which decides which index
line it repeats. One `noul` question `dup_r<n>`:

- Instructions: "Does `memory_index` already cover every required rule of reply `r<n>`? First settle from the
  `owner` turn and the `assistant` message which of the agent's changes the reply refers to and what it asks: a reply
  that undoes or stops that change ('roll that back', 'なしにして') asks for the instruction the change broke, from
  `owner` or a standing rule, plus any further instruction the reply states. A rule is an action (what the agent must
  do or not do) under a condition (when it applies); a rule that only sets this task's scope (what to change this
  time) is task-local. The required rules are all the reply asks, leaving out a task-local rule when the reply also
  asks a reusable rule that a line covers. A line covers a rule when it states the same condition and the same
  action, in any language or wording; a line requiring a result covers the fix that restores it in this case, while a
  method the reply sets for every case is a rule of its own; a task-local rule is covered by a line stating it as a
  standing rule or by a general line that applies to every case of its kind. A line sharing a rule's topic, object or
  keyword does not cover it when it governs another object of the same kind, applies only under another condition,
  asks a different action about the same thing, or is a rule the agent's action also broke while the reply asks for
  another."
- Criteria true: "the conversation establishes at least one required rule, settles any referent needed to interpret
  it, and for each required rule at least one line of the index covers it; an explicit standing instruction needs no
  earlier change to refer to"; false: "any of these does not hold: no required rule is established, a referent needed
  to read one is not settled, or a required rule has no covering line".

**Rules the question settles.** The required rules are defined once and both criteria use them: the false criterion
is the true one's complement, so `duplicate` needs positive evidence, and runtime `new` means **coverage not
established**: a required rule uncovered, or the rules or their referent left unsettled.

- A reply restating a covered rule and setting a new standing one ("leave vendor alone, and never regenerate fixtures
  on a version bump") is `new`.
- A task-local scope drops out only beside a covered reusable rule, so an overlap whose correction is stated reads
  `duplicate`, while a reply asking only a scope needs a line for that scope.
- An undo is read through the conversation, never through the index: "revert that" after a rounding change the owner
  ruled out repeats a line forbidding rounding changes, and "undo that" after a message reporting two changes, with
  no owner turn naming one, is `new` even when the index forbids one of them.
- A fix for this case (split this PR, put the wrapper back) is covered by a line requiring the result (a size limit,
  the shared wrapper); a method for every case is not.
- The four kinds a related line can differ by are named in the question: another object of the same kind, another
  condition, another action about the same thing, and a rule the agent's action also broke. They are the kinds behind
  the topic-related false positives among the calibration `fit` cases; the question names the kinds, not those cases'
  objects, and its examples are not corpus replies or rules.

**Outcome.** `duplicate` (at or above the cutoff); `new` (below it: **coverage not established in the assessed
index**; topic files are not read and an undetected match stays possible); `unassessed` (`transient`, `deadline`,
`malformed answer`, `request failed`, `too large`, `duplicate check disabled`, or a lookup reason above). A persistent
request failure marks only the items of that body: a failed `kind_` request leaves its items `unevaluated`
(`request failed`), a failed `dup_` request its item `unassessed` (`request failed`); other requests' results are
kept, and the run answers `warn`.

With the duplicate check disabled, every qualified item is `unassessed` (`duplicate check disabled`) and no `dup_`
request is sent.

## Order and deadline

- No request is sent before every source is read, since the newest-first order needs all items.
- A deadline during reading sends nothing: items already `unresolved` keep that reason, and every other item, read or
  not, is `unevaluated` (`preparation deadline`).
- Then work runs in groups, newest first: a group is the next 4 `kind_` requests (one round at 4 in flight), then the
  `dup_` requests of the items it qualified, before the next group. Each planned body is attempted once.
- A deadline cut thus leaves the newest replies fully checked and the oldest `unevaluated` (`deadline`); at most one
  group's qualified items are left `unassessed` (`deadline`).
- Qualified items whose duplicate check is `unassessed`, for any reason, are never dropped: they are counted and
  listed.

The budget is 5 min with a 20 s reserve ([`jev.md`](jev.md#budgets)).

## Volume

Every resolved reply is sent, unless it is too large for one request, qualification is disabled, or the deadline
comes first: no prefilter or cap. Nothing sent is narrowed, the savings would be small, and a bare link, hash or
one-word reply can be a correction of an earlier choice. The `dup_` count depends on what qualifies; a `no memory
yet` item needs none. A week that outgrows the budget reaches the deadline as above; if CAL-6 or CAL-8 shows that,
the first step is raising classify's own budget within the cycle stage's 30 min, the next reusing a label from an
earlier complete run whose input body hashes the same, rechecking the current index.

## Status and report

A run answers `pass`, whatever it found; hits are not findings. It answers `warn` for:

- an unusable observe file ([Input](#input));
- a persistent API error, a malformed answer included (`jev-error`);
- a replayed body with no record (`jev-unrecorded`);
- a report not written (`latest-not-written`, as observe's, with the cause and the context line
  "report not written"), a busy report lock included.

Work the run could not do this time is the shared `jev-unassessed` finding, which changes no status: `kind_` or
`dup_` work left by `preparation deadline`, `deadline`, `transient` or `too large`. Other reasons emit no
`jev-unassessed`: `malformed answer` and `request failed` come with the `warn` above, and `classification disabled`,
`duplicate check disabled` and the lookup reasons show only in the report and the context.

Every run that read a fresh observe file attempts to publish `~/.local/state/stack/jev-classify/latest.json` (0600),
a week with no owner reply included:

```text
{version, run: {id, started, finished}, window, sources: {transcripts, t3}, complete, model,
 decisions: {qualification, duplicate}, counts,
 items: [{id, where, status: classified|unresolved|unevaluated, reason, opener, choice, probabilities, qualified, kind,
          excerpt, duplicate: duplicate|new|unassessed, dup_p, dup_reason}], usage}
```

- `items` holds every `owner-reply` item exactly once, under observe's ID and locator; a qualified item also carries
  its reply's `excerpt` (≤ 160 characters, as observe cuts it), so every candidate past the context's ten is readable
  in the report.
- `sources` copies observe's status of its `transcripts` and `t3` sources. `decisions` says which are `enabled` or
  `disabled`.
- `reason` explains `unresolved` and `unevaluated`, `dup_reason` an `unassessed` or a lookup `new`.

## `complete`

`complete` is defined per item, over the work that item required. An item is *done* when it is:

- `unresolved`;
- `unevaluated` for `classification disabled`;
- `classified` and unqualified;
- qualified with a duplicate outcome: `duplicate`, `new`, or `unassessed` for a lookup reason (`cwd gone`,
  `cwd unknown`, `unsupported layout`, `project memory override`, `settings unreadable`, `index unreadable`) or
  `duplicate check disabled`.

It is not done when `unevaluated` for any other reason or `unassessed` for `transient`, `deadline`,
`malformed answer`, `request failed` or `too large`. `complete` is true when every item is done, so an empty week is
complete, and a removed worktree, a failed observe source or a disabled decision never makes a healthy run look
incomplete. Those are coverage, shown beside it: `sources`, `decisions`, `counts.unresolved` and
`counts.dup_unassessed_lookup`, and named in the context of every run whose report is published, an empty week
included.

## Publication

1. The report is first written to a temp file in its directory and synced.
2. Classify then takes an OS file lock on `latest.lock` in that directory, released by the kernel if the process dies.
   Acquisition is retried until its own cutoff, the work deadline plus half the finalisation reserve (10 s of the
   20 s), leaving the other half for the compare, the rename and the response. Still busy at the cutoff → the temp
   file is removed and the run answers `warn` `latest-not-written` (`report lock busy`).
3. Under the lock the existing report is read. It is replaced only when its `window.until` is earlier than this
   run's, or equal with its `run.started` not later. Otherwise this run's report is dropped (its temp file removed),
   since a newer report already stands: its context drops the stale summary and candidates for a notice, while its
   findings and their warnings (a persistent failure's action line) stay.
4. A missing or malformed existing report is replaced. One that exists but cannot be read is a failure, never
   replaced. A failed rename leaves the old file whole and answers `warn` `latest-not-written`.

The cutoff bounds only the lock acquisition. Writing and syncing the temp file, reading the existing report and the
rename run without a deadline of their own, so a stalled local file system can hold the response past the budget; no
test guards a bound on them.

On Windows the rename replaces the file, but Go promises no atomicity there; CLS-12 is the check on a Windows
machine.

## Context

In every run whose report is published:

- the counts, for example `n qualified (0 new, 0 duplicate, n dup unassessed)`;
- `new` qualified items, newest first, then qualified items whose duplicate check is `unassessed`, each marked
  `(dup unassessed: <reason>)`; up to 10 lines in all, each `<kind> <where>: <excerpt>`, then
  `(+k more in the report)`;
- the unresolved and unevaluated counts;
- any failed observe source and any disabled decision (`<decision> is disabled: <reason>`); for the duplicate check
  while qualification is enabled, followed by `; candidates are not checked against memory`, an empty week included,
  since it states what any week's list would be; with qualification disabled too there are no candidates and the
  suffix is left out;
- `complete: false` with the items not done and why.

A dropped run's context is the drop notice and its warnings only. Items judged `duplicate` are not candidates and
take no context line. While the duplicate check is disabled, the 10 context lines are shared by every qualified item
(all `unassessed`), corrections the index already states included, so a newer known correction can push a new rule
into `(+k more in the report)`; triage happens in the report, where every candidate's excerpt is listed.

## Cycle wiring expectation

The supported path, scheduled or manual, is a dedicated call in the dotfiles cycle job,
`stack run cycle --ext jev-classify`, made right after a valid observe with a fresh `latest.json` and before improve,
so the report depends on observe alone and is produced whatever improve does. The job and its `last.json` are
`shuymn/dotfiles`' (`docs/stack-cycle.md`):

- The job publishes `last.json` only when observe and improve are both valid; then the merged `last.json` lists the
  results in call order, observe, `jev-classify`, improve, and its status is `warn` when any is.
- Classify's own outcome never fails the job: missing → `skipped`; self-answered → merged; exit ≠ 0 or invalid
  output → a merged `warn` result named `jev-classify` with the fixed error `invalid output`; a synthetic `error` → a
  merged `warn` result keeping core's error text.
- The scheduled job needs the key for classify; without it classify opts out.

## Replay specifics

The shared record rules are in [`jev.md`](jev.md#replay-fixtures). For classify, what the test writes to disk is a
top-level fixture field, as semantic's `repo`:

- `observe` (the observe file's content), `files` (transcripts and other files, by path relative to the cwd) and
  `memory` (index text by repository or directory, written where classify's lookup places it, so the fixture follows
  the lookup and a decoy index at a wrong location stays unread; the lookup itself is pinned on fixed paths by CLS-7).
- `request.jev` holds only what the extension reads at run time: `records`, `now` (the clock), `observe` (the file's
  path), `claude` (the Claude configuration directory) and `t3` (per thread, its cwd and the rows its queries
  return), paths relative to the cwd. `now` and `observe` are required.
- In replay, relative locator paths and cwds in the observe file, transcripts and `t3` rows also resolve against the
  cwd, so no fixture names an absolute path.
- Replay reads `jev.t3` in place of running `sqlite3`, the one step replaced: no T3 database fits a JSON fixture, and
  no runner is assumed to have `sqlite3`. The queries are tested apart, against a fake and the real `sqlite3` (CLS-6).
- Replacing the records of a fixture keeps the other `jev` keys. Classify's `run.id` is asserted non-empty then
  normalised; its times come from `jev.now`.
- A `cal` fixture also holds the calibration-only `dup_` bodies, which replay never asks
  ([`jev-calibration.md`](jev-calibration.md#records)).

## Decisions

- **Settled: send every resolved reply, newest first; the deadline leaves the oldest `unevaluated`.** No reply is
  dropped unread; approvals and noise are paid for. Rejected: a deterministic prefilter (short, ID- or link-only
  replies), which drops input before sending, and a bare link, hash or "not that" can be a correction; a per-run item
  cap, whose cut is arbitrary and repeats daily. Flips toward reusing labels of an earlier complete run if runs hit
  the deadline.
- **Settled: five labels.** `request` and `noise` give the replies that are neither corrections nor approvals a place
  of their own instead of filling a catch-all `other` with no description; the cost is a larger question per item.
  Flips if calibration shows `request` absorbing corrections.
- **Settled: one cutoff on `p(correction) + p(drift)`.** A reply that both corrects and restores scope cannot fall
  between two cutoffs, and there is one decision to calibrate; the kind reported is the larger label, not scored.
  Rejected: a cutoff per label, where an overlap splits its probability and qualifies as neither.
- **Settled: the closing message, the opening owner turn and the reply, each whole.** `owner` separates drift from a
  new request, and nothing within a sent text is lost; earlier messages of the turn and tool output are not seen.
  Rejected: the whole assistant turn, since long turns would not fit one request; the closing message alone, since
  the same reply is drift or a request depending on what the owner asked; byte-bounded excerpts, where a scope rule
  or referent past the bound vanishes, turning drift into a request or a duplicate into `new`. Flips if calibration
  shows drift needs more of the turn.
- **Settled: an item is never split; too large is `unevaluated`.** A reply is judged with its whole context.
  Rejected: splitting and combining part answers, since a part without the reply has nothing to judge.
- **Settled: one reply per `dup_` request, with its whole closing message.** A body depends on its reply alone, so
  calibration records what runtime sends whatever else qualifies, and "not that" has its object. Rejected: the
  directory's qualified replies in one request, whose body depends on which other items qualified, so calibration's
  bodies would miss at replay (`jev-unrecorded`).
- **Settled: required rules defined once in the `dup_` question.** True and false criteria cannot both hold; the four
  named kinds of related line exclude the kinds behind every topic-related `fit` false positive; a new standing rule
  beside a covered one stays `new`; an undo keeps the rule it restores, never inferred from the index. The cost is a
  longer one-shot question (a recall risk). Rejected: a topic-only exclusion ("a line that only shares its topic"),
  under which a line on the same topic stating another rule still read as a match on the `fit` cases; one stated rule
  being enough, which hides a new standing rule asked beside a covered one; one question per index line, whose
  question count grows with the index and which judges a general line out of context. Flips if fresh held-out false
  positives come from a kind of line the criteria do not name, or `restatement`, `multi` or `undo` positives start to
  miss.
- **Settled: groups of 4 `kind_` requests, each followed by its `dup_` requests.** A cut leaves the newest items fully
  checked, with no reserve to size. Rejected: a fixed reserve for the duplicate phase, whose size depends on how many
  items qualify, unknown until classification has run.
- **Settled: after observe, before improve in the cycle job.** The report depends on observe alone and appears when
  improve fails or times out; improve starts up to 5 min later. Rejected: after improve, where an invalid improve
  ends the job before classify.
- **Settled: T3 rows in the fixture, read in place of `sqlite3`.** Replay runs on every OS with the live parser; the
  SQL is tested apart. Rejected: a fake `sqlite3` on `PATH` in the replay test (a test binary per OS, and it still
  cannot check the SQL); a database built with the real `sqlite3` (skips where it is absent).
- **Settled: the turn walk passes over only tool results and the reply's own consecutive owner messages.** A reply is
  never attached to a turn it may not answer, with one rule for both readers. Rejected: passing over every prompt
  until assistant output, where a reply sent after a server prompt and before its answer borrows the older turn
  silently. Flips if `intervening prompt` grows large in CAL-6.
- **Settled: only an ordinary checkout and a registered linked worktree are looked up.** Two cheap checks on files.
  Rejected: deriving the root from `--git-common-dir` for any layout, where a gitfile or separate metadata named
  `.git` can point the lookup at another checkout's index. Submodules and separate Git directories get no duplicate
  check.
- **Settled: `autoMemoryDirectory` from user settings only; a checkout setting it → `unassessed`.** It never scores
  an index Claude Code would ignore through the checked settings files, with no trust or read-boundary state to
  reconstruct; a repository's legitimate override gets no duplicate check. Rejected: honouring the checkout's
  settings files by precedence, since Claude Code applies workspace trust and its read boundary to them, which
  classify cannot see, so a wrong index could mark a new item `duplicate`. Flips if classify can read Claude Code's
  trust state.
- **Settled: an OS file lock with bounded acquisition for the report.** Released by the kernel on death, so there is
  no stale-lock rule for a paused writer to slip through. Rejected: an exclusive lock file with a stale age, where a
  writer paused past the age resumes after another has published and an older report can win, and a crash blocks
  runs until the age passes.

## Risks

- The memory lookup rests on observed behaviour: the project-directory encoding and the T3 schema are not documented,
  and two paths can encode to one directory; managed settings, `--settings` files and `CLAUDE_CODE_PROJECT_DIR_NAME`
  of the session that wrote the memory are invisible to classify. A wrong directory shows as `new`
  (`no memory yet`) or a wrong `duplicate`; CLS-7's decoys and CAL-6's audit are the checks.
- `new` means coverage not established in the index as loaded at session start (a required rule uncovered, or the
  reply's rules or referent unsettled); a rule kept only in a topic file, or past the index's first 200 lines or
  25 KB, reads as `new`. A repository that overrides the memory location in its own settings gets no duplicate check
  (`project memory override`).
- The published kind is advisory; qualification, the duplicate decision and the scored list are calibrated.
- The `dup_` criteria name the kinds of related line seen among the `fit` cases; a line related in another way can
  still read as a match, and related lines can still score `duplicate` even though the question names their kind
  ([`jev-calibration.md`](jev-calibration.md#status)).
- The `dup_` question is long (about 1.5 KB, several interacting clauses) and System One answers it in one shot with
  no reasoning text, so a reply with a covering line can still read `new`: a recall risk, measured by the positive
  categories of CAL-3.

## Contract checks

| ID | Claim (EARS) | Tests |
|---|---|---|
| CLS-1 | While no key is available, `jev-classify` shall answer a live `cycle` request carrying a fresh observe file with resolvable items with `pass` and no context, and send no request and write no report, ledger line or context; a present but unusable key file shall give `warn` with no request and no report, and replay shall never look the key up. | `extensions/jev/classify.TestOptOut`, `extensions/jev/classify.TestKeyFile` |
| CLS-2 | `jev-classify` shall stop at its work deadline: a deadline in preparation, a T3 query cut by it included, sends nothing (items already `unresolved` keep their reason, every other item is `unevaluated`, `preparation deadline`); a deadline during a later `kind_` group keeps the newer items checked and leaves the older ones `unevaluated`; a deadline during a group's `dup_` requests leaves its qualified items `unassessed` (`deadline`) and listed; each with `complete: false`; the report lock shall be acquired within its cutoff or given up as `latest-not-written` (`report lock busy`), and an acquired lock shall be followed by a publication attempt. In the exercised conditions (no newer report, a responsive file system), the report is published before the process deadline when the lock is released just before its cutoff, and `latest-not-written` is answered before the process deadline when the lock is held past it. | `extensions/jev/classify.TestBudget` (only lock acquisition has a cutoff: no test bounds the temp-file write, the existing-report read or the rename, which can outlast the reserve, fail publication or end in a drop) |
| CLS-3 | When a valid `cycle` request with a usable key or valid replay inputs carries a fresh observe file with no `owner-reply` item, `jev-classify` shall send no request and attempt to publish its empty report: it shall answer `pass` with its summary and coverage lines when the report is published, `pass` with the drop notice only when a newer report stands, and `warn` `latest-not-written` when publication fails, leaving any older report in place. | `extensions/jev/classify.TestNothingToAsk`, `extensions/jev/classify.TestContext`, `extensions/jev/classify.TestPublish`, `extensions/jev/classify.TestBudget` (the busy lock, on the publication path every week shares; the empty-week runs use replay inputs, and none runs the live key path) |
| CLS-4 | `jev-classify` shall qualify an item on the summed probability at the cutoff (just below, at and above), take the larger label as kind and `correction` on a tie, send no `kind_` request when qualification is disabled and no `dup_` request when the duplicate decision is, and still write the report. | `extensions/jev/classify.TestDecision` |
| CLS-5 | Every `fixed` classify fixture and every recorded `cal` one shall, through the built binaries, give exactly one self-answered result with its `expect` status and `want` (`cal`: exact findings, context and the report; `fixed`: the [fixed-fixture matching](jev-calibration.md#fixed-fixtures), `complete` and the context included), once with the key unset and once with a dummy key and an endpoint that fails the test on any request; a fixture with the records its replay consumes deleted shall fail its `want`, and so shall a fixture that asks a `dup_` question with one consumed `dup_` record deleted alone. | `extensions/jev/classify.TestFixtures` (`fixture`: `fixtures/jev/classify`; records the build never asks for, such as a `cal` fixture's `dup_` union under a disabled duplicate check, are not deleted, and a fixture that consumes no record skips the deletion check) |
| CLS-6 | `jev-classify` shall resolve both locator forms as [Resolution](#resolution) and [Turn boundary](#turn-boundary) state (T3 locators formed as observe forms them, thread and message IDs holding `:`, numeric and `null` payload IDs, observe's line numbering and owner provenance, the excerpt and timestamp check, and each query failure's outcome), asserting the exact `owner` and `assistant` sent, and report each unresolved item with its reason; the T3 queries shall run read-only through `sqlite3` with the stated outcomes for a failure, a diagnostic at exit 0, unusable output and a timeout, and the real SQL shall resolve IDs holding `:`, numeric and `null` payload IDs and ambiguous locators. | `extensions/jev/classify.TestResolve`, `extensions/jev/classify.TestResolveChanged`, `extensions/jev/classify.TestResolveFailures`, `extensions/jev/classify.TestLocators`, `extensions/jev/classify.TestT3`, `extensions/jev/classify.TestT3RealSQLite` (with `CI=true` on Linux and macOS a missing `sqlite3` fails rather than skips; no test asserts the 256 MiB output cap) |
| CLS-7 | `jev-classify` shall find the memory directory only as [Duplicates](#duplicates) establishes it (an ordinary checkout, a registered linked worktree, a subdirectory, a cwd outside any repository; `unsupported layout` for any other layout; `cwd gone`; `new` with no project directory or index; the user `autoMemoryDirectory` rules; `project memory override` for a checkout or main checkout setting it; `settings unreadable`; `CLAUDE_CONFIG_DIR`; an inherited `GIT_DIR` ignored), each case with a decoy index where a wrong lookup would land; it shall encode the project directory by replacing every byte outside `[A-Za-z0-9]` with `-`, and send only the first 200 lines or 25 KiB of the index, cut at a UTF-8 boundary. | `extensions/jev/classify.TestMemoryDir`, `extensions/jev/classify.TestProjectName`, `extensions/jev/classify.TestLoadedIndex` |
| CLS-8 | `jev-classify` shall send the units newest first under `r<n>` IDs, with no observe ID or local path in generated metadata and the same bodies under another root; run each group's `dup_` requests after its `kind_` requests, each phase starting only after the previous one's requests all returned, each `dup_` body carrying one qualified reply and no unqualified one, no body attempted twice; and send the `dup_r<n>` question with the state keys `memory_index`, `owner`, `assistant`, `reply` in order and the instructions and criteria exactly as [Duplicates](#duplicates) states them. | `extensions/jev/classify.TestState`, `extensions/jev/classify.TestPhases`, `extensions/jev/classify.TestDupQuestion` |
| CLS-9 | `jev-classify` shall publish its report under the lock only over an older one: replace an older report; on a failed rename keep the old file whole and answer `latest-not-written`; among contending or reverse-order runs, for different windows and for the same window, keep the newer and leave no temp file of the dropped run; answer `latest-not-written` for a lock held past its cutoff; not be blocked by a lock left by a killed process; and let an empty week replace an older report. | `extensions/jev/classify.TestPublish` |
| CLS-10 | `jev-classify` shall build the context as [Context](#context) states (order, markers, the 10-line bound, `(+k more in the report)` with every candidate's excerpt in the report; `complete` and coverage for an empty week, a failed source, an all-unresolved week and a removed worktree; the duplicate-disabled marker and line with and without its suffix), and its run shall answer `pass` with no write for a missing or stale observe file, `warn` for an unparsable file, an unknown `version` and a future window, `pass` with no hit finding for a week with `new` items, and `warn` for a persistent failure beside successful requests, those items not done and the other candidates kept. | `extensions/jev/classify.TestContext`, `extensions/jev/classify.TestRun` |
| CLS-11 | After a valid observe with a fresh `latest.json`, the dotfiles cycle job shall call observe, `jev-classify`, then improve, and classify's outcome shall never fail the job; `last.json` shall carry classify's outcome as [Cycle wiring expectation](#cycle-wiring-expectation) states. | `cross-repo` (`shuymn/dotfiles` `tests/test_stack_cycle.py`) |
| CLS-12 | On a Windows machine, the report replacement while a reader holds the old file open shall leave either the old or the new report whole. | `manual` |
