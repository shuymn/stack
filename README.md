# stack

A minimal, extensible Go CLI (`stack`) for personal AI coding agent orchestration (Claude Code, Codex, T3 Code,
`herdr`) on macOS, Linux, and Windows.

The core keeps an orchestration's state in kits, restores it when Claude Code compacts a session, merges pull
requests only on a checked head, and runs optional extensions at four stages (`entry`, `outbound`, `merged`,
`cycle`) over a JSON protocol on stdin and stdout. Everything else is an optional extension binary.

| Binary | Role | Design doc |
|---|---|---|
| `stack` | `kit open`/`close`; the SessionStart hooks (session id export, compact restore, active references); the raw-merge `PreToolUse` hook; `pr merge`; `run <stage>` with `--dry-run` and `--replay` | [`cli-config.md`](docs/design/cli-config.md), [`kits.md`](docs/design/kits.md), [`compaction.md`](docs/design/compaction.md), [`merge.md`](docs/design/merge.md), [`extensions.md`](docs/design/extensions.md) |
| `stack-guard` | a `PreToolUse` hook of its own: secrets reads, local paths in `gh` publish inputs, recursive `rm` of a root, Pencil Generate | [`guard.md`](docs/design/guard.md), [`powershell-guard.md`](docs/design/powershell-guard.md) |
| `stack-public` | local paths and private terms in public text: an `outbound` extension, and `stack-public check <base>..<head>` for direct callers | [`public-check.md`](docs/design/public-check.md) |
| `stack-audit-due` | a `merged` extension that says when a kit is due for an audit | [`audit-due.md`](docs/design/audit-due.md) |
| `stack-observe`, `stack-improve` | `cycle` extensions: a week of evidence, and an opt-in improvement PR | [`cycle.md`](docs/design/cycle.md), [`observe.md`](docs/design/observe.md), [`improve.md`](docs/design/improve.md) |
| `stack-jev-semantic`, `stack-jev-classify` | opt-in Jev extensions (`outbound`, `cycle`), advisory only | [`jev.md`](docs/design/jev.md), [`jev-classify.md`](docs/design/jev-classify.md) |
| `jev-calibrate` | the owner's calibration tool for the Jev cutoffs | [`jev-calibration.md`](docs/design/jev-calibration.md) |

`fixtures/` holds the `--replay` cases ([`extensions.md`](docs/design/extensions.md#stack-run)).

## Install

Install `stack` and the extensions from this checkout into one absolute directory on `PATH` (for scheduled runs,
also on the job's `PATH`), so core finds each extension as `stack-<name>`.

```sh
GOBIN="$HOME/.local/bin" go install ./cmd/stack ./extensions/observe/cmd/stack-observe \
  ./extensions/auditdue/cmd/stack-audit-due
GOBIN="$HOME/.local/bin" go install ./extensions/public/cmd/stack-public ./extensions/guard/cmd/stack-guard
GOBIN="$HOME/.local/bin" go install ./extensions/improve/cmd/stack-improve
GOBIN="$HOME/.local/bin" go install ./extensions/jev/semantic/cmd/stack-jev-semantic ./extensions/jev/classify/cmd/stack-jev-classify
```

Install `stack-improve` after `stack-public`, and before enabling improve check that `stack-public` resolves on the
`PATH` the cycle job runs with: improve's public check runs `stack-public check`, which reads
`~/.config/stack/safety.toml`. Reinstall:

- `stack-improve` after changing `extensions/improve/writing.md`, which it embeds;
- `stack-jev-semantic` after `jev-calibrate` changes `extensions/jev/semantic/cutoffs.json`;
- `stack-jev-classify` after `jev-calibrate --ext classify` changes `extensions/jev/classify/cutoffs.json`.

## Wire the hooks

Add four Claude Code hook entries, each in exec form (argv, no shell) and failure-continue (`onFailure:
"continue"`), so a hook that fails to start or times out lets the session go on:

| Event | Matcher | Command | Timeout |
|---|---|---|---|
| `SessionStart` | none | `stack hook claude session-start` | 60 s |
| `SessionStart` | `compact` | `stack hook claude session-start-references` | 10 s |
| `PreToolUse` | `Bash\|PowerShell` | `stack hook claude pre-tool-use` | 5 s |
| `PreToolUse` | `Bash\|PowerShell\|Read\|NotebookRead\|Grep\|Glob\|mcp__pencil__execute` | `stack-guard hook claude pre-tool-use` | 5 s |

The compaction limits assume these timeouts ([`compaction.md`](docs/design/compaction.md#wiring-assumptions)).
`stack-guard` is a hook, not a stage extension: never list it in `[stages]`, where it prints usage and exits 2. The
core hook denies only a raw merge; without `stack-guard` wired, nothing denies secrets reads, local paths in `gh`
publish inputs, recursive `rm` of a root or Pencil Generate ([`guard.md`](docs/design/guard.md#two-hooks)).

## Configure

- **`~/.config/stack/config.toml`** is optional; a missing file means the defaults
  ([`cli-config.md`](docs/design/cli-config.md#configtoml)).
- **Merge messages:** to check `stack pr merge --subject/--body` for local paths and private terms, set
  `[merge]` `message_checks = ["public"]` with `stack-public` installed. A listed check that blocks, is missing or
  fails refuses the merge ([`merge.md`](docs/design/merge.md#message-checks)).
- **Outbound order:** keep `public` first in `[stages].outbound` (the default order). It stops its git work 100 s
  after it starts handling the request, which leaves it room to answer before the stage's shared 120 s deadline;
  extensions that run before it use up that room. The room is not a guarantee: when the stage deadline passes first,
  core records a `warn`, and `stack run outbound` then exits 0 unless another extension blocked
  ([`public-check.md`](docs/design/public-check.md#limits)). A caller that must not publish without a passing check
  runs `stack-public check`, which exits non-zero on a hit or an error.
- **`~/.config/stack/safety.toml`** holds the settings of `stack-guard` and `stack-public`: the `secrets` list, the
  `private_terms` path and `deny_pencil_generate`. Without it both apply the defaults
  ([`guard.md`](docs/design/guard.md#safetytoml)).
- **Private terms:** `~/.config/stack/private-terms` by default, one term per line. A missing file means no terms, so
  the public check then matches local paths only, and no exit code reports a missing or stale file
  ([`public-check.md`](docs/design/public-check.md#private-terms)).

## Cycle

Run each cycle extension as its own stage, observe first, from the checkout of the repository improve may change:

```sh
stack run cycle --ext observe   # 7-day window; writes ~/.local/state/stack/observe/latest.json
stack run cycle --ext improve   # reads that file; off unless enabled below
```

Check that observe answered without a `latest-not-written` finding before running improve, which can otherwise
use an older `latest.json` (up to 24 hours old).

Improve is off by default. Once enabled it can make paid model calls and open a PR, so the owner opts in on this
machine:

```toml
# ~/.config/stack/improve.toml
enabled = true   # absent file or any other value = off
```

Enabled, it runs on macOS and Linux only. It shares one stamp per local ISO week across repositories under the same
home directory; a Claude attempt with nonzero or unknown cost keeps it. It starts Claude only after verifying that the
single `origin` URL is a public `github.com` repository whose default branch has `.stack/improve.toml` with a
non-empty `paths` list, and published changes modify only existing regular, non-executable files matching those
patterns ([`improve.md`](docs/design/improve.md#target)):

```toml
paths = ["home/dot_claude/skills/**"]
```

The scheduled daily run (`launchd`, macOS) lives in `shuymn/dotfiles`: each morning the `stack-cycle` job runs
observe and, when observe wrote a fresh `latest.json`, `jev-classify` and then improve (which does nothing unless
enabled as above). A `stack run cycle` without `--ext` runs `[stages].cycle`, by default observe, `jev-classify`, improve.
The job's order and validity rules are in [`cycle.md`](docs/design/cycle.md#the-cycle-in-use) and the job's own docs
in `shuymn/dotfiles`.

## Jev

The Jev extensions send data to TypeSafe's Jev API only with a key. One key serves every Jev extension: a key the
cycle job can read (the key file, or the variable in the job's environment) also lets the scheduled job send the
week's owner replies through `stack-jev-classify` (below), whether or not improve is enabled, when it is installed,
qualification is enabled and the week has eligible replies.

Set `TYPESAFE_API_KEY` or use `~/.config/stack/jev/key`; a non-blank environment value takes precedence. On Unix,
use a key file you own with mode `0600`. At the silent prompt of the snippet below (Bash or zsh), enter the key and
press Enter; EOF or empty input leaves the file untouched.

```sh
(umask 077; mkdir -p ~/.config/stack/jev &&
  IFS= read -rs k && [ -n "$k" ] &&
  f=~/.config/stack/jev/key && touch "$f" && chmod 600 "$f" &&
  printf '%s\n' "$k" > "$f")
```

To opt out, unset the variable and remove the file. Without a key a live request returns `pass` and sends nothing.
See the [key requirements](docs/design/jev.md#key) and [how failures are answered](docs/design/jev.md#request-handling).

**Data sent with a key** ([`jev.md`](docs/design/jev.md#data-sent)), each text whole and as written, paths included:

- **`stack-jev-semantic`** (`outbound`): the PR title, body and branch, the commit messages of the range and its diff.
  It runs wherever `outbound` runs with it selected (the default selection): a direct `stack run outbound` runs it
  even after `public` answered `block`, so text `public` refused can be sent. Nothing is sent for an empty range,
  and `stack pr merge` sends it an empty range. A hit is an advisory `warn`.
- **`stack-jev-classify`** (`cycle`, `stack run cycle --ext jev-classify`): the week's owner replies from observe's
  `latest.json`, each with the assistant message it answers and the owner turn before it, and for a qualified reply
  while the duplicate check is enabled, the loaded part of its project's memory index. The shipped cutoffs enable
  qualification and leave the duplicate check disabled; nothing is sent while qualification is disabled. It writes a
  local report to `~/.local/state/stack/jev-classify/latest.json` and never blocks.
- **`jev-calibrate`** (run by hand): the `cal` cases of the corpus it reads, the shipped synthetic corpora under
  `fixtures/jev/` by default, or what a `--fixtures DIR` holds.

`stack-guard` treats the key file as a secret. A hard link to it, and a Bash command that names it relatively from
its own directory (`cat key`) or through a symlink elsewhere, are not recognised
([`guard.md`](docs/design/guard.md#secrets)).

## Documentation

[`docs/architecture.md`](docs/architecture.md) is the overview: the core boundary, the safety policy, the layout
and the list of design docs. Library choices are in [`docs/prior-art.md`](docs/prior-art.md).
