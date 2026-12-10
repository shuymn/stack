# CLI and configuration

The `stack` binary: its commands, exit codes, failure policy, `config.toml`, file locations, path rules, repository
discovery, executable lookup and hook input and output. How `stack` runs extensions is in
[`extensions.md`](extensions.md); each command's own behaviour is in the doc linked from [Commands](#commands).

Every command runs with no `config.toml` and no extension installed. Nothing under `cmd/stack` or `internal/`
imports or runs anything from `extensions/` by path.

## Commands

```text
stack kit open <slug>
stack kit close <slug>
stack hook claude session-start
stack hook claude session-start-references
stack hook claude pre-tool-use
stack pr merge <pr> <head-sha> [--merge|--squash|--rebase] [--delete-branch] [--subject S] [--body B] [--allow-no-checks] [--auto]
stack run <entry|outbound|merged|cycle> [--dry-run] [--replay FILE] [--ext NAME]... [--range R] [--prompt-file F] [--title-file F] [--body-file F] [--branch B]
stack --version [--json]
```

| Command | Does | Contract |
|---|---|---|
| `kit open <slug>` | records `<slug>` in the session's kit list (through `STACK_SESSION_ID`), prints the kit context, then runs the `entry` stage | [`phase2-core.md` §4.1](phase2-core.md#41-stack-kit-open-slug--stack-kit-close-slug) |
| `kit close <slug>` | removes `<slug>` from the session's kit list, so a finished kit is not restored after compaction | [`phase2-core.md` §4.1](phase2-core.md#41-stack-kit-open-slug--stack-kit-close-slug) |
| `hook claude session-start` | every SessionStart event: exports `STACK_SESSION_ID` through `CLAUDE_ENV_FILE` when provided; on `compact` only: restores the session's kits, a detected worker and the handover, then runs the `entry` stage | [`phase2-core.md` §4.2](phase2-core.md#42-stack-hook-claude-session-start) |
| `hook claude session-start-references` | on `compact` only: restores the active references the session's kits declare, within its own budget | [`phase2-core.md` §4.2.1](phase2-core.md#421-stack-hook-claude-session-start-references) |
| `hook claude pre-tool-use` | denies a raw `gh pr merge` and its `gh api` merge forms only | [`phase2-core.md` §4.3](phase2-core.md#43-stack-hook-claude-pre-tool-use), [`core-stages.md` §4.5](core-stages.md#45-stack-guard-bundled-hook) |
| `pr merge` | merges the checked head SHA after its checks pass; runs `[merge].message_checks` on `--subject`/`--body` before any `gh` call; runs the `merged` stage after a verified merge | [`phase2-core.md` §4.4](phase2-core.md#44-stack-pr-merge-pr-head-sha---merge--squash--rebase---delete-branch---subject-s---body-b---allow-no-checks---auto), [`core-stages.md` §4.2](core-stages.md#42-stack-pr-merge-and-the-merged-stage) |
| `run <stage>` | runs the extensions of a stage and prints the aggregate | [`extensions.md`](extensions.md#stack-run) |
| `--version [--json]` | prints the version | [Version JSON](#version-json) |

`stack help`, `stack --help` and `stack -h` print the usage on stdout and exit 0; `stack` with no arguments prints
it on stderr and exits 2. `-v` is the same as `--version`.

Arguments of `kit`, `pr merge` and `run`:

- The command words come first; after them, flags and positional arguments may be given in any order.
- A flag that takes a value consumes the next argument, even one that starts with `-`; `--flag=value` also works.
- `--` ends flag parsing; every later argument is positional.
- `--help` or `-h` prints the command's synopsis and exits 0; an unknown flag or a wrong number of positional
  arguments is a usage error (exit 2).

Hook commands parse no arguments: extra arguments, `--help` included, are ignored and the hook runs on its stdin.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | ok |
| `1` | refused, finding or block |
| `2` | usage, input validation, configuration or environment error |

Hook commands always exit `0`. An unknown command or a missing subcommand prints `stack: unknown command "<word>"`
or `stack <group>: missing or unknown subcommand`, then the usage, on stderr and exits 2.

## Failure policy

Hooks fail open. A hook never breaks a session: an undecodable stdin, an internal error or a panic writes no stdout
and exits 0, and a file the hook cannot read drops only the part that needed it. Hook errors and panics reach stderr
only when `STACK_DEBUG=1`. Without it, the compact restore still writes one stderr line per `entry` result for
which not even its omitted marker fits the budget: `stack: entry context of <name> dropped: context limit`. Extension stderr is discarded
at the compact restore.

Commands follow the table below; it is the authoritative rule per entry point. `pr merge`, which guards an
irreversible step, refuses on anything it cannot verify.

| Entry point | `config.toml` missing | `config.toml` broken (syntax, type, `version`, unreadable) | Other failures |
|---|---|---|---|
| `hook claude session-start`, `session-start-references` | defaults | defaults; with `STACK_DEBUG=1` the load error on stderr | fail open |
| `hook claude pre-tool-use` | not read | not read | fail open |
| `kit open` | defaults | exit 2 before anything changes; an invalid name in `[stages].entry` also exits 2 | as its contract states |
| `kit close` | not read | not read | as its contract states |
| `pr merge` | defaults | exit 2 after argument checks and before any `gh` call, with or without message flags | refuses (exit 1) on anything it cannot verify |
| `run <stage>` without `--ext` | defaults | exit 2: the stage's selection cannot be read; an invalid name in `[stages].<stage>` also exits 2 | see [`extensions.md`](extensions.md#limits-and-failures) |
| `run entry` or `run merged` with `--ext` | defaults | `[stages]` is not read; with a valid `STACK_SESSION_ID` the request carries `kits: []`, stderr says `stack: <error>; kits not sent`, and the stage still runs | as without `--ext` |
| `run outbound` or `run cycle` with `--ext` | not read | not read | as without `--ext` |
| `--version` | not read | not read | — |

Argument errors of `stack run` are found before the configuration is read, so a usage error does not depend on it.
Unknown-key warnings are printed only by non-hook commands.

## `config.toml`

Location: `~/.config/stack/config.toml` (Windows: `%USERPROFILE%\.config\stack\config.toml`). The path is literal,
not the operating system's configuration directory, so the default paths below stay valid on every OS; XDG
variables are not consulted. A missing file means the defaults.

Schema and defaults:

```toml
version = 1

[kit]
root = "~/.local/state/stack/kits"

[worker]
agent_types = ["opus-worker"]
marker = "Follow the body of ~/.claude/agents/opus-worker.md"
body = "~/.claude/agents/opus-worker.md"

[handover]
T3CODE_THREAD_ID = "~/.config/stack/handover/t3.md"
HERDR_ENV = "~/.config/stack/handover/herdr.md"

[stages]
entry = ["jev-router"]
outbound = ["public", "jev-semantic"]
merged = ["audit-due"]
cycle = ["observe", "jev-classify", "improve"]

[merge]
message_checks = []
```

Validation:

- `version` other than `1` (valid TOML) is an error citing the file and the key `version`. A syntax or type error
  cites the file and the line.
- Each schema key is matched by its exact name. Every other key, case variants of schema keys and a leftover
  `[safety]` table included, is ignored with one warning per key: `stack: <file>: unknown key <key>`.
- Arrays replace the default (`stages.entry = []` disables entry extensions). A `[handover]` table replaces the
  default entries.
- Names in `[stages]` must match `^[a-z0-9][a-z0-9-]*$`; another name is a configuration error (exit 2) when the
  command reads that stage's selection.

Keys:

- `[kit].root`: the kit root; kit dir `<root>/<slug>`. The kit layout is in
  [`phase2-core.md` §2.1](phase2-core.md#21-paths-and-config-internalpaths-internalconfig).
- `[worker]`: how compaction detects a worker session and which body it restores
  ([`phase2-core.md` §4.2](phase2-core.md#42-stack-hook-claude-session-start)).
- `[handover]`: `ENV_VAR = "path"` entries in file order. The first active entry wins, so `T3CODE_THREAD_ID` beats
  `HERDR_ENV` with the defaults. An entry is active when its variable is non-empty, except `HERDR_ENV`, which is
  active only when exactly `1` (`HERDR_ENV=0` means no handover). Its file is rendered into the kit context
  ([`phase2-core.md` §4.1.1](phase2-core.md#411-kit-context-renderer-shared-with-compact-restore)).
- `[stages].<stage>`: the extensions each stage runs, in order ([`extensions.md`](extensions.md#selection-and-discovery)).
  `[stages].outbound` is the selection for `stack run outbound`, where a missing extension is skipped; with nothing
  installed, `stack run outbound` lists `public` and `jev-semantic` under `skipped`.
- `[merge].message_checks`: the outbound extensions `stack pr merge` requires for `--subject`/`--body`. It is
  separate from `[stages].outbound`, and every name in it is required: `stack pr merge --subject/--body` refuses
  before any `gh` call when one is missing, fails or blocks. With the default `[]` nothing runs
  ([`core-stages.md` §4.2](core-stages.md#42-stack-pr-merge-and-the-merged-stage)).

Paths in `config.toml` (`[kit].root`, `[worker].body`, `[handover]` values) expand `~` as [Paths](#paths) states; a
relative result is taken against the config file's directory, so it does not depend on the working directory, and
is then cleaned lexically (`link/../handover.md` names `handover.md` beside the config file, whatever `link`
points to). An absolute `[worker].body` or `[handover]` path, also one that `~` expansion made absolute, keeps
its components as written; `[kit].root` is always made absolute and cleaned lexically, so `link/../kits` names
`kits` in the directory that holds `link`, whatever `link` points to.

Extensions keep their own settings beside it, and core reads none of them: `~/.config/stack/safety.toml`
(`stack-guard` and `stack-public`, [`core-stages.md` §4.6](core-stages.md#46-configstacksafetytoml)),
`~/.config/stack/improve.toml` and `~/.config/stack/audit-due.toml`.

## File locations

| Item | Location (all OSes) |
|---|---|
| Home | `$HOME`; `%USERPROFILE%` on Windows. A command that needs it and cannot find it exits 2. |
| Config | `~/.config/stack/config.toml` |
| State root | `~/.local/state/stack` |
| Kit root and session kit lists | `[kit].root` and `~/.local/state/stack/sessions/` ([`phase2-core.md` §2.1](phase2-core.md#21-paths-and-config-internalpaths-internalconfig)) |
| Improve state | `~/.local/state/stack/improve/` (the weekly stamp `YYYY-Www`, lock and work trees) belongs to `stack-improve`; core writes nothing there |
| Cycle summary | `~/.local/state/stack/cycle/` is reserved for the cycle job in `shuymn/dotfiles`, which owns its files and their format (`docs/stack-cycle.md` there); `stack` writes nothing there |

Extensions keep their state in their own directories under the state root.

## Paths

- **`~` expansion:** only `~`, `~/…` and `~\…` expand to home; `~user` and every other form stay verbatim.
  Configuration values use this rule. In shell words only an unquoted leading `~` expands, as in bash: `'~'` names a
  directory called `~`.
- **File arguments** (`--title-file`, `--body-file`, `--prompt-file`, `--replay`): `~` expands, a relative path is
  joined to the working directory, and on Windows the Git Bash forms are mapped first: `/<drive>` and `/<drive>/…`
  become `<drive>:\…`; `/` is the Git Bash root, which is not a drive root and names no file (the rmroot rule treats it as a root; a
  file read under it is unknown and skipped); a path whose `..`
  climbs above the drive mount is classified by its cleaned form (`/c/..` is the Git Bash root); a drive-relative
  `C:x` is unknown. The contents must be UTF-8. An unresolvable path (the Git Bash root, `C:x`), an unreadable file
  or a non-UTF-8 file exits 2. The guards resolve paths in Bash commands by the same rules, but skip a path that
  is unknown instead of failing. Paths in PowerShell commands follow PowerShell's own rules, with no Git Bash
  mapping: on Windows `\x` and `/x` are rooted on the working directory's drive, so `/c` with the working directory
  `D:\work` is `D:\c` ([`powershell-guard.md`](powershell-guard.md#6-decision-4-code-location-and-dispatch)).
- **Shell working directory:** in a shell command the guards follow, the known working directory after `cd /` is
  unknown on Windows.
- **No lexical `..` removal** in file arguments and in paths the guards resolve, because past a symlink that would
  name another file; comparison cleans a path. Relative configuration paths are the exception (see
  [`config.toml`](#configtoml)).
- **Comparison** is by whole component, so `config/secrets-example` is not within `config/secrets`.
  Case is folded only where the platform file system is case-insensitive by default (macOS, Windows); on Linux
  `.DEV.VARS` and `.dev.vars` are different files.

## Repository discovery

`stack run` request building and `stack pr merge` find the repository from the working directory. They ignore the
repository-location variables a git hook exports (`GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`,
`GIT_OBJECT_DIRECTORY`, `GIT_ALTERNATE_OBJECT_DIRECTORIES`, `GIT_NAMESPACE`, matched case-insensitively), so a
push hook that calls `stack run outbound` names the repository around its working directory.

## Executables

`stack` runs `gh`, `git`, a kit's board, a repository's `.claude/merge-check` and extensions (`stack-<name>`).

- **Runnable:** on Unix a regular file this process may execute. On Windows only `<name>.exe` runs; `<name>` without
  an extension, `.cmd`, `.bat` and `.ps1` are found but not runnable. A directory or a dangling symlink is not
  runnable. A stat error other than "does not exist" is "cannot verify", never "absent".
- **`PATH` lookup** (extensions): the first runnable match in the absolute `PATH` entries; relative entries,
  including empty ones and `.`, are skipped. On Windows only `stack-<name>.exe` matches and `PATHEXT` is ignored, so
  a `.cmd` is never picked; when no `.exe` exists but another candidate does, the result is "found but not runnable".
- **Output:** a program's stdout is capped at 1 MiB unless its contract states another limit. Its stderr, when core
  keeps it for a diagnostic (a failing board or `gh` call), is cut to the first 64 KiB; stderr that core
  forwards as it arrives (extensions) is not capped.
- **Per caller:** a kit board that is not runnable renders `[board not runnable on this OS: <path>]` and is skipped;
  a `.claude/merge-check` that is not runnable or cannot be verified refuses the merge; an extension that is not
  runnable is a `warn` result with a synthetic finding.

## Hook input and output

Hooks read the whole stdin as one JSON object, with no size cap, so a large valid payload is still judged. Core
reads `session_id`, `transcript_path`, `cwd`, `hook_event_name`, `source`, `agent_type`, `tool_name` and
`tool_input`. Output is written once, at the end, and only for an explicit deny or a SessionStart context:

- deny: `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":…}}`
- context: `{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":…}}`

## Version JSON

`stack --version` prints the plain version. `stack --version --json` prints
`{"version":"<version>","gh_model":"<gh release>"}` and exits 0. `gh_model` is the `gh` release whose argument
syntax the raw-merge deny models; `stack-observe` reads it and must not import the core package that defines it.
Only the argument immediately after `--version` selects the format: `--json` there prints the JSON object
(`--version --json extra` too); anything else prints the plain version, and later arguments are ignored. A reader treats output that is
not this JSON object as an unknown `gh_model`.

## Removed commands

`stack check public` and `stack budget status` are unknown commands (exit 2). The public check is
`stack-public check` ([`core-stages.md` §4.4](core-stages.md#44-stack-public-outbound-extension)). There is no
kit-size command: nothing would call it, and a byte count is not what diverts attention
([`core-stages.md` §5.3](core-stages.md#53-budget-status-and-the-byte-threshold)).

## Decisions

- **Settled: hooks fail open, `pr merge` fails closed.** A hook runs inside every session, so its failure must
  never stop the session; `pr merge` guards an irreversible step, so it refuses what it cannot verify. Other
  commands degrade per entry point as [Failure policy](#failure-policy) states (for example `stack run --ext`
  without kits).
- **Settled: `stack run --ext` does not read `[stages]`.** An explicit selection runs without the configuration;
  only the kit list of an `entry` or `merged` request needs it, and that part degrades to `kits: []`.
- **Settled: exact key names with a warning for the rest.** The TOML decoder would match keys case-insensitively, so
  a case variant would apply silently; an unknown key, `[safety]` included, is reported and changes nothing.
- **Settled: `gh_model` stays in `--version --json`.** It describes the core deny's `gh` model, and `stack-observe`
  consumes it; removing it would break that contract for no gain.

## Contract checks

| ID | Claim (EARS) | Tests |
|---|---|---|
| CFG-1 | While no config file exists, loading the configuration shall return the defaults of [`config.toml`](#configtoml), with no `[safety]` table and no `deny_pencil_generate`. | `internal/config.TestLoadMissingFile`, `internal/config.TestLoadFullDefaultFile` |
| CFG-2 | If `config.toml` cannot be used, then each entry point shall behave as [Failure policy](#failure-policy) states: loading reports a syntax error with file and line and a `version` other than 1 with file and key; `stack pr merge` exits 2 before any `gh` call; `stack kit open` exits 2; `stack run` without `--ext` exits 2 when its `[stages]` selection cannot be read; an explicit `stack run --ext` of `entry` or `merged` with a valid `STACK_SESSION_ID` sends `kits: []` with a stderr line and still runs; both SessionStart hooks use the defaults. | `internal/config.TestLoadInvalid`; `internal/cli.TestPRMergeConfig`; `internal/cli.TestKitOpenConfig`; `internal/cli.TestRunConfigNames` (an invalid name; a broken file without `--ext`: no CLI test); `internal/cli.TestRunEntryBrokenConfig` (entry; `merged` shares the path); `internal/cli.TestSessionStart`, `internal/cli.TestSessionStartReferences` |
| CFG-3 | Path expansion shall expand `~`, `~/` and `~\` to home, leave `~user`, and on Windows map the Git Bash `/c/…` forms. | `internal/paths.TestExpand`, `internal/paths.TestResolve`, `internal/paths.TestResolveWindowsGitBash`, `internal/paths.TestResolveRules`, `internal/paths.TestResolvePOSIXRoot`, `internal/paths.TestResolveKeepsComponents` (the copy used by extensions: the same names in `extensions/internal/paths`) |
| CFG-4 | Path comparison shall use component boundaries and fold case only on macOS and Windows. | `internal/paths.TestCompare` |
| CFG-5 | If a hook's stdin cannot be decoded, or the hook errors or panics, then the hook shall write no stdout and exit 0. | `internal/hookio.TestFailOpen`, `internal/cli.TestPreToolUseMalformedStdin`, `internal/cli.TestHooksExitZeroSilently` |
| CFG-6 | `stack --version --json` shall print `version` and `gh_model`, the `gh` release the raw-merge deny models; `stack --version` shall print the plain version. | `internal/cli.TestVersionJSON`, `internal/cli.TestVersion` |
| CFG-7 | When `stack budget status` or `stack check public` is run, `stack` shall treat it as an unknown command (exit 2). | `internal/cli.TestUnknownCommand` (budget), `internal/cli.TestCommands` (`check public`: absent from usage, exit 2 with the unknown-command diagnostic) |
| CFG-8 | `stack run` request building and `stack pr merge` shall find the repository from the working directory, ignoring an inherited `GIT_DIR`/`GIT_WORK_TREE`. | `internal/cli.TestRunIgnoresHookRepoVars` (the request's `repo`, through `--dry-run`), `internal/cli.TestPrMergeIgnoresHookRepoVars` (only that fake `gh` receives no `GIT_DIR`, `GIT_WORK_TREE` or `GIT_INDEX_FILE`, the three it logs; which checkout supplies the top level is not asserted) |
