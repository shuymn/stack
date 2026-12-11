# stack

A minimal Go CLI (`stack`) and optional extension surface for personal AI agent orchestration across macOS (arm64), Linux (x64), and Windows (x64).

## Platforms

Develop on macOS, Linux or Windows: the full check runs on all three (on Windows as `mise exec -- bash scripts/test`, with mise installing MinGW gcc for `go test -race`). Windows (x64) is a supported runtime target, built and tested in CI (`windows-latest`: `go vet`, `go test -race`, build), so `cmd/stack` and `internal/` must stay portable across OSes (no Unix-only syscalls; handle Windows paths such as `C:\Users\...` in path resolution). Windows-only details that CI does not exercise (Git Bash path forms, UNC and drive-relative paths) are checked on a Windows machine. Scheduled `cycle` runs via `launchd` on macOS only, while `stack run cycle` itself works cross-platform.

## Commands

Go and development tools are pinned with mise (`mise.toml`, exact versions in `mise.lock`).

```sh
mise install
mise exec -- lefthook install
mise exec -- go build ./cmd/stack
mise exec -- bash scripts/test
```

`scripts/test` is the completion check of every change: `gofmt`, `golangci-lint`, and `go test -race ./...`. The hooks in `lefthook.yml` check formatting, workflows (`actionlint`, `ghalint`), and staged secrets (`betterleaks`) on commit, the commit message (`pommitlint`, Conventional Commits) on `commit-msg`, and run `scripts/test` on push.

## Architecture & Conventions

- **Design docs:** `docs/architecture.md` is the overview (core boundary, layout, design doc conventions) and maps each component to its contract in `docs/design/`. Change a contract in that doc, contract-check row included, in the same change as the code; docs state current behaviour only.
- **Minimal core (`cmd/stack`, `internal/`):** Zero runtime dependencies on `extensions/`. Must work cleanly with no extensions configured.
- **Hard safety boundaries only:** Only guard irreversible, near-zero-false-positive hazards (secrets read, local paths in public text, raw `gh pr merge`, recursive `rm` of `/`, home, a drive root, or a `.git` directory; plus the owner's Pencil Generate deny, on unless disabled). Do not reintroduce over-defensive mechanisms (owner-only merge lists, `readonly_` live locks, self-defending budget ratchets, recovery state machines, or broad wolf-crying denies).
- **Skills live in `shuymn/dotfiles`:** Do not duplicate `home/dot_claude/skills/` here; this repo owns the execution CLI (`stack`), optional `extensions/`, and `--replay` `fixtures/`.
- Commit messages follow Conventional Commits.
- Pin every GitHub Action by full commit SHA with a version comment, and add any new action or reusable workflow to `selected_actions.patterns_allowed` in `.github/infra.yaml`.
- `mise.lock` is updated by `.github/workflows/mise-update.yml`, not by Renovate.
