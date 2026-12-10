# `shuymn/stack` Architecture (v11)

## 1. Core Thesis

Single-user personal orchestration foundation built following `extensible-by-design`:
- **The core is the lifecycle and the extension contract.** It defines every stage (§4) and the protocol extensions use (§3), and holds only built-in behaviour that is required for every session with no extension installed, wrong or unsafe if left to extensions, and stable: session identity, kits and their restore at compaction, the extension protocol, and the guarantee that each stage fires (the checked `stack pr merge` and the raw `gh pr merge` deny, without which `merged` could be bypassed). Restore means the contract (which parts compaction restores, in which order, each hook output within its own budget, and which marker stands for an omitted part): the first restores the kits, worker and handover, the second the active references the kits declare; what a kit, worker or handover contains is config and kit files. An omitted part leaves its marker only when the marker fits; when neither fits, nothing shows it (`internal/session/budget.go:106-109,128-138`): Claude Code's 10,000-char output limit is a hard cap, the brief and kit-state markers are reserved before any text so this happens only when that marker no longer fits the room left, and a kit missing after compaction is re-read with `stack kit open <slug>` (`docs/design/phase2-core.md` §4.2 steps 5 and 7). A locked or unreadable `.kits` restores no kit and leaves its `[kits omitted: …]` marker beside any worker part, and a kit root that cannot be resolved restores no kit and leaves no marker (`internal/session/session.go:398-408`; when that happens: `docs/design/phase2-core.md` §4.2 step 2). Everything else is an extension or external, listed in §4 "Intentionally not in core". Design: `docs/design/core-stages.md`.
- **Safety extensions guard hard boundaries only (near-zero false positives, irreversible hazards):** secrets reads, local paths and private terms in public text, a direct recursive `rm` whose literal operand is `/`, the home directory, a drive root or a `.git` directory itself, and the owner's Pencil Generate deny. Nothing broader. This is the policy of `stack-guard` and `stack-public`, not a core pillar.
- **Drop over-defensive machinery & wolf-crying alerts:** No owner-only merge list (`.claude/kaizen-managed`), no `readonly_` (0444) live locks, no self-defending budget ratchets, no custom live swapper (`apply.py`), no `--restricted` sandbox / `commit-tree -S` / recovery state machine in `improve`, no `deny-rm.sh` or broad `git` / `deploy` denies.
- **Cross-platform (macOS, Linux, Windows):** `cmd/stack` and `internal/` are pure portable Go verified on `ubuntu-latest`, `macos-latest`, and `windows-latest` in CI. The public-text check (`stack-public`) handles both POSIX (`/Users/...`, `/home/...`) and Windows (`C:\Users\...`) local paths. Scheduled `cycle` runs via `launchd` on macOS only, while `stack run cycle` itself works cross-platform.
- **Boundary with `shuymn/dotfiles`:** `skills/` (Instruction Plane: `SKILL.md`, `references/`, `agents/`) stay in `shuymn/dotfiles` and deploy via `make apply` (chezmoi). `shuymn/stack` owns the Go CLI (`stack`), optional `extensions/`, and `--replay` `fixtures/`. The side whose code reads or writes an artifact owns its format: what `stack` reads or writes and the owner's setup also uses (kit files, `sessions/<id>.kits`, the restored text, the audit-due line) is specified here, and `shuymn/dotfiles` says only when and why to use it. See the kit and session contract index in `docs/design/kit-contracts.md` §2.

## 2. Repository Layout

```text
shuymn/stack/
├── cmd/stack/          # Go CLI entrypoint (`stack`)
├── internal/           # Minimal core packages (zero dependency on extensions/)
├── extensions/         # Optional extensions (observe, improve + writing.md, audit-due, public, guard, jev)
├── fixtures/           # Positive/negative fixtures for `--replay`
├── docs/               # Architecture spec
└── scripts/test        # Local & CI completion check
```

## 3. Core CLI Contract (`stack`)

Moved to [cli-config.md#commands](design/cli-config.md#commands) and [extensions.md](design/extensions.md).

`stack-guard hook claude pre-tool-use` is a bundled Claude Code hook built from `extensions/guard`, wired as its own
`PreToolUse` entry; it is not a stage extension and the core never runs it. It and the core share `internal/shell`,
`internal/ghargs`, `internal/paths` and `internal/hookio`, a narrow in-repo dependency allowed by `depguard` for
`extensions/guard` only; every other extension uses only the protocol and the documented CLI. Its deny reasons start
with `stack-guard (<rule>): `. With both hooks, an input matching the raw-merge rule and a moved rule is denied by
both, and the reason shown may differ from v10's single first-rule reason.

### Extension Protocol (Process Boundary)

Moved to [extensions.md](design/extensions.md).

## 4. Named Stages & Session Lifecycle

The stages, their table and their firing rules moved to [extensions.md#stages](design/extensions.md#stages).

Session identity and kits are core and not stages: `SessionStart` exports `STACK_SESSION_ID` via `CLAUDE_ENV_FILE`
(when Claude Code provides it) on every event (startup, resume, clear, compact, fork), and on `compact` restores
`<session_id>.kits` and `WORKER_LINE` (`opus-worker.md` + original brief); a second `SessionStart` command restores,
on `compact` and under its own budget, the active references those kits declare (`docs/design/phase2-core.md`
§4.2.1).

### Intentionally Not in Core

The extension contract's table of contents. Each row fails at least one core condition (required with no extension
installed, unsafe if left to extensions, stable); the reasoning per built-in is in `docs/design/core-stages.md` §1.

| Capability | Why not core | Extension path |
|---|---|---|
| `check public` (local paths, private terms) | optional; secret scanners and hooks are alternatives; the term policy varies | `stack-public`: `outbound` extension, and `stack-public check <range> …` for direct callers |
| Local-path / private-term check of `pr merge --subject/--body` | same policy as `check public` | outbound extensions listed in `[merge].message_checks` (the owner lists `public`), run by `stack pr merge` |
| Secrets read deny, local paths in `gh` publish inputs, catastrophic `rm` guard, Pencil Generate deny (on unless disabled) | optional; Claude Code settings, permission modes and scanners cover them; the lists are per user | `stack-guard hook claude pre-tool-use`, a bundled hook with its own `PreToolUse` entry (§3) |
| `[safety]` settings | read only by the checks above | `~/.config/stack/safety.toml` |
| `budget status` and a `state.md` byte threshold | display only, no caller; a byte count is not what diverts attention | dropped; the steward judges `state.md` by content; an extension if a caller appears |
| Audit-due signal | its rule (K merges, kit state not updated) is policy | `stack-audit-due`: `merged` extension |
| `observe`, `improve` | optional, paid, owner opt-in | `cycle` extensions |
| `jev-*` | optional | `entry` / `outbound` / `cycle` extensions |

### Mid-Session Promote & Handover (Unified)
- **T0 (Ordinary session):** `SessionStart` writes `STACK_SESSION_ID` to `CLAUDE_ENV_FILE` (when provided) and injects nothing (zero misfire).
- **T1 (Promote):** User invokes `/stack` (or `/hiden`); agent runs `stack kit open <slug>`, writes `~/.local/state/stack/kits/<slug>/state.md`, and proceeds.
- **T3 (Handover):** Parent orchestrator launches successor with `Run \`stack kit open <slug>\` and continue this orchestration.` (per-environment handover instructions live in `~/.config/stack/handover/{t3,herdr}.md`).
- **Worker detection:** `agent_type == "opus-worker"`, `WORKER_LINE` in first prompt, or `-worktrees/agent-*` only. Never guess from `~/.t3/worktrees/`.

### Optional Jev (System One) Extensions
- **Opt-in by key:** With no key, installed Jev extensions answer a live request (no `jev` replay field) with `pass` without a call. See the [setup instructions](../README.md#install) and the [key and failure contract](design/phase4-jev.md#31-opt-out-failure-batching-and-budgets-item-1).
- `jev-router` (`entry`): deferred. It would point to the reference for each kit's step in progress; an active reference the kit declares and the second compact output emits whole needs no pointer. The default stage skips the absent binary. See the [router trigger](design/phase4-jev.md#32-what-each-extension-sends-and-returns-item-2).
- `jev-semantic` (`outbound`): warns on possible meta-duty regressions and unsupported claims. The hiden `commit-pr` step calls it for PR creation and editing after `stack-public check` passes. CI runs without a live Jev key. See the [supported caller and request contract](design/phase4-jev.md#32-what-each-extension-sends-and-returns-item-2).
- `jev-classify` (`cycle`): labels the 7-day owner replies of observe's `latest.json` (correction, drift, approval, request, noise), checks the qualified ones against the project's auto memory index, and writes `~/.local/state/stack/jev-classify/latest.json`. Each decision runs only when calibration enabled it; with qualification disabled the replies are listed `unevaluated`, and with the duplicate check disabled every candidate is listed unchecked. Report-only: it never blocks and never feeds `improve`. See the [classify contract](design/phase4-jev.md#32-what-each-extension-sends-and-returns-item-2).

## 5. Configuration (`~/.config/stack/config.toml`)

Moved to [cli-config.md#configtoml](design/cli-config.md#configtoml).

## 6. Migration Roadmap

1. **Phase 1 (dotfiles immediate cleanup):** Stop ordinary-session misfires (`startup`/`resume` auto-injection, `Stop` block, `~/.t3/worktrees/` worker guess) and remove wolf-crying denies (`deny-rm.sh`, overly broad `git`/`deploy` rules) in `shuymn/dotfiles`.
2. **Phase 2 (`shuymn/stack` Go core):** Implement `kit open/close`, `hook claude session-start/pre-tool-use`, `pr merge`, `check public`, `budget status` (both left the core in item 5), `run` with unit/fixture tests passing on macOS, Linux, and Windows CI. Wire into dotfiles and delete the legacy Python hooks they replace.
3. **Phase 3 (retire legacy `kaizen` & switch `cycle`):** Implement minimal `extensions/observe` and `extensions/improve` (with `writing.md`), switch `launchd` to `stack run cycle`, retire `apply.py`/`ready.py`/old `improve.py`/`.claude/kaizen-managed`, and update `skills/` (`attention.md`, `commit-pr.md`, `retro.md`), `agents/steward.md`, and `statusline.sh.tmpl`. Design: `docs/design/phase3-cycle.md`. Status: done, including the last step, retiring the kaizen scripts in `shuymn/dotfiles` (design §6, dotfiles PR 4). The legacy cycle state and the live copy of the retired global attention items are removed (design §6, after retirement); the kept probe still uses its own results.
4. **Phase 4 (Jev extensions):** `jev-semantic` and `jev-classify` are implemented (classify's decisions ship enabled only when `jev-calibrate --ext classify` passes each decision's own gate, qualification also needing the end-to-end list to pass or a matching owner acceptance of its failure). The committed cutoffs enable qualification and leave the duplicate check disabled; [§3.5](design/phase4-jev.md#35-pinned-model-and-cutoffs-item-3) states the gates and the decision to stop tuning the duplicate check. `jev-router` is deferred under its own trigger. See the [Phase 4 design](design/phase4-jev.md) for calibration, offline replay and implementation order.
5. **Core stages (v11):** Done. §§3–5 state the stage semantics, which guards and checks live in `stack-guard` and `stack-public`, the `[merge].message_checks` of `pr merge` and the default `merged` extension. Design: `docs/design/core-stages.md`; the PowerShell guard and its oracle: `docs/design/powershell-guard.md` (C11).
