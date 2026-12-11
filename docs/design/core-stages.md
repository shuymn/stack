# Core Stages Design: Stages and the Extension Boundary

## 0. Principles

Moved to [architecture.md#core-boundary](../architecture.md#core-boundary) (the R, U, S rule and the
`gh_model` exception), [extensions.md#stages](extensions.md#stages) (one semantic per stage; extensions attach only
to the stages the core defines) and [architecture.md#safety-policy](../architecture.md#safety-policy) (the
hard-boundary policy of the safety extensions).

## 1. Inventory of Current Built-ins

Moved to [architecture.md#core-boundary](../architecture.md#core-boundary) and
[architecture.md#intentionally-not-in-core](../architecture.md#intentionally-not-in-core); the non-configurable
worker signal to [compaction.md#worker-detection](compaction.md#worker-detection); why `stack-guard` shares core's
parser packages to [guard.md#decisions](guard.md#decisions).

## 2. Stage Table

Moved to [extensions.md#stages](extensions.md#stages).

## 3. Intentionally Not in Core

Moved to [architecture.md#intentionally-not-in-core](../architecture.md#intentionally-not-in-core) and
[architecture.md#safety-policy](../architecture.md#safety-policy).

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

## 5. Decisions

### 5.1 Tool-use gate (#30 "To decide" 1)

Moved to [guard.md#decisions](guard.md#decisions).

### 5.2 Post-merge stage name and the audit-due contract

Moved to [audit-due.md#decisions](audit-due.md#decisions).

### 5.3 `budget status` and the byte threshold

Moved to [architecture.md#intentionally-not-in-core](../architecture.md#intentionally-not-in-core) and
[cli-config.md#removed-commands](cli-config.md#removed-commands).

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
| P1 | Dropped: the layout satisfies it ([extensions.md](extensions.md#stages) stage table and [architecture.md](../architecture.md#intentionally-not-in-core) "Intentionally not in core"). | | | |
| P2 | Moved to [extensions.md](extensions.md#contract-checks) EXT-8. | | | |
| P3 | Moved to [architecture.md](../architecture.md#contract-checks) ARC-1 (core part) and [merge.md](merge.md#contract-checks) MRG-9 (merge part). | | | |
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
| P15 | Merged into [extensions.md](extensions.md#contract-checks) EXT-1, [compaction.md](compaction.md#contract-checks) CMP-5, [merge.md](merge.md#contract-checks) MRG-6 and [cycle.md](cycle.md#contract-checks) CYC-2 (each call site). | | | |
| P16 | Removed: a one-time wiring check. | | | |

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
| C20 | Moved to [architecture.md](../architecture.md#contract-checks) ARC-1. | | |
| C21 | Moved to [improve.md](improve.md#contract-checks) IMP-10. | | |

The repository-discovery claim moved to [cli-config.md](cli-config.md#contract-checks) CFG-8.
