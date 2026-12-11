# Phase 2 Design: `stack` Go Core

Implementation design for the core CLI specified in `docs/architecture.md` §3–§5 (v10). Scope is Phase 2 of
`docs/architecture.md` §6: `kit open/close`, `hook claude session-start/pre-tool-use`, `pr merge`, `check public`,
`budget status`, `run`, and the extension process protocol. Wiring into dotfiles and deleting the legacy Python hooks
is a follow-up in `shuymn/dotfiles` (§7).

Legacy sources are cited by their deployed path (`~/.claude/...`, deployed from `shuymn/dotfiles:home/dot_claude/`,
byte-identical today) and `dotfiles:scripts/kaizen/public-check`.

`docs/design/core-stages.md` (architecture v11) supersedes parts of this design; for the current core-stage rules
see its §4.10 (what it overrides here), and for the guard rules [guard.md](guard.md).

§4.1, §4.1.1, §4.2 and §4.2.1 are also the contract for programs and agents outside this repository that read kit files,
`sessions/<id>.kits` or the restored text; `docs/design/kit-contracts.md` §2 indexes them.

## 0. Principles

1. **Hooks fail open, commands fail closed.** Moved to [cli-config.md#failure-policy](cli-config.md#failure-policy).
2. **Zero config, zero extensions.** Moved to [cli-config.md](cli-config.md).
3. **Hard boundaries only.** Rules: secrets read, local paths in published text, merging other than through the
   checked-head path, catastrophic `rm` of `/`, home, a drive root or a `.git` directory (`docs/architecture.md` §1),
   and the Pencil Generate rule (owner decision, [guard.md#pencil](guard.md#pencil)). Nothing else is denied (`docs/architecture.md` §1).
4. **Static scope, stated.** Moved to [guard.md#static-scope](guard.md#static-scope).
5. **One portable implementation.** No build-tagged Unix/Windows split in this repo except executable resolution
   ([cli-config.md#executables](cli-config.md#executables)), Git Bash path forms and the case-folding switch
   ([cli-config.md#paths](cli-config.md#paths)); file locking is delegated to `gofrs/flock` (§3).

## 1. Package Layout

```text
cmd/stack/            main: os.Args/stdio/env -> cli.Run -> os.Exit. Nothing else.
internal/
  cli/                subcommand routing, interspersed flag parsing, usage text, error -> exit-code mapping,
                      composition of kit open + entry stage
  paths/              home dir, `~` expansion, state/config locations, path comparison (component boundaries,
                      per-OS case folding), slug / session-id validation, agent-worktree pattern   (stdlib, leaf)
  config/             config.toml load, defaults (cli-config.md), validation, unknown-key warnings        (-> paths)
  hookio/             Claude Code hook stdin decode, deny / additionalContext encoders,
                      FailOpen wrapper (recover + swallow)                                    (stdlib, leaf)
  proc/               Runner over os/exec, executable resolution, deadlines, output caps and streaming;
                      proctest/ = re-exec fake executables                                    (stdlib, leaf)
  shell/              Bash command -> per-statement []Call (static argv words, bound heredoc/redirects, known cwd)
                      + handoff ranges, recursing into `bash -c` / `eval` literals and bash heredocs (mvdan.cc/sh, leaf)
  ghargs/             gh argv model: global flags, subcommand aliases, per-command flag table parsed with
                      pflag; publish-input table (guard.md#gh-publish)                        (spf13/pflag, leaf)
  publictext/         local-path matcher (POSIX + Windows) and private-term matcher           (stdlib, leaf)
  guard/              pre-tool-use decision: secrets.go, ghpublish.go, ghmerge.go (gqlparser), rmroot.go,
                      pencil.go (tdewolff/parse js)          (-> shell, ghargs, publictext, paths, config)
  kit/                <session_id>.kits store + OS lock (gofrs/flock), kit dir, context renderer
                      (state/items/handover/board)                                            (-> paths, config, proc)
  session/            session-start: CLAUDE_ENV_FILE export, compact restore, worker detection,
                      transcript first-prompt reader, context budget                          (-> kit, hookio, config, paths)
  github/             typed wrappers over `gh` and `git` for pr merge                         (-> proc)
  merge/              pr merge flow                                                           (-> github, proc, paths, publictext)
  checkpub/           check public: streams range texts from git, scans with publictext       (-> proc, publictext, config)
  budget/             budget status (display only)                                            (-> config, paths, kit)
  ext/                extension discovery, process protocol, aggregation, replay              (-> proc, config)
```

Dependency direction: `cmd/stack -> cli -> feature packages -> foundations (paths, config, hookio, proc, shell,
ghargs, publictext, github)`. Foundations never import feature packages; no package imports `cli`. Feature-to-feature
edges are `session -> kit` (compact restore reuses the renderer) and `budget -> kit` (kit listing and `.kits`). `kit`
does not import `ext`: `cli` runs `kit open`, then the entry stage, and appends each extension `context` with the
renderer's block format.

Lint fit (`.golangci.yaml`, `default: all`): wrapcheck applies at stdlib and third-party boundaries only (internal
packages are ignored, `.golangci.yaml:33-35`); sentinel errors are package-level `errors.New` (err113);
`gochecknoglobals` is disabled, and compiled regexps stay the only package-level vars besides `version` by
convention. Every subprocess goes through `exec.CommandContext` in `proc`, which carries the single
`//nolint:gosec // G204: no shell; executables are gh/git or user-owned paths (kit board, merge-check, stack-<name>
on PATH) that the user already controls, argv is passed as a list`. Files under a kit dir or the sessions dir are
opened through `os.Root` (Go 1.24+), which removes traversal and G304 concerns: a symlink inside a kit that points
outside the kit dir is no longer followed (legacy read it) and renders as an unreadable-file marker.

## 2. Shared Foundations

### 2.1 Paths and config (`internal/paths`, `internal/config`)

Home, config, state root and the reserved cycle directory moved to
[cli-config.md#file-locations](cli-config.md#file-locations).

Kit root, kit dir and slug rules moved to [kits.md#kit](kits.md#kit); the session kit list to
[kits.md#session-kit-list](kits.md#session-kit-list); the session id rule to
[compaction.md#session-identity-export](compaction.md#session-identity-export); the agent-worktree rule to
[compaction.md#worker-detection](compaction.md#worker-detection).

Path expansion, resolution and comparison moved to [cli-config.md#paths](cli-config.md#paths).

Config parsing and `[handover]` order moved to [cli-config.md#configtoml](cli-config.md#configtoml).

The `[safety]` defaults moved to [guard.md#safetytoml](guard.md#safetytoml).

### 2.2 Processes (`internal/proc`)

Moved to [cli-config.md#executables](cli-config.md#executables) and
[extensions.md#limits-and-failures](extensions.md#limits-and-failures).

### 2.3 Hook IO (`internal/hookio`)

Hook input and output moved to
[cli-config.md#hook-input-and-output](cli-config.md#hook-input-and-output).

Hook scope moved to [guard.md#two-hooks](guard.md#two-hooks),
[powershell-guard.md#purpose-and-scope](powershell-guard.md#purpose-and-scope) and
[compaction.md#session-identity-export](compaction.md#session-identity-export).

## 3. Library Choices

A check that judges another language or format (TOML, bash, `gh` argv, GraphQL, JavaScript) is built on what that
language's own parser returns; hand-written text analysis covers only what no parser reports (local paths in prose,
Git Bash path forms, the PowerShell subset).

| Need | Choice | Alternatives considered | Reason |
|---|---|---|---|
| TOML | `github.com/BurntSushi/toml` | `pelletier/go-toml/v2` | Both TOML 1.0 and both report error positions (`ParseError`; Pelletier's `DecodeError.Position()`); BurntSushi also gives `MetaData.Keys()` in file order (exact-key unknown-key warnings and `[handover]` order) and `Primitive` per-key decoding, with no transitive deps. |
| Bash command analysis | `mvdan.cc/sh/v3/syntax` | legacy regex splitting (`guard-agent-actions.py:53-66`) | The regex split breaks inside quotes and loses heredoc bodies. The `shfmt` AST gives calls, assignments, redirects, heredocs and `$(…)`. `Word.Lit()` returns only unquoted literals, so `shell` evaluates a word as static when it consists of `Lit`, `SglQuoted` and `DblQuoted` parts holding only literals; any expansion makes the word dynamic. Parsing follows bash's input unit: bash reads and executes a whole input line (with any heredoc bodies it opens) before reading the next, and a syntax error anywhere in a line stops that line from running. So the command is parsed whole; on a syntax error it is re-parsed up to the end of the last complete line before the error line (heredoc bodies attached), and only those statements are judged; the error line and later text are not judged as calls. A command bash rejects is first parsed again as zsh, the
shell the Bash tool may run ([guard.md#bash-command-analysis](guard.md#bash-command-analysis)). No regex fallback (it would restore the false positives). |
| PowerShell command analysis | hand-written recognizer (`internal/powershell`) | pwsh's `Parser.ParseInput` in a child process; `mvdan.cc/sh` | Approved exception to the parser rule: PowerShell's parser exists only inside pwsh, a process start per hook call and a runtime dependency; bash parsing misreads backticks, `&` and script blocks. The recognizer tokenizes as PowerShell does, judges only listed command positions, fails open, and is checked against PowerShell 5.1 and 7 ([powershell-guard.md#decisions](powershell-guard.md#decisions)). |
| `.kits` lock | `github.com/gofrs/flock` | hand-rolled `LockFileEx` / `flock(2)` behind build tags; `O_EXCL` lock file with stale reclaim | An OS lock is released when the process exits, so no time-based reclaim (which could break a live writer) is needed. flock wraps both OS calls behind one API with `TryLockContext`, is widely used, and keeps this repo free of build-tagged lock code; hand-rolling it would duplicate that for no gain. |
| `gh` argv (`ghargs`) | `github.com/spf13/pflag` + hand-written flag table | hand-written pflag-like parser; importing `cli/cli/v2` commands | gh parses argv with cobra/pflag, so pflag matches it on combined shorthands, `-b=x`, `--name=<bool>`, a value flag taking a following `-x`, and `--`. `cli/cli/v2` pulls in ~170 modules and pins gh's flags to our version, not the installed gh. The table lists name, shorthand, bool/value and repeatability for every flag of the inspected subcommands as of gh v2.105.0 ([guard.md#gh-publish](guard.md#gh-publish)). |
| GraphQL documents (raw merge) | `github.com/vektah/gqlparser/v2/parser`, no schema | hand-written lexer; `graph-gophers/graphql-go` (server, needs a schema); `graphql-go/graphql/language/parser` (standalone, no schema) | `ParseQuery` parses a document without a schema and keeps `Field.Alias` apart from `Field.Name`, with fragments and inline fragments, so block strings, escapes, comments and aliases are the spec parser's job. The compiled packages (`parser`, `lexer`, `ast`, `gqlerror`) import nothing outside the module. `graphql-go/graphql`'s parser would also fit (no schema, no deps) but its last release is from 2023, while gqlparser is released regularly and backs gqlgen. |
| JavaScript (Pencil rule) | `github.com/tdewolff/parse/v2/js` | hand-written lexer; `dop251/goja/parser` (heavy deps); esbuild (not importable) | Telling a regex literal from division (`/"/; Generate()`) needs parser context a string/comment lexer lacks. `js.Parse` + `js.Walk` give call expressions, incl. inside nested templates; `js.Lexer` serves the best-effort parse-error fallback ([guard.md#pencil](guard.md#pencil)). No runtime deps. |
| CLI flags (`stack` itself) | stdlib `flag` + an interspersed-args helper | `spf13/pflag`, `spf13/cobra` | Seven commands, few flags; `stack pr merge 12 abc --squash` needs flags after positionals. The helper keeps a value flag's next token as its value even when it starts with `-` (`--body "--x"`) and treats every token after `--` as positional. Kept for now although `ghargs` brings in pflag, which handles both natively; replacing the helper with pflag is a separate refactor decided after PR 4. Cobra is too much for seven commands. |
| JSON | stdlib `encoding/json` (+ `bufio` for JSONL) | `encoding/json/v2` | v1 is stable on the pinned toolchain; decode only the fields read, `tool_input` as `json.RawMessage`. |
| Local paths in text (`publictext`) | hand-written, stdlib `regexp` (RE2) + `unicode` boundary checks | gitleaks/betterleaks rules, trufflehog (AGPL) | Secret scanners detect credentials and use home paths only as allowlists; no library detects home-directory paths. RE2 `\w` and `\b` are ASCII-only, so the token-start rule of public-check is checked on the preceding rune with `unicode.IsLetter/IsDigit` and `資料/home/demo` keeps passing as in Python (`public-check:32`). Parity vectors: `dotfiles:tests/test_kaizen_public_check.py`. |
| Git Bash path forms (`paths`) | hand-written | MSYS2 `cygpath` (runtime tool) | No maintained Go library converts MSYS paths; shelling out adds a runtime dependency to hook latency. Rules follow MSYS2's conversion of `/` and `/<drive>` ([cli-config.md#paths](cli-config.md#paths)). |
| Fake `gh`/extensions in tests | TestMain re-exec (`proctest`) | bash scripts on PATH (legacy tests); stdlib helper-process pattern; `rogpeppe/go-internal/testscript` | Bash fakes do not run on `windows-latest`; the test binary copied as `gh.exe` does. The helper-process pattern needs the test to build the argv, but fakes are found by path and must survive `Cmd.Env` replacement; testscript sets a process-wide `PATH` and has no per-path scenarios, call log or grandchild. |

`git` is real in tests (present on all three runners); `gh` is always faked.

## 4. Command Contracts

Exit codes moved to [cli-config.md#exit-codes](cli-config.md#exit-codes).

### 4.1 `stack kit open <slug>` / `stack kit close <slug>`

Moved to [kits.md#opening-and-closing-a-kit](kits.md#opening-and-closing-a-kit) and
[kits.md#session-kit-list](kits.md#session-kit-list).

#### 4.1.1 Kit context renderer (shared with compact restore)

Moved to [kits.md#kit-context](kits.md#kit-context) and
[compaction.md#active-references](compaction.md#active-references).

### 4.2 `stack hook claude session-start`

Moved to [compaction.md#session-identity-export](compaction.md#session-identity-export),
[compaction.md#compact-restore](compaction.md#compact-restore), [compaction.md#budget](compaction.md#budget),
[compaction.md#output](compaction.md#output),
[compaction.md#entry-points-compared](compaction.md#entry-points-compared) and
[compaction.md#wiring-assumptions](compaction.md#wiring-assumptions).

### 4.2.1 `stack hook claude session-start-references`

Moved to [compaction.md#active-references](compaction.md#active-references).

### 4.3 `stack hook claude pre-tool-use`

Moved to [guard.md](guard.md): [Two hooks](guard.md#two-hooks),
[Bash command analysis](guard.md#bash-command-analysis), [Rules](guard.md#rules) and
[Static scope](guard.md#static-scope).

### 4.4 `stack pr merge <pr> <head-sha> [--merge|--squash|--rebase] [--delete-branch] [--subject S] [--body B] [--allow-no-checks] [--auto]`

Ports `~/.claude/bin/merge-pr` minus the owner-only list (`merge-pr:82-159,178-183`). Run
inside a checkout of the PR's repo; allowed from agent worktrees too (approval is the caller's duty). Step 1 failures
exit 2; later refusals exit 1 with a one-line reason on stderr.

1. `<pr>` decimal; `<head-sha>` 7–40 hex (`merge-pr:21-22`); `GH_REPO` unset (`merge-pr:23`); at most one method;
   `--subject`/`--body` contain no `publictext` local path and no configured private term.
2. `git rev-parse --show-toplevel`; running inside a checkout is a precondition, so when it fails or prints nothing
   (e.g. started in the `.git` directory) the merge is refused before any `gh` call. `gh` runs with this cwd
   throughout.
3. `gh pr view <pr> --json headRefOid,baseRefName,state,isDraft,mergeable`, retried 5× at 3 s while
   `mergeable == UNKNOWN` (`merge-pr:42-46`); `headRefOid` starts with `<head-sha>`; `OPEN`; not draft;
   `MERGEABLE`. From here on the **full** `headRefOid` (`H`) is the checked SHA.
4. Method: given, or the single one `gh repo view --json nameWithOwner,mergeCommitAllowed,squashMergeAllowed,rebaseMergeAllowed`
   allows (`merge-pr:54-61`).
5. Non-squash: no `fixup!`/`amend!`/`squash!` headline in `gh pr view <pr> --json commits` (`merge-pr:62-67`).
6. `<root>/.claude/merge-check <pr> <H>`: absent → continue; present but not runnable on this OS (incl. a
   non-executable file on Unix) → refuse; non-zero → refuse (`merge-pr:69-71`). A placed check is treated as
   required; legacy skipped a non-executable one.
7. `gh api graphql … isMergeQueueEnabled` must be `false` (`merge-pr:173-176`).
8. Checks of `H`, read last, right before the merge, so a rerun during the earlier steps is seen: `gh api graphql`
   with `repository(owner,name){ object(oid: H){ ... on Commit { oid statusCheckRollup { contexts(first: 100, after: $c) { totalCount pageInfo nodes { CheckRun{name status
   conclusion} StatusContext{context state} } } } } } }`, paging to the end. The response `oid` must equal `H`. Every
   CheckRun must be `COMPLETED` with conclusion `SUCCESS`, `NEUTRAL` or `SKIPPED`; every StatusContext `SUCCESS`.
   A confirmed empty set (commit found, rollup `null` or `totalCount 0`) refuses unless `--allow-no-checks`; any query
   error refuses. Chosen over `gh pr checks` (reads whatever head the PR has at that moment and returns no SHA) and
   over REST `commits/{sha}/check-runs` + `/status` (two paginated calls) because one query is pinned to `H` and
   covers both check runs and commit statuses (`merge-pr:161-170`).
9. Without `--auto`: `gh pr merge <pr> <method> --match-head-commit H [--delete-branch] [--subject S] [--body B]`; GitHub rejects the
   merge if the head moved after step 8. Then, **whatever its exit code**, read back
   `gh pr view <pr> --json state,headRefOid,mergeCommit` (`merge-pr:189-207`) on its own 30 s deadline, also when
   SIGINT/SIGTERM (which cancel the context and kill the running child) arrived after `gh pr merge` started.
   `MERGED`, `headRefOid == H` and a merge OID that is a full SHA (40 or 64 lower-case hex) → stdout
   `MERGED <H> <merge-oid>`, exit 0, plus a stderr note if `gh pr merge` exited non-zero (e.g. branch deletion failed
   after the merge), so the caller does not retry. `OPEN` → exit 1, not merged. A failed read-back or any other
   state → exit 1 with `result unknown — check the PR before retrying`, never an invitation to retry.

10. `--auto` (for repositories whose rules only let GitHub merge after merge intent, e.g. a required status that an
   automerge gate posts on `auto_merge_enabled`; an admin bypass is not used). Steps 1–8 run unchanged, and step 3
   also reads `autoMergeRequest`: one already active at preflight (e.g. the owner's) is refused. No lock: callers
   must not run concurrent `--auto` attempts on the same PR. Then `gh pr merge <pr> <method> --auto --match-head-commit H …`: gh either merges
   directly (merge state `CLEAN`/`HAS_HOOKS`/`UNSTABLE`) or enables auto-merge, both with `expectedHeadOid: H`, so a
   head other than `H` at submission is rejected by GitHub. Read-back decides the outcome, never gh's exit code:
   - Every read here fetches `state`, `headRefOid`, `mergeCommit` and `autoMergeRequest` (explicit `null` = none;
     a missing field is unreadable). Read immediately after gh returns (any exit code, also after a cancel), then every 20 s, under one absolute 15-minute deadline that
     also bounds each read; an unreadable or malformed read is retried within the deadline (`merge-pr:185-198`).
   - `MERGED` + `H` + full merge OID → `MERGED <H> <oid>`, exit 0 (stderr note on a non-zero gh, as in step 9).
   - `MERGED` with another head → exit 1 naming both SHAs: inspect the PR (a merge cannot be undone).
   - Stop conditions, checked after a read that is not a merge: a non-zero gh exit; `OPEN` on `H` with no
     `autoMergeRequest` (nothing will merge it); a head other than `H` while `OPEN`; `CLOSED`; the deadline; or
     SIGINT/SIGTERM after gh started. Each attempts `gh pr merge <pr> --disable-auto` on a fresh 30 s context, then read back
     once more on its own 30 s deadline, whatever the disable returned. That read wins: `MERGED` is judged as above;
     `OPEN` with no `autoMergeRequest` → exit 1 `not merged; auto-merge disabled`; anything else →
     exit 1 `result unknown — auto-merge may still be enabled; check the PR before retrying`.
   - `--delete-branch` acts only on gh's direct-merge path; after a deferred merge the branch is left to the
     repository's auto-delete setting.

   **Accepted gap:** while auto-merge is active, GitHub can merge a later head that a writer pushed; GitHub disables
   auto-merge only on a push by a user without write access, and the gate re-evaluates the new head. Accepted because
   in this owner's repositories only the owner, their agents and their bots push to PR branches, the first read that
   sees a moved head triggers a disable attempt, and a merge of any other head is reported as a failure. Step 8 is a snapshot
   of the contexts already on `H`; GitHub enforces the required contexts at merge time. If a gate run already posted
   failure on `H`, rerun the failed CI and the gate for `H` (or push a new head) before retrying. The raw-merge rule
   keeps denying `gh pr merge --auto` and `enablePullRequestAutoMerge` outside `stack pr merge`.

No config needed. Not done: owner-only list, chezmoi lookup, shallow-unshallow, base-moved recheck (all served the
list), and the delegated-worktree refusal.

### 4.5 `stack check public <base>..<head> [--title-file F] [--body-file F] [--branch B]`

Moved to [public-check.md](public-check.md) (`stack-public check`): [What is scanned](public-check.md#what-is-scanned),
[Local-path matcher](public-check.md#local-path-matcher), [Private terms](public-check.md#private-terms),
[Output and exit codes](public-check.md#output-and-exit-codes) and
[This repository's own text](public-check.md#this-repositorys-own-text).

### 4.6 `stack budget status`

Moved to [cli-config.md#removed-commands](cli-config.md#removed-commands).

### 4.7 `stack run <entry|outbound|cycle> [--dry-run] [--replay FILE] [--ext NAME]... [--range R] [--prompt-file F]`

Moved to [extensions.md](extensions.md) (stages, request, response, limits, aggregation and [`stack run`](extensions.md#stack-run)).

## 5. Legacy Parity

| Legacy behaviour (source) | v10 | Why |
|---|---|---|
| Secrets deny for Bash/Read/Grep/Glob/NotebookRead (`guard-agent-actions.py:21,33-38,94,124-127`) | **Changed**: config-driven list; component boundaries (`secrets-example` passes); case folded only on darwin/windows; relative paths against `cwd`; `Grep.glob` added; Bash keeps the legacy any-mention rule, with the `$(cat F)` exemption narrowed to an AST-identified single `cat F`/`< F` substitution that is an assignment or flag value, the whole word of a here-string, or an argument of a redirect-free `echo`/`printf` feeding a pipe (the owner's `sudo -S` password workflow: the parity replay's only new secrets denies were these forms); Glob/Grep patterns are also scanned as text; symlink target for Read | §1 item 1, §5 `[safety].secrets` |
| Local paths in gh write command/body files (`guard-agent-actions.py:39,69-90`) | **Changed**: per-command published inputs instead of all words; adds `pr new`/`release new`, `--attach` alt text (every `pr`/`issue` command that takes it), every value of repeated `-f`/`-F`, `-R` before subcommand, bound heredoc/`< F` stdin, `--notes-file`, `-F k=@f`, `cd X &&` resolution, Windows paths; hits inside a body file deny even when equal to its own path; excludes asset paths and read-only `gh api`; shared matcher with `check public` | §1, §3 pre-tool-use |
| Raw `gh pr merge` deny (`guard-agent-actions.py:40-41,99-103`) | **Kept**, on effective flags; `--disable-auto` allowed (intentional change: legacy denied it, but gh returns after disabling auto-merge without merging); `gh api` PUT merge (with or without leading `/`, or as an absolute URL), calls on a line only zsh parses, and GraphQL merge mutations (incl. `query=@file`; parsed with gqlparser; mentions in strings, comments, aliases or read queries pass) added | §3; same hazard |
| `deny-rm.sh` broad rm deny (dotfiles, removed in Phase 1) | **Dropped**; narrow `rmroot` (`/`, home, drive root, a `.git` directory itself) added | §1 item 2 vs. §1 drop list |
| Delegated-worktree deny of git push / gh writes / wrangler / publish (`guard-agent-actions.py:22-32,97-115`) | **Dropped** | §1 (no broad git/deploy denies), §4 S2 retires `~/.t3/worktrees/` guess |
| Pencil Generate deny on any `mcp__pencil__*` JSON (`guard-agent-actions.py:42,128-132`) | **Changed**: on by default, `false` disables; only executed code of `mcp__pencil__execute`, a parsed call whose callee name starts with `generate` (identifier or member property, case-insensitive); unparsable `input` and each `edits[].replace` judged by the best-effort token fallback, so a call that a replacement inserts between string fragments of the unseen snippet passes (legacy denied it) | owner decision |
| SessionStart injection on startup/resume/clear (`orchestration-context.py:14-17,288-302`) | **Dropped**; every event (incl. `fork`) only exports `STACK_SESSION_ID` | §4 S1, T0 |
| cwd/ancestor kit discovery, `worker-signals.json` (`orchestration-context.py:94-145`) | **Dropped**; `<session_id>.kits` via explicit `kit open` | §4 S1 |
| Compact restore of kit state/items/board/handover (`orchestration-context.py:219-255`) | **Kept** for kits listed in `.kits`; no extensions; `os.Root` stops following out-of-kit symlinks | §3, §4 S1 |
| Built-in T3/herdr handover text (`orchestration-context.py:55-75`) | **Changed**: text from `~/.config/stack/handover/*.md`, rewritten to use `stack kit open`; `HERDR_ENV=1` exact, T3 first | §4 T3, §5 |
| Global register items + budget line + macro QUESTIONS in injection (`orchestration-context.py:49-52,160-173,222`) | **Dropped** (instruction-plane text belongs in skills) | §1, §4 S2 |
| Compact WORKER_LINE restore, first-prompt selection (`orchestration-context.py:258-285`) | **Kept** incl. tool_result skip and block arrays; marker from config; plus worktree/`agent_type` signals; explicit truncation priority | §4 worker detection |
| Listed-worker rules injection (`orchestration-context.py:223-228`) | **Dropped** | depends on `worker-signals.json` |
| Stop mtime block (`orchestration-context.py:314-330`) | **Dropped** | §4 S1 retired |
| Never fail a session (`orchestration-context.py:23,341`) | **Kept** for both hooks; new for the guard (legacy raised on bad JSON) | constraint |
| `merge-pr` head/state/draft/mergeable/method/fixup/checks/merge-queue/merge-check/readback (`merge-pr`) | **Kept**; checks pinned to the full head OID; readback after non-zero `gh pr merge`; non-runnable merge-check refuses | §3 pr merge |
| `merge-pr --auto` wait and disable (`merge-pr:74-80,192-205`) | **Kept** (§4.4 step 10): submission pinned to `H`; 15-min read-back wait; disable then re-read on a moved head, `CLOSED`, timeout or cancel; an existing auto-merge request is refused; a merge of another head is reported, not prevented | dotfiles needs merge intent for its required gate status, and the owner cannot approve their own PRs |
| `merge-pr` `.claude/kaizen-managed` + chezmoi + unshallow + base-moved recheck (`merge-pr:82-159,178-183`) | **Dropped** | §1 (owner-only merge list) |
| `merge-pr` refuses in delegated worktree (`merge-pr:24-26`) | **Dropped** | §4 S2 |
| public-check range/message/paths/added lines/title/body/branch, private terms (`public-check:118-164`) | **Kept**, streamed; `--title` → `--title-file`; Windows paths; Unicode boundaries; one-character names still match; `.t3` fragments to private terms | §3 check public |
| public-check `--host-toml` values (`public-check:76-89`) | **Dropped** from core; dotfiles moves the values into private-terms; legacy script stays for kaizen callers | §5 has only `private_terms` |
| Budget `status` (`attention-budget.py:158-173`) | **Changed**: kit-based counts with an `all` column, exit always 0; global register/prose out of scope | §3 display-only |
| Budget `ratchet`, `pre` hook, self-protection (`attention-budget.py:176-245`) | **Dropped** | §1 |

## 6. Hazard Inventory

Moved to [guard.md#input-encodings](guard.md#input-encodings), [guard.md#static-scope](guard.md#static-scope),
[powershell-guard.md#not-judged](powershell-guard.md#not-judged),
[public-check.md#local-path-matcher](public-check.md#local-path-matcher),
[public-check.md#private-terms](public-check.md#private-terms) and [cli-config.md#paths](cli-config.md#paths).

## 7. PR Split

Each PR passes `scripts/test` on Linux/macOS and `go vet` + `go test -race` + build on Windows (`.github/workflows/ci.yml`).

1. **feat: add paths, config, and CLI dispatch** — `internal/paths`, `internal/config` (+ BurntSushi/toml),
   `internal/cli` routing with usage/exit codes; `main.go` delegates. Done when: C1–C4 pass at the config level
   (defaults incl. `deny_pencil_generate = true`, syntax/version errors); `--version` unchanged.
2. **feat: add hook IO and process runner** — `internal/hookio`, `internal/proc`, `internal/proc/proctest`. Done
   when: C5 passes; a copied fake `gh.exe` runs on Windows CI; a timeout with a pipe-holding grandchild returns
   within 2 s of `Wait` returning after the kill, and a non-zero exit with a pipe-holding grandchild reports both the exit status and `WaitDelayExceeded`.
3. **feat: add check public** — `internal/publictext`, `internal/checkpub`, `stack check public`. Done when: the
   legacy public-check cases (`dotfiles:tests/test_kaizen_public_check.py:111-260`, minus every case that depends on
   `--host-toml` or the `--host-toml --private-terms` pair) pass as Go tables against real temp repos, plus C6–C8.
4. **feat: add pre-tool-use guard** — `internal/shell` (+ mvdan.cc/sh), `internal/ghargs` (+ spf13/pflag), `internal/guard`
   (secrets, gh publish, raw merge + vektah/gqlparser, rmroot), `stack hook claude pre-tool-use`. Done when: C9–C14 pass on golden
   payloads in `internal/guard/testdata/`, the CLI config fallback of C2 yields the secrets deny, and malformed stdin
   is silent.
5. **feat: add Pencil Generate deny** — `guard/pencil.go` (+ tdewolff/parse) wired to the PR 1 config key. Done when: C15 passes and
   the CLI config fallback of C2 yields the Pencil deny. `edits[].replace` is judged only by the best-effort token
   fallback (the patched snippet is not available), and §4.3 and §5 state that limit.
6. **feat: add kit open and close** — `internal/kit` (store, lock, renderer, board), `stack kit open/close`. Done
   when: C16–C17 pass.
7. **feat: add session-start hook** — `internal/session`, `stack hook claude session-start`. Done when: C18–C20 pass.
8. **feat: add extension protocol and run** — `internal/ext`, `stack run`, entry stage after `kit open`. Done when:
   C21–C22 pass.
9. **feat: add checked-head pr merge** — `internal/github`, `internal/merge`, `stack pr merge`. Done when: C23–C26
   pass.
10. **feat: add budget status** — `internal/budget`, `stack budget status`. Done when: C27 passes.

Order: PR 1–3, then PR 9 and PR 4+5 (PR 9 lands before the guard ships, because the raw-merge deny points to
`stack pr merge`), with PR 6 → 7 in parallel; then the dotfiles switch of both hooks. PR 8 and PR 10 are not
prerequisites of the switch.

Dotfiles switch (in `shuymn/dotfiles`, not this repo): wire both hooks and the merge wrapper call sites; ship
`~/.config/stack/config.toml` only if a default must change; place the existing private terms (including the
`.t3` fragments and the private `host.toml` values) in `~/.config/stack/private-terms` and the T3/herdr handover
texts, rewritten to use `stack kit open`, in `~/.config/stack/handover/`; re-open live kits explicitly (cwd discovery
is gone); run the parity replay (§8); then delete `guard-agent-actions.py`, `orchestration-context.py` and
`bin/merge-pr`, and unwire the `attention-budget.py` hooks. `attention-budget.py status` (used by `ready.py`, called
from `cycle.py`) and `public-check --host-toml --private-terms` (used by `improve.py`) stay until Phase 3 migrates
those callers.

## 8. Test Strategy

- **Unit, table-driven** for `paths`, `publictext`, `shell`, `ghargs`, `guard` rules, config decoding, protocol
  parsing, aggregation, context budget. Literal local paths in test sources are built at run time.
- **Golden payloads:** `internal/guard/testdata/*.json` and `internal/session/testdata/` hold Claude Code payloads
  and transcript excerpts (anonymised) with expected stdout; `-update` regenerates. Each golden asserts both the
  decision and, for denies, the rule name in the reason.
- **Real git:** `checkpub` tests create temp repos (`git init`, `-c core.autocrlf=false`, fixed author env).
- **Fake executables:** `proctest.Install(t, "gh", scenario)` copies the test binary to `t.TempDir()/gh[.exe]` and
  returns its absolute path. Each package's `TestMain` calls `proctest.Main()` before `m.Run`; a copy that finds its
  JSON scenario file next to its own executable answers argv from it (`argv → stdout, stderr, exit, sleep, spawn
  grandchild`) and appends argv and stdin to a log the test asserts on. Detection does not use the environment, so a
  fake still works when the code under test replaces `Cmd.Env`. Code under test receives the resolved path
  through the `Runner`/lookup seam; tests that must change `PATH` (discovery) are not parallel, because setting `PATH`
  in `Cmd.Env` does not change the parent's `PATH` lookup. The same helper fakes extensions and boards.
- **Processes:** the inherited-pipe test spawns a grandchild that keeps stdout open after the child exits and
  measures the return time from `Wait` returning (child exit observed, after the kill on timeout), not from start. `.kits` concurrency tests start separate
  `stack` processes: contending writers, a writer against a contending reader, and interleaved open/close; on Windows
  they also assert the temp handle is closed before rename (no sharing violation). Windows cancellation is tested by injecting a context; console
  Ctrl+C delivery is not claimed.
- **CLI:** `cli.Run(ctx, args, Env{Stdin, Stdout, Stderr, Getenv, Home})` in-process, so tests never mutate global
  env except where `exec` needs `PATH`.
- **Measure (design targets, not v10 requirements):** (1) pre-tool-use wall time (`BenchmarkDecide` < 20 ms
  in-process; real hook process < 100 ms); (2) parity: replay historical `PreToolUse` Bash/Read payloads from
  `~/.claude/projects/**/*.jsonl` through the legacy hook and `stack`, counting as evidence only payloads whose cwd and
  referenced body files are still recoverable; expected differences are the dropped worktree rules, the per-command gh
  inputs, the narrowed secrets rule and rmroot; (3) false positives: each `stack` deny on that corpus that is not a
  legacy deny is reviewed.

## 9. Acceptance Criteria

### 9.1 Purpose layer

| ID | EARS criterion | Source | Observable result / failure | Verify on the real thing |
|---|---|---|---|---|
| P1 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-1. | | | |
| P2 | Moved to [guard.md](guard.md#contract-checks) GRD-2 (file tools) and GRD-3 (Bash). | | | |
| P3 | Moved to [guard.md](guard.md#contract-checks) GRD-3. | | | |
| P4 | Moved to [guard.md](guard.md#contract-checks) GRD-4. | | | |
| P5 | Moved to [guard.md](guard.md#contract-checks) GRD-5. | | | |
| P6 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-5. | | | |
| P7 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-2 (core part) and [guard.md](guard.md#contract-checks) GRD-9 (`stack-guard` part). | | | |
| P8 | Moved to [compaction.md](compaction.md#contract-checks) CMP-4. | | | |
| P9 | Moved to [compaction.md](compaction.md#contract-checks) CMP-1. | | | |
| P10 | Moved to [compaction.md](compaction.md#contract-checks) CMP-2. | | | |
| P11 | Moved to [compaction.md](compaction.md#contract-checks) CMP-3. | | | |
| P12 | Moved to [public-check.md](public-check.md#contract-checks) PUB-2 (the scan) and PUB-4 (CLI exit codes). | | | |
| P13 | When `pr merge` merges without `--auto`, it shall merge only the checked full head SHA, after every check of that SHA passed (or none exist and `--allow-no-checks` is given) and `.claude/merge-check` is absent or passed; with `--auto`, steps 1–8 shall check that SHA, the submission shall require it, and success shall require a verified merge of it; a merge of any other head (GitHub cannot pin the head it later merges while auto-merge is active) is reported as a failure (§4.4 step 10). | §3 | stdout `MERGED <H> …`; refusals exit 1 | scratch GitHub repo PR: stale SHA, failing check, no checks without the flag, refusing merge-check, then success; `--auto`: a dotfiles PR whose gate status is absent until auto-merge is enabled merges `H` |
| P14 | Moved to [guard.md](guard.md#contract-checks) GRD-6. | | | |
| P15 | Moved to [extensions.md](extensions.md#contract-checks) EXT-7. | | | |
| P16 | Moved to [extensions.md](extensions.md#contract-checks) EXT-2 (block) and EXT-5 (malformed or timed-out output). | | | |
| P17 | Moved to [public-check.md](public-check.md#contract-checks) PUB-1 (the Windows path forms, on all three CI OSes); the cross-platform CLI and hook input and output: [cli-config.md](cli-config.md#contract-checks) CFG-5 and the CI job of AGENTS.md. | | | |
| P18 | Moved to [guard.md](guard.md#contract-checks) GRD-7. | | | |
| P19 | Removed command: [cli-config.md](cli-config.md#contract-checks) CFG-7. | | | |
| P20 | Moved to [compaction.md](compaction.md#contract-checks) CMP-7. | | | |
| P21 | Moved to [compaction.md](compaction.md#contract-checks) CMP-13. | | | |
| P22 | Moved to [compaction.md](compaction.md#contract-checks) CMP-7. | | | |
| P23 | Moved to [compaction.md](compaction.md#contract-checks) CMP-11. | | | |
| P24 | Moved to [compaction.md](compaction.md#contract-checks) CMP-18. | | | |

### 9.2 Plan layer

| ID | EARS claim | Test | Required assertions |
|---|---|---|---|
| C1 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-1. | | |
| C2 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-2. | | |
| C3 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-3. | | |
| C4 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-4. | | |
| C5 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-5. | | |
| C6 | Moved to [public-check.md](public-check.md#contract-checks) PUB-1; the tree scan: `extensions/internal/publictext.TestRepoTree` ([public-check.md](public-check.md#this-repositorys-own-text)). | | |
| C7 | Moved to [public-check.md](public-check.md#contract-checks) PUB-2. | | |
| C8 | Moved to [public-check.md](public-check.md#contract-checks) PUB-3. | | |
| C9 | Moved to [guard.md](guard.md#contract-checks) GRD-1. | | |
| C10 | Moved to [guard.md](guard.md#contract-checks) GRD-2. | | |
| C11 | Moved to [guard.md](guard.md#contract-checks) GRD-3. | | |
| C12 | Moved to [guard.md](guard.md#contract-checks) GRD-4. | | |
| C13 | Moved to [guard.md](guard.md#contract-checks) GRD-5. | | |
| C14 | Moved to [guard.md](guard.md#contract-checks) GRD-6. | | |
| C15 | Moved to [guard.md](guard.md#contract-checks) GRD-7. | | |
| C16 | Moved to [kits.md](kits.md#contract-checks) KIT-1. | | |
| C17 | Moved to [kits.md](kits.md#contract-checks) KIT-2. | | |
| C18 | Moved to [compaction.md](compaction.md#contract-checks) CMP-1. | | |
| C19 | Moved to [compaction.md](compaction.md#contract-checks) CMP-2 (kits) and CMP-5 (entry). | | |
| C20 | Moved to [compaction.md](compaction.md#contract-checks) CMP-3. | | |
| C21 | Moved to [extensions.md](extensions.md#contract-checks) EXT-5. | | |
| C22 | Moved to [extensions.md](extensions.md#contract-checks) EXT-6. | | |
| C23 | If any pre-merge step fails, then `pr merge` shall not invoke `gh pr merge`. | `merge.TestRefusals` (argv log) | one fake scenario per step; checks query OID ≠ `H` refuses; confirmed-empty vs query-error distinguished |
| C24 | On success `pr merge` shall merge the full checked SHA with the chosen method. | `merge.TestMerge` | argv has `--match-head-commit <full H>`, method; checks query used `H`; stdout `MERGED <H> <oid>` |
| C25 | `pr merge` shall treat `.claude/merge-check` absent as pass, and not runnable or non-zero as refusal. | `merge.TestMergeCheck` | three separate cases |
| C26 | When `gh pr merge` exits non-zero, `pr merge` shall read back and report merged only for `MERGED` + `H` + merge OID; it shall refuse `--subject/--body` with a local path. | `merge.TestReadback`, `merge.TestMessageLocalPath` | exit 0 + stderr note vs exit 1; empty or non-SHA merge OID → exit 1 |
| C27 | Removed command: [cli-config.md](cli-config.md#contract-checks) CFG-7. | | |
| C28 | When `--auto` is given, `pr merge` shall send `--auto --match-head-commit <full H>` only after steps 1–8 pass (and no auto-merge request is active), report success only for a read-back of `MERGED` + `H` + full merge OID, and on every stop condition attempt to disable auto-merge and decide by a final read-back. | `merge.TestAuto` | fake gh, injected clock, no real sleeps; exact exit code, stdout and argv order for: existing request refused; immediate merge; delayed merge; non-zero gh then verified merge; non-zero gh then open → disable without polling; open on `H` with no request → stop; merged other head; moved head → disable; `CLOSED`; unreadable polls to the deadline; disable fails then `OPEN` + `null` → not merged, then active or unreadable request → unknown, then `MERGED` `H` → success; cancel → disable |
| C29 | Moved to [compaction.md](compaction.md#contract-checks) CMP-7. | | |
| C30 | Moved to [compaction.md](compaction.md#contract-checks) CMP-8. | | |
| C31 | Moved to [compaction.md](compaction.md#contract-checks) CMP-8. | | |
| C32 | Moved to [compaction.md](compaction.md#contract-checks) CMP-9. | | |
| C33 | Moved to [compaction.md](compaction.md#contract-checks) CMP-10. | | |
| C34 | Moved to [compaction.md](compaction.md#contract-checks) CMP-11. | | |
| C35 | Moved to [compaction.md](compaction.md#contract-checks) CMP-11. | | |
| C36 | Moved to [compaction.md](compaction.md#contract-checks) CMP-11. | | |
| C37 | Moved to [compaction.md](compaction.md#contract-checks) CMP-12. | | |
| C38 | Moved to [compaction.md](compaction.md#contract-checks) CMP-13. | | |
| C39 | Moved to [compaction.md](compaction.md#contract-checks) CMP-7. | | |
| C40 | Moved to [compaction.md](compaction.md#contract-checks) CMP-14. | | |
| C41 | Moved to [compaction.md](compaction.md#contract-checks) CMP-15. | | |
| C42 | Moved to [compaction.md](compaction.md#contract-checks) CMP-16. | | |
| C43 | Moved to [compaction.md](compaction.md#contract-checks) CMP-17. | | |
