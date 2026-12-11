# Guards

The two Claude Code `PreToolUse` hooks that deny hard-boundary hazards: the core hook
`stack hook claude pre-tool-use` (raw merge only) and `stack-guard hook claude pre-tool-use` (secrets, gh-publish,
rmroot, pencil). This doc covers which hook holds which rule, how a Bash command is analysed, each rule, which inputs
are decoded or scanned as bytes, `~/.config/stack/safety.toml` and what is out of static scope. How a `PowerShell`
command is recognised and matched is in [`powershell-guard.md`](powershell-guard.md); the local-path matcher both
guards and `stack-public` share is in [`public-check.md`](public-check.md#local-path-matcher).

Both hooks guard only irreversible, near-zero-false-positive hazards. A hook is a static guard against the agent's
own mistakes, not a sandbox: what it cannot see statically it allows ([Static scope](#static-scope)).

## Two hooks

| | Core hook | `stack-guard` |
|---|---|---|
| Command | `stack hook claude pre-tool-use` | `stack-guard hook claude pre-tool-use` |
| Built from | `cmd/stack` | `extensions/guard` |
| Rules | raw-merge | secrets, gh-publish, rmroot, pencil |
| Tools judged | `Bash`, `PowerShell` | `Bash`, `PowerShell`; secrets also `Read`, `NotebookRead`, `Grep`, `Glob`; pencil `mcp__pencil__execute` |
| Owner's matcher | `Bash\|PowerShell` | `Bash\|PowerShell\|Read\|NotebookRead\|Grep\|Glob\|mcp__pencil__execute` |
| Deny reason starts with | `stack guard (raw-merge): ` | `stack-guard (<rule>): ` |
| Configuration | none | [`safety.toml`](#safetytoml) |

The owner's Claude Code settings (`shuymn/dotfiles`) wire each as its own `PreToolUse` entry: exec form (argv, no
shell), `timeout: 5`, `onFailure: "continue"`. Claude Code runs the matching hooks of an event in parallel and
denies the call when either denies, so an input that matches raw-merge and a `stack-guard` rule is denied by both,
and the reason Claude Code shows may be either. The distinct prefixes show which hook denied.

- **Core hook.** Holds only raw-merge, which keeps `stack pr merge` the only merge path an agent session has within
  the static scope, so the `merged` stage cannot be skipped ([`extensions.md`](extensions.md#stages)). It reads no
  configuration; it reads only the files a `gh api graphql` call names as its query (`-F query=@F`, `--input F`,
  or a literal `< F` stdin).
  Every other tool and input is allowed. With no extension installed it is the only guard: secrets, local paths in
  `gh` publish inputs, recursive `rm` of a root and Pencil Generate are then not denied by anything.
- **`stack-guard`.** A hook bundled with this repository, not a stage extension: core never runs it, and it must not
  be listed in `[stages]`. Its argv must be exactly `hook claude pre-tool-use`; any other argv, none included,
  prints `usage: stack-guard hook claude pre-tool-use` on stderr and exits 2, so a `guard` name put in `[stages]` by
  mistake shows up as a `warn` result. It reads `safety.toml` on every call, the files a `gh` publish or the
  `gh api graphql` query names, symlink targets of `Read` and `NotebookRead`, whether a `.git` operand is a
  directory, and on Windows the host's drive letters.

Order within `stack-guard`; the first deny wins and no later rule runs:

| Tool | Order |
|---|---|
| `Bash` | secrets, gh-publish, rmroot |
| `PowerShell` | secrets, gh-publish, rmroot over the outer script, then each nested Bash script through the `Bash` order |
| `Read`, `NotebookRead`, `Grep`, `Glob` | secrets |
| `mcp__pencil__execute` | pencil |
| any other tool | allowed |

The core hook judges a `PowerShell` command's outer `gh` calls first, then each nested Bash script. The file-tool
and pencil rules apply on every OS; `PowerShell` commands follow [`powershell-guard.md`](powershell-guard.md).

**Fail open.** Both hooks decode stdin as one JSON object ([`cli-config.md`](cli-config.md#hook-input-and-output)).
An undecodable payload, an internal error or a panic writes no stdout and exits 0; with `STACK_DEBUG=1` the error
reaches stderr as `stack hook: <error>`. A hook that does not start, or runs past Claude Code's timeout, is a hook
failure, which `onFailure: "continue"` also lets through. A deny is the PreToolUse deny JSON of
[`cli-config.md`](cli-config.md#hook-input-and-output); every allow is empty stdout and exit 0.

## Bash command analysis

Both hooks judge a `Bash` `command` through one parse, at the payload `cwd`:

- **Input unit.** Bash reads and runs a whole input line (with the heredoc bodies it opens) before reading the next,
  and a syntax error anywhere in a line stops that line. The command is parsed whole as bash; when bash rejects it, as
  zsh, the shell the Bash tool may run, and it is judged as that shell would run it. When both fail, only the
  statements of the complete lines before the error line are judged as calls (heredocs bound); the error line and
  later text are not.
- **Calls.** For each statement, each simple command with: its program, after stripping `env` (its assignments and
  flags), `command`, `nohup`, `time`, `mise exec --` and leading assignments; its words, each static or dynamic (a
  word is static when it holds only literal and quoted literal text; any expansion makes it dynamic), a static word
  marked when its leading `~` is unquoted; its stdin (a bound heredoc or here-string, or a literal `< F`; a pipe is
  dynamic); and its known working directory.
- **Known working directory.** Starts as the payload `cwd`. Across `cd X && …` with a static `X` it becomes `X`
  (the rest of that `&&` chain runs only if `cd` succeeded); `cd && …` and `cd ~ && …` make it home. After
  `cd X; …`, `cd X || …`, `cd - && …`, a `cd` that is not static, `pushd` or `env -C` it is unknown. A `cd` inside
  `( … )` does not change it outside the subshell, and a nested `bash -c` script starts from the call's working
  directory. On Windows it is unknown after `cd /` ([`cli-config.md`](cli-config.md#paths)). An absolute path
  resolves whether or not the working directory is known; a relative one under an unknown working directory is not
  judged.
- **Stdin redirects.** The stdin of a group or loop (`{ …; } <<'EOF'`, `( … ) < F`, `done <<< '…'`) is the stdin of
  the calls inside it. A `< F` resolves against the working directory where the redirect stands, so
  `(cd docs && gh … -F -) < body.md` reads `body.md` of the outer directory. A duplicated or closed stdin (`<&3`,
  `<&-`) is dynamic.
- **Nesting.** The parse recurses into `bash|sh|zsh -c '<literal>'`, `eval '<literal>'`, a `bash`/`sh`/`zsh` call
  whose stdin is a literal heredoc or here-string, and `$(…)` or backticks, to depth 2. Quoted text and heredoc
  bodies of other commands never become calls.
- **Handoff substitutions.** The parse also reports the source ranges the secrets rule exempts: a `$(…)` whose whole
  body is exactly one `cat F` or `< F` with a single static operand and no other redirect, and which is (part of) the
  value word of a variable assignment (`X="$(cat F)"`, `export X=…`, `env X=… cmd`) or of a flag (`--flag="$(cat
  F)"`, or the word right after a word starting with `-` other than `--`, before any `--`, as in
  `--token "$(cat F)"` or `-H "Bearer $(cat F)"`). Calls whose program is `echo`, `printf` or `cat` never get the
  flag-value form, so `echo -n "$(cat F)"` is not a handoff. Two stdin forms are handoffs too: the whole word of a
  here-string (`cmd <<< "$(cat F)"`), and an argument of a redirect-free `echo` or `printf` whose output feeds a pipe
  (`printf '%s\n' "$(cat F)" | sudo -S …`); an `echo` or `printf` writing to the terminal or a file is not. A quoted
  heredoc fed to `bash`/`sh`/`zsh` keeps the handoffs of its script; a script passed as a here-string
  (`bash <<< '…'`) does not.

A command name (`gh`, `rm`) matches the basename of a call's static first word, without a `.exe` suffix in any
case, so an absolute or relative path to the program matches too (`/opt/…/gh`, `gh.exe`); a dynamic first word
matches nothing. Paths a rule opens resolve
against the call's known working directory by the rules of [`cli-config.md`](cli-config.md#paths), with the Git Bash
forms on Windows; a path that cannot be resolved is not judged.

## Rules

### secrets

`stack-guard`. Each `secrets` entry of [`safety.toml`](#safetytoml) is a `~` entry (`~/.config/app/token`), an
absolute path, or a relative entry such as `.dev.vars`. A `~` or absolute entry names one path, and a file-tool
target denies when it is or lies within that path; a relative entry matches as whole consecutive components anywhere
in a target path.
Comparison is by component, with the case rule of the host ([`cli-config.md`](cli-config.md#paths)), so
`secrets-example` is not within `secrets` and `.dev.vars.example` is not `.dev.vars`. When a `~` or absolute entry is
itself reached through a symlink, a file-tool path is also compared with the entry's resolved target.

- **File tools.** The paths of `Read` (`file_path`), `NotebookRead` (`notebook_path`, `file_path`), `Grep`
  (`path`) and `Glob` (`path`) resolve against the payload `cwd`; a path within a `~` or absolute entry, or holding
  a relative entry's components, denies. For `Read` and `NotebookRead` the resolved symlink target is judged too.
  Glob patterns (`Grep` `glob`, `Glob` `pattern`) deny when a component equals a one-component relative entry, or
  contains its literal text and matches it as a glob (`.dev.vars*` denies; `*` and `*.example` pass); when the
  pattern's literal leading components, joined to `path` (else the cwd), lie within a `~` or absolute entry; or when
  the pattern mentions an entry as the Bash rule below reads it. A `Grep` `glob` field is split as Claude Code splits
  it (at white space and commas outside `{…}`); a pattern starting with `!` excludes files and is skipped.
- **Bash.** Any mention of an entry in the command text denies: a `~` entry by its home-relative part
  (`.config/app/token`), any other entry as written, each on component boundaries (not preceded or followed by a
  letter, digit, `.`, `-` or `_`, so `.dev.vars.example` passes), a `/` in the entry also matching `\`, with the
  host's case rule. It applies in words, quotes, heredoc bodies and the unparsable tail after a syntax error alike,
  because even a listing can print a value. The only exemption is the text inside the
  [handoff substitutions](#bash-command-analysis); everything else, redirections and nested calls included, is
  scanned, so `X="$(cat .dev.vars)" cmd < .dev.vars` denies.
  - Allowed handoffs: `K="$(cat .dev.vars)" cmd`, `export K="$(< .dev.vars)"`, `--token "$(cat .dev.vars)"`,
    `--token="$(cat .dev.vars)"`, `cmd <<< "$(cat .dev.vars)"`, `printf '%s\n' "$(cat .dev.vars)" | sudo -S -v`.
  - Denied: `cat .dev.vars`, `cat < .dev.vars`, `bash -c 'cat .dev.vars'`, `ls .dev.vars`,
    `echo "never read .dev.vars"`, `printf %s "$(cat .dev.vars)"` and `printf '%s\n' "$(cat .dev.vars)"` (to the
    terminal), `echo -n "$(cat .dev.vars)"`, `cmd -- "$(cat .dev.vars)"`, `K="$(cat .dev.vars | tee x)" cmd`,
    `echo "$(cat .dev.vars)" > f`, `cmd <<< "pw $(cat .dev.vars)"`, and `cat .dev.vars` on a line before a later
    syntax error.
- **PowerShell.** Any mention denies, with no handoff exemption
  ([`powershell-guard.md`](powershell-guard.md#secrets)).
- **Unknown home.** A `~` entry is matched by its home-relative components wherever they appear in a path, and
  `safety.toml` is not read ([`safety.toml`](#safetytoml)).

Not recognised: a hard link to a secret (any tool), and a Bash command that names the file relatively from its own
directory (`cat key`) or through a symlink elsewhere ([Static scope](#static-scope)).

### gh-publish

`stack-guard`. For each `gh` call, the argv is parsed as `gh` parses it (below), and the inspected inputs of the
table are collected. A local-path hit of the [shared matcher](public-check.md#local-path-matcher) in any of them
denies; private terms are not checked here. Body files (`--body-file F` and the like, `-F k=@F`, `--input F`) are
read whole, with no size cap, when they are regular files: an absolute path as written, or, in a Bash command, an unquoted `~/…` with a known home (under PowerShell the same on macOS and Linux; on Windows a `~` operand of a native `gh` call is not judged), whether or not the working
directory is known; a relative path against the call's known working directory; a stdin `< F` against the working
directory where the redirect stands ([Bash command analysis](#bash-command-analysis)). A relative path under an
unknown working directory, an unreadable file or anything that is not a regular file (a FIFO, a device, a directory:
opening a FIFO would block) skips that input. The argument word naming a body file is not scanned (it is not
published); any hit inside the file denies, also one equal to the file's own path.

An effective help skips gh-publish and raw-merge for that call (`gh` only prints help); it does not skip secrets,
which judges the whole command text first, so `gh pr create --help -F .dev.vars` still denies. An effective
`pr create --dry-run` skips the call's inspected inputs, because `gh` creates no pull request; `gh` may still push
the branch and create a fork before printing the preview, and the guard does not judge that push (pushed commits
are what `stack-public check` scans, [`public-check.md`](public-check.md)).

| gh command (aliases) | Inspected inputs | Inspected file and stdin inputs |
|---|---|---|
| `pr create` (`pr new`), `issue create` (`issue new`) | `-t/--title`, `-b/--body`; the alt text after `#` in each `--attach` value (it becomes image alt text in the body), on every `pr`/`issue` `create`, `edit` and `comment` command that takes `--attach` | `-F/--body-file F`; `F` = `-` reads the call's stdin |
| `pr edit`, `issue edit` | `-t/--title`, `-b/--body` | `-F/--body-file` |
| `pr comment`, `issue comment`, `pr review` | `-b/--body` | `-F/--body-file` |
| `release create` (`release new`), `release edit` | `-t/--title`, `-n/--notes` | `-F/--notes-file`; asset operands excluded |
| `api` with an effective method other than `GET` | every `-f/--raw-field` and `-F/--field` value | `-F k=@F` (`@-` reads stdin), `--input F` (`-` reads stdin) |

Not inspected, although some are sent: the fields of a `gh api` call whose effective method is `GET` (`gh` sends
them as query parameters), `-H` header values, `--jq` and `--template` values, `-R` values, release asset paths,
and the file path of an `--attach` value (before `#`). The call's stdin is its bound heredoc or
here-string or a literal `< F`; a pipe is dynamic and skipped. `--fill`, `--fill-first` and `--fill-verbose` copy
commit text that this hook does not see ([Static scope](#static-scope)).

**`gh` argument model.** Each inspected command's argv is parsed with `gh`'s own flag parser (pflag, which `gh`
uses through cobra) over a flag table listing every flag of that command: name, shorthand, boolean or value,
repeatable. The table models one `gh` release, which `stack --version --json` reports as `gh_model`
([`cli-config.md`](cli-config.md#version-json)). So no known flag can swallow a value:

- `--name=value`; `--name value` only for value flags; combined shorthands (`-sd`, where a value flag letter takes
  the rest or the next token); booleans accept `--name=<bool>`; every token after `--` is positional; a token is a
  flag only where the model says so (`--help` as the value of `--subject` is a value).
- Repeatable flags are registered as `gh` registers them (`gh api` `-f` and `-F` are string arrays), and every value
  is scanned, so a clean second `-f` cannot hide a local path in the first.
- The global `-R/--repo` is accepted before or after the command; `GH_REPO` changes no decision.
- Help is effective when `-h`/`--help` parses as a true boolean (`-h=false` and `--help=false` are not help);
  `--disable-auto` likewise (`--disable-auto=false` merges).
- `gh api` method: the `-X/--method` value, else `POST` when any field or `--input` is given, else `GET`.
- A flag missing from the table (a newer `gh`) stops parsing with an unknown-flag error. The call is then denied if
  an input collected before the error has a hit, and otherwise every word from the failing one on is scanned as
  literal text for local paths, so parsing never silently stops before a later published flag value. Only the words
  are scanned: a later `--body-file F` is not opened, so a hit only inside that file passes. The deny reason names
  the word where parsing stopped and the modelled `gh` release.

### raw-merge

Core hook. A `gh` call is denied when it:

- is `gh pr merge` without an effective help or `--disable-auto`, in any `-R` placement;
- is `gh api` with an effective method `PUT` whose endpoint, normalised as `gh` does it (leading `/` stripped, so
  `/repos/…` and `repos/…` are one endpoint; an absolute URL's scheme, host, Enterprise `api/v3/` prefix and any
  query string stripped too), is `repos/<o>/<r>/pulls/<n>/merge`;
- is `gh api graphql` whose query (inline through `-f`/`-F query=…`, from `-F query=@F`, or the `query` of an
  `--input F` JSON file; `-F query=@-` and `--input -` read the call's static stdin, as gh-publish does) is a document with a `mutation` operation whose selection set, following fragment spreads
  and inline fragments of the same document, selects a field named (not aliased) `mergePullRequest` or
  `enablePullRequestAutoMerge`. The field denies inside a named fragment or an inline fragment of a mutation and
  under an alias (`m: mergePullRequest(…)`). A query, a comment, a string or an alias that only mentions the name
  passes, and so does a fragment that is not spread into a mutation. A query that does not parse is allowed.

The reason names `stack pr merge <pr> <head-sha> [--merge|--squash|--rebase]`. `gh pr merge --help`, `-h`,
`--disable-auto`, `--disable-auto=true` and `gh pr view` pass. A `gh pr merge` on a line before a later syntax error
is still denied.

### rmroot

`stack-guard`. A call whose program is `rm`, with a recursive flag (`-r`, `-R`, `--recursive`, also inside combined
shorthands such as `-rf`) anywhere before `--`, denies when any static operand, resolved against the call's known
working directory, is `/`, the home directory, a drive root or an existing directory whose last component is `.git`.
Every word after `--` is an operand. `~` and `~/` count only unquoted (`rm -rf '~'` removes a directory named `~`
and passes). On Windows the Git Bash root `/` counts as a root, and `/c`, `/c/`, `C:/` and `'C:\'` are drive roots.
`cd / && rm -rf .` denies by resolution (GNU `rm` itself refuses `.`), while `cd /; rm -rf .` and `cd / || rm -rf .`
pass (working directory unknown). A linked worktree's `.git` file does not match, and a relative operand under an
unknown working directory is not judged. Child paths (`.git/hooks`, `~/src`), globs (`/*`), `rm -f .git` and
`echo rm -rf /` pass. A `PowerShell` command follows [`powershell-guard.md`](powershell-guard.md#rmroot) instead.

### pencil

`stack-guard`, for `mcp__pencil__execute`, unless `deny_pencil_generate = false`. It denies executed code that calls
a function or method whose name starts with `generate`, case-insensitively. In parsed `input` that name is an
identifier, the property of a member expression, or a constant string or template index taken as written, escapes
included (`Generate(…)`, `x.Generate(…)`, `generateImage(…)`, `api?.generate?.()`, `api['generateImage'](…)`,
``api[`Generate`](…)``, and `api['generate\u0041'](…)` by its written prefix; `regenerate()` passes). A computed
name (`api[name](…)`) is not judged, nor is a name whose escapes hide the `generate` prefix. The token fallback below
recognises only an identifier token followed by `(`, so a bracket call (`api['generateImage'](…)`) in unparsable
`input` or in an `edits[].replace` passes. A helper of the user's own named
`generate*` is denied too, and the reason says to rename it.

- `input` is parsed as the body of an async function, so top-level `return` and `await` parse, and walked, which
  reaches calls inside `${…}` of nested templates. `Print("Generate()")`, a template literal whose text holds
  `Generate()`, `// Generate()`, `/* Generate() */` and `/x/.test(s)` pass; `Generate({…})`, `/"/; Generate()` and
  `${Generate(…)}` inside a nested template deny.
- **Token fallback**, used when `input` does not parse and for every `edits[].replace`: the token stream of the same
  JavaScript library; an identifier starting with `generate` followed by `(` outside string, template and comment
  tokens denies. It is best-effort where `/` is ambiguous: it reads a regular expression only where the previous
  significant token cannot end an expression (start of input, an operator or opening punctuator, a keyword such as
  `return`); after `)`, `]`, `}` or an identifier it reads division, so a regular expression there
  (`if (x) /Generate(a)/.test(s)`) is read as code and may deny.
- **`edits[].replace` coverage limit.** Pencil applies each `find`/`replace` to the failed snippet and reruns it,
  and the payload does not carry that snippet, so the patched code cannot be parsed; each `replace` is judged on its
  own with the token fallback. A replacement that closes an existing string, inserts a call and opens the next
  string (`"); Generate(x); ("`) lexes as string contents and passes.
- `description`, `uri` and other tools are not inspected. The field names are those of the Pencil MCP `execute`
  tool (`input`: a JavaScript snippet; `edits`: `find`/`replace` patches).

## Input encodings

- **Hook payload.** Decoded as JSON, so a `Bash` or `PowerShell` `command` and every path field are judged as decoded
  strings, after JSON escapes are resolved.
- **Undecodable input.** A payload that does not decode as one JSON object, a `tool_input` whose judged fields are not
  strings, or a `Bash` or `PowerShell` `command` that is not a non-empty string is allowed silently, by both hooks.
- **Files a rule reads.** Body files, `@F` field files and `--input` files are regular files read whole without UTF-8
  validation and scanned as bytes; invalid sequences match no name rune.
- **`stack-public check`** validates its title, body and private-terms files as UTF-8 and exits 2 otherwise
  ([`public-check.md`](public-check.md#output-and-exit-codes)).

## `safety.toml`

`~/.config/stack/safety.toml` (Windows: `%USERPROFILE%\.config\stack\safety.toml`) holds the settings of the safety
extensions. This section owns its schema for both readers, `stack-guard` and `stack-public`. Core reads none of it,
and a `[safety]` table left in `config.toml` gets the unknown-key warning and changes nothing
([`cli-config.md`](cli-config.md#configtoml)).

| Key | Type | Default | Used by |
|---|---|---|---|
| `secrets` | array of strings | the T3 Code secrets directory (home, then the components `.t3`, `userdata` and `secrets`), `.dev.vars` and the Jev key file `~/.config/stack/jev/key` | `stack-guard` ([secrets](#secrets)) |
| `private_terms` | string, a path | `~/.config/stack/private-terms` | `stack-public` ([`public-check.md`](public-check.md#private-terms)) |
| `deny_pencil_generate` | boolean | `true` | `stack-guard` ([pencil](#pencil)) |

"Used by" names the reader that acts on a key; both readers load and validate the whole file, so a wrongly typed key
breaks it for both (a wrongly typed `secrets` makes `stack-public` fail closed, a wrongly typed `private_terms` makes
`stack-guard` drop every custom entry).

- A missing file or key means the default. A configured `secrets` list replaces the default list, except that the
  Jev key file is always kept: it is appended when the list does not name it (`secrets = []` leaves only it), and
  repeats of it are dropped, so a custom list cannot unprotect it. Only an explicit `deny_pencil_generate = false` turns the pencil rule off; no other
  rule has a switch.
- `~` in values expands to home ([`cli-config.md`](cli-config.md#paths)).
- Keys are matched by their exact name. Every other key, a case variant of a known one included, is ignored with a
  warning `<file>: unknown key <key>`.
- A broken file (a syntax or type error, or a file that exists but cannot be read, a directory included) yields the
  defaults as a whole: no custom entry of it is kept until it is fixed. The error names the file, and the line when
  the decoder reports one.

Per reader:

| Case | `stack-guard` | `stack-public` |
|---|---|---|
| unknown-key warning | discarded | printed on stderr as `stack-public: <file>: unknown key <key>` |
| broken file | applies the defaults: the default secrets and the pencil deny | fails closed ([`public-check.md`](public-check.md#safetytoml-failures)) |
| home unknown | reads no file and applies the defaults | fails closed |

## Static scope

The shell rules judge what the parsed command statically shows. Out of scope, so allowed (secrets still scans the
whole text of a Bash or PowerShell command):

- user `gh` aliases, `xargs`, scripts, interpreter code strings (`python -c`), variable expansions (`$VAR` words),
  commands built at run time and dynamic pipes (`cat f | gh … -F -`, a GraphQL query from a pipe or a variable);
- the unparsable tail after a syntax error (no calls; the secrets mention rule still scans it);
- a Bash command that reaches a secret through a symlink elsewhere or by a relative name from the secret's own
  directory (`cat key`), and a hard link to a secret, for every tool;
- merges outside the agent session (the GitHub UI, another machine, a `gh` alias), which do not fire `merged`;
- commit text a `gh pr create --fill`, `--fill-first` or `--fill-verbose` copies: it is covered only when
  `stack-public check` ran on the same range before publishing (the order of the owner's commit-pr step);
- a path declared in a kit's `active-references.txt`, which the second SessionStart hook reads without any guard
  ([`compaction.md`](compaction.md#declaration));
- the `PowerShell` forms listed in [`powershell-guard.md`](powershell-guard.md#not-judged).

Where precision would need new machinery, a rule keeps the simpler behaviour and states it here instead of guessing.

## Decisions

- **Settled: guards are a second hook, not a stage.** Claude Code's `PreToolUse` list already orders, filters
  (matchers) and combines (any deny wins) tool-use gates. A `tool-use` stage would add a process per extension on
  the hottest path, serially, bind the request to one harness's hook payload, duplicate the matcher, ordering and
  deny merging, and still allow on a broken guard (`warn`). Two hooks run in parallel, so the added wall time is
  expected near the slower process rather than the sum; the price is one more process per matching call, guards
  invisible to `stack run --dry-run`, and a multi-rule deny that may show either reason. Running `stack-guard` from
  the core hook as a sub-process was rejected for the serial cost. Revisit a stage only when a second harness needs
  the same guards through one interface.
- **Settled: raw-merge stays in core.** Without it the `merged` stage could be bypassed and its extensions silently
  skipped. The other four rules are optional: Claude Code settings, permission modes and scanners cover them, and
  their lists are per user.
- **Settled: `stack-guard` shares core's parser packages.** `extensions/guard` (non-test files) may import exactly
  `internal/shell`, `internal/powershell`, `internal/ghargs`, `internal/paths` and `internal/hookio`; `depguard`
  enforces this list and every other extension uses only the protocol and the documented CLI. `shell` and `ghargs`
  are not policy-free (`shell` reports the handoff ranges the secrets rule exempts, `ghargs` decides which `gh`
  inputs are published), but raw-merge needs `shell`, `ghargs` and the GraphQL parser, so they stay in core. Copying
  them would let raw-merge and `stack-guard` drift apart on the same `gh` release; a public `pkg/` tree would rename
  every core import for the same coupling.
- **Settled: every check is built on the judged language's own parser** (bash and zsh, `gh`'s flags, GraphQL,
  JavaScript); hand-written analysis covers only what no parser reports (local paths in prose, Git Bash path forms,
  the PowerShell subset, [`powershell-guard.md`](powershell-guard.md#decisions)). Library choices are in
  [`prior-art.md`](../prior-art.md).
- **Settled: the Bash secrets rule denies any mention, with a narrow handoff.** A listing or an `echo` can print a
  value, so mentions deny anywhere; the handoff forms let a command consume a secret without showing it (the owner's
  `sudo -S` password workflow among them).
- **Settled: `--disable-auto` is allowed.** `gh pr merge --disable-auto` returns after disabling auto-merge without
  merging.
- **Settled: an unparsable GraphQL query is allowed.** The rule is a static guard against the agent's own mistakes;
  that GitHub also rejects every document the parser rejects is assumed, not verified.
- **Settled: the unknown-flag fallback scans the rest as text.** It may deny a call the installed `gh` would reject
  for its unknown flag, but parsing never silently skips a later published input.

## Contract checks

| ID | Claim (EARS) | Tests |
|---|---|---|
| GRD-1 | The Bash command analysis shall return, statement by statement, the calls behind wrappers, `bash -c`, bash heredocs, `$(…)` and `&&`, with static words, bound stdin and the known working directory, no call for a quoted mention, the statements before a later syntax error but not the tail, a line only zsh parses, and handoff ranges only for the forms of [Bash command analysis](#bash-command-analysis). | `internal/shell.TestParseCalls`, `internal/shell.TestParseWords`, `internal/shell.TestParseCwd`, `internal/shell.TestParseStdin`, `internal/shell.TestParseStdinDir`, `internal/shell.TestParseSyntaxError`, `internal/shell.TestParseHandoffs`, `internal/shell.TestParseDepth`, `internal/shell.TestParseDepthZero` |
| GRD-2 | When a `Read`, `NotebookRead`, `Grep` or `Glob` call targets a secret (by its path relative to `cwd`, its symlink target for `Read`, a `Grep` `path` or `glob`, or a `Glob` `pattern`), `stack-guard` shall deny it; `.dev.vars.example` and `secrets-example` shall pass. | `extensions/guard.TestSecretsFileTools` |
| GRD-3 | When a `Bash` command mentions a secret outside a handoff substitution, `stack-guard` shall deny it; when the secret appears only inside a handoff substitution, the secrets rule shall not deny. | `extensions/guard.TestSecretsBash` |
| GRD-4 | When a statically known inspected input of a `gh` call (flag, body file, bound heredoc or `< F`) contains a local path, `stack-guard` shall deny it, including after an unknown flag (by the literal words); a `< F` shall be read in the working directory where the redirect stands; release asset paths, a read-only `gh api` and the body file's own path as the argument shall pass, and a body file holding its own path shall deny; a FIFO body file shall be skipped. | `extensions/guard.TestGhPublish`, `extensions/guard.TestGhPublishOwnPath`, `extensions/guard.TestGhPublishStdin`, `extensions/guard.TestSkipsFIFOBodyFile` (Unix only); the `GET` fields: `internal/ghargs.TestAPI`. No test asserts that a `pr create --dry-run` push is unjudged, that help leaves secrets judging, or that a body file after an unknown flag is not opened |
| GRD-5 | The core hook shall deny raw merges (`gh pr merge` without effective help or `--disable-auto`, `gh api` PUT merge endpoints, GraphQL merge mutations) and allow everything else, including a secret read, `rm -rf /` and a Pencil `Generate()`. | `internal/guard.TestRawMerge`, `internal/cli.TestPreToolUseCoreOnly` (no test sends a GraphQL query through `-F query=@-` or `--input -` to the hook) |
| GRD-6 | When a recursive `rm` targets `/`, home, a drive root or an existing `.git` directory, `stack-guard` shall deny it, and nothing else. | `extensions/guard.TestRmRoot` |
| GRD-7 | While `deny_pencil_generate` is not `false`, `stack-guard` shall deny a Pencil `execute` whose parsed `input` calls a function or method named `generate*` (case-insensitive) by an identifier, a member property or a constant string or template index taken as written, allow a computed name, and allow the name in strings, comments and regular expression literals the parser reads; for unparsable `input` and each `edits[].replace` it shall deny an identifier token `generate*` followed by `(` outside string, template and comment tokens (a bracket call passes there, and a regular expression after `)`, `]`, `}` or an identifier may be read as code). | `extensions/guard.TestPencil` (the fallback's regular expression is asserted only after `=`; no case fixes the ambiguous position, an escaped index or a bracket call in a replacement) |
| GRD-8 | `stack-guard hook claude pre-tool-use` shall decide secrets, gh-publish, rmroot and pencil with reasons starting `stack-guard (<rule>): `, print usage and exit 2 without exactly that argv, and allow a malformed payload silently; the core binary shall deny none of its goldens. | `extensions/guard.TestBinary`, `extensions/guard.TestGolden` |
| GRD-9 | While `safety.toml` is absent or invalid, `stack-guard` shall apply the defaults (the default secrets and the pencil deny) and keep no custom entry of a broken file; under any `secrets` list the Jev key file shall stay a secret, appended once when missing. | `extensions/guard.TestSafetyConfig`, `extensions/guard.TestJevKeySecret`, `extensions/internal/safety.TestLoadBroken`, `extensions/internal/safety.TestLoadJevKeyKept` |
