# Phase 3 Design: `cycle` Stage (`observe`, `improve`) and Kaizen Retirement

Moved to [cycle.md](cycle.md), [observe.md](observe.md) and [improve.md](improve.md).

## 0. Principles

Moved to [cycle.md#shared-extension-rules](cycle.md#shared-extension-rules) and
[cycle.md#decisions](cycle.md#decisions).

## 1. Overview

Moved to [cycle.md#the-cycle-in-use](cycle.md#the-cycle-in-use).

## 3. Contracts

### 3.1 Layout and language

Moved to [cycle.md#shared-extension-rules](cycle.md#shared-extension-rules).

### 3.2 Core addition: `stack --version --json`

Moved to [cli-config.md#version-json](cli-config.md#version-json).

### 3.3 `stack-observe`

Moved to [observe.md](observe.md): [Input, window and deadline](observe.md#input-window-and-deadline),
[Sources](observe.md#sources), [Owner tally](observe.md#owner-tally), [Signals](observe.md#signals),
[Replay of PreToolUse decisions](observe.md#replay-of-pretooluse-decisions), [gh version](observe.md#gh-version),
[Response](observe.md#response) and [`latest.json`](observe.md#latestjson).

### 3.4 `stack-improve`

Moved to [improve.md](improve.md): [Enablement](improve.md#enablement), [Target](improve.md#target),
[Run lock](improve.md#run-lock), [Base and repository config](improve.md#base-and-repository-config),
[Open-PR gate](improve.md#open-pr-gate), [Week stamp](improve.md#week-stamp), [Evidence](improve.md#evidence),
[Claiming the week](improve.md#claiming-the-week), [Worktree](improve.md#worktree),
[Model call](improve.md#model-call), [Billing](improve.md#billing), [Result checks](improve.md#result-checks),
[Publication](improve.md#publication), [Cleanup](improve.md#cleanup), [Time budget](improve.md#time-budget),
[Response](improve.md#response), [Stamp file](improve.md#stamp-file) and
[Owner check](improve.md#owner-check-effective-settings).

### 3.5 State files

Moved to [cycle.md#state-files](cycle.md#state-files).

### 3.6 The cycle wrapper (dotfiles)

Moved to [cycle.md#the-cycle-in-use](cycle.md#the-cycle-in-use).

### 3.7 Statusline (dotfiles)

Moved to [cycle.md#the-cycle-in-use](cycle.md#the-cycle-in-use).

### 3.8 How a proposal reaches the owner

Moved to [cycle.md#how-a-proposal-reaches-the-owner](cycle.md#how-a-proposal-reaches-the-owner).

### 3.9 Time budget

Moved to [observe.md#input-window-and-deadline](observe.md#input-window-and-deadline),
[improve.md#time-budget](improve.md#time-budget) and [cycle.md#decisions](cycle.md#decisions) (one call per
extension).

## 4. Structure Choices

### 4.1 Extension language and packaging

Moved to [cycle.md#decisions](cycle.md#decisions).

### 4.2 Where the statusline's source comes from

Moved to [cycle.md#decisions](cycle.md#decisions).

### 4.3 How improve gets observe's evidence

Moved to [cycle.md#decisions](cycle.md#decisions).

### 4.4 Improve target and scope

Moved to [improve.md#decisions](improve.md#decisions).

### 4.5 Replay baseline

Moved to [observe.md#decisions](observe.md#decisions).

### 4.6 T3 Code source

Moved to [observe.md#decisions](observe.md#decisions).

### 4.7 gh model version source

Moved to [observe.md#decisions](observe.md#decisions).

### 4.8 Time budget

Moved to [cycle.md#decisions](cycle.md#decisions).

### 4.9 Run serialisation

Moved to [improve.md#decisions](improve.md#decisions).

## 8. Acceptance Criteria

### 8.1 Purpose layer

| ID | Moved to |
|---|---|
| P1 | owned and tested by `shuymn/dotfiles` (`docs/stack-cycle.md`, `tests/test_stack_cycle.py`) |
| P2 | [observe.md](observe.md#contract-checks) OBS-1, OBS-2, OBS-8 (the counts, window and `latest.json` contract) and [observe.md#response](observe.md#response) (the per-signal counts); its real-machine run is dropped |
| P3 | (a) [observe.md](observe.md#contract-checks) OBS-6; (b) dropped: a one-time measurement on the owner's machine |
| P4 | [observe.md](observe.md#contract-checks) OBS-7 |
| P5 | (b) [improve.md](improve.md#contract-checks) IMP-6; (c) IMP-10; (a) and the first-run measurements dropped |
| P6 | owned and tested by `shuymn/dotfiles` (`tests/test_statusline.py`) |
| P8 | [improve.md](improve.md#contract-checks) IMP-17 |
| P9 | [cycle.md](cycle.md#contract-checks) CYC-2 |
| P10 | owned and tested by `shuymn/dotfiles` (`tests/test_stack_private_terms.py`) |
| P11 | [improve.md](improve.md#contract-checks) IMP-18 |

### 8.2 Plan layer

| ID | EARS claim | Test | Required assertions |
|---|---|---|---|
| K1 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-6. | | |
| K2 | Non-test files under `extensions/` other than `extensions/guard` shall not import `internal/` (`extensions/guard` may import exactly `internal/shell`, `internal/powershell`, `internal/ghargs`, `internal/paths` and `internal/hookio`), and `cmd/`, `internal/` shall not import `extensions/`; extension tests may import `proctest` and `gittest`. | `golangci-lint` depguard in `scripts/test` | checked once in the PR: a scratch import in each forbidden direction fails lint, an extension test importing `proctest` passes |
| O1 | Moved to [observe.md](observe.md#contract-checks) OBS-1. | | |
| O2 | Moved to [observe.md](observe.md#contract-checks) OBS-2. | | |
| O3 | Moved to [observe.md](observe.md#contract-checks) OBS-3. | | |
| O4 | Moved to [observe.md](observe.md#contract-checks) OBS-4. | | |
| O5 | Moved to [observe.md](observe.md#contract-checks) OBS-5. | | |
| O6 | Moved to [observe.md](observe.md#contract-checks) OBS-6. | | |
| O7 | Moved to [observe.md](observe.md#contract-checks) OBS-7. | | |
| O8 | Moved to [observe.md](observe.md#contract-checks) OBS-8. | | |
| O9 | Moved to [observe.md](observe.md#contract-checks) OBS-9. | | |
| O10 | Moved to [cycle.md](cycle.md#contract-checks) CYC-1. | | |
| I1 | Moved to [improve.md](improve.md#contract-checks) IMP-1. | | |
| I2 | Moved to [improve.md](improve.md#contract-checks) IMP-2. | | |
| I3 | Moved to [improve.md](improve.md#contract-checks) IMP-3. | | |
| I4 | Moved to [improve.md](improve.md#contract-checks) IMP-4. | | |
| I5 | Moved to [improve.md](improve.md#contract-checks) IMP-5. | | |
| I6 | Moved to [improve.md](improve.md#contract-checks) IMP-6. | | |
| I7 | Moved to [improve.md](improve.md#contract-checks) IMP-7. | | |
| I8 | Moved to [improve.md](improve.md#contract-checks) IMP-8. | | |
| I9 | Moved to [improve.md](improve.md#contract-checks) IMP-9. | | |
| I10 | Moved to [improve.md](improve.md#contract-checks) IMP-10. | | |
| I11 | Moved to [improve.md](improve.md#contract-checks) IMP-11. | | |
| I12 | Moved to [improve.md](improve.md#contract-checks) IMP-12. | | |
| I13 | Moved to [improve.md](improve.md#contract-checks) IMP-13. | | |
| I14 | Moved to [improve.md](improve.md#contract-checks) IMP-14. | | |
| I15 | Moved to [improve.md](improve.md#contract-checks) IMP-15. | | |
| I16 | Moved to [improve.md](improve.md#contract-checks) IMP-16. | | |
| D1 | Owned and tested by `shuymn/dotfiles` (`tests/test_stack_private_terms.py`). | | |
| D2 | Owned and tested by `shuymn/dotfiles` (`tests/test_statusline.py`). | | |
| D3 | Owned and tested by `shuymn/dotfiles` (`tests/test_stack_cycle.py`). | | |
