# Extension protocol

How `stack` runs optional extensions: the stages, how extensions are selected and found, the request and response,
limits, aggregation, `stack run` and how the protocol evolves. Extensions (`observe`, `improve`, `audit-due`,
`public`, `jev-*`) talk to core only through this protocol and the documented CLI; core never imports or inspects
`extensions/`. `stack-guard` is a Claude Code hook, not a stage extension.

## Stages

The core defines every stage. Extensions attach only to these and never add one; a new stage is a core change and
follows the [evolution rule](#evolution-rule). Each stage has one semantic, a gate (can block) or an injection or
observation point (cannot block), and core enforces it, so an extension author reads the semantic from this table
and never from the caller.

Precedence within a stage is the configured order: `[stages].<stage>`, `[merge].message_checks` for
`stack pr merge`'s message check, or the repeatable `--ext` of `stack run`. Extensions run sequentially in that
order under one stage deadline; results aggregate `block > warn > pass`. A stage may have no built-in behaviour; it
still runs its extensions.

| Stage | Fires (position) | Semantic | Can block | Deadline | Failure of an extension | Default selection |
|---|---|---|---|---|---|---|
| `entry` | after `stack kit open` printed the kit; at the compact restore, after the restored kits; `stack run entry` | inject | no | 10 s | `warn` marker after the kit; the kit and the restore are unaffected | `jev-router` |
| `outbound` | `stack run outbound` (push hooks, CI, skills); `stack pr merge` before any `gh` call | gate | yes: `stack run` exits 1, `pr merge` refuses | 120 s | `warn`, does not block | `public`, `jev-semantic` |
| `merged` | `stack pr merge` at its one verified-success point; `stack run merged` | observe / inject | no: the merge is irreversible | 10 s | `warn` marker after the `MERGED` line; exit code unchanged | `audit-due` |
| `cycle` | the cycle job (`launchd` → `stack run cycle`, macOS); `stack run cycle` anywhere | observe | no | 30 min | `warn` | `observe`, `jev-classify`, `improve` |

Call-site rules:

- **`entry` at the compact restore** runs only when at least one kit was restored and `[stages].entry` is not
  empty; without either it adds nothing. With both, when its runner deadline is less than 1 s away, its place
  shows `[entry skipped: deadline]` if that fits. Its deadline is also bounded by the hook's cut-off
  ([Limits and failures](#limits-and-failures)).
- **`outbound` at `stack pr merge`** runs when `--subject` or `--body` is given, with `[merge].message_checks`
  instead of `[stages].outbound` (default `[]`: nothing runs). A listed check that is missing or fails refuses the
  merge.
- **`merged` at `stack pr merge`** fires at the read-back of `MERGED` on the checked head with a full merge OID: on
  the direct path and on every `--auto` success, including the final read-back after auto-merge was disabled. It does
  not fire when the run was cancelled (SIGINT/SIGTERM). Its 10 s run from the stage's start and include request
  preparation and pipe reaping; `stack run merged` prepares its request outside them.

**Block at a stage that cannot block.** At `entry`, `merged` and `cycle` the core records a `block` response as a
result with `status` `warn`, the extension's `context` and findings kept, the synthetic finding
`{"extension":<name>,"error":"block is not allowed at stage <stage>"}` appended, and `error` set to that reason. A
demoted result is an extension failure like any other: `kit open` shows it with a `warn` marker, and the dotfiles
cycle job, which accepts only results with an empty `error`, rejects it, records `last-error` and keeps the
previous `last.json`. `stack run` exits 1 on `block` only at
`outbound`, and `--replay` compares `expect` with the aggregate after demotion.

**Guarantee that each stage fires.**

- `entry` fires on every `kit open`, and on every compact restore that restores a kit with a non-empty
  `[stages].entry` while its runner deadline is at least 1 s away (otherwise its place shows
  `[entry skipped: deadline]` if that fits). It then
  checks the whole name list and, only when every name is valid, looks the names up; the lookup or a start can still
  use up the deadline.
- `merged` fires on every merge `stack pr merge` verifies, except after a cancel (the owner asked to stop; the merge
  result stands). The raw-merge deny makes `stack pr merge` the only merge path an agent session has within the
  guard's static scope ([`phase2-core.md` §0.4, §6](phase2-core.md#0-principles)). Merges outside it (the GitHub
  UI, another machine, a `gh` alias) do not fire `merged`; that is accepted, as the stage observes the agent's own
  work.
- `outbound` fires where its callers run it; the core guarantees the `pr merge` call site only, and there only when
  `[merge].message_checks` lists an extension.
- `cycle` fires where the owner schedules it.
- Within a firing stage, an extension not started by the stage's deadline is left unstarted with a `warn`.

**Tool use is not a stage.** Claude Code's `PreToolUse` hook list already orders, filters (matchers) and combines
(any deny wins) tool-use gates, and `stack-guard` is one entry in it; the core does not duplicate that
([`core-stages.md` §4.5, §8.1](core-stages.md#45-stack-guard-bundled-hook)).

## Selection and discovery

- **Names** match `^[a-z0-9][a-z0-9-]*$`, so a name is one file-name component on every OS (`../x`, `a/b` and `C:x`
  are not). An invalid name is a configuration error when it comes from `config.toml` and a usage error when it
  comes from `--ext` (exit 2 either way).
- **Selection:** the names come from `[stages].<stage>`; at `stack pr merge`'s message check from
  `[merge].message_checks` instead; for `stack run` with `--ext NAME` (repeatable) from those flags only, and then
  `[stages]` is not read. They run in that order.
- **Discovery:** core runs the first runnable `stack-<name>` in the absolute `PATH` entries (on Windows
  `stack-<name>.exe`; `PATHEXT` is ignored), never a direct path, and never looks inside `extensions/`. The lookup
  rules are in [`cli-config.md`](cli-config.md#executables).
- **Missing** (not found on `PATH`): skipped without a warning; `stack run` lists it under `skipped`, and
  `--dry-run` shows it in the plan. Found but not runnable, or failing to start: a `warn` result.
- An installed extension that lacks its own key or configuration answers for itself (for example `pass` with no
  context); that opt-out is the extension's contract, not core's.

## Invocation

- No arguments; the working directory is the invoker's.
- The environment is inherited, with `STACK_STAGE` set to the stage (replacing an inherited value).
  `STACK_SESSION_ID` is passed through when set; at the compact restore core sets it to the hook payload's session id.
- stderr is forwarded to the caller's stderr with `[<name>] ` before each line, for `stack run`, `kit open`,
  `pr merge` and the `merged` stage. At the compact restore it is discarded, also with `STACK_DEBUG=1`.

## Request

stdin is one UTF-8 JSON object, read to EOF:

| Field | Sent by | Value |
|---|---|---|
| `stage` | every request | `entry`, `outbound`, `merged` or `cycle` |
| `repo` | every request | the Git top level of the working directory ([found from the working directory](cli-config.md#repository-discovery)), or `""`; the compact restore runs no Git and sends `""` |
| `range` | every request | `--range R`, which Git must resolve (else exit 2); else at `outbound` the literal `@{upstream}..HEAD` when Git resolves `@{upstream}`; else `""` |
| `prompt` | every request | the `--prompt-file` contents, or `""` |
| `kits` | live `entry` and `merged` requests | `[{"slug":"<slug>","dir":"<absolute kit dir>"}]`: the kits listed for a valid `STACK_SESSION_ID` whose dir exists under the configured kit root, in list order; `[]` without a valid session id |
| `title`, `body`, `branch` | live `outbound` requests | strings, `""` when absent: from `--title-file`, `--body-file` and `--branch`, or from `pr merge`'s `--subject` and `--body` (`branch` `""`) |
| `merge` | `merged` requests from `pr merge` | `{"pr":<int>,"head":"<full head SHA>","oid":"<merge OID>"}`; `stack run merged` sends no `merge` field |

Caller differences:

- `kit open` sends `range` and `prompt` `""`. The compact restore sends `repo`, `range` and `prompt` `""` and, as
  `kits`, the list the restore already read.
- The outbound run of `pr merge` sends `range` `""` (it checks only the message), `title` and `body` from
  `--subject` and `--body`, and `branch` `""`.
- The compact restore never reads the list again: it sends the list it already read, and with no restored kit it
  runs no `entry` stage ([`compaction.md`](compaction.md#entry-at-compaction)).
- The callers that build a fresh request read `kits`, with a valid `STACK_SESSION_ID` and a known home, under the
  session's kit-list lock with a 1 s timeout: `stack run entry` and `stack run merged` while preparing the request;
  `kit open` after it has recorded the slug and printed the kit context, only when a runnable `entry` extension
  exists; `pr merge`'s `merged` stage only when a runnable extension exists. Without a valid session id or a known
  home the list is `[]` and no lock is taken. When the lock timeout ends the wait, the list is `[]` and stderr says
  `stack: <id>.kits locked; kits not sent`; when the list cannot be read, or the caller's own deadline ends the
  wait first, it is `[]` and stderr says `stack: <error>; kits not sent`. The stage then runs with that list, except
  at `pr merge`'s `merged` stage when its runner deadline has passed by then: no extension starts, as the next item
  states. At `kit open` this
  is separate from its own 5 s lock wait, which refuses with exit 1 before anything is printed
  ([`kits.md`](kits.md#opening-and-closing-a-kit)); a process taking the lock between the two leaves the
  extensions `kits: []` while `kit open` exits 0.
- `kit open` and `stack run` look the extensions up and build the request before the stage's deadline starts. The
  compact restore fixes its deadline first, so its lookup uses up its window.
- For the `merged` stage of `pr merge` the wait ends at the earlier of the lock's 1 s and the stage's runner
  deadline. When the runner deadline has already passed before the read, or passes during it, no extension
  starts: each runnable one is a `warn` result `not started: stage deadline of 10s exceeded`. The deadline bounds
  the lock retries only; a file system operation within one lock attempt, the synchronous read of the list and the
  kit-dir checks after the lock is taken are not interrupted.

Extensions get session identity and kits from core and never parse `config.toml` or the sessions directory
themselves. `outbound` and `cycle` requests carry no `kits`. Extensions ignore unknown fields. With `--replay`, the
fixture's request object is sent as is.

Session identity is described in [`compaction.md`](compaction.md#session-identity-export) and the kit list in
[`kits.md`](kits.md#session-kit-list); the `entry` request at the compact restore in
[`compaction.md`](compaction.md#entry-at-compaction).

## Response

stdout is one UTF-8 JSON object followed by nothing but white space:

```json
{"status": "pass|warn|block", "context": "...", "findings": [...]}
```

`status` is required. `context` (a string) and `findings` (an array) may be omitted and then default to `""` and
`[]`; `null` is neither. Unknown fields are ignored. `findings` is kept as the extension wrote it. Once core accepts
the response, the exit code is ignored: a valid `block` counts even with a non-zero exit.

## Limits and failures

- **Deadline:** one per stage, shared by its extensions: `entry` 10 s, `outbound` 120 s, `merged` 10 s, `cycle`
  30 min. An extension not started by the deadline is left unstarted.
- **Output:** all stdout bytes count toward a 1 MiB limit.
- **Process end:** at the deadline core kills the extension. Once the extension has exited, core waits at most 2 s
  (the pipe-reaping allowance) for its stdout and stderr pipes, then closes them, so a grandchild that still holds a
  pipe cannot hang `stack`. The bound assumes the caller keeps draining `stack`'s stderr: forwarding a line to a
  stderr nobody reads blocks, and core waits for that write. Descendants are not killed; on Windows killing the
  extension leaves its children running.
- **Request preparation:** for `stack run`, the request (Git discovery, up to 30 s per Git call) is built before the
  stage starts and is outside its deadline.
- **Failures:** before parsing stdout, core checks for a lookup or start failure, the deadline, a pipe still open
  when the pipe-reaping allowance ends, and oversized stdout; each is a `warn` even when the bytes received so far
  are a valid response. Then stdout that is not UTF-8, not one JSON object, followed by other data, empty, with an
  unknown `status` or a wrongly typed `context` or `findings` is a `warn`. Every `warn` core produces carries the
  synthetic finding `{"extension":<name>,"error":<reason>}` and sets `error`; core never produces `block`.
- **`entry` at the compact restore:** the runner's deadline is the earlier of the stage's 10 s and the hook's cut-off, 55 s
  after the hook started (Claude Code's 60 s less 5 s for the output), less the pipe-reaping allowance. The cut-off
  bounds only the entry runner, not the restore's own reads and boards, the extension lookup or the output write;
  those rest on the restore's own I/O progressing and Claude Code draining the hook's stdout. The stage runs only
  with a restored kit and a non-empty `[stages].entry`, and leaves `[entry skipped: deadline]` if that fits when its
  runner deadline is less than 1 s away ([`compaction.md`](compaction.md#entry-at-compaction)).
- **`merged` run by `pr merge`:** the 10 s include request preparation, and the runner's deadline is the stage's end
  less the pipe-reaping allowance, so reaping ends about at the stage's end, later by the operating system's kill
  and wait latency ([`core-stages.md` §4.2](core-stages.md#42-stack-pr-merge-and-the-merged-stage)).

## Aggregation and exit codes

Statuses aggregate as `block > warn > pass`; no result (everything skipped) is `pass`. `stack run` writes the
aggregate to stdout:

```json
{"stage": "...", "status": "...", "results": [{"name": "...", "status": "...", "context": "...", "findings": [], "error": ""}], "skipped": ["..."]}
```

After writing it, `stack run` exits by the aggregate, not by any single result: one extension's `warn` (for
example a malformed response) leaves the exit to the other results.

| Case | Exit |
|---|---|
| live run or `--replay` without `expect`, aggregate `pass` or `warn` | 0 |
| live run or `--replay` without `expect`, aggregate `block` (only `outbound` can produce it) | 1 |
| `--replay` with `expect`: the demoted aggregate matches / differs | 0 / 1 |
| `--dry-run` with a plan written | 0 |
| usage, input or configuration error, or the aggregate or plan cannot be written | 2 |

Other callers show results instead of the aggregate. `stack kit open`, and the compact restore within its budget, append
each `entry` result's `context` and, for a result that is not `pass`, the marker `[extension <name>: warn:
<reason>]`. `stack pr merge` refuses on a `block` from a check listed in `[merge].message_checks`, and also when a
listed check is missing or fails, and prints each `merged` context after its `MERGED` line. Findings appear only in
the `stack run` aggregate.

## `stack run`

```text
stack run <entry|outbound|merged|cycle> [--dry-run] [--replay FILE] [--ext NAME]... [--range R] [--prompt-file F] [--title-file F] [--body-file F] [--branch B]
```

- `--ext NAME` (repeatable): run exactly these extensions instead of `[stages].<stage>`.
- `--range R`, `--prompt-file F`: set `range` and `prompt` of the request.
- `--title-file F`, `--body-file F`, `--branch B`: set `title`, `body` and `branch`; `outbound` only. Files are
  read as [`cli-config.md`](cli-config.md#paths) states. An empty file or `--branch=` sends `""`, like an absent
  flag.
- `--dry-run`: build the request and print the plan, run no extension. Git reads needed for the request are
  allowed. The output is `stage: <stage>`, `plan:` with one line per name (`<name> -> <path>`, `<name> -> skipped`
  or `<name> -> not runnable: <reason>`; `(no extensions)` when none), and `request: <request JSON>`.
- `--replay FILE`: send a fixture's request instead of building one.

Usage errors (exit 2), each checked before the configuration is read: an unknown stage; `--title-file`,
`--body-file` or `--branch` at another stage; `--replay` together with `--range`, `--prompt-file`, `--title-file`,
`--body-file` or `--branch`; an explicitly empty `--range=`, `--prompt-file=`, `--title-file=` or `--body-file=`; an
invalid `--ext` name. Also exit 2: a `--range` Git cannot resolve; an input file that cannot be resolved, read or
decoded as UTF-8; an unusable replay file; a replay whose `request.stage` differs from the command's stage.

**Replay fixture format:**

```json
{"request": {"stage": "outbound", "...": "..."}, "expect": {"status": "pass|warn|block"}}
```

`request` must be an object with a string `stage`; `expect` is optional. Fixtures for this repository's extensions
live in `fixtures/<ext>/*.json`.

## Evolution rule

Existing fields, types, defaults, statuses, stages and meanings are kept. New fields are optional, safe to ignore
and distinct from existing keys, also case-insensitively; a new stage runs only when selected. An incompatible
change needs an explicit protocol selection that keeps this contract for current extensions. There is no version
field until a second dialect exists.

## Decisions

- **Settled: a broken extension warns, never blocks.** Only a valid `block` from a working extension at `outbound`
  gates; a missing, crashing or slow extension cannot stop a stage. Where a check must not be skipped,
  `pr merge` lists it in `[merge].message_checks`, which refuses instead.
- **Settled: missing extensions are skipped and listed.** Every stage works with nothing installed, and `skipped`
  shows what did not run without a warning on every call.
- **Settled: `block` is demoted where a stage cannot block.** The stage's semantic is the core's, not each caller's,
  so an extension cannot stop a kit from opening, a merge report or a cycle run.
- **Settled: `kits` only at `entry` and `merged`.** Those are the stages whose consumers use it (entry contexts per
  kit, `stack-audit-due`); extensions never read the sessions directory themselves.
- **Settled: tool use is not a stage.** A `tool-use` stage would add a process per extension on every tool call,
  bind the request to one harness's hook payload, and duplicate Claude Code's matcher, ordering and deny merging.

## Contract checks

| ID | Claim (EARS) | Tests |
|---|---|---|
| EXT-1 | When an extension answers `block` at `entry`, `merged` or `cycle`, core shall record `warn` with the stage finding and `error`, keeping `context` and findings; at `outbound` it shall keep `block`. | `internal/ext.TestBlockDemotion` |
| EXT-2 | A live `stack run` shall exit 1 only on an aggregate `block`, which only `outbound` can produce; with `--replay` and `expect`, exit 1 shall mean a mismatch against the demoted aggregate; `--title-file`/`--body-file`/`--branch` at another stage or with `--replay` shall exit 2. | `internal/cli.TestRunBlockExit` |
| EXT-3 | When `STACK_SESSION_ID` is valid and the kit list can be read in time, every live `entry` and `merged` request shall carry `kits` with the open kits whose dirs exist under the configured kit root, in list order; otherwise `[]`. The compact restore's `entry` request shall carry the restored kits with `repo`, `range` and `prompt` `""`. | `internal/cli.TestRequestKits` (default root; held lock); `internal/cli.TestRelativeKitRoot`, `internal/session.TestRelativeKitRoot` (a relative root, through `kit open` and the compact restore, not `stack run`); `internal/session.TestCompactEntry` (the compact request) |
| EXT-4 | `stack run outbound --title-file/--body-file/--branch` shall send `title`, `body` and `branch`; an empty file or `--branch=` shall send `""`; an empty file argument (`--title-file=`) and a non-UTF-8 file shall exit 2. | `internal/cli.TestRunOutboundTexts` |
| EXT-5 | Core shall skip missing extensions, record a `warn` result for an extension that cannot run, times out, holds a pipe open after exit, overflows stdout or answers malformed output, reject names that are not one file-name component, and aggregate `block > warn > pass`. | `internal/cli.TestRunCommand` (malformed output at `cycle`: `warn`, exit 0), `internal/ext.TestRunResponses`, `internal/ext.TestEvaluateOrder`, `internal/ext.TestEvaluateStrictResponse`, `internal/ext.TestRunStageDeadline`, `internal/ext.TestRunAggregate`, `internal/ext.TestValidName`, `internal/ext.TestRunDiscovery`, `internal/ext.TestRunStartFailure`, `internal/ext.TestRunWaitDelay` |
| EXT-6 | `--replay` shall send the fixture's request, compare `expect`, and reject a stage mismatch. | `internal/cli.TestRunReplay`, `internal/ext.TestParseReplay` |
| EXT-7 | While no extension is installed, `stack run <stage>` shall pass and list the skipped names. | `internal/cli.TestRunNoExtensions` (`entry`, `outbound`, `cycle`; `merged` is not exercised) |
| EXT-8 | When a stage the core does not define is named, `stack run` shall exit 2, and an unknown key in `[stages]` shall get the unknown-key warning. | `internal/cli.TestArgumentErrors`, `internal/cli.TestRunUsageErrors`; the unknown-key warning mechanism: `internal/config.TestLoadExactKeys` (its cases are keys in other tables and the `[Stages]` case variant; no test asserts the warning for a new key inside `[stages]`) |
| EXT-9 | When `--dry-run` is given, the request can be built and the plan is written, `stack run` shall print the plan and the request, run no extension and exit 0. | `internal/cli.TestRunDryRun` |
