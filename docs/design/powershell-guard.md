# PowerShell guard

How the guards judge Claude Code's `PowerShell` tool: the core hook decides raw-merge, and `stack-guard` decides
secrets, gh-publish and rmroot, for `PowerShell` commands as for `Bash`, with the same rule IDs, reason prefixes and
hard-boundary policy (near-zero false positives, irreversible hazards only, fail open). Which hook holds which rule,
the `Bash` rules and `safety.toml` are in [`guard.md`](guard.md).

## Purpose and scope

A session can offer both the `Bash` and the `PowerShell` tool. A hook that judged only `Bash` would let a command
denied through `Bash` (a secret read, a local path published through `gh`, a raw `gh pr merge`, a recursive delete
of home or a drive root) pass through `PowerShell`.

In scope: the raw-merge, secrets, gh-publish and rmroot rules for `tool_name` `PowerShell` on every host the tool
runs on (Windows, and Linux, macOS and WSL where Claude Code enables it), and the replay of `PowerShell` calls by
`stack-observe` ([Replay (owned by observe)](#replay-owned-by-observe)). The owner's settings put `PowerShell` in
both matchers ([`guard.md`](guard.md#two-hooks)); without it a `PowerShell` call reaches no rule and is allowed.

Out of scope: a full PowerShell parser; `CLAUDE_ENV_FILE` and `STACK_SESSION_ID` in PowerShell-only sessions
([`compaction.md`](compaction.md#session-identity-export)); the pencil rule (not a shell rule); every construct
listed in [Not judged](#not-judged).

## Tool input

Claude Code (2.1.330, recorded on Windows) sends `tool_name: "PowerShell"` with a `tool_input` of `command` and an
optional `description` (one recorded call has none); the tool schema also has `timeout`, `run_in_background` and
`dangerouslyDisableSandbox`, the `Bash` tool's fields. The hooks read only `command`; an input that does not decode,
or a `command` that is not a non-empty string, is allowed with no output by both hooks. Exec-form hooks (`command`
plus `args`) are started directly by `claude.exe`, with no shell between. One golden test per rule replays an input
recorded on Windows unchanged.

## Recognizer

`internal/powershell` is a bounded recognizer of a PowerShell subset, not a parser. It tokenizes as PowerShell does,
never matches regular expressions over raw text, and judges only the command positions and operand forms listed in
this section and in [Matching per rule](#matching-per-rule). PowerShell 5.1 and 7 are its test oracles
([Decisions](#decisions)); every engine behaviour this doc calls measured was measured on Windows PowerShell
5.1.26100, PowerShell 7.7.0 (Windows) and 7.6.5 (Linux) ("5.1" and "7.7" are the Windows engines).

### Boundary rule

The recognizer judges a finite, named list of command positions and operand forms: the ones this doc lists.
Everything else is opaque and fails open (no call, no operand), and [Not judged](#not-judged) names the opaque
categories. A missed construct is added only by extending this list with its own paired tests, never by widening a
general rule.

### Tokens

`'…'` (`''` escapes; also `‘’`), `"…"` (backtick escapes, `""`; also `“”`), here-strings whose opener `@'`/`@"` is
followed by optional horizontal white space and a newline and whose closer `'@`/`"@` stands at column 0, `#`
comments at token start, `<#…#>` block comments, backtick escapes in barewords (`` g`h `` is `gh`) and
backtick-newline continuation. File redirections (`>`, `>>`, `2>`, `*>`, `3>`…, with their target word) are consumed
and never become arguments; merging redirections (`2>&1`, `*>&1`, …) are complete tokens with no target, so
`gh pr merge 7 2>&1 --help` keeps `--help` and passes. A `$(…)` inside a target is still walked for calls, as in
bash, so `Write-Output ok > $(gh pr merge 7; 'out.txt')` denies and `> out.txt` adds nothing.

### Statements

Separators: newline, `;`, `|`, `&&`, `||`, trailing `&`. A statement's command is:

- its first token when that is a bareword other than a language keyword; for `return`, `throw` and `exit` the
  pipeline after the keyword;
- the token after the `&` or `.` call operator, quoted or not;
- inside `(…)`, `$(…)`, `@(…)` and `$(…)` of an expandable string or here-string, the first token of each inner
  statement;
- the right side of `=` or a compound assignment operator only in assignment position: the statement starts with a
  variable or `[type]$x` lvalue, or the `=` is a key's value inside `@{…}`;
- inside a script block only for exactly these blocks: an invoked block (`& {…}`, `. {…}`); the bodies of
  control-flow statements (`if`/`elseif`/`else`, `foreach`, `for`, `while`, `do`, `switch`, `try`/`catch`/`finally`,
  `trap`); the first positional block or `-Process`/`-Begin`/`-End` block of `ForEach-Object` (`%`, `foreach`); the
  first positional block or `-FilterScript` of `Where-Object` (`?`, `where`); and the first positional block or
  `-ScriptBlock` of a local `Invoke-Command` (`icm`) whose only other parameters are `-ArgumentList`, `-NoNewScope`
  and common parameters. Any other parameter shape (`-ComputerName`, `-HostName`, `-Session`, `-VMName`, …) is
  opaque, and so is any other block: `$p = {…}`, a block inside an expression,
  `Write-Output { gh pr merge 7 } | Get-Member`, `-ArgumentList { … }`, remote `Invoke-Command`, and `Start-Job`
  (its own working directory).

Statements starting with a variable, number, string, `[type]` or `(` are expressions with no command of their own.

In argument mode `=` and `:` are argument text: `--disable-auto=false`, `-f key=val` and `-Name:value` stay one word
(a colon-bound value keeps its quoting and known-variable mark). Commas differ by command kind: for cmdlet binding
an unquoted `,`, with or without spaces, splits a list (`-Path a,C:\` is two elements) and a quoted `'a,C:\'` is one
literal; native argv keeps `a,b` as one word.

A token that starts with a quote ends at its closing quote, for cmdlets and native commands alike (5.1 and 7.7):
`'a'b`, `"a"b` and `"a"$x` are two arguments and `gh pr 'merge'7` runs `gh pr merge 7`, while `a'b'` is one word
`ab` and `'a''b'` one word `a'b`. A member access or index right after such a token is part of it, an expression, so
the word is dynamic (`'--help'.foo` is `$null` and passes no argument, `'--help'[0]` passes `-`; `'a'. x` has no
member and stays three words). A native `,` right after such a token makes an array the engines pass differently
(`'a',b`: 5.1 `a,b`, 7.7 `'a',b`), so that word is dynamic, and each quote-started element of it also ends at its
quote (`'a','b'c d` is the array, `c`, `d` on both engines, so a trailing `'a','b'--help` stays its own argument).

Command names compare case-insensitively after a `.exe` suffix and a module qualifier are stripped
(`Microsoft.PowerShell.Management\Remove-Item`). Parameters starting with `–`, `—` or `―` count as dashes for cmdlet
parameters only, and are never rewritten in native argv.

### Command kind

Each call keeps its kind through name normalisation: *cmdlet* (a cmdlet name, module-qualified or not, or a
built-in alias of one on that host) or *native* (any other name, and always an explicit path or a name ending in
`.exe`). `& 'C:\Program Files\Git\usr\bin\rm.exe' -r '~'` is native, never `Remove-Item`.

### `--%`

The stop-parsing token is a token that does not start with a quote and whose decoded value is `--%`: `--%`, the
backtick-escaped `` `--% `` and quotes inside such as `-'-%'`, `--'%'` or `-"-%"` (both engines, measured with an
argv stub), as a whole token followed by a blank; `a`--%` is an ordinary word and `'--'%` two words, `--` and `%`.

- A cmdlet keeps the token as a value and gets the rest of the tail as one literal argument
  (`Write-Output a --% $x b` writes `a`, `--%`, `$x b`), so `` Remove-Item -Recurse -Path `--% ~ `` is refused
  (PositionalParameterNotFound) and not judged.
- A native command has it stripped from argv. The verbatim tail ends at a CR or LF, quoted or not, or at an
  unquoted `|`, `&&` or `||` (the 7.x tokenizer's boundaries; `;` and a quoted `"a|b"` stay in the tail), and is
  split at white space outside double quotes (`"`, `“`, `”`, `„`). A word holding a double quote is dynamic, since
  the engines differ (5.1 passes `"c d"` as one argument `c d` and `x"c d"y` as `xc dy`, 7.7 as `"c`, `d"` and
  `x"c`, `d"y`, for `--%` and `` `--% `` alike), and so is one holding `%NAME%`.
- What follows the boundary is parsed normally, so `git --% status && gh pr merge 7` denies and
  ``Write-Output `--% ; gh pr merge 7`` passes. A token directly followed by `;`
  (``Write-Output `--%; gh pr merge 7``) is the stop-parsing token too, for both engines and the recognizer, so the
  `gh` text is part of the tail and that passes as well.

A native argument that starts with a quote and whose decoded value is `--%` (`'--%'`, `"--%"`, `` "--`%" ``, a
here-string) is not the stop-parsing token: parsing goes on (variables still expand), but 5.1 and 7.7 drop that
argument from argv and pass every later argument joined into the command line as written (measured with an argv
stub). So the recognizer drops it, splits each later static value at blanks (`"merge 7"` becomes `merge`, `7`), and
leaves a later `~` as written: `gh pr '--%' "merge 7"` denies and `gh pr merge 7 '--%' --help` passes.

### Ambiguous region

From the first argument after a quoted `--%` whose boundaries or value can differ between 5.1 and 7.7 to the end of
the call, every word is **ambiguous**: a value holding `"`, `,`, a tab (5.1 splits there, 7.7 does not; neither
splits at other Unicode spaces) or a line break (5.1 joins `'--body=a"b' --help` into one argument, 7.7 passes two),
a `%NAME%` (expanded to an unknown value), an empty value (an argument on 7.7, none on 5.1), a bare parameter token
such as `-h` or `-h=true` (5.1 drops it, 7.7 passes an empty value, and both keep the quotes of the argument after
it), a word that is not static (a variable or interpolation, whose value may hold any of these), an array, another
quoted `--%` (dropped too) and a later `--%` or `` `--% `` (its tail joins the region).

An ambiguous word keeps its static text, so checks still match it, but nothing in the region can prove a call
harmless: raw-merge never counts a `--help` or `--disable-auto` found there, nor gh-publish a `--help` or
`--dry-run`
(`gh pr merge 7 --squash '--%' '--body=a"b' --help` denies); rmroot still matches its operands
(`& rm.exe -r '--%' '' .git` denies); gh-publish still reads its body files
(`gh pr comment 1 '--%' '--body=a"b' --body-file=b.md` denies). The over-denies this accepts stay inside the region:
`gh pr merge 7 '--%' '' --help` and `gh pr merge 7 '--%' '--%' --help` deny although both engines pass a separate
`--help`. A cmdlet keeps such a value as an ordinary argument (`Write-Output a '--%' b`); a dynamic word whose value
may be `--%` (`"--$('%')"`, which both engines also drop) is not modelled. A script run through an explicit
`powershell.exe` or `pwsh` is judged by these rules whatever engine version that wrapper starts.

Known differences kept: a cmdlet's `--%` tail is trimmed and an empty one dropped, where both engines pass it
untrimmed and `Write-Output --%` passes an empty value (no rule judges that text); and in a native array whose
closing quoted element follows a bare one (`a,'b'c d`, `'a',b,'c'd e`), the text glued to that closing quote stays
in the dynamic array word, where both engines pass it as the next argument (a separate `--help` there is not
counted, an over-deny).

### Words

A word keeps its text, whether it is static, its quoting (bare, single, double, here-string), the parameter it binds
to after cmdlet binding, its `,`-list group and a known-variable mark. A word is static when it holds no unescaped
`$`, no leading `@` and no subexpression, and, in native argv on hosts other than Windows, no unquoted wildcard
(`*`, `?`, `[`, backtick-escaped or not: PowerShell globs the unescaped bareword there).

A bare or double-quoted `$HOME`, `${HOME}`, `$env:USERPROFILE`, `${env:USERPROFILE}`, `$env:SystemDrive` or
`${env:SystemDrive}` (names case-insensitive; an escaped `` `$ `` is literal), alone or followed by static path text,
is a known-variable word; `'$HOME'` is the literal text `$HOME`. A known variable the script assigns before the word
(`$HOME =`, `$env:USERPROFILE =`, `Set-Variable`, `Set-Item env:…`) is dynamic. rmroot recognises all of them
symbolically ([rmroot](#rmroot)). Native argv gets only the home forms substituted, with the hook's home as their one
known binding: `$HOME` and `${HOME}` on every host, and `$env:USERPROFILE` and `${env:USERPROFILE}` on Windows only
(elsewhere it is an ordinary environment variable, so dynamic). `$env:SystemDrive` is never substituted into native
argv (the hook does not know the process's system drive), so such a `gh` input is dynamic and skipped.

### Home `~` words

A native **home `~` word** is one whose first part is unquoted, outside a `--%` tail and not after a quoted `--%`,
and whose decoded value (after quotes and backtick escapes) is exactly `~`, `~/…`, or on Windows `~\…`, holding no
white space (Unicode spaces such as U+00A0 and line breaks included): `~`, `` `~ ``, `` ~\`. ``, `` ~`\ ``, `~'\x'`
and `~"\x"` all are. PowerShell 7 expands it for native commands on Linux and macOS, and on Windows from 7.6, where
the feature is on by default (Microsoft's documentation lists `PSNativeWindowsTildeExpansion` as experimental from
7.5-preview.2 and mainstream from 7.6-preview.6; 7.7 expands it, measured with an argv stub); Windows PowerShell 5.1
never expands it, and PowerShell 7.0–7.5 on Windows pass it as written.

Everything else stays as written: a quote-started `'~'` or `"~"`, `~user`, `~foo/x` (also spelt `~'foo'/x`), `x~`, a
value holding white space (`~'\a b'`), a `~` in a `--%` tail, and a `~` after a quoted `'--%'` (joined as written).
A home form whose value holds a `"` is dynamic (unmeasured). Because the Windows result depends on the engine
version, the native rules use the home word differently:

- the native-`rm` path of rmroot takes it as home on every host. A miss would be an irreversible deletion of home
  (`& rm.exe -r ~`) on the default engine, and the only false deny is a directory literally named `~` on 5.1 or
  7.0–7.5, which `.\~` names instead;
- `gh` inputs (gh-publish body files and raw-merge's `gh api graphql --input`) take it as home on hosts other than
  Windows and as dynamic on Windows: there the file `gh` opens is `<home>\…` or `.\~\…` depending on the engine, so
  judging either copy could deny a clean call or pass a published one.

When the hook knows no home, a home `~` word names an unknown file and is not judged; it is never read as a literal
`~` under the working directory.

### Nested scripts and evaluation order

Each nested script carries its dialect. `Invoke-Expression`/`iex` and `pwsh`/`powershell` `-Command`/`-c` with one
static string are parsed as PowerShell; `bash`/`sh`/`zsh -c` with one static string is a nested Bash script, judged
by the `Bash` rules of [`guard.md`](guard.md#bash-command-analysis) (with the Git Bash path forms) at the call's known
working directory. The depth allowance (2, as in bash) is shared across dialects: a nested script continues from the
depth already consumed, so `iex "bash -c 'gh pr merge 7'"` is judged and one more wrapper inside the Bash script is
beyond the limit. Each dialect keeps its own error handling: nested Bash yields its valid prefix as a `Bash` command
does, nested PowerShell follows the failure table below. Without cross-shell recursion `bash -c 'gh pr merge 1'`
from PowerShell would be unguarded.

Both hooks judge the outer PowerShell calls first and then each nested Bash script through the `Bash` path, the
first deny winning: the core hook raw-merge over the outer `gh` calls; `stack-guard` secrets over the whole text,
then gh-publish and rmroot over the outer calls ([`guard.md`](guard.md#two-hooks)).

### Failure boundaries

| Failure | Result |
|---|---|
| payload `tool_input` undecodable, `command` not a string or empty | allow, no output (both hooks) |
| top-level lexing fails (unclosed quote or here-string, unbalanced brackets) | no calls: raw-merge, gh-publish and rmroot judge nothing (PowerShell runs nothing of a script it cannot parse); secrets still scans the whole text, so a mention denies even though the engine would reject the script (as for `Bash`) |
| a script nests deeper than the syntax recursion cap (200 levels of brackets, blocks, hash values and assignments; distinct from the nested-script depth 2) | no calls, as for a lexing failure (fail open) |
| a nested PowerShell script fails to lex | only that nested script is skipped; the outer calls stand, so `gh pr merge 7; iex 'Write-Output "'` denies |
| a nested Bash script has a syntax error | the `Bash` rule: the complete lines before the error line are judged, so `bash -c 'gh pr merge 7`⏎`if ('` denies |

### String literals

String literals are argument values, never commands, outside the positions above: `echo "gh pr merge 1"` passes
raw-merge; `echo "$(gh pr merge 1)"` and `& 'gh' pr merge 1` deny. Secrets scans every byte regardless.

## Path resolution

A path a `PowerShell` rule opens or compares resolves by PowerShell's rules on the host, with no Git Bash mapping
(the `Bash` rules use [`cli-config.md`](cli-config.md#paths)):

- A home `~` word (`~`, `~/…`, and on Windows `~\…`) is home, and unknown when the hook knows no home. A `~` that is
  not a home word (`'~\b.md'`, `~user`, `~foo/x`, and on other hosts `~\b.md`) is a literal name under the working
  directory.
- A relative path joins the working directory with the host separator, so a real file opens on every OS; with an
  unknown working directory it is unknown.
- On Windows `\x` and `/x` are rooted on the working directory's drive, so `/c` with the working directory `D:\work`
  is `D:\c`, not drive C; without a drive in the working directory they are unknown. A drive-relative `C:x` is
  unknown.
- Comparison with home and roots follows the host's rule: on Windows case is folded and `\` equals `/`
  (`C:\Users\<Name>` is `c:/users/<name>`); elsewhere the host rule of [`cli-config.md`](cli-config.md#paths).

An unknown path is not judged.

## Matching per rule

The host is the OS the hook runs on (tests inject either, so Linux CI runs both sets). On Windows: case-insensitive
names and paths, `\` equals `/`, drive roots, `rm`, `rmdir`, `ri`, `del`, `erase` and `rd` are `Remove-Item`
aliases, and `mount` and `ndr` are `New-PSDrive` aliases. Elsewhere: the host's case rule (folded on macOS, not on
Linux), `/` roots only, and `rm`, `rmdir` and `mount` are native commands (PowerShell defines them as aliases only
on Windows; `ri`, `del`, `erase`, `rd` and `ndr` stay aliases there too; the oracle asserts this set per host). Path
syntax follows the command kind, not only the host: `Remove-Item` and its real aliases use FileSystem-provider syntax
(`\` and `/` both separators) on every host, so `Remove-Item -Recurse '.\.git'` on Linux is judged; native commands
use the host's native path syntax.

### raw-merge

Core hook. A call named `gh` (`gh`, `gh.exe`, `GH.EXE` on Windows, `& gh`,
`& 'C:\Program Files\GitHub CLI\gh.exe'`) is turned into its native argv and judged exactly as for `Bash`
([`guard.md`](guard.md#raw-merge)): `gh pr merge` without effective help or `--disable-auto` (so `--help=false` and
`--disable-auto=false` deny), `gh api` PUT `…/pulls/<n>/merge`, and `gh api graphql` merge mutations inline or from
`-F query=@q.graphql` or `--input`, read through [Path resolution](#path-resolution); a home `~` word in such a file
argument follows [Home `~` words](#home--words) (home on hosts other than Windows, skipped on Windows).
`gh pr view`, `gh pr merge --help` and a string mentioning `gh pr merge` pass.

### secrets

`stack-guard`. Any mention of a configured entry anywhere in the command text denies, with the `Bash` mention rule
([`guard.md`](guard.md#secrets)): `~` entries by their home-relative part, other entries as written, on component
boundaries, a `/` in an entry matching `\`. On Windows case is folded and runs of `/` and `\` count as one
separator; elsewhere the host rule applies, as for `Bash`. With a `~` entry `~/.config/app/token` and a relative
entry `.dev.vars`: on Windows `~\.config\app\token`, `C:/Users/<name>/.CONFIG/APP/…`,
`$env:USERPROFILE\.config\\app\token`, `Get-Content .\.DEV.VARS` and `type .dev.vars` deny; on Linux
`Get-Content .DEV.VARS` passes (a different file). `.dev.vars.example` passes. There is no handoff exemption
([Decisions](#decisions)): `Write-Output 'Copy .dev.vars.example to .dev.vars'` denies, as the same `echo` does
through `Bash`. The rule ID and the `stack-guard (secrets): ` prefix are kept; the advice is tool-specific:
"Commands must not show a secret file. No PowerShell form passes a secret file; use the Bash tool's
`K="$(cat <file>)" cmd` handoff where it exists, or ask the user."

### gh-publish

`stack-guard`. The `gh` calls of [raw-merge](#raw-merge) go through the `Bash` gh-publish rule
([`guard.md`](guard.md#gh-publish)): published flags, `--body-file F`/`-F F`, `--notes-file`, `gh api` fields and
`--input`, and the literal scan after an unknown flag. The unknown-flag fallback can deny
`gh pr create --bogus -b 'C:\Users\<name>\log'`, which the installed `gh` would reject: the same trade-off as for
`Bash`. Only published inputs count, so `cd 'C:\Users\<name>\repo'; gh pr create -t x -b y` passes, as in bash.

- **Stdin** for `-F -`/`--input -`: a pipeline whose element directly before the `gh` call is one static string or
  here-string (`@'`⏎`…`⏎`'@ | gh pr comment 1 -F -`) is the call's stdin text; an expandable here-string with `$(…)`
  is dynamic. Any other pipe, `Get-Content F | gh …` included (encoding and provider semantics), is dynamic and
  skipped.
- **Known working directory:** the payload `cwd`, changed only by `Set-Location`/`cd`/`sl`/`chdir X &&` with a static
  `X`; `cd` with no argument, any other location change, `Push-Location`/`pushd` and `Pop-Location`/`popd` make it
  unknown. Location updates are tracked for at most 32 steps and 4,096 bytes; beyond that the working directory is
  unknown and call collection continues. The byte check is a conservative estimate made before the path is built
  (from the current working directory, home and target lengths), so a very long home or working directory can leave
  a short result unknown.
- **Body files** resolve against the known working directory. A home `~` word follows
  [Home `~` words](#home--words): on hosts other than Windows `-F ~/b.md` reads the home copy, on Windows
  `-F ~\b.md` and `-F ~/b.md` are skipped (the file depends on the engine), and a quoted `'~\b.md'` names a file
  under the working directory on every host. A `~` in inline text (`-b ~\notes.md`) is published text, not a path,
  and the local-path matcher does not match `~` forms, so it passes.

### rmroot

`stack-guard`. A cmdlet-kind `Remove-Item` call (name or alias, module-qualified or not) with `-Recurse` effective
denies when a path operand is the home directory, an existing `.git` directory, on Windows a drive root, and on
other hosts the root `/` (`ri -r /` on Linux; same rule ID and reason as for `Bash`). `-Recurse` and `-WhatIf` are
judged only as bare switches or with a literal `$true` or `$false` (`-Recurse:$true`); any other value
(`-Recurse:$x`) leaves the call unjudged, even on a known root. The operand, after its trailing separators and terminal `.` components are
trimmed, must end in a `.git` component that is a directory itself (not followed through a symlink); `..` is not
collapsed (through a symlink a lexical collapse can name another directory), so forms such as `.git/hooks/..` are not
judged, and `.git/.` checks a `.git` symlink itself, not its target.

A native `rm` (`rm` on hosts other than Windows, `/bin/rm`, `rm.exe`, any explicit path) goes through the `Bash`
rmroot matcher ([`guard.md`](guard.md#rmroot)) with native argv, since it is the binary the `Bash` rule guards:
home-form known variables reach it substituted, and a home `~` word is home on every host, so
`& 'C:\…\rm.exe' -r ~`, `-r ~\`, `` -r `~ ``, `` -r ~\`. `` and `-r ~"\"` deny while `-r '~'`, `-r ~\src` and
`& rm.exe --% -r ~` pass, and `-r ~'foo'/.git` is the literal `~foo/.git` under the working directory. A nested
script is judged by the same rule whatever engine runs it, so `powershell.exe -Command '& rm.exe -r ~'` (5.1, which
passes `~` as written) denies: the old-engine false deny above.

- **Binding** follows PowerShell over a table of `Remove-Item`'s parameters, their aliases (`LiteralPath`: `PSPath`,
  `LP`) and the common parameters: an exact name or alias wins, else a unique prefix (`-r`, `-Rec`, `-RECURSE`); an
  ambiguous or unknown parameter makes PowerShell refuse the call, which is then not judged (`-p` is ambiguous on all
  three measured engines). `-Path` and `-LiteralPath` are in different parameter sets, so a call binding both, also
  through a positional `Path` next to a named `-LiteralPath` (`Remove-Item -Recurse -LiteralPath '.git'build`), is
  refused (PositionalParameterNotFound on 5.1 and 7.7). `--` ends parameters. `-Recurse:$false` is not recursive;
  `-WhatIf` (and `-WhatIf:$true`) skips the call, `-WhatIf:$false` does not. `-rf` is no parameter, so on Windows
  `rm -rf ~` passes (PowerShell refuses it).
- **Operands:** the values of `-Path`/`-LiteralPath`, each element of their `,` list; when neither is named, only the
  word at positional index 0 (with its `,` list); a further positional word makes PowerShell refuse the call (no
  other `Remove-Item` parameter is positional), so it is not judged. Values of `-Filter`, `-Include` and `-Exclude`
  are never operands, so `Remove-Item -Recurse -Exclude a, .git .\build` and
  `Remove-Item -Recurse .\build -Filter '.git'` pass.
- **Home:** `~`, `~\`, `~/` (quoted or not: the FileSystem provider expands `~`; on 5.1 and 7.7 `Remove-Item`
  removes home this way even with a directory named `~` in the working directory) through `-Path` and positional 0.
  Through `-LiteralPath` (`-LP`, `-PSPath`, and each element of its list) only the measured forms count: on Windows
  `~` followed by nothing but separators and `.` components (`'~'`, `~\`, `'~/'`, `'~\.'`, `'~/./'`, all reaching
  home on 5.1 and 7.7) is home, and any other value starting with `~` (`'~\x'`, `'~user'`, `'~.'`) is not judged.
  `-LP` binds on 7.7, while 5.1 refuses it (NamedParameterNotFound); judging it denies only a call 5.1 would not
  run. On other hosts nothing was measured, so `~`, `~/…` and `~\…` through `-LiteralPath` are not judged and
  `'~user'` is a literal name. As for bare roots, a non-FileSystem current location is out of scope. Also the known
  variables `$HOME`, `${HOME}`, `$env:USERPROFILE`, `${env:USERPROFILE}` with at most trailing separators or `.`,
  and any static path equal to the payload home under the host comparison. `'$HOME'` is a directory named `$HOME`
  and passes.
- **Drive roots (Windows):** `C:\`, `C:/`, `c:\.`, and bare `\`, `/`, `\.`, `/.` (the root of the current drive,
  whatever that drive is, so a root even with an unknown working directory), and `$env:SystemDrive\`,
  `${env:SystemDrive}\` (recognised symbolically). A non-FileSystem current location is out of scope. A script that
  runs `New-PSDrive` (`ndr`, and `mount` on Windows) leaves bare roots opaque, since the current drive may then be a
  custom one; this also skips a bare root that is still on the OS volume, a limitation kept for the
  no-false-positive rule. A drive the script declares with a static `New-PSDrive -Name X` is a custom drive, so paths
  on `X:` are opaque, as resolved operands (a relative one under a working directory on `X:` too); a name that is not
  static makes every letter opaque, and a call PowerShell refuses to bind declares nothing, and so does a declaration
  named after an existing volume: a letter of the host's logical drives (read by the hook on Windows) or the drive of
  the payload `cwd` or home (`New-PSDrive` fails with DriveAlreadyExists, so that root and bare roots stay judged).
  Declarations are collected script-wide, not in statement order and not by scope, so a later declaration also makes
  an earlier `X:\` opaque, and a declaration inside a block that shadows an existing drive in that child scope still
  leaves the drive judged (over-judging only that contrived form). Another volume's root (`C:\`) still denies. `C:`
  alone is the current directory of drive C and is not judged.
- **Allowed:** `Remove-Item -Recurse .\build`, `Remove-Item -Recurse .\build ~` (two positionals: PowerShell refuses
  it), `Remove-Item ~\x -Recurse`, `Remove-Item C:\` without `-Recurse`, `Remove-Item -Recurse .git\hooks`, a
  worktree's `.git` file, `echo "Remove-Item -Recurse C:\"`.

## Not judged

The [Boundary rule](#boundary-rule) makes everything outside the listed positions opaque. Named categories, all
allowed by the call rules (secrets still scans the text):

- **All call rules:** a script that fails to lex; constructs outside the listed command positions (script blocks other
  than the listed ones, calls inside method-call arguments other than `$()`, parameter defaults, even of an invoked
  block: `& { param($x=$(gh …)) }`); `cmd /c`; `Start-Process`; .NET and COM calls; splatting; variables other than
  the known home and drive names; syntax errors outside lexing that the engine rejects (a bare command inside
  method-call arguments: its calls are still judged, over-judging a script that runs nothing); a native argument
  holding `"` under Windows PowerShell 5.1's legacy argument passing (the program receives it split or unquoted, not
  as the static word). Native argv is modelled for the measured forms above; other engine-specific argument forms
  after a quoted `--%` or adjacent to quote-started tokens are judged by their static text and may differ from the
  engine.
- **raw-merge and gh-publish:** `gh` reached only through those; a native home `~` file argument on Windows (the file
  `gh` opens depends on the engine version); a home `~` form whose value holds `"`.
- **gh-publish:** file-producing pipes (`Get-Content F | gh … -F -`); `~` in inline text
  (`gh pr comment 1 -b ~\notes.md` publishes a literal `~`, which the local-path matcher does not match);
  `$env:USERPROFILE` in native argv on hosts other than Windows; the working directory after `;`, `Push-Location` or
  a bare `cd`.
- **rmroot:** pipeline input to `Remove-Item`; globs (`C:\*`); provider-qualified, `\\?\`, UNC and non-FileSystem
  paths (`HKCU:\`); a `-LiteralPath` value starting with `~` other than `~` with trailing separators on Windows, and a
  `~`, `~/…` or `~\…` one on other hosts (unmeasured); a native home `~` form whose value holds `"`; bare roots and
  paths on drives declared by `New-PSDrive` anywhere in the script (also before the declaration); `.git` forms that
  need a `..` collapse (`.git/hooks/..`).
- **secrets:** deliberate obfuscation (a backtick in a name, built strings).

## Replay (owned by observe)

`stack-observe` replays each `PowerShell` call it selects for replay like a `Bash` call: through both hooks, or
through `stack` alone with a `replay-hook-missing` finding when `stack-guard` is not on `PATH`. A
`PowerShell` call counts as replayable only with a non-empty string `command`; a call with no `command` is not
replayable and reaches neither hook. Which calls are selected (working directory, duplicates, limits, missing hooks)
is `stack-observe`'s replay contract.

## Decisions

- **Settled: a bounded recognizer, an approved exception to the parser rule** ([`guard.md`](guard.md#decisions)).
  PowerShell's parser (`System.Management.Automation.Language.Parser`) exists only inside `pwsh` and
  `powershell.exe`, and no Go library parses PowerShell that this design relies on. Rejected: running PowerShell's
  parser per hook call (`[Parser]::ParseInput` over `-EncodedCommand`), which adds a PowerShell process start to
  every `PreToolUse` call of both hooks inside the 5 s timeout, makes `pwsh` a runtime dependency (no `pwsh`, no
  guard) and still differs between 5.1 and 7; and reusing the bash parser, which misreads backticks, `&`, `{…}`,
  `@(…)`, `$env:X` and here-strings. In-process recognition keeps the hook's cost that of a `Bash` call: on a Windows
  desktop under load both hooks' p95 on a `PowerShell` payload equals the `Bash` one, far under the 5 s timeout.
- **Settled: the engines are the oracle.** A test parses every case of the PS contract checks, plus positive
  controls, with each installed engine's own parser (5.1 and 7 on Windows, 7 elsewhere) and compares the calls it
  finds at the positions of [Statements](#statements), in the nested scripts, their command kind and static argv
  with the recognizer's; native calls also run against an argv-printing stub, and their argv is compared with the
  recognizer's native argv. It runs only with `STACK_PS_ORACLE=1`, in the non-required `powershell-oracle` CI job on
  `windows-latest`, `ubuntu-latest` and `macos-latest`, and fails on any fail or inconclusive verdict (a missing or
  failing engine, a timeout, a position the binding cannot decide, a missing stub record, a failing positive control,
  among others). Declared cases are written only from a Windows run of both engines, never from the recognizer, and a
  changed or removed declaration needs an explicit update that prints the difference. Documented differences are
  asserted by name: 5.1 rejects `&&`, `||` and a trailing `&`; the engine rejects a bare command inside method
  arguments (only the commands before the first error are compared); 5.1's legacy passing of a word holding `"`;
  `-UseTransaction` (5.1) and `Where-Object`'s comparison parameters are absent from the binding tables; the
  unquoted wildcard on hosts other than Windows is the one declared exception. The stub's value of a word the recognizer marks as
  a home `~` word is not compared (its expansion depends on the engine), and the ambiguous region is compared with
  neither the parser nor the stub.
- **Revisit the recognizer** on a material syntax or argv disagreement the subset cannot be narrowed around, if
  end-to-end Windows timings of both real hooks with PowerShell's own parser stay near the current hook, or if
  Claude Code's payload starts carrying a parsed AST (no child process). A binding or provider disagreement would
  survive a switch to the AST and is fixed in the rule, not the parser.
- **Settled: secrets denies every mention, with no handoff.** A narrow exemption (only the exact
  `--flag (Get-Content -Raw -LiteralPath F)` value of a consumer's argument) would give PowerShell-only sessions the
  owner's `Bash` handoff, but needs exact-form ranges in the recognizer and its own acceptance tests. Denying every
  mention keeps the `Bash` mention rule, can loosen to the exemption later without breaking anything, and leaves the
  `Bash` handoff in a session that has both tools. PowerShell has no command-scoped environment prefix
  (`$env:K = …` persists for the rest of the script), and `"$(Get-Content F)"` joins lines with spaces, so no form is
  a faithful equivalent of `K="$(cat F)" cmd`. Revisit when observe or a live session shows a PowerShell-only session
  needing a handoff.
- **Settled: cross-shell recursion.** A PowerShell command's `bash -c` script is judged by the `Bash` path with the
  shared depth allowance; deferring it would leave `bash -c 'gh pr merge 1'` unguarded.
- **Settled: the recognizer lives in core.** Raw-merge needs it and core never imports `extensions/`; `stack-guard`
  imports it as one of its five allowed core packages ([`guard.md`](guard.md#decisions)).

## Checking on a Windows machine

Windows details that CI does not exercise are checked with the real binaries. Build both binaries into a temporary
directory inside the worktree, set `USERPROFILE`/`HOME` to a temporary home whose `safety.toml` lists `.dev.vars`,
write the PowerShell command to a file `<tmp>/cmd.ps1` with an editor, and pipe a payload built with `jq`:

```sh
set -o pipefail
jq -nc --arg cwd '<tmp>' --rawfile cmd '<tmp>/cmd.ps1' \
  '{hook_event_name:"PreToolUse",tool_name:"PowerShell",cwd:$cwd,tool_input:{command:$cmd}}' |
  <tmp>/stack hook claude pre-tool-use
```

Likewise `<tmp>/stack-guard hook claude pre-tool-use`. A deny is the JSON reason, an allow empty stdout; the exit
code is always 0. Keep the command in the file: pasting it into a JSON string (`printf`, `echo`) can make the
payload invalid (an unescaped `\` in a Windows path), which both hooks allow silently, or change the command (`\t`
becomes a tab), and pasting it into a shell argument lets the shell consume its quotes (`& 'gh'` becomes `& gh`).
Save the file as UTF-8 without a BOM (Windows PowerShell 5.1 writes UTF-16 or a BOM by default, and the hooks then
allow everything), and keep `pipefail` so a `jq` error is not read as an allow.

Run it when the recognizer, the matching rules or Claude Code's `PowerShell` tool input change, with each pair:
`& gh.exe pr merge 7 --squash` (core: `stack guard (raw-merge): `) and `gh pr merge --help` (empty);
`Get-Content .\.DEV.VARS` and `type C:/work/repo/.dev.vars` (`stack-guard (secrets): `);
`Remove-Item -Recurse -Force $HOME`, `ri -r C:\` and `rm -r .git` (`stack-guard (rmroot): `, with the real home);
`gh pr create -t t --body-file b.md` with a home path in `b.md`, and a here-string with real newlines piped to
`gh pr comment 1 -F -` (`stack-guard (gh-publish): `); the [PS-8](#contract-checks) allow commands (empty);
`"tool_input":"x"`, `{"command":7}` and `{}` (empty, both binaries).

## Risks

- The subset diverges from PowerShell on a construct: a miss or a false deny (the oracle comparison and the revisit
  conditions in [Decisions](#decisions)).
- 5.1 and 7 differ: `&&`, `||` and a trailing `&` are 5.1 parse errors, so judging them only denies what would not
  run; 5.1 passes a native word holding `"` split or unquoted; on 5.1 the `cd X &&` working-directory form does not
  exist, so a `cd sub; gh … --body-file b.md` stays a miss.
- The Windows native `~` expansion depends on the engine version ([Home `~` words](#home--words)).
- `Remove-Item` parameter table drift: a new parameter starting with `r` makes `-r` ambiguous, so the rule then
  over-judges only a call PowerShell refuses.

## Contract checks

Every allow case of these tests is paired with a deny case that differs only in the behaviour under test.

| ID | Claim (EARS) | Tests |
|---|---|---|
| PS-1 | The recognizer shall return the command calls of the positions of [Recognizer](#recognizer), with exact argv and command kind, nested scripts with their dialect and consumed depth, and no call for literal quoted text outside `$(…)`. | `internal/powershell.TestParse`, `internal/powershell.TestParseKind`, `internal/powershell.TestParseNested`, `internal/powershell.TestParseKnownVariables`, `internal/powershell.TestParseCommaGroups`, `internal/powershell.TestParseStdin`, `internal/powershell.TestParseCwd`, `internal/powershell.TestParseCwdGrowth`, `internal/powershell.TestParseCwdBudgetInBlocks`, `internal/powershell.TestParseBinding`, `internal/powershell.TestParseFailure`, `internal/powershell.TestParseDeepNesting`, `internal/powershell.TestAmbiguousRegion`, `internal/powershell.TestShellCall` |
| PS-2 | When a `PowerShell` `gh` call merges, the core hook shall deny it with the `stack guard (raw-merge): ` reason, and every probe the recognizer denied shall still deny except the measured forms where both engines pass a harmless argv. | `internal/guard.TestRawMergePowerShell`, `internal/guard.TestRawMergePowerShellTilde`, `internal/guard.TestRawMergePowerShellNoNewAllow`, `internal/guard.TestRawMergePowerShellCurrentDrive` (Windows: a query file rooted on the current drive) |
| PS-3 | When a `PowerShell` command mentions a configured secret in any separator or case form the host treats as the same path, `stack-guard` shall deny it with the `stack-guard (secrets): ` reason and the PowerShell advice; no handoff form shall pass. | `extensions/guard.TestSecretsPowerShell` |
| PS-4 | When a `PowerShell` `gh` call publishes a path the local-path matcher recognizes (a flag, a body file or a piped literal here-string), `stack-guard` shall deny it with the `stack-guard (gh-publish): ` reason. | `extensions/guard.TestGhPublishPowerShell`, `extensions/guard.TestPowerShellNoNewAllow` |
| PS-5 | When a `PowerShell` `Remove-Item` with effective `-Recurse` (a bare switch or a literal `$true`), or a native `rm`, targets home, an existing `.git` directory, on Windows a drive root or on other hosts `/`, by one of the [rmroot](#rmroot) forms, `stack-guard` shall deny it with the `stack-guard (rmroot): ` reason; a `-Recurse` or `-WhatIf` value other than a literal `$true` or `$false` shall leave the call unjudged. | `extensions/guard.TestRmRootPowerShell`, `extensions/guard.TestPowerShellNoNewAllow`, `extensions/guard.TestRmRootPowerShellExistingDrive`, `extensions/guard.TestRmRootPowerShellHostDrive`, `extensions/guard.TestRmRootPowerShellGitSymlink` (a non-literal `-Recurse` value is asserted; no case asserts a non-literal `-WhatIf` value) |
| PS-6 | If the input is undecodable, the top level fails to lex, or a nested script fails, then both hooks shall apply the [Failure boundaries](#failure-boundaries), through hook stdout. | `internal/guard.TestPowerShellFailOpen`, `extensions/guard.TestPowerShellFailOpen` (no case asserts that gh-publish judges nothing after a top-level lexing failure) |
| PS-7 | The core hook shall deny no `PowerShell` input that only a `stack-guard` rule covers. | `extensions/guard.TestGolden` (the core binary answers none of the `stack-guard` goldens) |
| PS-8 | When a `PowerShell` command matches no rule, both hooks shall print nothing: `Get-Content README.md`, `Remove-Item -Recurse .\build`, `gh pr view 5`, `echo "gh pr merge"`, `git status; git diff --stat`, each next to its deny pair. | `internal/guard.TestGolden`, `extensions/guard.TestGolden` |
| PS-9 | `PowerShell` path resolution shall follow [Path resolution](#path-resolution): no Git Bash forms, `\x` and `/x` on the working directory's drive on Windows, `C:x` unknown, `~` forms per host and unknown without a home, and Windows comparison only with the Windows rule. | `internal/paths.TestResolvePowerShell` |
| PS-10 | Where a PowerShell engine is installed, the recognizer shall return, for each case, exactly the calls the engine's own parser finds at the recognized positions and in the nested scripts, with the engine's static argv (and command kind outside nested scripts), and the native argv a program receives, except the compared-by-name differences of [Decisions](#decisions): the stub's value of a home `~` word and the ambiguous region are not compared. | `internal/powershell.TestOracle` (only with `STACK_PS_ORACLE=1`, the non-required `powershell-oracle` CI job), `internal/powershell.TestMergeDeclared` and `internal/powershell.TestVerdictNestedUndecided` (the declaration update and an undecidable nested position; neither asserts argv equality); `manual` on a Windows machine ([Checking on a Windows machine](#checking-on-a-windows-machine)) |
| PS-11 | When observe replays a `PowerShell` tool call it selected for replay, it shall replay it like a `Bash` call, through both hooks (through `stack` alone with `replay-hook-missing` when `stack-guard` is absent); a `PowerShell` call with no `command` shall not be replayable and shall reach neither hook. | `extensions/observe.TestReplayRealHookPowerShell`, `extensions/observe.TestReplayPowerShellPayloads`; the absent-hook path: `extensions/observe.TestReplayHooks` |
