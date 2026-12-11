# Compaction

What `stack` does at Claude Code's SessionStart events: it exports the session id on every event and, after a
compaction, restores what the session was working from. Two hook commands share the work:

- `stack hook claude session-start` writes the session identity export and, on `compact`, the **compact restore**: the
  session's kits, a detected worker's rules and brief, the handover and the kits' boards, then the `entry` results.
- `stack hook claude session-start-references` writes, on `compact`, the **active-reference output**: the files the
  kits declare as the rules of the step in progress, under a budget of its own.

The kit layout and the kit context are in [`kits.md`](kits.md); the extension protocol in
[`extensions.md`](extensions.md). Programs and agents outside this repository that read the restored text use this
doc as their contract.

## Session identity export

For any `source` (`startup`, `resume`, `clear`, `compact`, `fork`, or a future value) with a valid `session_id`
(`^[A-Za-z0-9_-]{1,128}$`), when Claude Code provides `CLAUDE_ENV_FILE`, the first hook appends the line
`export STACK_SESSION_ID='<id>'`:

- preceded by a newline when the file does not end in one, so a last line without one cannot swallow the assignment;
- unless the file's last line naming `STACK_SESSION_ID` is already that line, compared byte for byte without its LF.
  Bash reads a CR as part of the value, so after a CRLF line a fresh LF export is appended. A later line naming the
  variable (another id, an `unset`) makes the hook append again, so the last assignment is this id.

The check matters because Claude Code keeps this file across the session's events and the hook fires on every resume
and compact. An unconditional append would grow it without bound; on Windows the sourced files and the tool command
share one command line (about 8 KB), so a grown file truncates longer Bash calls and, once it alone fills the limit,
every one.

- When `CLAUDE_ENV_FILE` is unset or empty, nothing is written and the hook continues; a `compact` still restores.
  Without Git Bash (PowerShell sessions) Claude Code provides no `CLAUDE_ENV_FILE`, so `STACK_SESSION_ID` is unset
  and `kit open` takes its unrecorded path ([`kits.md`](kits.md#opening-and-closing-a-kit)).
- `--resume` and `--continue` keep the session id, and with it the session kit list. `--fork-session`
  (`source: "fork"`) starts a new id with no kits.
- Nothing is printed on stdout on any source other than `compact`.

Both hooks follow the hook failure policy of [`cli-config.md`](cli-config.md#failure-policy). They load the
configuration before they look at `source` or `session_id`, so with `STACK_DEBUG=1` a broken `config.toml` prints
`stack hook: <error>; using defaults` on stderr on every source. An export that fails (a `CLAUDE_ENV_FILE` that cannot
be opened or written) does not stop the compact restore; its error reaches stderr only with `STACK_DEBUG=1`.

## Compact restore

On `compact` the first hook builds the restore from:

- **Kits:** with a valid `session_id` and a known home, it takes the session's lock with a 1 s timeout, reads the
  [session kit list](kits.md#session-kit-list), releases the lock, and renders the state and items parts
  ([`kits.md`](kits.md#kit-context)) of each recorded kit whose dir exists under the kit root, in list order. A
  missing list is an empty one.
  - Lock not taken within 1 s: the kit part is `[kits omitted: .kits locked]`.
  - Any other lock or read failure (such as a lock file that cannot be opened): `[kits omitted: .kits unreadable]`.
  - A kit root that cannot be made absolute (on POSIX, for example, a relative `HOME` and a working directory that
    cannot be resolved): the kit part ends before the list is read, with no marker and no handover.
  - In every case the worker part below is still restored.
- **Worker:** when the session is a [worker](#worker-detection), its rules file and its [original brief](#brief).
- **Handover:** the one active `[handover]` file ([`kits.md`](kits.md#kit-context)), once per compaction, only when at
  least one kit was restored.
- **Boards:** each restored kit's board, as [Boards](#boards) states.
- **`entry` results:** last, as [Entry at compaction](#entry-at-compaction) states.

An unreadable kit file loses only its part. A transcript that breaks before the first prompt is found loses the
brief, and with it the marker signal of
[worker detection](#worker-detection): a worker detected only by its marker then gets neither rules nor brief, while one
detected by `cwd` or `agent_type` keeps its rules.

### Worker detection

A session is a worker when any of these holds:

- a line of the first prompt starts with `[worker].marker`;
- the payload's `cwd` has a path component ending in `-worktrees` followed by a component `agent-<name>` with a
  non-empty name (`…-worktrees/agent-` alone does not match). This is the one detection rule that is not
  configurable;
- the payload's `agent_type` is in `[worker].agent_types`. It is present when the session itself runs as that agent
  (`claude --agent …`); in-process subagents are not assumed to receive SessionStart.

Worker detection does not depend on the session id or the kits. The rules come from `[worker].body` with a leading
`---` frontmatter block stripped (CRLF-tolerant) and CRLF turned into LF. A detected worker without a readable brief
gets the rules only.

### Brief

The original brief is the first user prompt of the transcript JSONL at `transcript_path`:

- lines have no length limit and lose surrounding white space (so a trailing CR goes); blank lines are skipped;
- records that are not `type: "user"`, or are `isMeta`, `isCompactSummary` or `isSidechain`, are skipped;
- `message.content` as a string is the prompt; as a block array, the `text` blocks joined by blank lines are the
  prompt; an array with no text block but a `tool_result` block is skipped (next record); any other array yields an
  empty prompt, and no brief;
- a malformed line, or a user record whose content is neither a string nor an array, ends the read with no brief.

### Boards

Boards run in list order after the handover is budgeted and before the `entry` results:

- a kit with no board yields nothing; a board that cannot be resolved or run on this OS yields its marker
  ([`kits.md`](kits.md#kit-context));
- a runnable board is launched only when the remaining budget holds its tags, one body character and a cut marker
  sized for the 1 MiB output cap; otherwise it is not launched and leaves `[board omitted: context limit: <path>]`,
  even when its actual output would have fit;
- one deadline of 40 s covers all boards, starting when the board phase begins (after the kits, brief and handover
  are placed). Board lookups run on that clock but cannot be interrupted; once the deadline has passed, a runnable
  board that clears the space check is not launched and leaves `[board skipped: deadline]`. A running board is killed
  at the deadline. After a board exits, killed or not, `stack` waits up to 2 s for pipes a descendant still holds,
  which can end after the deadline;
- a board's leading repeat of the state of any restored kit is dropped.

Each marker appears only when it fits.

## Budget

The whole compact restore is at most **9,500 characters**: block tags, path headers, markers, the blank lines between
pieces and the final LF. Characters are UTF-16 code units, the string length Claude Code compares with its
10,000-character hook output limit; cuts fall on code-point boundaries.

1. **Reservations.** Before any text is placed, in this order, each marker reserves its space when it still fits: the
   brief's `[brief omitted: context limit]`; then a `.kits` failure marker or, per kit in list order, each
   `NORTH.md`/`state.md` block's `[state omitted: context limit: <path>]` and each bare kit marker (such as
   `[new kit: …]`). Each reservation stands on its own: one that does not fit takes nothing, and a later, shorter
   marker can still fit after it. A reserved marker is replaced only by a longer rendering.
2. **Placement**, in priority order:
   1. the worker rules;
   2. the brief;
   3. kits: first, per kit in list order, the header and up to the first 600 characters of the body of each
      `NORTH.md`/`state.md` block, so with several kits each kit keeps its start while room allows; then, again in
      list order, the rest of those blocks and the items blocks, each body capped at 4,500 characters;
   4. the handover block;
   5. the board blocks;
   6. the `entry` results, each body capped at 4,500 characters, with no reservation.
3. **Each piece** takes its whole text when that fits within its cap; else, for a tagged block or an `entry` result,
   its body cut at the tail and closed with `[...cut N chars]` (N the units removed; the marker comes on top of the
   cap); else its omitted marker when that fits; else it leaves no text. A later pass never shrinks text an earlier
   pass placed.

An omitted part leaves its marker only when the marker fits. The brief and kit-state markers are reserved before any
text, so a part disappears without a marker only when its marker no longer fits the room left.

## Output

Only `compact` prints, and only when something was placed: one JSON line
`{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":"<text>"}}`. The text holds the placed
pieces separated by blank lines and ends with LF. Display order:

1. for a worker, the line
   `A compaction summarized this conversation; the verbatim worker rules and, when available, your original brief follow.`,
   a blank line and `<worker-rules path="<body file>">`, or `[unreadable: <body file>]` after that line when the body
   cannot be read;
2. `<original-brief>`, which has no `path`;
3. per kit in list order, its state and items parts ([`kits.md`](kits.md#kit-context)) and its board;
4. the `entry` results as `kit open` shows them ([`kits.md`](kits.md#kit-open-output));
5. the handover, only when at least one kit was restored.

Markers of the restore, besides the kit markers of [`kits.md`](kits.md#kit-context):

- `[kits omitted: .kits locked]`, `[kits omitted: .kits unreadable]`;
- `[<part> omitted: context limit: <path>]`, `<part>` one of `state`, `items`, `board`, `handover`, `worker rules`;
- `[brief omitted: context limit]`;
- `[...cut N chars]`, closing a cut body inside its tags, or closing a cut `entry` result that is a bare warn marker;
- `[entry skipped: deadline]`, `[entry extensions skipped: <reason>]` (an invalid name in `[stages].entry`) and
  `[entry context omitted: context limit: <name>]`.

The restore writes no attention-item diagnostic to its text or to stderr, also with `STACK_DEBUG=1`: stderr does not
reach the agent's context. Its only stderr line without `STACK_DEBUG=1` is the dropped-entry note of
[Entry at compaction](#entry-at-compaction).

## Entry at compaction

When at least one kit was restored, the first hook runs `[stages].entry` once, after the restore is built.

- **Request:** `kits` is the list the restore read under the lock (no second read); `repo`, `prompt` and `range` are
  `""`, and no Git call is made, so a slow repository cannot delay it. `STACK_SESSION_ID` is set in the extensions'
  environment to the payload's `session_id`: the line appended to `CLAUDE_ENV_FILE` does not reach this hook's own
  children, and an inherited value may name another session. Extension stderr is discarded.
- **Time:** the hook has a cut-off 55 s after it started (Claude Code's 60 s hook timeout less 5 s to format, encode
  and write the output). The cut-off bounds only the entry runner. Once the restore is built, the stage's end is the
  earlier of 10 s from its start and the cut-off, and the runner's deadline is that end less the 2 s pipe-reaping
  allowance ([`extensions.md`](extensions.md#limits-and-failures)). An extension that runs to the deadline and leaves
  a pipe open to a grandchild is reaped about at the stage's end, later by the operating system's kill and wait
  latency. The runner kills an extension at the deadline and starts no further extension once it has passed.
- **Skips**, checked in this order:
  1. with no restored kit or an empty `[stages].entry`, the stage does nothing and leaves no text;
  2. when the runner's deadline is less than 1 s away, the stage leaves `[entry skipped: deadline]` if that fits, so
     that marker appears only with a restored kit and a non-empty selection;
  3. an invalid name in `[stages].entry` leaves `[entry extensions skipped: <reason>]` if that fits and starts
     nothing;
  4. when every selected `stack-<name>` is missing from `PATH`, nothing runs and no text is left.
- **Discovery:** the deadline is fixed before the lookup, so the lookup's time comes out of the stage's window. When
  the lookup returns past the deadline, a missing extension still leaves nothing, one found but not runnable or not
  verifiable leaves its lookup-error `warn`, and a runnable one is not started and leaves its deadline `warn`.
- **Restore first:** the rules, brief, kits, boards and handover are placed before the stage starts and are never
  changed by it. Whatever the extensions do (hang, crash, flood stdout, leave a pipe open), the hook's text holds the
  restore, plus what `entry` added.
- **Delivery:** the hook writes its one JSON line only after the stage has ended, so a slow extension delays the
  whole restore until the runner's deadline and its pipe reaping, at most about the cut-off. The extension lookup has
  no deadline: a stalled lookup can hold the output past Claude Code's timeout ([Wiring
  assumptions](#wiring-assumptions)). `kit open` differs: it writes the kit context before any extension starts
  ([`kits.md`](kits.md#kit-open-output)).
- **Placement:** each result `kit open` would show becomes one piece after the boards, in stage order, capped at 4,500
  characters and cut with `[...cut N chars]` on a code-point boundary, or replaced by
  `[entry context omitted: context limit: <name>]` when the cut piece does not fit. When not even that marker fits
  (the restore or an earlier result left less room than the marker), the result leaves no text and the hook writes
  one line per such result to stderr: `stack: entry context of <name> dropped: context limit`.

## Entry points compared

Which text each entry point can emit:

| Text | `stack kit open <slug>` (stdout) | `compact` restore (`additionalContext`) | Other SessionStart sources |
|---|---|---|---|
| State and items parts, `[new kit: …]`, `[unreadable: …]` | the opened kit | each restorable kit in list order, within the budget | nothing |
| `<orchestration-handover>` | when an entry is active | the one active handover, after the `entry` results, when at least one kit was restored and the budget permits | nothing |
| `<orchestration-board>` and board markers | yes | as [Boards](#boards) states, within the budget | nothing |
| `<extension-context>`, warn markers, `[entry extensions skipped: …]` | each `entry` result; the skip marker when the request cannot be built | each `entry` result and the skip marker for an invalid name in `[stages].entry`, room permitting | nothing |
| Worker line, `<worker-rules>`, `<original-brief>` | never | for a detected worker | nothing |
| `[kits omitted: …]`, `[… omitted: context limit…]`, `[...cut N chars]`, `[entry skipped: deadline]` | never | as they apply | nothing |
| `<active-reference>`, `[active reference …]` markers, `[active references omitted: …]` | never | never; the active-reference output, within its own 9,500 units | nothing |
| Size | no total budget; 1 MiB caps per board output and per extension response | 9,500 UTF-16 units in all | — |

When the budget runs out, a kit's state block can be replaced by its `[state omitted: …]` marker or omitted, while the
kit's other pieces are budgeted independently. An agent that misses a kit's state block after compaction reruns
`stack kit open <slug>`, whose output has no total budget.

## Active references

A kit may hold a declaration, `active-references.txt`: the files the orchestrator declares as the rules of the step
in progress, each one an active reference. The second hook emits them at compaction, each whole when it fits.
`kit open`, the first hook and `stack-audit-due` never interpret the file as a declaration.

The orchestrator writes the declaration. At a step change it clears it first, settles the next step in `state.md`,
then writes the new list, so a compaction between the two finds no declaration rather than the previous step's.
Clearing is an empty file or deleting it.

### Declaration

- **File:** read through the kit dir like the other kit files. Absent means no declaration. A file that is not
  regular, a symlink leaving the kit or dangling, a file over 1 MiB, or any read error renders
  `[unreadable: <kit dir>/active-references.txt]`.
- **Lines:** one leading U+FEFF is dropped; the text is split on LF and each line trimmed of surrounding white space
  (so CR and stray spaces go, and `guide.md ` names `guide.md`); blank lines are skipped; there is no comment syntax.
  Order is priority. A line that is not valid UTF-8 renders `[active reference skipped: invalid UTF-8: <line>]`, with
  U+FFFD in place of the invalid bytes, and is not read.
- **Paths:** each line is resolved with no working directory: `~`, `~/` and `~\` under home, an absolute path as
  written, a relative line refused. On Windows a Git Bash path `/<drive>/…` maps to `<drive>:\…`, and a UNC path is
  absolute. `[active reference skipped: not absolute: <line>]` stands for a relative line, `~user`, a `~` form while
  home is unknown, a result that is not absolute on the running OS (a relative home), and on Windows `C:x`, `\x`, the
  Git Bash root (`/`) and any other path under it that names no drive. Components are kept as written, except that a
  Git Bash path whose `..` climbs above its drive mount is classified by its cleaned form (`/c/..` is the Git Bash
  root, `/c/../d/x.md` is `D:\x.md`). Symlinks are followed.
- **Reading one active reference:** a stat comes first, because opening a FIFO blocks until a writer appears;
  Windows devices and named pipes are not regular files either. A file that cannot be used renders
  `[active reference skipped: <reason>: <path>]` with reason `missing`, `not a regular file`, `over 1 MiB` (by the
  stat, or by reading more than 1 MiB) or `unreadable` (any other stat, open or read error).
- **Body:** the file text with invalid UTF-8 replaced by U+FFFD, CRLF turned into LF and surrounding white space
  trimmed; frontmatter is kept.
- **Repeats:** a path whose resolved string was already taken, in this kit or an earlier one, is dropped without a
  marker. Only the exact string counts: two spellings of one file (`a/link/../g.md`, `a/g.md`) are both read.
- **No allowed roots:** any absolute path is read. The core holds no path policy, active references live in several
  places, and `stack-guard` does not judge this read.

### Active-reference output

1. **Inputs.** The SessionStart payload; the configuration as for the first hook (a broken file falls back to the
   defaults, with the diagnostic above). Only `compact` with a valid `session_id` and a known home does anything;
   every other source prints nothing on stdout. It never writes `CLAUDE_ENV_FILE`.
2. **Kits.** It reads the session kit list under the lock with a 1 s timeout, on its own: a `kit close` between the
   two hooks' reads can make their lists differ. It takes the restorable kits in list order. A kit dir that vanished
   after the list read is skipped silently; any other failure to open it renders `[unreadable: <kit dir>]`. A kit
   root that cannot be resolved prints nothing.
3. **Pieces**, per kit in list order and per line in declaration order: the declaration's `[unreadable: …]` marker,
   or for each line its skip marker or the block `<active-reference kit="<slug>" path="<resolved path>">`, LF, body,
   LF, `</active-reference>`. Attribute order is `kit`, then `path`; both are Go-quoted. Pieces are separated by blank
   lines and the text ends with LF. The order of the two hooks' outputs is not specified, so each block names its kit
   and path, and each marker names the path, declaration or line it stands for.
4. **Budget: 9,500 UTF-16 units** for the whole text, counted as in [Budget](#budget). First every minimal form is
   reserved in piece order, each only when it fits: the markers whole, and for each block its
   `[active reference omitted: context limit: <path>]`. A marker that does not fit takes nothing, and a later,
   shorter one can still fit. Then bodies are placed in the same order with no per-file cap. Each active reference
   ends in one of four cases:
   - *whole*;
   - *cut*: the longest prefix on a code-point boundary that fits, closed by `[...cut N chars]` inside its tags (N the
     units removed);
   - *omitted*: its reserved marker;
   - *nothing*: not even that marker fit.

   So an active reference is emitted whole when it is declared, readable and fits what the earlier pieces and the
   reserved markers leave; many unusable lines can turn an earlier readable one into its omitted marker. There is no
   fairness across kits: the first kit's first active reference can take the room of later kits' bodies, whose
   markers stay reserved when they fit.
5. **Output.** One JSON line as in [Output](#output), only when some piece was placed. A session whose kits were read
   and declare nothing (absent or blank files) prints nothing. Exit 0 always; markers are part of the output.

| Case | stdout | stderr (only with `STACK_DEBUG=1`) |
|---|---|---|
| undecodable payload, panic | nothing | the error |
| broken `config.toml` | as with the defaults, on any source | the config error, on any source |
| not `compact`, invalid id, no home, no kit, every declaration absent or blank | nothing | nothing besides the config error of a broken file |
| kit root unresolvable | nothing | the kit root error |
| list lock not taken within 1 s | `[active references omitted: .kits locked]` | nothing |
| list unreadable | `[active references omitted: .kits unreadable]` | the read error |
| kit dir vanished / other open failure | nothing / `[unreadable: <kit dir>]` | nothing |
| declaration unreadable | `[unreadable: <kit dir>/active-references.txt]` | nothing |
| a line unusable, a file over the budget | the skip marker, or the cut or omitted forms of step 4, each when it fits | nothing |

The `.kits locked` marker is printed although the session's kits may declare nothing: without the list the hook
cannot tell, and printing nothing would hide a loss when declarations exist. No process is launched.

## Wiring assumptions

The owner's Claude Code settings (`shuymn/dotfiles`) wire both commands; the limits above assume this wiring:

- `stack hook claude session-start`: a `SessionStart` entry with no matcher, exec form (argv, no shell), `timeout: 60`
  (the basis of the 55 s cut-off), failure-continue (`onFailure: "continue"` where the pinned Claude Code version
  supports it) so a launch failure or timeout is also fail-open.
- `stack hook claude session-start-references`: a `SessionStart` group of its own with `"matcher": "compact"`, exec
  form, `timeout: 10`, failure-continue. Without the group, declarations do nothing at compaction. A `stack` too old to
  know the command exits 2 with usage on stderr, which Claude Code treats as a failed hook.
- Both hooks rest on their file I/O progressing (the configuration, the env file, the transcript, the worker body,
  the kit list and kit files, the handover, the `PATH` lookup) and on Claude Code draining their stdout. These calls
  cannot be cancelled, so outside that premise a stalled read or write can hold a hook past its timeout, and that
  hook's whole output is lost.

## Decisions

- **Settled: the core owns the restore contract.** Compaction is where an orchestration's essence is lost, it runs
  inside a hook with a hard output limit, and only the core sees the whole budget. What a kit, worker or handover
  contains is configuration and kit files.
- **Settled: 9,500 characters, counted in UTF-16 units.** Claude Code's 10,000-character hook output limit is a hard
  cap, and counting as Claude Code counts keeps every cut and omission under `stack`'s control.
- **Settled: reserved markers.** The brief and kit-state markers are reserved before any text, so a large worker body
  or brief cannot make a kit disappear without a trace.
- **Settled: the restore comes before `entry`.** Entry contexts reserve nothing and take only the room the restore
  left, so an extension can never displace or change the restored state. It can delay its delivery, bounded by the
  runner's deadline and the cut-off ([Entry at compaction](#entry-at-compaction)).
- **Settled: active references have their own hook and budget.** Rejected channels:
  - the first hook's budget: active references would come after state, items and handover and be cut on large kits,
    or cut `state.md` if placed first;
  - an `entry` extension: a 4,500-unit cap per result, no reservation, after the whole restore in the same budget;
  - a PreToolUse gate: it delivers no content and blocks ordinary calls on a reversible condition;
  - a flag on `session-start`: an old binary ignores it and reruns the restore and export in parallel.
- **Settled: no allowed roots for active references.** The core holds no path policy, and active references live in
  several places; the declaration is written from paths the orchestrator has just read.

## Accepted limits

| Limit | Why it does not harm the purpose |
|---|---|
| A body whose own text ends with a `[...cut N chars]` line is indistinguishable from a cut one | a block whose body ends with such a line is treated as cut; the full file is still on disk |
| Both hooks take the list lock, each with its own 1 s wait: a `session-start-references` hook stalled while holding the lock can make the first hook print `[kits omitted: .kits locked]`, as a concurrent `kit open` can | each hook keeps its contract as a command run on its own; the marker reports the loss, and `kit open` rereads the kit |
| A declared file swapped for a FIFO between the stat and the open blocks the open | only a process acting on the declared path in that window causes it; the second hook's 10 s timeout then drops its own output, not the first hook's |
| A mistyped declaration line or a link retargeted later is read too, and its content enters the context and the transcript | the declaration is the orchestrator's own choice; the core holds no path policy |

## Contract checks

| ID | Claim (EARS) | Tests |
|---|---|---|
| CMP-1 | When any SessionStart event with a valid id fires and `CLAUDE_ENV_FILE` is provided, the first hook shall append the export line unless the file's last line naming `STACK_SESSION_ID` is already it; it shall print nothing on stdout except on `compact`. | `internal/session.TestExport`, `internal/cli.TestSessionStart` |
| CMP-2 | When the source is `compact`, the first hook shall restore the kits recorded under that session id whose dirs exist; a lock not taken within 1 s shall leave `[kits omitted: .kits locked]` and still restore the worker part. | `internal/session.TestCompact` (the lock is held throughout; the 1 s wait is verified in code, not measured) |
| CMP-3 | When a worker session compacts, the first hook shall restore its rules and original brief within 9,500 UTF-16 units in the priority of [Budget](#budget), each whole when it fits, else cut with `[...cut N chars]`, else its omitted marker when that fits, else nothing. | `internal/session.TestWorker`, `internal/session.TestMultiKitReservation`, `internal/session.TestReservedMarkers`, `internal/session.TestBudgetUTF16` |
| CMP-4 | The compact restore shall emit the tags and markers of [Output](#output) within 9,500 UTF-16 units, each piece whole, cut, replaced by its omitted marker or absent as [Budget](#budget) states; an unreadable kit file shall lose only its own part (a marker in its place); a transcript that breaks before the first prompt is found shall lose the brief, and, when the prompt marker was the only worker signal, the worker rules too (a worker detected by `cwd` or `agent_type` keeps its rules); other sources shall print nothing on stdout. | `internal/session.TestWorker`, `internal/session.TestCompact`, `internal/session.TestReservedMarkers`, `internal/session.TestMultiKitReservation`, `internal/session.TestBudgetUTF16`, `internal/session.TestBoards`, `internal/session.TestEntryOmittedMarker`, `internal/session.TestExport`, `internal/session.TestRestoreMarkers`, `internal/session.TestCompactEntryMarkers` |
| CMP-5 | When the compact restore restored at least one kit, `[stages].entry` is not empty and the runner's deadline is at least 1 s away, the first hook shall check the whole name list once and, only when every name is valid, look up the names and run the runnable ones in one `entry` stage with the restored kits and the payload's session id, place each result after the boards within the budget without changing the restore, and start no further extension once the deadline has passed; with an empty `[stages].entry` it shall run no extension. | `internal/session.TestCompactEntry`, `internal/session.TestCompactEntryDeadline`, `internal/session.TestCompactEntryBudget`, `internal/session.TestCompactEntryMarkers` (an invalid name starts nothing; that the lookup does not run first is verified in code) |
| CMP-6 | The first hook shall not write any attention-item diagnostic, to its output or to stderr, also with `STACK_DEBUG=1`. | `internal/cli.TestSessionStartItems` |
| CMP-7 | When a restored kit's declaration lists readable files, the second hook shall emit one `active-reference` block per distinct resolved path that fits, in kit then declaration order, each naming its kit before its path and holding the rendered file, for any declared file name. | `internal/session.TestReferencesCompact` |
| CMP-8 | The declaration parser shall drop one leading U+FEFF, trim each line, skip blank lines, mark an invalid-UTF-8 line without reading it, expand `~` forms under home, and mark `not absolute` for relative lines, `~user`, `~` forms with an unknown home and results that are not absolute. | `internal/kit.TestReferenceLines` |
| CMP-9 | On Windows the declaration parser shall mark `C:x`, `\x`, `/` and `/c/..` as not absolute, map `/c/<p>` to `C:\<p>` and accept a UNC path. | `internal/kit.TestReferenceLinesWindows` (Windows CI); `manual` on a Windows machine for Git Bash argument conversion, UNC shares, named pipes and devices |
| CMP-10 | De-duplication shall drop a repeat of the exact resolved string only. | `internal/session.TestReferencesDedupe`, `internal/kit.TestReferencesSeen` |
| CMP-11 | If a declared path is missing, not a regular file (a FIFO is not opened), over 1 MiB by its stat, or fails to stat or open, then the second hook shall emit the matching skip marker when it fits and continue with later lines; a symlink to a regular file shall be read through; both hooks shall exit 0. | `internal/kit.TestReferenceSkips` (a stat error other than not-exist on POSIX only, an open failure on non-root Unix only; a read error after a successful open is not tested), `internal/kit.TestReferenceFIFO` (Unix), `internal/kit.TestReferenceSymlink` (skipped where symlinks cannot be created), `internal/cli.TestSessionStartHooksWithDeclaration` |
| CMP-12 | If `active-references.txt` is a directory, a dangling symlink, a symlink leaving the kit, or over 1 MiB when read, then the second hook shall emit `[unreadable: <path>]` when it fits; if it is absent or blank, nothing for that kit. | `internal/session.TestReferencesDeclarationFile` |
| CMP-13 | When the declared files exceed the budget, the second hook shall place them in kit then declaration order, each whole, else cut with `[...cut N chars]`, else its reserved omitted marker, else nothing, with the total at most 9,500 UTF-16 units. | `internal/session.TestReferencesBudget` |
| CMP-14 | When the source is not `compact`, or the list and the kits were read and no restored kit has a non-empty declaration, the second hook shall print nothing; it shall never write `CLAUDE_ENV_FILE`. | `internal/session.TestReferencesQuiet` |
| CMP-15 | If the list lock is not taken within 1 s, the second hook shall print `[active references omitted: .kits locked]`; if the list cannot be read, `[active references omitted: .kits unreadable]`; in both cases it shall exit 0. | `internal/cli.TestSessionStartReferencesKits` (the lock is held throughout; the 1 s wait is verified in code, not measured) |
| CMP-16 | A kit whose dir vanished after the list read shall be skipped silently; another open failure shall show `[unreadable: <kit dir>]`. | `internal/session.TestReferencesVanishedKit` |
| CMP-17 | `stack hook claude session-start-references` shall print the compact output through the CLI, use the configured kit root, fall back to the defaults on a broken `config.toml`, and exit 0 with no stdout on an undecodable payload. | `internal/cli.TestSessionStartReferences`, `internal/cli.TestSessionStartReferencesKitRoot` |
| CMP-18 | `kit open` and the compact restore shall not interpret `active-references.txt` as a declaration: while every rendered input (kit files, handover, worker body, transcript) and every board and `entry` result stays unchanged, adding or removing a declaration shall change neither the `kit open` output nor the compact restore (same build, compared before and after). | `internal/session.TestCompactIgnoresDeclaration`, `internal/cli.TestKitOpenIgnoresDeclaration` |
