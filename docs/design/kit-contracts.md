# Kit Contracts Design: One Owner per Kit and Session Artifact

The ownership rule and the artifact index moved to
[kits.md#artifacts-and-owners](kits.md#artifacts-and-owners).

## 1. Where the contracts live

Moved to [kits.md#artifacts-and-owners](kits.md#artifacts-and-owners).

## 2. Where each contract is stated

Moved to [kits.md#artifacts-and-owners](kits.md#artifacts-and-owners).

## 3. Decisions

### 3.1 `sessions/<id>.kits` is read directly

Moved to [kits.md#decisions](kits.md#decisions).

### 3.2 The audit-due line names no dir

Moved to [audit-due.md#decisions](audit-due.md#decisions).

## 4. Warning about ignored attention items

Moved to [kits.md#attention-items](kits.md#attention-items) (the warning at `kit open`) and
[compaction.md#output](compaction.md#output) (no diagnostic at compaction). Its claims W1–W4 are
[kits.md](kits.md#contract-checks) KIT-6–KIT-9 and W5 is [compaction.md](compaction.md#contract-checks) CMP-6.

## 5. Related contracts

### 5.1 Improve writing guide

Moved to [improve.md#decisions](improve.md#decisions).

### 5.2 Cycle summary files

Moved to [cycle.md#decisions](cycle.md#decisions).

## 6. Accepted limits

The limits on ignored items and lockless reads moved to
[kits.md#accepted-limits](kits.md#accepted-limits), the limit on the due line to
[audit-due.md#accepted-limits](audit-due.md#accepted-limits).

## 7. Acceptance criteria

### 7.1 Purpose layer

| ID | Acceptance condition | Source | Observable result | Check on the real CLI |
|---|---|---|---|---|
| A1 | Moved to [kits.md](kits.md#contract-checks) KIT-4. | | | |
| A2 | Moved to [kits.md](kits.md#contract-checks) KIT-5 (`kit open`) and [compaction.md](compaction.md#contract-checks) CMP-4 (compaction). | | | |
| A3 | Moved to [kits.md](kits.md#contract-checks) KIT-1. | | | |
| A4 | Moved to [audit-due.md](audit-due.md#contract-checks) AUD-6. | | | |
| A5 | Moved to [architecture.md](../architecture.md#contract-checks) ARC-3. | | | |
| A6 | Dropped: the layout satisfies it (each artifact points to its owner in [kits.md](kits.md#artifacts-and-owners)). | | | |

### 7.2 Plan layer

| ID | EARS claim | Source | Verified by |
|---|---|---|---|
| L1 | Moved to [kits.md](kits.md#contract-checks) KIT-4. | | |
| L2 | Moved to [kits.md](kits.md#contract-checks) KIT-5. | | |
| L3 | Moved to [compaction.md](compaction.md#contract-checks) CMP-4. | | |
| L4 | Moved to [kits.md](kits.md#contract-checks) KIT-1. | | |
| L5 | Moved to [audit-due.md](audit-due.md#contract-checks) AUD-5 (the due-line context) and [merge.md](merge.md#contract-checks) MRG-6 (its placement after `MERGED`). | | |
| L6 | Moved to [extensions.md](extensions.md#contract-checks) EXT-3. | | |
| L7 | Moved to [architecture.md](../architecture.md#contract-checks) ARC-3. | | |
