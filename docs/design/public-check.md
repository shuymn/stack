# Public check

`stack-public`, the check for local paths and private terms in what a push or a pull request would publish. This
doc covers its two modes, what it scans, the local-path matcher (shared with the `stack-guard` gh-publish rule),
the private-terms file, its output and exit codes, its limits, how it fails on a broken `safety.toml`, and the check
of this repository's own text. The core has no content check; with `stack-public` not installed, nothing checks
published text.

## Modes

`extensions/public`, binary `stack-public`:

- **Stage mode:** `stack-public` with no arguments answers one request of the extension protocol
  ([`extensions.md`](extensions.md#request)). Two callers run it:
  - `stack run outbound`, which selects it through `[stages].outbound` (default) or `--ext public` and sends the
    `range`, `title`, `body` and `branch` it built. On a live run a `block` makes `stack run` exit 1 (with
    `--replay` and `expect`, the exit compares the aggregate with `expect`); when `public` is missing,
    cannot start, times out or answers invalid output, the result is skipped or `warn`, and the exit follows the other
    results (0 when none blocks).
  - `stack pr merge`, only when the owner lists `public` in `[merge].message_checks` and the merge is given
    `--subject` or `--body` (an empty value included). It sends `title` and `body` from those flags, `range` and
    `branch` `""`, so it checks the message and no commit. A `block` refuses the merge, and so does a `public` that
    is missing, cannot start, times out or answers invalid output; a valid `warn` continues, its marker on stderr
    ([`cli-config.md`](cli-config.md#configtoml), [`extensions.md`](extensions.md#stages)).
- **CLI mode:** `stack-public check <base>..<head> [--title-file F] [--body-file F] [--branch B]` for direct
  callers: the owner's commit-pr step before a push or a PR edit, and `stack-improve` before it publishes. A missing
  binary fails such a caller closed (command not found), where a missing stage extension would be skipped.
- `stack-public help`, `-h` or `--help` prints both invocations on stdout and exits 0; any other first argument
  prints `stack-public: unknown command "<word>"` and the usage on stderr and exits 2.

## What is scanned

1. **The range** `<base>..<head>`: both ends non-empty, neither starting or ending with `.` nor starting with `-`
   (which git would take as an option), and no second `..` (so `a...b` is refused). The repository is the work
   tree around the working directory in CLI mode, and around the request's `repo` (or the working directory when
   `repo` is `""`) in stage mode; inherited repository-location variables (`GIT_DIR`, `GIT_WORK_TREE`, …) are
   ignored. For each commit of `git rev-list --reverse <range>`, in order:
   - its message, decoded as UTF-8 whatever the repository's log encoding;
   - its destination paths: names added, copied, modified, renamed or type-changed, with rename detection and merges
     diffed against their first parent; a deleted or renamed-away name is not published anew;
   - the added lines of its patch, as text, without colour, external diff or textconv, with submodule changes shown
     whatever the repository's `diff.ignoreSubmodules`.
2. **The texts:** the title, the body and the branch (CLI mode: `--title-file`, `--body-file`, `--branch`; stage
   mode: the request's `title`, `body` and `branch`), each line on its own.

Git output is streamed with no size cap, so a large lockfile diff is scanned in full and nothing passes because
output was cut. Lines are split on `\n` only: a bare CR or U+2028 stays inside its line, as git publishes it. In
stage mode an empty `range` scans the texts only and runs no git. Each line is matched against the
[local-path matcher](#local-path-matcher) and the [private terms](#private-terms).

## Local-path matcher

One matcher, used here and by the gh-publish rule of `stack-guard` ([`guard.md`](guard.md#gh-publish)). A hit
starts a token (the start of the text, or a preceding rune that is not a Unicode letter or digit and not `.`, `-` or
`_`) and has a name component of Unicode letters, digits and `._-`, ending at `/`, `\` or a rune outside that set;
the hit includes the separator after the name, if any.

- `/Users/<name>`, `/home/<name>`, `/Volumes/<name>` (case-sensitive);
- `C:\Users\<name>` and `C:/Users/<name>`: any drive, case-insensitive, one or more `\` (so JSON-escaped `\\` too);
- `/c/Users/<name>` and `/mnt/c/Users/<name>` (Git Bash and WSL forms, any drive letter, `Users` case-insensitive);
- the per-user temp forms `/tmp/claude-<digits>/` and `/private/var/folders/<name>`, which need no token start.

Only syntactic placeholders are not names: a name component that is exactly `...`, or one that starts with a rune
outside the name set (`<name>`, `…`, `{user}`, `$USER`, `%USERNAME%`). Any other name matches, a one-character one
included, so tests and docs build real-name-shaped literals at run time or write `<name>`.

Not matched: `~` forms (`~/x`, `~\notes.md`), repository paths such as `home/dot_x`, `資料/home/demo` (a letter
before the slash), and other roots (`/opt/home/x`). Directory fragments that are local only by convention (the
`.t3/{scratch,worktrees,userdata}/` fragments, for example) are not in the matcher; the private-terms file can list
them.

## Private terms

- **Location:** the `private_terms` path of [`safety.toml`](guard.md#safetytoml), default
  `~/.config/stack/private-terms`, `~` expanded.
- **Format:** UTF-8. The text is split into lines at every line break Python's `str.splitlines` recognises (LF, CR,
  CRLF, VT, FF, FS, GS, RS, NEL, U+2028, U+2029), each line is trimmed of surrounding white space, and blank lines
  and lines starting with `#` are ignored. Each other line is a term, matched as a case-insensitive substring.
- **Missing file:** no terms; the check then matches local paths only. A file that exists but is a directory, cannot
  be read or is not UTF-8 is an error: CLI mode exits 2, stage mode answers `block`.
- **Generator trap:** the owner's terms file is generated by `shuymn/dotfiles` (`scripts/stack-private-terms`), and
  the apply script that runs it skips it with exit 0 when its runtime is missing, writing no file. Since a
  missing file means no terms, a missing or stale file is noticed only by comparing the term set, not by an exit
  code.

## Output and exit codes

A hit line is `check public: <where>: local path '<hit>'` or `check public: <where>: private term '<term>'`, where
`<where>` is `commit <first 9 hex digits> message`, `… path` or `… diff`, or the text (`--title-file`,
`--body-file`, `--branch` in CLI mode; `title`, `body`, `branch` in stage mode). Each distinct line is reported once,
in scan order.

**CLI mode.** Flags may come before or after the range; `-x` equals `--x`; a flag takes `--x=v` or the next argument,
even one starting with `-`; `--` ends flags. The title and body files resolve as
[`cli-config.md`](cli-config.md#paths) states (`~` and, on Windows, the Git Bash forms) and must be UTF-8. Inputs
are validated in this order before git runs: the range, home, `safety.toml`, the private-terms file, the title and
body files.

| Case | stderr | Exit |
|---|---|---|
| clean | nothing, except any `safety.toml` unknown-key warnings | 0 |
| hits | every hit line, then `stack check public: refused: found text that must not be published` | 1 |
| `-h` or `--help` where the parser reads it as an option (not after `--`, and not as the value of a flag: `--branch --help` sets the branch) | nothing; `usage: stack check public <base>..<head> [--title-file F] [--body-file F] [--branch B]` on stdout | 0 |
| usage error (not one range, an unknown flag, a flag without a value) | `stack check public: <error>` and the usage line | 2 |
| invalid range, unknown home, broken `safety.toml`, unusable private-terms, title or body file, git failure or timeout | `stack check public: <error>` | 2 |

A git failure after hits were printed still exits 2. Unknown-key warnings of `safety.toml` go to stderr as
`stack-public: <file>: unknown key <key>`. The `stack check public` prefix of the diagnostics is kept from the
removed core command, so callers that parse its output need no change.

**Stage mode.** The response:

| Case | `status` | `context` | `findings` |
|---|---|---|---|
| a valid request for a stage other than `outbound` | `pass` | `""` | `[]` |
| no hit | `pass` | `""` | `[]` |
| hits | `block` | the hit lines, one per line | one `{"hit":"<where>: …"}` per kept hit line |
| its own error | `block` | the hit lines found before it, then the error line `stack-public: <error>` (cut to 1,000 bytes), then the `N more hits` trailer if hits were left out | the hits, then `{"error":"stack-public: <error>"}` |

The whole request is decoded before the stage is looked at, so a request whose known fields (`stage`, `repo`,
`range`, `title`, `body`, `branch`) have the wrong type is an error at any stage: `{"stage":"entry","repo":7}`
answers `block`. A `null` optional field reads as `""`; a `null` or missing `stage` is an error. Its own errors are a request that is not a JSON object with a string `stage` or that does not
decode, an unknown home, a broken
`safety.toml`, an unusable private-terms file, an invalid range, a git failure and its own deadline. It fails
closed by its own choice: none of these is a `pass`. Outside `outbound` no file is read and nothing is scanned, even
with a broken setup. Its stderr (the unknown-key warnings) is forwarded by core with the `[public] ` prefix.
The process exits 0 after writing the response, and 1 with `stack-public: write response: <error>` on stderr when
the response cannot be written (core then records a `warn`).

## Limits

| Mode | Clock | Limit | When exceeded |
|---|---|---|---|
| stage | from the start of its response handling, after process start and the home lookup | 100 s for its git work, as a context deadline: the outbound stage's 120 s, less core's 2 s pipe-reaping allowance and 18 s kept for the killed git to exit and the response to be written | `block` with the hits found so far and the error `the check did not finish by its deadline (1m40s): …` |
| stage | — | response under 512 KiB: hit lines in scan order while the encoded response stays under 512 KiB less 16 KiB kept for the error line, the trailer and the envelope; each hit line cut to 1,000 bytes on a UTF-8 boundary | later hits are left out and the context ends with `check public: N more hits`; at least one hit line is always kept, so a hit is always a valid `block` |
| CLI | each git call | 10 min | git is killed; exit 2 |
| CLI | — | no output cap: every hit is printed | — |

Two clocks apply in stage mode. Core's 120 s outbound deadline is shared by every extension of the stage run and
starts with the stage ([`extensions.md`](extensions.md#limits-and-failures)); `stack-public`'s own 100 s starts when
`public` begins handling the request, after its process start and home lookup, and is a context deadline for its
git calls only; a killed git's pipe cleanup can run past it. The request, `safety.toml` and the private-terms file are read
without a deadline, as local files of the owner's, so a stalled local read can still run into core's deadline. When
`public` runs first, its git calls are cancelled about 100 s after it began handling the request, and the 18 s reserve is meant to let it
answer before core's 120 s deadline; the reserve is an intent, not a guarantee, since process start, local reads,
the scan of the texts and writing the response also take time, and core's shared deadline can still expire first
and turn `public` into a `warn` (at `stack pr merge`, a refusal). When it runs later, it has only what the
extensions before it left. So `public` stays first in `[stages].outbound` (the default order). Each stage-mode git call also has the 10 min bound, which the 100 s
reaches first.

## `safety.toml` failures

The schema is in [`guard.md`](guard.md#safetytoml). `stack-public` needs only `private_terms`, and a broken file
leaves no trusted terms path, so it fails closed:

| Case | CLI mode | Stage mode |
|---|---|---|
| broken file (syntax or type error, unreadable) | exit 2, the error names the file, and the line when the decoder reports one | `block` with the error |
| home unknown | exit 2, `home directory unknown` | `block` with the error |
| unknown key | a stderr warning; the check runs | a stderr warning; the check runs |

## This repository's own text

`shuymn/stack` is public, so its own files carry no local path. A Go test runs the matcher over every file
`git ls-files` lists (tracked, plus untracked files that are not ignored, so a file is checked before its commit),
skipping binary files; every file must pass, and `docs/architecture.md` must be among them. Test sources and docs
write placeholders or build real-name-shaped literals at run time. Private terms are checked by running
`stack-public check` on the range of each change before it is pushed.

## Decisions

- **Settled: two modes in one binary.** Direct callers that must fail closed (the commit-pr step, improve) use CLI
  mode: a missing binary is "command not found", and every hit is printed. Rejected: running
  `stack run outbound --ext public` and reading its exit code, because a missing extension is skipped and a timeout
  becomes `warn` with exit 0, so those callers would open silently; a core `stack check public` alias, because the
  core would again name a content check; a `--strict` flag on `stack run`, a core addition for one caller
  (`stack pr merge` applies that strictness itself to `[merge].message_checks`, as a core call site).
- **Settled: stage mode fails closed.** A check that cannot verify the text answers `block` rather than `pass`.
  Core still records a missing `public` as skipped and a crashed or slow one as `warn` at `stack run outbound`;
  where the check must not be skipped, the caller uses CLI mode, or lists `public` in `[merge].message_checks`,
  which refuses a merge when a listed check is missing or fails.
- **Settled: stage mode caps its own response.** Past the protocol's 1 MiB stdout limit core would record an
  oversized `warn`, and `stack run outbound` would exit 0 on a hit; under the cap a hit is always a valid `block`.
- **Settled: a home path is matched by syntax, with only syntactic placeholders.** No library detects home-directory
  paths (secret scanners treat them as allowlists); a one-character name still matches, and tests build literals at
  run time instead of weakening the matcher.

## Contract checks

| ID | Claim (EARS) | Tests |
|---|---|---|
| PUB-1 | The local-path matcher shall match the POSIX, Windows (including JSON-escaped `\\`), Git Bash and WSL home forms and the per-user temp forms at Unicode token boundaries, a one-character name included, and shall not match placeholders, `~` forms or repository paths. | `extensions/internal/publictext.TestLocalPath` (runs on all three CI OSes) |
| PUB-2 | The scan shall cover the message, destination paths and added lines of every commit of the range, and the title, body and branch, without a size cap, reporting each distinct hit once and a git failure as a failure. | `extensions/internal/checkpub.TestRangeMessage`, `extensions/internal/checkpub.TestRangeDestinationPaths`, `extensions/internal/checkpub.TestRangeIntermediateCommit`, `extensions/internal/checkpub.TestRangeMerge`, `extensions/internal/checkpub.TestRangeRenameDestination`, `extensions/internal/checkpub.TestRangeMetadata`, `extensions/internal/checkpub.TestRangeAfterLargePatch`, `extensions/internal/checkpub.TestRangeEmptyRangeScansMetadata`, `extensions/internal/checkpub.TestRangeLineBreaks`, `extensions/internal/checkpub.TestRangeDuplicateHitsOnce`, `extensions/internal/checkpub.TestRangeCleanPasses`, `extensions/internal/checkpub.TestRangeGitFailure`, `extensions/internal/checkpub.TestRangePrivateTerm`, `extensions/internal/checkpub.TestRangeVolumeAndBareHomePaths`, `extensions/internal/checkpub.TestRangeDisplayConfig` (no test fixes how a destination path holding a line break is reported in stage mode) |
| PUB-3 | If the private-terms file exists but is a directory, unreadable or not UTF-8, then reading it shall fail with an input error; a missing file shall yield no terms; terms shall be split at every `str.splitlines` break, trimmed, without blank and `#` lines, and matched case-insensitively. | `extensions/internal/checkpub.TestPrivateTermsUnreadable` (the reader's error; the CLI exit 2 is PUB-4's `TestCheckBadSetup`), `extensions/internal/checkpub.TestParseTerms` |
| PUB-4 | `stack-public check` shall print every hit line on stderr and exit 1, exit 0 when clean, and exit 2 with a `stack check public: ` diagnostic on a usage error, an invalid range, an unknown home, a broken `safety.toml`, an unusable private-terms, title or body file, or a git failure; git shall find the repository from the working directory, ignoring inherited repository-location variables (`GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, …). | `extensions/public.TestCheck`, `extensions/public.TestCheckBadSetup`, `extensions/public.TestCheckCommitHit`, `extensions/internal/checkpub.TestInheritedRepoVarsIgnored` (the scan, not the CLI; no test passes `-h`, a flag without a value or `--` to `check`) |
| PUB-5 | In stage mode `stack-public` shall answer `block` on a hit or its own error and `pass` otherwise, pass silently on a valid request outside `outbound`, keep a response of over 1 MiB of hits under 512 KiB with the `N more hits` trailer (each hit line cut to 1,000 bytes on a UTF-8 boundary, an error line before the trailer), so that `stack run outbound --ext public` exits 1 on it, and answer `block` with the hits found so far when its git work passes its own deadline, whose reserve is meant to fit within the outbound deadline. | `extensions/public.TestStage`, `extensions/public.TestStageLarge`, `extensions/public.TestHitsCut`, `extensions/public.TestStageDeadline`, `extensions/public.TestStageDeadlineFits` (the reserve arithmetic only, not wall time; no test sends a wrongly typed known field outside `outbound` or a long error line) |
