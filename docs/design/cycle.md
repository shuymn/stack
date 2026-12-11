# Cycle

The cycle is the owner's daily review of how the agent setup performs: `stack-observe` collects a week of evidence,
and `stack-improve`, when the owner enables it, may turn public evidence into one pull request on the repository
that holds the agent instructions. This doc covers what the two extensions share: how the cycle runs, the rules
both follow, their state files and how a proposal reaches the owner. Each extension's contract is in
[`observe.md`](observe.md) and [`improve.md`](improve.md); the stage itself (deadline, block demotion, aggregate)
is in [`extensions.md`](extensions.md#stages).

## The cycle in use

Three names, three things:

- **Cycle job:** the daily `launchd` job `stack-cycle` and its wrapper script `scripts/stack-cycle`, both in
  `shuymn/dotfiles` (macOS only). Its `docs/stack-cycle.md` states the order of the calls, what makes a run valid,
  the summary files it writes under `~/.local/state/stack/cycle/` (`last.json`, `last-error`) and how the
  statusline shows them.
- **Cycle stage:** `stack run cycle`, the core stage the job calls. It works on every OS.
- **Cycle extensions:** `stack-observe` and `stack-improve` (this doc), and `stack-jev-classify`
  ([`jev-classify.md`](jev-classify.md#cycle-wiring-expectation)).

The job runs from the checkout of the repository improve may change and makes one `stack run cycle --ext <name>`
call per extension: observe, then `jev-classify`, then improve, the last two only after observe's call is valid and
wrote a fresh `observe/latest.json`. `jev-classify`'s outcome never decides the run's validity
([`jev-classify.md`](jev-classify.md#contract-checks) CLS-11). What the job relies on from this repository:

- `stack run cycle --ext <name>` runs only the named extension, so `[stages].cycle` is not read by the job, and
  gives each call a 30-min stage of its own. It prints one aggregate on stdout; an extension not found on `PATH` is
  listed under `skipped` with no result, and one that fails without a usable answer is a `warn` result with `error`
  set ([`extensions.md`](extensions.md#limits-and-failures)). A failure of core itself exits 2 with its error on
  stderr, and stdout is then not guaranteed to hold a complete aggregate
  ([`extensions.md`](extensions.md#aggregation-and-exit-codes)).
- `observe/latest.json` as [`observe.md`](observe.md#latestjson) specifies it, including the `latest-not-written`
  finding.

A manual run is `stack run cycle --ext observe`, then `stack run cycle --ext improve`, from the same checkout.

## Shared extension rules

- **The owner decides; the cycle reports.** The cycle applies nothing to the live `~/.claude`, merges nothing, never
  changes the working tree, index, branches or stash of the owner's checkout (improve's fetch and push update only
  `refs/remotes/origin/<default>` and `refs/remotes/origin/improve/<W>` there) and deletes no owner state. Improve
  removes only the worktree its own run created and reports a leftover one. A change reaches the owner as one pull
  request; applying a merged change is the owner's `make apply` in `shuymn/dotfiles`.
- **Never block.** Both extensions answer `pass` or `warn`, never `block`; any finding makes the answer `warn`.
  Core demotes a `block` at `cycle` anyway ([`extensions.md`](extensions.md#stages)), so a live `stack run cycle`
  exits 0 whatever the extensions answer.
- **Request and response.** Each reads one request from stdin and writes one response to stdout. Observe reads only
  `stage`; improve reads `stage` and `repo`; both ignore every other field. A request whose `stage` is not `cycle`
  gets `pass` with the context `stack-<name> runs in the cycle stage only`; a request that cannot be read or decoded
  gets `warn` with an `internal-error` finding. Progress goes to stderr. An internal error during a run is `warn`
  with an `internal-error` finding. The process exits 0 after writing the response, 1 when that write fails.
- **Finding shape:** `{"kind": "<slug>", "where": "<file:line | URL | path>", "detail": "<at most 300 characters>"}`.
- **Own deadline.** Each extension sets an absolute deadline on a monotonic clock when it starts, before core's
  30-min stage deadline, keeps a reserve at its end for cleanup and the response, and cuts every child's timeout to
  fit ([`observe.md`](observe.md#input-window-and-deadline), [`improve.md`](improve.md#time-budget)). Core's
  deadline is then reached only on an abnormal path.
- **Children.** Each extension captures at most 32 MiB of a child's stdout and 64 KiB of its stderr; more stdout
  makes the call fail, more stderr is dropped (a replay hook whose stderr passed the cap is not comparable). Every
  tool an extension starts gets a timeout from the extension's deadline and an environment
  without the Git repository-location variables (`GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`,
  `GIT_OBJECT_DIRECTORY`, `GIT_ALTERNATE_OBJECT_DIRECTORIES`, `GIT_NAMESPACE`). On macOS and Linux the child starts
  in its own process group; the whole group is killed at the timeout, and again after the direct child exits, so a
  grandchild (a hook, a `git` helper, a `gh` pager) outlives it in neither case. On Windows only the direct child
  is killed; improve runs no paid or publishing step there ([`improve.md`](improve.md#enablement)).
- **Killed from outside.** These guarantees hold for the extension's own timeouts. When the extension itself is
  killed (a `SIGKILL`, core's stage deadline, a shutdown), nothing kills its children's groups: they can outlive
  it, improve's run lock is released with it, and the next improve run reports the leftover worktree instead of
  removing it ([`improve.md`](improve.md#worktree)).
- **Tools.** The extensions need no runtime besides the tools they find on `PATH`: observe runs `gh`, `git`,
  `sqlite3`, `stack` and `stack-guard`; improve runs `git`, `gh`, `stack-public`, `claude` and `codex`. Install
  `stack-public` where the cycle job's `PATH` finds it before enabling improve.
- **Platforms.** The extensions are Go in this module, built and tested on macOS, Linux and Windows like core. They
  read what they find: a source missing on a machine is a source status, not a crash. Only the cycle job's
  scheduling is macOS-specific; an enabled improve answers `pass` on Windows without running.

## State files

| Path | Writer | Readers | Lifetime |
|---|---|---|---|
| `~/.local/state/stack/cycle/` | the cycle job | the dotfiles statusline, owner | files, formats and lifetimes: `shuymn/dotfiles` `docs/stack-cycle.md` |
| `~/.local/state/stack/observe/latest.json` | `stack-observe` | `stack-improve`, `stack-jev-classify`, the cycle job, owner | replaced by each observe run that writes it |
| `~/.local/state/stack/improve/<YYYY>-W<ww>` | `stack-improve` | `stack-improve`, owner | one per ISO week; `patch` holds the diff, cut to its first 256 KiB plus a marker only when longer, the other fields are small but not capped; never pruned automatically |
| `~/.local/state/stack/improve/lock` | `stack-improve` | `stack-improve` | permanent empty file; the lock lives only while a run holds it |
| `~/.local/state/stack/improve/work/<YYYY>-W<ww>/` | `stack-improve` | — | removed at the end of the run that created it; a leftover of an abnormal end is reported, never removed by a run |
| `~/.config/stack/improve.toml` | owner | `stack-improve` | owner-managed opt-in |

[`cli-config.md`](cli-config.md#file-locations) reserves the improve state directory and the `cycle/` directory;
core writes nothing in either.

## How a proposal reaches the owner

A change is one pull request on the target repository's `origin`, branch `improve/<YYYY>-W<ww>`, created with the
owner's own `gh` and `git` credentials after the Codex check found no HIGH finding; its body ends with the evidence
URLs. The owner reviews it, merges it as any other pull request there, and runs `make apply`. A change that could
not be published (`proposal:*`, `pushed-no-pr`, `publish-unknown`, `failed:*`) is a `warn` in the cycle job's
`last.json` and in the statusline (so is a published or `no-change` run with a finding, such as an unknown cost), with what the stamp could record: the patch, or the branch, OID, title and body
([`improve.md`](improve.md#stamp-file)). A failed stamp claim or a failed diff read leaves no patch.

## Decisions

- **Settled: one `stack run cycle` call per extension, in one job.** Core gives each call one 30-min deadline and
  kills only the direct child when it passes ([`extensions.md`](extensions.md#limits-and-failures)). One call per
  extension gives improve a stage of its own, so its own 29-min deadline fits (the model gets about 17 min); improve
  runs only after a valid, fresh observe; one job keeps one log and one `last.json`, and core needs no change. With
  both extensions in one call (`[stages].cycle`), improve would share 30 min with observe and core's deadline could
  kill it mid-publish, leaving its children; two jobs would lose the order (after sleep, improve can fire before
  observe). The cost: the job names its extensions, so `[stages].cycle` is unused by it, and the job merges the
  aggregates.
- **Settled: the job, not core, writes the summary.** The wrapper validates each aggregate and renames the merged
  result to `last.json`, so the previous valid result survives a failed run and core gains no output-file option
  for one caller. `shuymn/dotfiles` owns those files and their validation, freshness and display rules. Revisit if
  a reader outside `shuymn/dotfiles` needs the summary or `stack` gains its own scheduled runner; having
  `stack run cycle` write the files would be a public behaviour change for the owner to decide.
- **Settled: improve reads observe's evidence from `latest.json` with a freshness bound.** No protocol change, the
  owner can read the same file, and improve can run alone on a recent observation. The price is a versioned file
  schema between two extensions. Improve querying `gh` itself would duplicate the gh source and its rules; core
  passing earlier results in the request would make core interpret extension output.
- **Settled: stateless observation, one stamp for improvement.** Observe recomputes a fixed 7-day window on every
  run and keeps no watermark. Improve keeps one stamp per ISO week and one run lock; there are no attempt
  directories, journals or recovery states.
- **Settled: no per-run history beyond the job's `last.json`.** The live inputs (transcripts, the live skill files,
  the review ledgers, `gh`, the installed hook the replay runs) change, so no earlier observation is reproducible,
  and none is needed: each run reports its own window.
- **Settled: the extensions are Go in this module.** One pinned toolchain, CI on all three OSes, single binaries on
  `PATH` that core finds by name, and shared test helpers. The import boundary that keeps them out of `internal/`
  is a lint rule, not the compiler.

## Contract checks

| ID | Claim (EARS) | Tests |
|---|---|---|
| CYC-1 | On macOS and Linux, a child of observe or improve shall not leave processes of its group behind: at its timeout the whole group shall be killed, and after it exits the rest of its group shall be killed. | `extensions/observe.TestKillGroup`, `extensions/improve.TestKillGroup` |
| CYC-2 | Where Linux or Windows is the runtime, `stack run cycle` shall not fail because of the cycle extensions: core shall adopt observe's response on every OS; a disabled improve shall answer `pass` through the built CLI on every OS and start no tool; an enabled improve shall answer `pass` "improve runs on macOS and Linux" on Windows (an invalid `improve.toml` still warns before that check); an enabled improve's response shall be adopted by core on macOS and Linux. | `extensions/observe.TestProtocol`; `extensions/improve.TestProtocolDisabled`; `extensions/improve.TestNotConfigured` (subtest `windows`, which runs on macOS and Linux with the OS injected; no case combines it with an invalid `improve.toml`); `extensions/improve.TestProtocol` (skipped on Windows) |
