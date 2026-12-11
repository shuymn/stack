# Phase 4 Design: Jev Extensions (`jev-semantic`, `jev-router`, `jev-classify`)

Moved to [jev.md](jev.md), [jev-classify.md](jev-classify.md) and [jev-calibration.md](jev-calibration.md).

## 1. Purpose and scope

Moved to [jev.md](jev.md).

## 2. Backend facts

Moved to [jev.md#backend-facts](jev.md#backend-facts).

## 3. Decisions

### 3.1 Opt-out, failure, batching and budgets (item 1)

Moved to [jev.md#request-handling](jev.md#request-handling), [jev.md#key](jev.md#key),
[jev.md#batching](jev.md#batching) and [jev.md#budgets](jev.md#budgets).

### 3.2 What each extension sends and returns (item 2)

Moved to [jev.md#data-sent](jev.md#data-sent), [jev.md#pinned-model](jev.md#pinned-model),
[jev.md#jev-semantic](jev.md#jev-semantic), [jev.md#jev-router](jev.md#jev-router) and
[jev-classify.md](jev-classify.md) (the cycle wiring:
[jev-classify.md#cycle-wiring-expectation](jev-classify.md#cycle-wiring-expectation)).

### 3.3 Layout and shared client (item 5)

Moved to [jev.md#usage-ledger](jev.md#usage-ledger) and [jev.md#replay-fixtures](jev.md#replay-fixtures).

### 3.4 `--replay` without a key (item 4)

Moved to [jev.md#replay-fixtures](jev.md#replay-fixtures) and
[jev-classify.md#replay-specifics](jev-classify.md#replay-specifics).

### 3.5 Pinned model and cutoffs (item 3)

Moved to [jev.md#pinned-model](jev.md#pinned-model) and [jev-calibration.md](jev-calibration.md):
[Scored units](jev-calibration.md#scored-units), [`jev-calibrate`](jev-calibration.md#jev-calibrate),
[Cutoff rule](jev-calibration.md#cutoff-rule), [Corpus rules](jev-calibration.md#corpus-rules),
[Records](jev-calibration.md#records), [Activation](jev-calibration.md#activation),
[Status](jev-calibration.md#status), [Fixed fixtures](jev-calibration.md#fixed-fixtures) and
[Model bump](jev-calibration.md#model-bump).

### 3.6 Cost and latency estimates (item 6)

Moved to [jev.md#cost](jev.md#cost).

## 4. Alternatives

Moved to [jev.md#decisions](jev.md#decisions), [jev-classify.md#decisions](jev-classify.md#decisions) and
[jev-calibration.md#decisions](jev-calibration.md#decisions).

## 6. Acceptance criteria

Moved to [jev.md#contract-checks](jev.md#contract-checks),
[jev-classify.md#contract-checks](jev-classify.md#contract-checks) and
[jev-calibration.md#contract-checks](jev-calibration.md#contract-checks).

### 6.1 Purpose layer

| ID | Moved to |
|---|---|
| P1 | [jev.md](jev.md#contract-checks) JEV-1 |
| P2 | [jev.md](jev.md#contract-checks) JEV-8 |
| P3 | [jev.md](jev.md#contract-checks) JEV-8 |
| P4 | [jev.md](jev.md#contract-checks) JEV-10 |
| P5 | [jev.md](jev.md#contract-checks) JEV-11 |
| P6 | [jev-classify.md](jev-classify.md#contract-checks) CLS-10 |
| P7 | [jev-calibration.md](jev-calibration.md#contract-checks) CAL-1 |
| P8 | [jev.md](jev.md#contract-checks) JEV-8 |
| P9 | [jev.md](jev.md#contract-checks) JEV-2 |
| P10 | [jev.md](jev.md#contract-checks) JEV-9 |
| P11 | [jev-classify.md](jev-classify.md#contract-checks) CLS-11 |

### 6.2 Plan layer

| ID | Moved to |
|---|---|
| C1 | [jev.md](jev.md#contract-checks) JEV-1; classify: [jev-classify.md](jev-classify.md#contract-checks) CLS-1 |
| C2 | [jev.md](jev.md#contract-checks) JEV-2 |
| C3 | [jev.md](jev.md#contract-checks) JEV-3 |
| C4 | [jev.md](jev.md#contract-checks) JEV-4; classify: [jev-classify.md](jev-classify.md#contract-checks) CLS-2 |
| C5 | [jev.md](jev.md#contract-checks) JEV-5; classify: [jev-classify.md](jev-classify.md#contract-checks) CLS-3 |
| C6 | [jev.md](jev.md#contract-checks) JEV-6 |
| C7 | [jev.md](jev.md#contract-checks) JEV-7; classify: [jev-classify.md](jev-classify.md#contract-checks) CLS-4 |
| C8 | [jev.md](jev.md#contract-checks) JEV-11 |
| C9 | [jev-classify.md](jev-classify.md#contract-checks) CLS-6 (resolution), CLS-7 (memory lookup), CLS-8 (state, order, `dup_` question), CLS-9 (publication), CLS-10 (context and run outcomes) |
| C10 | [jev-calibration.md](jev-calibration.md#contract-checks) CAL-1 |
| C11 | [jev-calibration.md](jev-calibration.md#contract-checks) CAL-2 |
| C12 | [jev.md](jev.md#contract-checks) JEV-8; classify: [jev-classify.md](jev-classify.md#contract-checks) CLS-5 |
| C13 | the import-boundary claim, merged with [phase3-cycle.md](phase3-cycle.md) K2 (`lint`: the `depguard` rules of `.golangci.yaml`) |
| C14 | [jev.md](jev.md#contract-checks) JEV-9 |
| C15 | [jev.md](jev.md#contract-checks) JEV-10 |
| C16 | [jev.md](jev.md#contract-checks) JEV-12 |
| C17 | [jev-classify.md](jev-classify.md#contract-checks) CLS-11 |

## 7. Test plan

Moved to [jev.md#contract-checks](jev.md#contract-checks) (CI) and
[jev-calibration.md#contract-checks](jev-calibration.md#contract-checks): O1 → CAL-3, O2 → CAL-4, O3 → CAL-5, O4 → CAL-6,
O5 → CAL-7, O6 → CAL-8; the Windows report-replacement check → [jev-classify.md](jev-classify.md#contract-checks)
CLS-12.

## 8. Risks

Moved to [jev.md#risks](jev.md#risks) and [jev-classify.md#risks](jev-classify.md#risks).
