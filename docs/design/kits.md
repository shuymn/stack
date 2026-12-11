# Kits

A kit is the directory that holds one orchestration's state. This doc covers the kit layout, `stack kit open` and
`stack kit close`, the session kit list, the kit context `kit open` prints, and which repository owns each kit and
session artifact. How compaction restores kits is in [`compaction.md`](compaction.md).

Programs and agents outside this repository that read kit files, `sessions/<id>.kits` or the text `stack` prints
use this doc and [`compaction.md`](compaction.md) as their contract.

## Kit

- **Kit root:** `[kit].root`, default `~/.local/state/stack/kits`, resolved as
  [`cli-config.md`](cli-config.md#configtoml) states (a relative root against the config file's directory, then made
  absolute and cleaned lexically). `kit open`, the compact restore and the `kits` field of requests therefore name
  the same directory from any working directory.
- **Kit dir:** `<kit root>/<slug>/`, created with mode `0700` by `kit open`.
- **Slug:** matches `^[a-z0-9][a-z0-9._-]{0,63}$`, contains no `..` and does not end in `.` (Windows strips a
  trailing dot, so `demo.` would alias `demo`). The part before the first `.` is not a Windows device name (`con`,
  `nul`, `aux`, `prn`, `com1`–`com9`, `lpt1`–`lpt9`), so `con.txt` is rejected too. An invalid slug exits 2.

Files in a kit dir:

| File | Written by | Read by | Contract |
|---|---|---|---|
| `NORTH.md`, `state.md` | the orchestrator | kit context, compact restore, `stack-audit-due` | [Kit context](#kit-context); content and headings: the hiden skill in `shuymn/dotfiles` |
| `attention/items.json` | the orchestrator | kit context, compact restore | [Attention items](#attention-items) |
| `bin/board` | the orchestrator, optional | kit context, compact restore | [Kit context](#kit-context), [`compaction.md`](compaction.md#boards) |
| `active-references.txt` | the orchestrator, optional | interpreted as a declaration by the second SessionStart hook only | [`compaction.md`](compaction.md#active-references) |
| `audit-due.json` | `stack-audit-due` | `stack-audit-due` | [`core-stages.md` §4.7](core-stages.md#47-stack-audit-due-merged-extension) |

## Opening and closing a kit

`stack kit open <slug>` checks, in this order, the slug, that home is known, that a set `STACK_SESSION_ID` matches
`^[A-Za-z0-9_-]{1,128}$`, the configuration (including the names in `[stages].entry`) and the kit root; each failure
exits 2 before anything changes. Then:

- **With `STACK_SESSION_ID`:** it takes the session's lock, creates the kit dir when absent and, only when that
  succeeded, adds the slug to the [session kit list](#session-kit-list). A kit path that cannot be a directory
  exits 2 and records nothing.
- **Without `STACK_SESSION_ID`** (PowerShell sessions, environments without the SessionStart hook): it creates the
  kit dir, records nothing, prints the kit context, writes
  `stack: STACK_SESSION_ID unset; <slug> not recorded and will not be restored after compaction` to stderr and exits
  0, so a handover still delivers its context.
- It prints the [kit context](#kit-context) to stdout, then runs the `entry` stage
  ([`extensions.md`](extensions.md#stages)) with `prompt` and `range` `""` and appends each result as it completes.
- When writing stdout fails after the slug was recorded, it exits 2 with
  ``…; <slug> is recorded, rerun `stack kit open <slug>` to print it``.

`stack kit close <slug>` removes the slug from the session kit list. It is idempotent, deletes an emptied list, never
touches the kit dir and reads no configuration. Without `STACK_SESSION_ID` it exits 2, because there is no record to
change.

Both commands wait up to 5 s for the session's lock. On timeout they exit 1 with
`stack kit <open|close>: <id>.kits is locked by another process`, change nothing (`open` creates no kit dir) and print
no context; the caller reruns the whole command. No command retries by itself.

## Session kit list

`stack` serialises its reads and writes of a session's kit list through an exclusive OS lock on `<id>.lock`, per
lower-cased session id. The OS releases the lock when its holder exits, so nothing reclaims a stale lock, and the
lock file stays. A write replaces the whole list at once; an emptied list is deleted. A session's end triggers no
cleanup: the files are tiny, and the list and lock file of an abandoned session persist until a `kit close` with that
session id removes its last slug (the lock file stays even then).

Programs that cannot run `stack` (a Claude Code hook, an agent limited to file tools) may read the list directly.
The format below is stable; changing it is a breaking change.

- **Path:** `~/.local/state/stack/sessions/<id>.kits`, `<id>` the session id lower-cased. Neither `[kit].root` nor an
  XDG variable moves it.
- **Content:** UTF-8, one slug per line. `stack` writes only valid slugs, de-duplicated, each line ending in LF, in the
  order they were added; a slug closed and opened again goes last. `stack` reads each line with surrounding white
  space trimmed (so CRLF and a last line without LF read the same) and skips blank lines, invalid slugs and repeats;
  a reader does the same.
- **Meaning:** a file written by `stack` exists only while it lists a slug, so a non-empty file means at least one
  slug is recorded for that id. A recorded slug means `kit open` recorded it and no `kit close` removed it. It is not
  yet a restorable kit: the compact restore and the `kits` field of live requests take only recorded slugs whose
  `<kit root>/<slug>` exists and is a directory. The list says nothing about whether the session still runs or
  whether another session has the same kit open, and it names no directory.
- **Lockless reads:** a reader never creates, locks, renames or deletes anything in the sessions dir and ignores
  `<id>.lock` and the `<id>.kits.*.tmp` files of a write in progress. A reader that only needs presence checks
  metadata (exists, non-empty) and never opens the file; a reader of the content opens, reads and closes it at once.
  - On Unix a reader sees the whole old or the whole new list, with no freshness bound: a read racing the first
    `open` or the last `close` can see either side.
  - On Windows a reader holding the file open can make a concurrent `open`'s rename or a last `close`'s delete fail
    (exit 2). The failed `open` records nothing but may already have created the kit dir; the failed `close` leaves
    the slug recorded. Rerunning the command succeeds once the reader has closed the file.

## Kit context

`stack kit open` prints the kit context; the compact restore renders the same parts within its budget
([`compaction.md`](compaction.md#compact-restore)).

**Format.** A block is `<tag path="<absolute path>">`, LF, the body, LF, `</tag>`; the path is Go-quoted (`"` and `\`
escaped, so a Windows path shows doubled backslashes). A marker is one bare line in brackets. Blocks and markers are
separated by one blank line, and the whole text ends with LF. A body is the file or output text with invalid UTF-8
replaced by U+FFFD and surrounding white space trimmed. State files and board output also have CRLF turned into LF;
the handover body keeps any CR inside it. The items body is built from the rules (below), not trimmed.

**Parts of one kit**, in order:

| Part | Rendered as | Absent | Unreadable |
|---|---|---|---|
| `NORTH.md` | `<orchestration-state path=".../NORTH.md">` | nothing | `[unreadable: <path>]` |
| `state.md` | `<orchestration-state path=".../state.md">` | `[new kit: <kit dir>; write state.md here]` | `[unreadable: <path>]` |
| `attention/items.json` | `<orchestrator-attention-items path=".../attention/items.json">`, one `- ` line per rendered rule | nothing | `[unreadable: <path>]` |
| handover file of the first active `[handover]` entry ([`cli-config.md`](cli-config.md#configtoml)) | `<orchestration-handover path="<file>">` | nothing (no active entry) | `[unreadable: <path>]` |
| `bin/board` (on Windows `bin/board.exe`), found by the executable lookup of [`cli-config.md`](cli-config.md#executables) and run with the kit dir as working directory | `<orchestration-board path="<executable>">` (below) | nothing | `[unreadable: <path>]`, `[board not runnable on this OS: <path>]`, or `[board skipped: deadline]` once the deadline has passed |

- Both state files use the tag `orchestration-state`; a reader tells them apart by `path`.
- `NORTH.md`, `state.md` and `attention/items.json` are read through the kit dir only: a symlink leaving the kit,
  or a dangling one, is unreadable, not absent. The board is found by the executable lookup instead, which follows a
  symlink inside or outside the kit and treats a dangling one as not runnable. A kit dir that cannot be opened renders `[unreadable: <kit dir>]` in place of its state and items parts;
  the handover, board and `entry` parts still run as they apply. One unreadable part never stops the others.
- **`NORTH.md` only:** a kit with `NORTH.md` and no `state.md` renders the `NORTH.md` block, then the `[new kit: …]`
  marker, so it has an `orchestration-state` block and still asks for `state.md`.
- **Board block:** the board's stdout minus a leading repeat of the kit's state files, then, as they apply,
  `[board output truncated]` (stdout past 1 MiB), `[board output incomplete: its pipes outlived it]`, and
  `[board exit N: <last stderr line or "no output">]` when it exits non-zero or leaves no output after that removal
  (also with exit 0). A board that fails to start or times out holds `[board failed: <error>]` or
  `[board timed out]` instead.
- **Board deadline:** at `kit open` one deadline of 40 s starts before the kit's files are read. The board lookup
  runs on that clock but cannot be interrupted: a runnable board found after the deadline is not launched and leaves
  `[board skipped: deadline]`. A running board is killed at the deadline. After the board exits, killed or not, `stack`
  waits up to 2 s for pipes a descendant still holds, which can end after the deadline. The compact restore has its own
  board rules ([`compaction.md`](compaction.md#boards)).

### Attention items

Accepted shape: one JSON object whose `items` is an array of objects, each with a string `role` and a string
`rule`; other fields are ignored.

```json
{"items": [{"role": "orchestrator", "rule": "Check the current objective before continuing."}]}
```

- Keys match as Go's JSON decoding matches them: `items`, `role` and `rule` in any letter case, and for a repeated key
  the last value in file order wins. An earlier `items` that is neither an array nor `null` still rejects the file
  even when a later one is an array, and an `items` whose last value is `null` leaves no array. An earlier `role` or
  `rule` of another type is replaced by a later string, unless the earlier value cannot be decoded at all (a number
  past float64 such as `1e400`), which rejects the element.
- An item is rendered when its `role` is exactly `orchestrator` or `all` (case-sensitive) and its `rule` is a string:
  `- ` followed by the rule verbatim (not trimmed; a rule holding newlines keeps them under its one `- ` prefix; an
  empty rule renders as `- `), one per item in file order, joined by LF. Items for other roles (for example `worker`)
  may stay in the file; `stack` renders them nowhere.
- Three cases render nothing, with no marker in the output:
  - a *malformed file*: invalid JSON, a top-level value that is not an object, or an `items` that is missing, `null`
    or not an array (no block);
  - a *malformed element*: one that is not an object (`null` included), or whose `role` or `rule` is missing, `null`
    or not a string (that element is skipped);
  - a *valid but not rendered* item, whose `role` is neither `orchestrator` nor `all`. A file with no rendered item,
    including an empty `items` array, has no block.

**Ignored items at `kit open`.** When a readable items file is a malformed file or holds malformed elements,
`kit open` writes exactly one line to stderr; stdout and the exit code are those of the normal `kit open` contract:

- malformed file: `stack: <path>: attention items ignored: <reason>`;
- malformed elements: `stack: <path>: <n> of <m> attention items ignored (first: item <i>: <reason>)`, with `<i>` the
  0-based array index of the first ignored element; the other items still render.

A reason names what was found: `invalid JSON: <decoder error>`, `top level is <kind>, not an object`,
`"items" is missing`, `"items" is <kind>, not an array`; for an element `<kind>, not an object`,
`"role" is missing`, `"rule" is <kind>, not a string`, and so on, `<kind>` being `an object`, `an array`, `a string`,
`a number`, `a boolean` or `null`. A missing file, an unreadable file, an unopenable kit and a valid but not rendered
item produce no line. The compact restore writes no item diagnostic
([`compaction.md`](compaction.md#output)).

### `kit open` output

`kit open` writes to stdout, as plain text, the parts above in that order (state files, items, handover, board),
then each `entry` result as it completes ([`extensions.md`](extensions.md#aggregation-and-exit-codes)):

- a result with context: an `<extension-context path="<executable>">` block holding the trimmed context, its first
  line the warn marker `[extension <name>: warn: <reason>]` when the result warned;
- a result without context: that marker alone; a passing result without context shows nothing;
- when the entry request cannot be built: the line `[entry extensions skipped: <reason>]` instead of the results.

The kit context is written before any extension starts, so a slow extension never holds the kit back. The extension
lookup and the request (Git discovery and a fresh read of the session kit list) are prepared before the stage's
10 s deadline starts; when that read cannot take the lock within 1 s, the extensions get `kits: []` with a stderr line
and `kit open` still exits 0 ([`extensions.md`](extensions.md#request)).

The output has no total budget: the board's stdout keeps the 1 MiB cap of
[`cli-config.md`](cli-config.md#executables) and each extension response the protocol's 1 MiB cap
([`extensions.md`](extensions.md#limits-and-failures)). `kit open` is the full read of a kit, also after a compaction
that omitted part of it ([`compaction.md`](compaction.md#entry-points-compared)).

## Artifacts and owners

The repository whose code reads or writes an artifact owns its format. `stack` reads or writes the kit files, the
session kit list, the printed and restored text and the audit-due line, so their contracts are stated here; the
owner's setup in `shuymn/dotfiles` (the hiden skill, the steward agent, hooks) says when and why to use them and
points here for the format.

| Artifact | Writer | Outside readers | Contract |
|---|---|---|---|
| Kit dir, `NORTH.md`, `state.md` | the orchestrator (content); `kit open` creates the dir | steward reads them by instruction | [Kit](#kit), [Kit context](#kit-context); content and headings: hiden |
| `attention/items.json` | the orchestrator | hiden's retrospective reads the rendered block | [Attention items](#attention-items) |
| `bin/board` | the orchestrator, optional | none | [Kit context](#kit-context), [`compaction.md`](compaction.md#boards) |
| Kit context (`kit open` stdout), compact restore, active-reference output | `stack` | the hiden skill checks `<orchestration-state>` after `kit open` in a handover session and `<orchestrator-attention-items path=…>` in a retrospective | [Kit context](#kit-context), [`compaction.md`](compaction.md) |
| `active-references.txt` | the orchestrator | none | [`compaction.md`](compaction.md#active-references) |
| `sessions/<id>.kits` | `stack kit open`, `stack kit close` | the ask-owner hook (presence only) and steward, both in `shuymn/dotfiles`; steward's caller lookup is best effort, and its instructions say how it reports the session it inspected or an unresolved caller | [Session kit list](#session-kit-list) |
| The audit-due line | `stack-audit-due`, printed by `pr merge` | the orchestrator by instruction | [`core-stages.md` §4.7](core-stages.md#47-stack-audit-due-merged-extension) "The due line" |
| Steward request and report | the orchestrator; steward | — | `shuymn/dotfiles` (`agents/steward.md`, hiden) |
| `~/.local/state/stack/cycle/` | the dotfiles cycle job | the dotfiles statusline | reserved in [`cli-config.md`](cli-config.md#file-locations); contract: `shuymn/dotfiles` `docs/stack-cycle.md` |

## Decisions

- **Settled: the session kit list is read directly.** Steward has only file tools, and the ask-owner hook checks
  presence by metadata alone, so it needs no extra `stack` process on a hot path. Revisit with a read command when
  the file needs a new field, or when a reader that can run commands needs the resolved kit dirs.
- **Settled: `kit open` without a session id still prints and exits 0.** A handover must deliver its context even
  where the session id cannot be exported; the stderr line says the kit will not be restored after compaction.
- **Settled: an OS lock, no time-based reclaim.** The OS releases the lock when its holder exits, so no reclaim can
  break a live writer; a timeout is an explicit failure the caller reruns.
- **Settled: ignored attention items are reported by `kit open` only.** Malformed items can silently remove a rule the
  orchestrator relies on after compaction. `kit open` is the moment the caller sees stderr and can fix the file;
  when hiden seeds the file after the first `kit open` of a new kit, a later open (a reopen or a handover)
  diagnoses it. At compaction stdout is the restore and stderr does not reach the agent, so the restore adds no
  diagnostic.
- **Settled: no size note and no total budget at `kit open`.** A byte count is not what diverts attention, and
  `kit open` is the place to read a whole kit; the compaction budget marks what it omits.

## Accepted limits

| Limit | Why it does not harm the purpose |
|---|---|
| Ignored items get no marker in the kit context or the restore | valid state and valid items still render; `kit open` reports the loss when the orchestrator can fix the file, and the stated shape lets a loss seen after compaction be diagnosed |
| A lockless read of the session kit list racing a session's first `kit open` or last `kit close` can see either side, so the ask-owner hook may show or skip its checklist for that one question | one reminder more or less on one question |

## Contract checks

| ID | Claim (EARS) | Tests |
|---|---|---|
| KIT-1 | When `stack kit open` runs with a valid `STACK_SESSION_ID`, it shall record the slug once in that session's kit list, in the order slugs were added, and `stack kit close` shall remove it and delete an emptied list; one session id in either letter case shall name one list, updates shall be serialised across processes, and a reader shall skip blank, invalid and repeated lines and read CRLF as LF. If the command's own lock is held past the timeout, then `kit open` and `kit close` shall exit 1 with the lock message, change nothing and print no context. If the slug is invalid, then both shall exit 2 with a diagnostic on stderr and write nothing; if a set session id is invalid, then `kit open` shall do the same. While `STACK_SESSION_ID` is unset, `kit open` shall print the context, warn on stderr, record nothing and exit 0, and `kit close` shall exit 2. | `internal/kit.TestStore` (mixed-case ids, serially), `internal/kit.TestStoreProcesses` (concurrency with same-case ids), `internal/kit.TestStoreReadsCRLFAndSkipsInvalidLines`, `internal/kit.TestStoreTempFileIsUnique`, `internal/kit.TestStoreRejectsInvalidInput`, `internal/cli.TestKitOpenClose`, `internal/cli.TestKitLocked`, `internal/cli.TestKitInvalidInput`, `internal/cli.TestKitOpenWithoutSessionID` |
| KIT-2 | The renderer shall select the handover of the first active `[handover]` entry in file order (`HERDR_ENV` active only when `1`, a relative path under the config file's directory) and render unreadable parts as markers. | `internal/kit.TestRender` |
| KIT-3 | The kit context shall render a state file of any size without size-based truncation or a size note, after the normalization of [Kit context](#kit-context). | `internal/kit.TestRender`, `internal/cli.TestKitOpenClose` |
| KIT-4 | The renderer shall render the items whose `role` is exactly `orchestrator` or `all` and whose `rule` is a string, in file order, and render no items block for a malformed file. | `internal/kit.TestRenderStateAndItems`, `internal/kit.TestRenderNewKit`, `internal/kit.TestItemsDiagnostics` |
| KIT-5 | When a kit has `NORTH.md` and no `state.md`, the renderer shall render the `NORTH.md` block, then `[new kit: …]`. | `internal/kit.TestRenderNorthOnly` |
| KIT-6 | When `stack kit open` renders a kit whose `attention/items.json` is readable but is a malformed file, it shall write exactly one line `stack: <path>: attention items ignored: <reason>` to stderr. | `internal/cli.TestKitOpenItemsWarning` |
| KIT-7 | When `items` is an array holding malformed elements, `stack kit open` shall write exactly one line `stack: <path>: <n> of <m> attention items ignored (first: item <i>: <reason>)` to stderr and still render the remaining `orchestrator` and `all` items. | `internal/cli.TestKitOpenItemsWarning`, `internal/kit.TestItemsDiagnostics` |
| KIT-8 | While the items file is absent or every element is well-formed, `stack kit open` shall write nothing about the items, including for items whose role is neither `orchestrator` nor `all`, an empty `rule`, and an empty `items` array. | `internal/cli.TestKitOpenItemsWarning` |
| KIT-9 | In every KIT-6–KIT-8 case, the warning shall affect stderr only; stdout and the exit code shall follow the normal `kit open` contract. | `internal/cli.TestKitOpenItemsWarning` |
