# Phase 2 Design: `stack` Go Core

## 0. Principles

Moved to [cli-config.md#failure-policy](cli-config.md#failure-policy) (hooks fail open, commands fail closed),
[cli-config.md](cli-config.md) (zero configuration, zero extensions),
[architecture.md#safety-policy](../architecture.md#safety-policy) (hard boundaries only),
[guard.md#static-scope](guard.md#static-scope) (static scope) and
[architecture.md#platforms](../architecture.md#platforms) (one portable implementation).

## 1. Package Layout

Moved to [architecture.md#layout-and-import-boundaries](../architecture.md#layout-and-import-boundaries).

## 2. Shared Foundations

### 2.1 Paths and config (`internal/paths`, `internal/config`)

Home, config, state root and the reserved cycle directory moved to
[cli-config.md#file-locations](cli-config.md#file-locations).

Kit root, kit dir and slug rules moved to [kits.md#kit](kits.md#kit); the session kit list to
[kits.md#session-kit-list](kits.md#session-kit-list); the session id rule to
[compaction.md#session-identity-export](compaction.md#session-identity-export); the agent-worktree rule to
[compaction.md#worker-detection](compaction.md#worker-detection).

Path expansion, resolution and comparison moved to [cli-config.md#paths](cli-config.md#paths).

Config parsing and `[handover]` order moved to [cli-config.md#configtoml](cli-config.md#configtoml).

The `[safety]` defaults moved to [guard.md#safetytoml](guard.md#safetytoml).

### 2.2 Processes (`internal/proc`)

Moved to [cli-config.md#executables](cli-config.md#executables) and
[extensions.md#limits-and-failures](extensions.md#limits-and-failures).

### 2.3 Hook IO (`internal/hookio`)

Hook input and output moved to
[cli-config.md#hook-input-and-output](cli-config.md#hook-input-and-output).

Hook scope moved to [guard.md#two-hooks](guard.md#two-hooks),
[powershell-guard.md#purpose-and-scope](powershell-guard.md#purpose-and-scope) and
[compaction.md#session-identity-export](compaction.md#session-identity-export).

## 3. Library Choices

Moved to [prior-art.md](../prior-art.md).

## 4. Command Contracts

Exit codes moved to [cli-config.md#exit-codes](cli-config.md#exit-codes).

### 4.1 `stack kit open <slug>` / `stack kit close <slug>`

Moved to [kits.md#opening-and-closing-a-kit](kits.md#opening-and-closing-a-kit) and
[kits.md#session-kit-list](kits.md#session-kit-list).

#### 4.1.1 Kit context renderer (shared with compact restore)

Moved to [kits.md#kit-context](kits.md#kit-context) and
[compaction.md#active-references](compaction.md#active-references).

### 4.2 `stack hook claude session-start`

Moved to [compaction.md#session-identity-export](compaction.md#session-identity-export),
[compaction.md#compact-restore](compaction.md#compact-restore), [compaction.md#budget](compaction.md#budget),
[compaction.md#output](compaction.md#output),
[compaction.md#entry-points-compared](compaction.md#entry-points-compared) and
[compaction.md#wiring-assumptions](compaction.md#wiring-assumptions).

### 4.2.1 `stack hook claude session-start-references`

Moved to [compaction.md#active-references](compaction.md#active-references).

### 4.3 `stack hook claude pre-tool-use`

Moved to [guard.md](guard.md): [Two hooks](guard.md#two-hooks),
[Bash command analysis](guard.md#bash-command-analysis), [Rules](guard.md#rules) and
[Static scope](guard.md#static-scope).

### 4.4 `stack pr merge <pr> <head-sha> [--merge|--squash|--rebase] [--delete-branch] [--subject S] [--body B] [--allow-no-checks] [--auto]`

Moved to [merge.md](merge.md): [Role](merge.md#role), [Steps](merge.md#steps), [`--auto`](merge.md#--auto) and
[Accepted gaps](merge.md#accepted-gaps).

### 4.5 `stack check public <base>..<head> [--title-file F] [--body-file F] [--branch B]`

Moved to [public-check.md](public-check.md) (`stack-public check`): [What is scanned](public-check.md#what-is-scanned),
[Local-path matcher](public-check.md#local-path-matcher), [Private terms](public-check.md#private-terms),
[Output and exit codes](public-check.md#output-and-exit-codes) and
[This repository's own text](public-check.md#this-repositorys-own-text).

### 4.6 `stack budget status`

Moved to [cli-config.md#removed-commands](cli-config.md#removed-commands).

### 4.7 `stack run <entry|outbound|cycle> [--dry-run] [--replay FILE] [--ext NAME]... [--range R] [--prompt-file F]`

Moved to [extensions.md](extensions.md) (stages, request, response, limits, aggregation and [`stack run`](extensions.md#stack-run)).

## 6. Hazard Inventory

Moved to [guard.md#input-encodings](guard.md#input-encodings), [guard.md#static-scope](guard.md#static-scope),
[powershell-guard.md#not-judged](powershell-guard.md#not-judged),
[public-check.md#local-path-matcher](public-check.md#local-path-matcher),
[public-check.md#private-terms](public-check.md#private-terms) and [cli-config.md#paths](cli-config.md#paths).

## 9. Acceptance Criteria

### 9.1 Purpose layer

| ID | EARS criterion | Source | Observable result / failure | Verify on the real thing |
|---|---|---|---|---|
| P1 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-1. | | | |
| P2 | Moved to [guard.md](guard.md#contract-checks) GRD-2 (file tools) and GRD-3 (Bash). | | | |
| P3 | Moved to [guard.md](guard.md#contract-checks) GRD-3. | | | |
| P4 | Moved to [guard.md](guard.md#contract-checks) GRD-4. | | | |
| P5 | Moved to [guard.md](guard.md#contract-checks) GRD-5. | | | |
| P6 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-5. | | | |
| P7 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-2 (core part) and [guard.md](guard.md#contract-checks) GRD-9 (`stack-guard` part). | | | |
| P8 | Moved to [compaction.md](compaction.md#contract-checks) CMP-4. | | | |
| P9 | Moved to [compaction.md](compaction.md#contract-checks) CMP-1. | | | |
| P10 | Moved to [compaction.md](compaction.md#contract-checks) CMP-2. | | | |
| P11 | Moved to [compaction.md](compaction.md#contract-checks) CMP-3. | | | |
| P12 | Moved to [public-check.md](public-check.md#contract-checks) PUB-2 (the scan) and PUB-4 (CLI exit codes). | | | |
| P13 | Moved to [merge.md](merge.md#contract-checks) MRG-1 (refusals) and MRG-5 (`--auto`). | | | |
| P14 | Moved to [guard.md](guard.md#contract-checks) GRD-6. | | | |
| P15 | Moved to [extensions.md](extensions.md#contract-checks) EXT-7. | | | |
| P16 | Moved to [extensions.md](extensions.md#contract-checks) EXT-2 (block) and EXT-5 (malformed or timed-out output). | | | |
| P17 | Moved to [public-check.md](public-check.md#contract-checks) PUB-1 (the Windows path forms, on all three CI OSes); the cross-platform CLI and hook input and output: [cli-config.md](cli-config.md#contract-checks) CFG-5 and the CI job of AGENTS.md. | | | |
| P18 | Moved to [guard.md](guard.md#contract-checks) GRD-7. | | | |
| P19 | Removed command: [cli-config.md](cli-config.md#contract-checks) CFG-7. | | | |
| P20 | Moved to [compaction.md](compaction.md#contract-checks) CMP-7. | | | |
| P21 | Moved to [compaction.md](compaction.md#contract-checks) CMP-13. | | | |
| P22 | Moved to [compaction.md](compaction.md#contract-checks) CMP-7. | | | |
| P23 | Moved to [compaction.md](compaction.md#contract-checks) CMP-11. | | | |
| P24 | Moved to [compaction.md](compaction.md#contract-checks) CMP-18. | | | |

### 9.2 Plan layer

| ID | EARS claim | Test | Required assertions |
|---|---|---|---|
| C1 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-1. | | |
| C2 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-2. | | |
| C3 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-3. | | |
| C4 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-4. | | |
| C5 | Moved to [cli-config.md](cli-config.md#contract-checks) CFG-5. | | |
| C6 | Moved to [public-check.md](public-check.md#contract-checks) PUB-1; the tree scan: `extensions/internal/publictext.TestRepoTree` ([public-check.md](public-check.md#this-repositorys-own-text)). | | |
| C7 | Moved to [public-check.md](public-check.md#contract-checks) PUB-2. | | |
| C8 | Moved to [public-check.md](public-check.md#contract-checks) PUB-3. | | |
| C9 | Moved to [guard.md](guard.md#contract-checks) GRD-1. | | |
| C10 | Moved to [guard.md](guard.md#contract-checks) GRD-2. | | |
| C11 | Moved to [guard.md](guard.md#contract-checks) GRD-3. | | |
| C12 | Moved to [guard.md](guard.md#contract-checks) GRD-4. | | |
| C13 | Moved to [guard.md](guard.md#contract-checks) GRD-5. | | |
| C14 | Moved to [guard.md](guard.md#contract-checks) GRD-6. | | |
| C15 | Moved to [guard.md](guard.md#contract-checks) GRD-7. | | |
| C16 | Moved to [kits.md](kits.md#contract-checks) KIT-1. | | |
| C17 | Moved to [kits.md](kits.md#contract-checks) KIT-2. | | |
| C18 | Moved to [compaction.md](compaction.md#contract-checks) CMP-1. | | |
| C19 | Moved to [compaction.md](compaction.md#contract-checks) CMP-2 (kits) and CMP-5 (entry). | | |
| C20 | Moved to [compaction.md](compaction.md#contract-checks) CMP-3. | | |
| C21 | Moved to [extensions.md](extensions.md#contract-checks) EXT-5. | | |
| C22 | Moved to [extensions.md](extensions.md#contract-checks) EXT-6. | | |
| C23 | Moved to [merge.md](merge.md#contract-checks) MRG-1. | | |
| C24 | Moved to [merge.md](merge.md#contract-checks) MRG-2. | | |
| C25 | Moved to [merge.md](merge.md#contract-checks) MRG-3. | | |
| C26 | Moved to [merge.md](merge.md#contract-checks) MRG-4 (read-back); the message clause is superseded by MRG-9. | | |
| C27 | Removed command: [cli-config.md](cli-config.md#contract-checks) CFG-7. | | |
| C28 | Moved to [merge.md](merge.md#contract-checks) MRG-5. | | |
| C29 | Moved to [compaction.md](compaction.md#contract-checks) CMP-7. | | |
| C30 | Moved to [compaction.md](compaction.md#contract-checks) CMP-8. | | |
| C31 | Moved to [compaction.md](compaction.md#contract-checks) CMP-8. | | |
| C32 | Moved to [compaction.md](compaction.md#contract-checks) CMP-9. | | |
| C33 | Moved to [compaction.md](compaction.md#contract-checks) CMP-10. | | |
| C34 | Moved to [compaction.md](compaction.md#contract-checks) CMP-11. | | |
| C35 | Moved to [compaction.md](compaction.md#contract-checks) CMP-11. | | |
| C36 | Moved to [compaction.md](compaction.md#contract-checks) CMP-11. | | |
| C37 | Moved to [compaction.md](compaction.md#contract-checks) CMP-12. | | |
| C38 | Moved to [compaction.md](compaction.md#contract-checks) CMP-13. | | |
| C39 | Moved to [compaction.md](compaction.md#contract-checks) CMP-7. | | |
| C40 | Moved to [compaction.md](compaction.md#contract-checks) CMP-14. | | |
| C41 | Moved to [compaction.md](compaction.md#contract-checks) CMP-15. | | |
| C42 | Moved to [compaction.md](compaction.md#contract-checks) CMP-16. | | |
| C43 | Moved to [compaction.md](compaction.md#contract-checks) CMP-17. | | |
