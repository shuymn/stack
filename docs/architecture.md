# Architecture

`stack` is a single-user foundation for orchestrating AI coding agents (Claude Code and the sessions it hands over
to). A small Go core defines the session lifecycle and an extension protocol; everything optional is an extension
binary that talks to the core only through that protocol and the documented CLI. This page is the entry point: the
core boundary, the safety policy, the ownership split with `shuymn/dotfiles`, the layout and the design docs.

## Core boundary

A built-in behaviour stays in the core only when all three hold:

- **R** — it is required for every session with no extension installed;
- **U** — it is wrong or unsafe if left to extensions;
- **S** — its contract is stable.

Everything else is an extension, configuration, or external. The core holds:

- the session identity export (`STACK_SESSION_ID`), written on a SessionStart whose payload has a valid session id
  when Claude Code provides `CLAUDE_ENV_FILE`; every stage that needs the session keys on it
  ([`compaction.md`](design/compaction.md#session-identity-export));
- kits: `stack kit open`/`close` and the session kit list, the one record of what compaction restores
  ([`kits.md`](design/kits.md));
- the compact restore contract: which parts compaction restores, in which order, within each hook output's budget,
  and which marker stands for an omitted part ([`compaction.md`](design/compaction.md)). What a kit, worker or
  handover contains is configuration and kit files; the `-worktrees/agent-*` worker signal is the one detection rule
  that is not configurable ([`compaction.md`](design/compaction.md#worker-detection));
- the stages and the extension protocol: discovery, request and response, deadlines, aggregation and `stack run`
  ([`extensions.md`](design/extensions.md));
- the guarantee that each stage fires where the core runs it: `entry` after `kit open`, and at the compact restore
  when a kit was restored, `[stages].entry` is not empty and the runner's deadline is at least 1 s away; the checked
  `stack pr merge` that runs `merged` ([`merge.md`](design/merge.md)), and the raw `gh pr merge` deny, without which
  `merged` could be bypassed ([`guard.md`](design/guard.md#two-hooks));
- repository discovery from the working directory, ignoring a git hook's repository variables
  ([`cli-config.md`](design/cli-config.md#repository-discovery)).

One compatibility exception: `stack --version --json` keeps `gh_model`, a diagnostic that fails R and U, because
`stack-observe` reads it ([`cli-config.md`](design/cli-config.md#version-json)).

### Intentionally not in core

The extension contract's table of contents. Each row fails at least one of R, U and S.

| Capability | Why not core | Extension path |
|---|---|---|
| Public check (local paths, private terms) | optional; secret scanners and hooks are alternatives; the term policy varies | `stack-public`: an `outbound` extension, and `stack-public check <range> …` for direct callers ([`public-check.md`](design/public-check.md)) |
| Local-path / private-term check of `pr merge --subject/--body` | same policy as the public check | outbound extensions listed in `[merge].message_checks` (the owner lists `public`), run by `stack pr merge` ([`merge.md`](design/merge.md#message-checks)) |
| Secrets read deny, local paths in `gh` publish inputs, catastrophic `rm` guard, Pencil Generate deny (on unless disabled) | optional; Claude Code settings, permission modes and scanners cover them; the lists are per user | `stack-guard hook claude pre-tool-use`, a bundled hook with its own `PreToolUse` entry ([`guard.md`](design/guard.md#two-hooks)) |
| Safety settings | read only by the checks above | `~/.config/stack/safety.toml` ([`guard.md`](design/guard.md#safetytoml)); a `[safety]` table in `config.toml` gets the unknown-key warning |
| A kit-size command and a `state.md` byte threshold | display only, no program caller; a byte count is not what diverts attention | none; the steward judges `state.md` by content; an extension if a caller appears ([`cli-config.md`](design/cli-config.md#removed-commands)) |
| Audit-due signal | its rule (K merges, kit state not updated) is policy | `stack-audit-due`: a `merged` extension ([`audit-due.md`](design/audit-due.md)) |
| `observe`, `improve` | optional; improve makes paid model calls and is off until the owner enables it | `cycle` extensions ([`cycle.md`](design/cycle.md)) |
| `jev-*` | optional; they send data only with the owner's key | `outbound` (`jev-semantic`) and `cycle` (`jev-classify`) extensions; the `entry` extension `jev-router` is not built ([`jev.md`](design/jev.md)) |

## Safety policy

The safety extensions (`stack-guard`, `stack-public`) guard hard boundaries only: irreversible hazards with
near-zero false positives. They deny secrets reads, local paths and private terms in public text, a direct recursive
`rm` whose literal operand is `/`, the home directory, a drive root or a `.git` directory itself, and the owner's
Pencil Generate call. Nothing broader. The core keeps only the raw-merge deny, which protects a stage, not content.

The design keeps no over-defensive machinery: no owner-only merge list, no read-only live locks, no self-defending
budget ratchets, no recovery state machines, no broad `git`, `rm` or deploy denies. A hook is a static guard against
the agent's own mistakes, not a sandbox ([`guard.md`](design/guard.md#static-scope)).

## Platforms

macOS (arm64), Linux (x64) and Windows (x64); [`AGENTS.md`](../AGENTS.md) states the CI and portability rules.

## Ownership with `shuymn/dotfiles`

`shuymn/dotfiles` holds the skills (the hiden orchestrator skill, its references and agents), the owner's Claude
Code settings that wire the hooks, the owner's `config.toml`, and the scheduled cycle job; it deploys them with
`make apply`. This repository holds the `stack` CLI, the optional `extensions/` and the `--replay` `fixtures/`.

The side whose code reads or writes an artifact owns its format. What `stack` reads or writes and the owner's setup
also uses (kit files, `sessions/<id>.kits`, the printed and restored text, the audit-due line) is specified here;
`shuymn/dotfiles` says only when and why to use it. The index of those artifacts is
[`kits.md`](design/kits.md#artifacts-and-owners). The steward's report format and dispatch rules belong to
`shuymn/dotfiles` and are not specified here.

## Layout and import boundaries

```text
cmd/stack/          the `stack` binary
internal/           the core packages
extensions/         optional extension binaries (observe, improve, audit-due, public, guard, jev-*) and their
                    shared packages under extensions/internal/
fixtures/           `--replay` fixtures
docs/               this page, prior art and the design docs under docs/design/
scripts/test        the completion check
```

The extensions are Go in this module: one pinned toolchain, CI on all three OSes, single binaries on `PATH` that the
core finds by name, and shared test helpers. The boundary between them and the core is therefore a lint rule
(`depguard` in `.golangci.yaml`), not the compiler ([`cycle.md`](design/cycle.md#decisions)):

- **`extensions`:** non-test files under `extensions/` import no `internal/` package; they use the extension
  protocol and the documented CLI.
- **`extension-guard`:** the exception. Non-test files of `extensions/guard` may import exactly `internal/shell`,
  `internal/powershell`, `internal/ghargs`, `internal/paths` and `internal/hookio`, so `stack-guard` and the core
  raw-merge deny parse commands alike ([`guard.md`](design/guard.md#decisions)).
- **`extension-tests`:** extension tests may import only `internal/proc/proctest` and `internal/gittest`.
- **`core`:** nothing under `cmd/` or `internal/` imports `extensions/`.

Packages the extensions need from the core's behaviour are copies under `extensions/internal/` (paths, process
runner); they follow the contract of the doc whose component uses them.

## Stages

The core defines every stage; extensions attach only to these
([`extensions.md`](design/extensions.md#stages)):

- **`entry`** injects context after `stack kit open` and at the compact restore; cannot block.
- **`outbound`** gates text before it leaves (push hooks, CI, skills, and `stack pr merge` messages); the only stage
  that can block.
- **`merged`** observes a merge `stack pr merge` verified; cannot block.
- **`cycle`** observes the owner's scheduled review; cannot block.

Tool use is not a stage: Claude Code's `PreToolUse` hooks already order, filter and combine tool-use gates.

## Components and docs

| Code | Doc |
|---|---|
| `cmd/stack`, `internal/cli` (dispatch, exit codes), `internal/config`, `internal/paths`, `internal/hookio`, `internal/proc`, `internal/input` | [`cli-config.md`](design/cli-config.md) |
| `internal/ext`, `stack run`, the `--replay` fixture format | [`extensions.md`](design/extensions.md) |
| `internal/kit`, `stack kit` | [`kits.md`](design/kits.md) |
| `internal/session`, the active-reference declarations, the SessionStart hooks | [`compaction.md`](design/compaction.md) |
| `internal/merge`, `internal/github`, `stack pr merge` | [`merge.md`](design/merge.md) |
| `extensions/auditdue` | [`audit-due.md`](design/audit-due.md) |
| `internal/guard`, `internal/shell`, `internal/ghargs`, the core PreToolUse hook, `extensions/guard`, `extensions/internal/safety` | [`guard.md`](design/guard.md) |
| `internal/powershell`, the PowerShell paths of both guards | [`powershell-guard.md`](design/powershell-guard.md) |
| `extensions/public`, `extensions/internal/publictext`, `extensions/internal/checkpub` | [`public-check.md`](design/public-check.md) |
| what the cycle extensions share | [`cycle.md`](design/cycle.md) |
| `extensions/observe` | [`observe.md`](design/observe.md) |
| `extensions/improve` | [`improve.md`](design/improve.md) |
| `extensions/internal/jev`, `extensions/jev/semantic`, the router (not built) | [`jev.md`](design/jev.md) |
| `extensions/jev/classify`, `extensions/internal/t3loc` | [`jev-classify.md`](design/jev-classify.md) |
| `extensions/jev/calibrate`, `jev-calibrate`, the Jev calibration corpora | [`jev-calibration.md`](design/jev-calibration.md) |

`extensions/internal/paths` and `extensions/internal/proc` (copies for extensions) and the test helpers
`internal/proc/proctest` and `internal/gittest` have no doc of their own. Library and dependency choices are in
[`prior-art.md`](prior-art.md).

## Design doc conventions

- **One place per contract.** Each contract is stated once, in the doc of the component whose code implements it;
  other docs link to it.
- **Current state only.** A design doc states the contract as it is: no history, no version labels, no review
  rounds.
- **Template:** scope, then the contract sections, then Decisions (settled or provisional; the decision and its
  reason, a rejected option only when it explains the design), Accepted limits or Risks, and Contract checks.
  Headings are unnumbered; references are `doc.md#heading`.
- **Contracts, not internals.** Caller-visible behaviour stays even where the code shows it: markers, exit codes,
  limits, formats, settings, environment variables. Internal mechanics, `file:line` citations and helper or type
  names are left to the code.
- **One term per concept:** *kit context* (what `kit open` prints), *compact restore* (the first SessionStart
  hook's output), *active-reference output* (the second hook's output), *extension result* (one extension's entry in
  the aggregate), *aggregate* (`stack run` stdout), *cycle job* (the dotfiles `launchd` job), *cycle stage*
  (`stack run cycle`), *message checks* (`[merge].message_checks`) and *outbound selection* (`[stages].outbound`).
  Literal keys, markers and output labels are kept verbatim.
- **Contract checks** are the one table `| ID | Claim (EARS) | Tests |` in each doc, the first table under its
  `## Contract checks` heading. A test is `<package dir>.<TestName>` (the directory tells same-named tests apart) or
  a kind: `lint` (a `.golangci.yaml` rule run by `scripts/test`), `fixture` (a replay fixture run by a named test),
  `manual` (a recurring owner check), `cross-repo` (a test in `shuymn/dotfiles`), `provisional` (a claim of an
  unbuilt component). A cell says what the named test does not assert when it covers only part of the claim.
- **Go comments** cite a claim by its ID and a doc by its path, without section numbers.

Each doc's claim IDs carry its prefix:

| Prefix | Doc |
|---|---|
| `ARC` | this page |
| `CFG` | [`cli-config.md`](design/cli-config.md) |
| `EXT` | [`extensions.md`](design/extensions.md) |
| `KIT` | [`kits.md`](design/kits.md) |
| `CMP` | [`compaction.md`](design/compaction.md) |
| `MRG` | [`merge.md`](design/merge.md) |
| `AUD` | [`audit-due.md`](design/audit-due.md) |
| `GRD` | [`guard.md`](design/guard.md) |
| `PS` | [`powershell-guard.md`](design/powershell-guard.md) |
| `PUB` | [`public-check.md`](design/public-check.md) |
| `CYC` | [`cycle.md`](design/cycle.md) |
| `OBS` | [`observe.md`](design/observe.md) |
| `IMP` | [`improve.md`](design/improve.md) |
| `JEV` | [`jev.md`](design/jev.md) |
| `CLS` | [`jev-classify.md`](design/jev-classify.md) |
| `CAL` | [`jev-calibration.md`](design/jev-calibration.md) |

## Contract checks

| ID | Claim (EARS) | Tests |
|---|---|---|
| ARC-1 | The core shall not name or link in a content check: `stack` usage shall not list `check public`, `stack check public` shall be an unknown command (exit 2), and `./cmd/stack` shall depend on no `extensions/` package, no `internal/publictext` or `internal/checkpub` package and no `tdewolff` package; with no extension installed, the core shall still provide every stage, session identity, kits and their restore, the checked merge and the raw-merge deny. | `internal/cli.TestCommands`; `lint` (`core` rule). `TestCommands` asserts the usage, the unknown command and the dependency list. The zero-extension clause has no test of its own: [EXT-7](design/extensions.md#contract-checks) covers `stack run` with nothing installed at `entry`, `outbound` and `cycle` (not `merged`), and the other capabilities are covered by their component docs' checks |
| ARC-2 | Non-test files under `extensions/` shall import no `internal/` package, except `extensions/guard`, which may import exactly `internal/shell`, `internal/powershell`, `internal/ghargs`, `internal/paths` and `internal/hookio`; extension tests shall import only `internal/proc/proctest` and `internal/gittest` from the core; nothing under `cmd/` or `internal/` shall import `extensions/`. | `lint` (`extensions`, `extension-guard`, `extension-tests`, `core` rules) |
| ARC-3 | The docs shall carry no local path or private term, and no steward report format or dispatch rule (owned by `shuymn/dotfiles`). | `extensions/internal/publictext.TestRepoTree` (local paths in every listed file; it does not check private terms); `stack-public check` on the range of each change (local paths and private terms); `manual`: review changed docs for a report length, a report or evidence format, or when and how steward is started |
