# Core Stages Design: Stages and the Extension Boundary

Design for issues #30 (keep only stages and the extension contract in the core) and #28 (signal a due audit after
a verified merge), applied to `docs/architecture.md` v10 and the code at `5f057a7`. It changes the approved design,
so `docs/architecture.md` moves to v11 with it, and it overrides the items of `docs/design/phase2-core.md` and
`docs/design/phase3-cycle.md` listed in §4.10. Code is cited as `path:line` at that commit; skill text in
`shuymn/dotfiles` as `dotfiles:<path>:<line>`; the decision rule is the "Quick Decision Guide" of the
`extensible-by-design` skill (`~/.claude/skills/extensible-by-design/SKILL.md`).

## 0. Principles

1. **The core is the lifecycle and the contract.** A built-in behaviour stays in core only when all three hold:
   (R) it is required for every session with no extension installed, (U) it is wrong or unsafe if left to
   extensions, (S) its contract is stable. Everything else is an extension, or external, and is listed in the
   negative-space table (§3) with its reason and path. One exception: existing CLI output that describes a core
   behaviour stays as compatibility (`gh_model`, §1).
2. **Each stage has one semantic.** Moved to [extensions.md#stages](extensions.md#stages).
3. **Extensions attach only to stages the core defines.** Moved to [extensions.md#stages](extensions.md#stages).
5. **Hard-boundary policy moves with the checks.** "Near-zero false positives, irreversible hazards only, no
   wolf-crying" (`docs/architecture.md` §1) stops being a pillar of the core and becomes the policy of the safety
   extensions (§3).

## 1. Inventory of Current Built-ins

Verdict per behaviour against R, U and S (§0.1). "Core" needs all three; one failing condition is enough for
"Extension".

| Built-in (file:line) | R | U | S | Verdict |
|---|---|---|---|---|
| `STACK_SESSION_ID` export on every SessionStart (`internal/session/session.go:54-80`) | yes: every stage that needs the session (kits, `merged`) keys on it | yes: identity must be one value shared by core and every extension | yes: one env var, unchanged since v10 | **Core** |
| `kit open/close`, `<id>.kits` store and lock (`internal/cli/kit.go:55-139`, `internal/kit/store.go:46-200`) | yes | yes: the record decides what compaction restores; a second writer would race the lock | yes | **Core** |
| Compact restore contract ([`compaction.md`](compaction.md#budget) Budget, Output, Entry points compared, Active references): what compaction restores (the session's kits, a detected worker's body and brief, the handover, the kits' boards; in a second hook output, the active references the kits declare), in which order and within each output's 9,500-char budget (`internal/session/session.go`, `internal/session/references.go`, `internal/session/budget.go`, `internal/kit/render.go`, `internal/kit/references.go`) | conditionally: a no-op without a kit or worker, required as soon as one exists, since compaction is where essence is lost (#28 comment) | yes: compaction runs inside a hook with a hard output limit; only the core sees the whole budget | yes | **Core** |
| Replaceable restore content: which state files a kit has (`NORTH.md`, `state.md`, `internal/kit/render.go:37`), the worker marker, agent types and body (`[worker]`), the handover files per environment (`[handover]`), each kit's board command, each kit's declared active references (`active-references.txt`) | no: each is the owner's choice | no | no: varies per user | **Config and kit files** read by the core contract; the built-in `-worktrees/agent-*` worker signal (`internal/session/session.go:214-260`) stays as the one non-configurable detection rule |
| 3,000-byte `state.md` note (`internal/kit/render.go:24-25,123-126`) | no: a size number is not what diverts attention (#28 comment) | no | no: the threshold is policy | **Removed** (§5.3) |
| Extension discovery, protocol, deadlines, aggregation (`internal/ext/ext.go:27-418`, `internal/ext/request.go`) | yes | yes: it is the contract | yes: evolution rule | **Core** |
| `stack run <stage>` (`internal/cli/run.go:31-80`) | yes: the stage runner | yes | yes | **Core** |
| Entry stage after `kit open` (`internal/cli/run.go:216-238`) | yes: the stage must fire | yes | yes | **Core** |
| `stack pr merge` checked head, checks, `merge-check`, read-back (`internal/merge/merge.go:157-232`) | yes: the only merge path, so `merged` fires (#30) | yes: a merge is irreversible and the stage would be skipped otherwise | yes: v10 contract; repository policy already plugs in through `.claude/merge-check` | **Core** |
| Git environment cleanup `DropRepoVars` (`internal/checkpub/checkpub.go:219-229`, called by `internal/cli/prmerge.go:41` and `internal/cli/run.go:180`) and input file resolution (`readInputFile`, `internal/cli/checkpublic.go:71-83`; `ReadUTF8`, `internal/checkpub/checkpub.go:113-122`) | yes: `pr merge` and every stage request find the repository from the cwd, never from a git hook's `GIT_DIR`; `stack run outbound --title-file` reads files | yes | yes | **Core**, moved out of `checkpub` into core packages before `checkpub` leaves (§7 PR 7) |
| Raw `gh pr merge` deny (`internal/guard/ghmerge.go:20-102`, order at `internal/guard/guard.go:68-81`) | yes: without it `merged` can be bypassed and its extensions silently skipped (#30) | yes | yes: the rule is fixed; the gh model it parses is versioned (`internal/ghargs/table.go:3`) | **Core** |
| `stack --version --json` `gh_model` (`internal/cli/cli.go:204-210`) | no: a diagnostic, not an input of the deny | no | yes | **Core, kept CLI compatibility**: it describes the core deny's gh model, and `stack-observe` consumes it ([`cli-config.md`](cli-config.md#version-json)); removing it would break that documented contract for no gain |
| Secrets read deny (`internal/guard/secrets.go:40-321`) | no: optional; Claude Code permission rules and modes cover reads | no: a guard that is missing fails open today too (`hookio` fail-open) | no: the list is per user (`[safety].secrets`) | **Bundled hook** (`stack-guard`) |
| Local paths in `gh` publish inputs (`internal/guard/ghpublish.go:13-49`) | no | no | no: shares the term and path policy with `check public` | **Bundled hook** (`stack-guard`) |
| Catastrophic `rm` (`internal/guard/rmroot.go:15-83`) | no | no: permission modes and sandboxing cover it | yes, but R fails | **Bundled hook** (`stack-guard`) |
| Pencil Generate deny (`internal/guard/pencil.go:31-173`) | no: one owner's tool | no | no: owner decision, tool-specific | **Bundled hook** (`stack-guard`) |
| `stack check public` (`internal/checkpub/checkpub.go:126-383`, `internal/cli/checkpublic.go:17-83`) | no: optional; secret scanners and hooks are alternatives | no | no: the private-term policy varies | **Extension** (`stack-public`) |
| Local path / private term check of `pr merge --subject/--body` (`internal/merge/merge.go:133-150`) | no | no | no: same policy as `check public` | **Extension**: the outbound extensions listed in `[merge].message_checks`, run by `pr merge` ([merge.md](merge.md#message-checks)) |
| `[safety]` config table (`internal/config/config.go:52-57,80-84,160-163`) | no: only the moved checks read it | no | no | **Extension config** (`~/.config/stack/safety.toml`, [guard.md](guard.md#safetytoml)) |
| `stack budget status` (`internal/budget/budget.go:60-262`) | no: display only, no program caller (§6) | no | no | **Removed** (§5.3) |

Why `stack-guard` shares core's parser packages moved to [guard.md#decisions](guard.md#decisions).

## 2. Stage Table

Moved to [extensions.md#stages](extensions.md#stages).

## 3. Intentionally Not in Core

This table is the extension contract's table of contents; `docs/architecture.md` §4 carries it.

| Capability | Why not core | Extension path |
|---|---|---|
| `check public` (local paths, private terms) | optional; secret scanners and hooks are alternatives; the term policy varies | `stack-public`: `outbound` extension, and `stack-public check` for direct callers |
| Local-path / private-term check of `pr merge --subject/--body` | same policy as `check public` | outbound extensions listed in `[merge].message_checks` (the owner lists `public`), run by `stack pr merge` |
| Secrets read deny, local paths in `gh` publish inputs, catastrophic `rm` guard, Pencil Generate deny | optional; Claude Code settings, permission modes and scanners cover them; the lists are per user | `stack-guard hook claude pre-tool-use`, a bundled Claude Code hook of its own (not a stage extension) |
| `[safety]` settings | read only by the checks above | `~/.config/stack/safety.toml`, read by `stack-guard` and `stack-public` |
| `budget status` and the `state.md` byte threshold | display only, no program caller; a byte count is not what diverts attention | dropped; the steward judges `state.md` by content (#28); an extension if a caller appears |
| Audit-due signal | its rule (K merges, kit state not updated) is policy | `stack-audit-due`: `merged` extension |
| `observe`, `improve` | optional, paid, owner opt-in | `cycle` extensions (already) |
| `jev-*` | optional | `entry` / `outbound` / `cycle` extensions (already) |

**Policy of the safety extensions** (moved from `docs/architecture.md` §1): guard only irreversible,
near-zero-false-positive hazards; no owner-only merge lists, live locks, budget ratchets, recovery state machines or
broad denies. The rules: [guard.md#rules](guard.md#rules) and [public-check.md](public-check.md).

## 4. Contracts

### 4.1 Protocol additions

Moved to [extensions.md#request](extensions.md#request).

### 4.2 `stack pr merge` and the `merged` stage

Moved to [merge.md](merge.md): [Steps](merge.md#steps), [Message checks](merge.md#message-checks) and
[The `merged` stage at `pr merge`](merge.md#the-merged-stage-at-pr-merge).

### 4.3 `entry` at compaction

Moved to [compaction.md#entry-at-compaction](compaction.md#entry-at-compaction).

### 4.4 `stack-public` (outbound extension)

Moved to [public-check.md](public-check.md): [Modes](public-check.md#modes),
[Output and exit codes](public-check.md#output-and-exit-codes) and [Limits](public-check.md#limits).

### 4.5 `stack-guard` (bundled hook)

Moved to [guard.md#two-hooks](guard.md#two-hooks); the import boundary to
[guard.md#decisions](guard.md#decisions).

### 4.6 `~/.config/stack/safety.toml`

Moved to [guard.md#safetytoml](guard.md#safetytoml) and
[public-check.md#safetytoml-failures](public-check.md#safetytoml-failures).

### 4.7 `stack-audit-due` (merged extension)

Moved to [audit-due.md](audit-due.md): [Behaviour](audit-due.md#behaviour) and
[The due line](audit-due.md#the-due-line).

### 4.8 The audit itself (shuymn/dotfiles)

Moved to [audit-due.md#what-shuymndotfiles-owns](audit-due.md#what-shuymndotfiles-owns).

### 4.10 What v11 overrides in the phase designs

- `docs/design/phase3-cycle.md`: §3.1's tool list and §3.4 step 12.5 call `stack-public check`; I10 runs the real
  `stack-public` instead of `stack check public` (§7 PR 7). §3.3 replay and O6 pipe
  each call to `stack` and `stack-guard` at once; a recorded rule either denies is unchanged, otherwise the
  replayed decision is the first deny (`stack`, then `stack-guard`) or `no-deny`; a `stack guard (<rule>)` or
  `stack-guard (<rule>)` reason names the same rule, and only an error tool result is a recorded deny. With
  `stack-guard` not on `PATH` a warn finding `replay-hook-missing` names it and a recorded deny of a rule
  `stack-guard` holds (all but raw-merge) is `not-comparable`.

## 5. Decisions

### 5.1 Tool-use gate (#30 "To decide" 1)

Moved to [guard.md#decisions](guard.md#decisions).

### 5.2 Post-merge stage name and the audit-due contract

Moved to [audit-due.md#decisions](audit-due.md#decisions).

### 5.3 `budget status` and the byte threshold

Removed. Without the byte note `stack budget status` lists kit sizes and per-role item counts
(`internal/budget/budget.go:129-200`); `kit open` already renders the orchestrator items, and `items.json` is plain
JSON. No program calls it (§6). The renderer drops the size note at both call sites (`kit open` and compact,
`internal/kit/render.go:123-126`). The compaction budget ([`compaction.md`](compaction.md#budget)) stays: it is
where essence is actually lost, and it already marks what it omits.

### 5.4 Migration order

§7. The invariants: no caller switches to a safety extension before the owner's `[safety]` values are in
`safety.toml` and the extension binary is on every `PATH` that caller runs with; from the dotfiles PR that wires
`stack-guard` until the core removal, both hooks deny the moved rules (duplicate denies are harmless); the core copy
goes only after `stack-guard` is proven to deny by itself with the applied settings (P7, P8) and PR 10's wiring is
proven in an isolated setup (P16).

## 6. Callers

| Caller | Today | After |
|---|---|---|
| `extensions/improve/publish.go:198-220` (step 12.5) | `stack check public <base>..<oid> --title-file --body-file --branch`; exit 1 → `proposal:public-check`, other failure → `failed:check` | `stack-public check …`, same arguments and exit codes; a missing binary is a start failure → `failed:check`, so no Codex check, push or PR follows. `stack-public` joins the tools improve needs (`docs/design/phase3-cycle.md` §3.1) |
| `dotfiles:home/dot_claude/skills/hiden/references/commit-pr.md:7` | `stack check public <base>..<head> --title-file … --body-file … --branch …` before each push and PR edit | `stack-public check …`, same arguments; a binary that does not start stops the push or PR edit like a hit |
| `dotfiles:scripts/stack-private-terms:5` | docstring: writes the terms `stack check public` rejects | wording: `stack-public`; file path unchanged (`private_terms` default) |
| `dotfiles:home/dot_claude/skills/hiden/references/attention.md:5` | says per-role counts are shown by `stack budget status` (display only) | sentence removed; the items stay in `attention/items.json` |
| `stack pr merge --subject/--body` callers | refused with exit 2 on a local path or private term | with `[merge].message_checks = ["public"]` (the owner's wiring): refused with exit 1 by `stack-public`, or when a listed check cannot answer, before any `gh` call; with the default `[]`: not checked (§4.2) |
| `dotfiles:scripts/stack-cycle:15-20` | rejects a cycle result with `block` or a non-empty `.error` | unchanged: a demoted `block` carries `.error` and is still rejected (§2) |
| `README.md:10-13`, `AGENTS.md:7`, `cmd/stack/main_test.go:75` | describe or test `check public`, `budget status`, the five-rule guard | updated in the PRs that move them |

No script, hook or statusline calls `stack budget status` (`grep` of this repository and `shuymn/dotfiles`); the
dotfiles hiden text already says to write only what later decisions depend on, without a byte number
(`dotfiles` commit `ac1392b9`), so #28's dotfiles wording change is done. `dotfiles:home/dot_claude/attention/create_budget.json`
belongs to the legacy `attention-budget.py`, retired by Phase 3, and is not a caller.

## 7. PR Split

`shuymn/stack` PRs pass `scripts/test` and the Windows CI job; dotfiles PRs pass their own tests.

1. **docs: design core stages and extension boundary** — this note, `docs/architecture.md` v11.
2. **feat: give each stage one semantic** — block demotion at `entry`/`cycle` (§2) with fixture migration,
   `kits` request field (§4.1), entry at compaction (§4.3). Done when C1–C4 pass.
3. **feat: add the merged stage** — `merged` (stage, 10 s, `merge` field, `stack run merged`), `stack pr merge`
   runs it (§4.2 step 3), default `[stages].merged = ["audit-due"]`. Done when C5–C7 pass.
4. **feat(ext): add audit-due** — `extensions/auditdue`, README install line. Done when C8–C11 pass.
5. dotfiles **docs: audit on the merged stage's due signal** — the owner's setup reacts to the due line (§4.8),
   `attention.md:5` sentence removed, `stack-audit-due` added to the install command. After PR 4. Done when P14
   passes.
6. **refactor: drop the state.md byte threshold and budget status** — `StateLimit`, `internal/budget`, the
   command, docs. After PR 5 (its last textual caller). Done when C12 passes.
7. **feat(ext): add stack-public** — `extensions/public` (both modes, reading `safety.toml`), `stack run outbound
   --title-file/--body-file/--branch`, improve switched to `stack-public check`, default `[stages].outbound =
   ["public", "jev-semantic"]`, the core config key `[merge].message_checks` (default `[]`, validated as stage
   names, read by nothing until PR 10, so the wiring of PR 9 loads without an unknown-key warning), README install
   line. `DropRepoVars` and the input file reader move from `checkpub` to core packages
   with their existing regression tests (`pr merge` and stage requests ignore a hook's `GIT_DIR`); `publictext` and
   `checkpub` are copied into `extensions/internal/`, and core keeps its copies until PR 10. Done when C13–C15 and
   C21 pass, including phase 3 I10 with the real `stack-public` binary and "binary missing → `failed:check`, no
   Codex, push or PR". **Install order** (owner): (a) write `~/.config/stack/safety.toml` from the effective
   `[safety]` of `config.toml` and compare custom `secrets` paths, a custom `private_terms` file and an explicit
   `deny_pencil_generate = false` (the table stays in `config.toml` while the core still reads it); (b) install
   `stack-public` and check it resolves both in an interactive shell and on the `launchd` job's `PATH`
   (`shuymn/dotfiles` `nix/home/profiles/dev.nix`, `docs/design/phase3-cycle.md` §3.6); (c) only then reinstall `stack-improve`.
8. **feat(ext): add stack-guard** — `extensions/guard`, `safety.toml` reader, `stack-guard (<rule>): ` reasons,
   depguard allow list (§4.5). The core hook is unchanged, so both deny. Done when C16–C17 pass.
9. dotfiles **feat(claude): wire stack-guard and stack-public** — install both binaries, add the `stack-guard`
   `PreToolUse` entry (settings test asserts it), `[merge].message_checks = ["public"]` in the owner's
   `config.toml`, `commit-pr.md` (including that a `stack-public` that does not start stops the step) and
   `stack-private-terms` to `stack-public`. After PRs 7–8 and PR 7's install order. Then `make
   apply` and the live checks P7–P9 with the applied settings and installed binaries, and P16 (PR 10's wiring in an
   isolated setup).
10. **refactor!: keep only the raw-merge deny in the core hook** — remove the four rules, `check public`,
    `[safety]`, core `publictext`/`checkpub`, `tdewolff/parse`; `pr merge --subject/--body` runs
    `[merge].message_checks` (§4.2 step 2). Only after PR 9's live checks pass. Done when C18–C20 pass, the
    owner's applied `config.toml` has `[merge].message_checks = ["public"]` and `stack-public` resolves on the
    `PATH` the owner's sessions use, and P10 passes on a real `pr merge` with that configuration. Rollback: if a guard check fails after PR 10 is installed, reinstall the pre-PR-10 core (full guard)
    first, then fix the wiring.
11. dotfiles **chore(claude): narrow the stack hook matcher to Bash** — after PR 10 is installed. Optional: the core
    hook allows every non-Bash call anyway.

Order: 1 → 2 → 3 → 4 → 5 → 6, and 7 → 8 → 9 → 10 → 11 (the second chain may start after 2). Guards stay active
throughout: before PR 9 only the core hook has them, between PR 9 and PR 10 both do, after PR 10 only `stack-guard`
does, and PR 10 is not installed before PR 9 is applied and verified.

## 8. Alternatives

### 8.1 Tool-use gate

Moved to [guard.md#decisions](guard.md#decisions).

### 8.2 How direct callers reach the public check

Moved to [public-check.md#decisions](public-check.md#decisions).

### 8.3 The merge message check

Moved to [merge.md#decisions](merge.md#decisions).

### 8.4 Audit-due detection

Moved to [audit-due.md#decisions](audit-due.md#decisions).

## 9. Acceptance Criteria

### 9.1 Purpose layer

| ID | EARS criterion | Source | Observable result / failure | Verify on the real thing |
|---|---|---|---|---|
| P1 | The architecture shall define every lifecycle stage in the core, each with one semantic, position, precedence, deadline and failure mode, and list every capability left out of core with the core condition it fails. | #30 acceptance 1 | [extensions.md](extensions.md#stages) stage table and `docs/architecture.md` §4 "Intentionally Not in Core" | read §4 against §1–§3 here |
| P2 | Moved to [extensions.md](extensions.md#contract-checks) EXT-8. | | | |
| P3 | When no extension is installed, the core shall provide every stage, session identity, kits and their restore, the checked merge and the raw-merge deny, and shall run no content check. | #30 acceptance 4 | no deny for a secret `Read`; deny for `gh pr merge`; `stack check public` unknown; a local path in outbound texts passes | `PATH` without `stack-*`, empty `HOME`: pipe a `Read .dev.vars` and a `gh pr merge 1` payload to the core hook; `stack run outbound --body-file` with a home path → pass with `skipped`; no `config.toml`, `pr merge --body <home path>` on a scratch PR → merged |
| P4 | Moved to [merge.md](merge.md#contract-checks) MRG-8. | | | |
| P5 | Moved to [audit-due.md](audit-due.md#contract-checks) AUD-1. | | | |
| P6 | Moved to [audit-due.md](audit-due.md#contract-checks) AUD-2 (count) and AUD-3 (state). | | | |
| P7 | Moved to [guard.md](guard.md#contract-checks) GRD-8. | | | |
| P8 | Moved to [guard.md](guard.md#contract-checks) GRD-9. | | | |
| P9 | Moved to [public-check.md](public-check.md#contract-checks) PUB-4. | | | |
| P10 | Moved to [merge.md](merge.md#contract-checks) MRG-9. | | | |
| P11 | Moved to [kits.md](kits.md#contract-checks) KIT-3 (no size note) and [compaction.md](compaction.md#contract-checks) CMP-4 (the 9,500-unit budget). | | | |
| P12 | Moved to [compaction.md](compaction.md#contract-checks) CMP-5. | | | |
| P13 | Moved to [extensions.md](extensions.md#contract-checks) EXT-1. | | | |
| P14 | Moved to [audit-due.md](audit-due.md#contract-checks) AUD-6. | | | |
| P15 | Each stage shall fire at every call site of [extensions.md](extensions.md#stages), except where its deadline rule skips it. | #30 stage table | one request per call site in the stub's log | a logging stub selected at every stage and in `[merge].message_checks` in a temporary config: `kit open`, `/compact` (well inside the hook's time), `pr merge --body` and the merge itself on a scratch PR, `stack run cycle`, `stack run merged` |
| P16 | Before PR 10 is installed, its wiring shall deny the four moved rules through `stack-guard` alone and check merge messages through `stack-public`. | #30 acceptance 5, §5.4 | `stack-guard (<rule>): ` denies; raw merge denied by `stack guard (raw-merge): `; `pr merge --body <home path>` refused by `public` before `gh` | an isolated Claude Code config with PR 10's `stack` build, the `stack-guard` entry and PR 9's `config.toml` (`message_checks = ["public"]`): the P7 checks and a scratch-PR merge with a home path in `--body` |

### 9.2 Plan layer

| ID | EARS claim | Test | Required assertions |
|---|---|---|---|
| C1 | Moved to [extensions.md](extensions.md#contract-checks) EXT-1. | | |
| C2 | Moved to [extensions.md](extensions.md#contract-checks) EXT-2. | | |
| C3 | Moved to [extensions.md](extensions.md#contract-checks) EXT-3. | | |
| C4 | Moved to [compaction.md](compaction.md#contract-checks) CMP-5. | | |
| C5 | Moved to [merge.md](merge.md#contract-checks) MRG-6. | | |
| C6 | Moved to [merge.md](merge.md#contract-checks) MRG-7. | | |
| C7 | Moved to [merge.md](merge.md#contract-checks) MRG-8. | | |
| C8 | Moved to [audit-due.md](audit-due.md#contract-checks) AUD-1. | | |
| C9 | Moved to [audit-due.md](audit-due.md#contract-checks) AUD-2. | | |
| C10 | Moved to [audit-due.md](audit-due.md#contract-checks) AUD-3. | | |
| C11 | Moved to [audit-due.md](audit-due.md#contract-checks) AUD-4. | | |
| C12 | Moved to [kits.md](kits.md#contract-checks) KIT-3; the removed-command clause: [cli-config.md](cli-config.md#contract-checks) CFG-7. | | |
| C13 | Moved to [public-check.md](public-check.md#contract-checks) PUB-4. | | |
| C14 | Moved to [public-check.md](public-check.md#contract-checks) PUB-5. | | |
| C15 | Moved to [extensions.md](extensions.md#contract-checks) EXT-4. | | |
| C16 | Moved to [guard.md](guard.md#contract-checks) GRD-8. | | |
| C17 | Moved to [guard.md](guard.md#contract-checks) GRD-9. | | |
| C18 | Moved to [guard.md](guard.md#contract-checks) GRD-5. | | |
| C19 | Moved to [merge.md](merge.md#contract-checks) MRG-9. | | |
| C20 | Core shall not import or name any content check. | `depguard` + `cli.TestCommands` | `check public` absent from usage; `internal/publictext` gone; `go list -deps ./cmd/stack` has no `tdewolff`; `extensions/` other than `guard` still denied `internal/`; P3's zero-extension checks |
| C21 | Improve shall publish only after `stack-public check` passes on the pinned OID and fixed texts. | phase 3 I10 (`improve.TestPublicCheck` with the real `stack-public` built in `TestMain`) | I10's existing assertions with `stack-public`; `stack-public` absent from `PATH` → `failed:check`, and the fake Codex, `git push` and `gh pr create` logs are empty |

The repository-discovery claim moved to [cli-config.md](cli-config.md#contract-checks) CFG-8.

## 10. Owner Questions

None. Every public behaviour change here follows from #28 and #30 or is decided here: the
`merged` stage and its output, `check public` and the guards becoming extensions (with the CLI name `stack-public
check` and the `stack-guard` hook), `budget status` and the byte note removed, `block` demoted at stages that cannot
block, entry contexts restored at compaction (the #30 stage table lists "compaction restore" under `entry`), the
fail-closed merge message check with exit 1, `kits` sent only to `entry` and `merged`, the multi-rule deny display,
and the audit-due comparison point (§5.2). That includes the merge message check: v10 checked merge messages by
default, v11 checks them only when `[merge].message_checks` lists a check. This follows from #30 acceptance 4 (with
no extension installed the core runs no content check and the checked merge still works), and the owner keeps the
v10 check through the dotfiles wiring (§4.2, §7 PR 9), so it needs no owner question.
