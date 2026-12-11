# Pull request merge

`stack pr merge` merges a pull request only on the head SHA it checked, after every check of that SHA passed, and
then reads the result back. This doc covers its steps, `--auto`, the message checks it runs on `--subject` and
`--body`, the `merged` stage it runs after a verified merge, and its limits. The raw-merge deny that keeps it the
only merge path an agent session has is in [`guard.md`](guard.md#raw-merge); the stage protocol is in
[`extensions.md`](extensions.md); the default `merged` extension is in [`audit-due.md`](audit-due.md).

## Role

```text
stack pr merge <pr> <head-sha> [--merge|--squash|--rebase] [--delete-branch] [--subject S] [--body B] [--allow-no-checks] [--auto]
```

- It runs inside a checkout of the PR's repository, also from an agent worktree. Approval is the caller's duty:
  `pr merge` checks the PR, not who asks.
- It refuses on anything it cannot verify, so `gh pr merge` runs only when every step passed.
- `gh` and `git` find the repository from the working directory and ignore the repository-location variables a git
  hook exports ([`cli-config.md`](cli-config.md#repository-discovery)).
- **stdout** holds only the `MERGED <H> <merge-oid>` line and, after it, the results of the `merged` stage.
  **stderr** holds notes and refusal reasons, each line starting with `stack pr merge: `, the warn markers of the
  message checks, the extensions' stderr ([`extensions.md`](extensions.md#invocation)) and the output of
  `gh pr merge` and `.claude/merge-check`.

| Exit | Meaning |
|---|---|
| `0` | merged on the checked head (also when stdout cannot be written, and whatever the `merged` stage answered) |
| `1` | refused, not merged, or result unknown |
| `2` | invalid arguments or configuration, before any `gh` call ([`cli-config.md`](cli-config.md#failure-policy)) |

**Stop signals.** SIGINT and SIGTERM cancel the run instead of ending the process: the running child is killed, a
`gh pr merge` that already started is still read back, and with `--auto` auto-merge is disabled first. A stop
before the merge call refuses (exit 1). SIGPIPE is caught too, so a consumer that closed stdout or stderr cannot end
`pr merge` while auto-merge may be enabled: writes there fail and the cleanup still runs. Only `pr merge` catches
these signals; every other command keeps the default exit on signal.

**Time limits.** Each `git` call and each `gh` call other than `gh pr merge` is bounded at 2 min, `gh pr merge` at
5 min and `.claude/merge-check` at 30 min. A call of steps 2–8 that times out, exits non-zero, holds a pipe open past the
pipe-reaping allowance, overflows the output cap of [`cli-config.md`](cli-config.md#executables) or prints JSON that
does not decode (or is followed by anything but white space) fails its step, which refuses. Only `gh pr merge` and
`gh pr merge --disable-auto` are judged by a read-back instead of their exit code.

## Steps

1. **Arguments** (exit 2): `<pr>` is decimal; `<head-sha>` is 7–40 lower-case hex; `GH_REPO` is unset; at most one
   method flag. Then `config.toml` is loaded and validated once, with or without message flags, and supplies
   `[merge].message_checks` and `[stages].merged`; a broken file or an invalid name in either list exits 2 before any
   `gh` call ([`cli-config.md`](cli-config.md#failure-policy)).
2. **Top level:** `git rev-parse --show-toplevel`. A `git` that cannot run, or one that prints nothing or exits
   non-zero (for example started in the `.git` directory), refuses before any `gh` call. `gh` runs in this top level
   from here on. Then the [message checks](#message-checks) run when `--subject` or `--body` is given.
3. **PR state:** `gh pr view <pr> --json headRefOid,baseRefName,state,isDraft,mergeable`, read up to 5 times 3 s
   apart while `mergeable` is `UNKNOWN`. `headRefOid` must be a full SHA that starts with `<head-sha>`, the PR
   `OPEN`, not a draft and `MERGEABLE`. From here on the full `headRefOid` (`H`) is the checked SHA.
4. **Method:** the one given, or the single one
   `gh repo view --json nameWithOwner,mergeCommitAllowed,squashMergeAllowed,rebaseMergeAllowed` allows; with none
   or several allowed and none given, it refuses.
5. **Fixups:** unless the method is squash, no commit headline in `gh pr view <pr> --json commits` starts with
   `fixup! `, `amend! ` or `squash! `.
6. **Merge check:** `<top level>/.claude/merge-check <pr> <H>`, found by the executable lookup of
   [`cli-config.md`](cli-config.md#executables). Absent: continue. Present but not runnable on this OS (a
   non-executable file on Unix, a directory), exiting non-zero, timing out or leaving its output open after it
   exits: refuse. Its stdout and stderr go to `pr merge`'s stderr.
7. **Merge queue:** the base must not merge through a merge queue (`gh api graphql` `isMergeQueueEnabled` is
   `false`); an unreadable answer refuses.
8. **Checks of `H`**, read last, right before the merge, so a rerun during the earlier steps is seen: one
   `gh api graphql` query of `H`'s `statusCheckRollup` contexts (check runs and commit statuses), paged to the end.
   The answer must name `H`. Every check run must be `COMPLETED` with conclusion `SUCCESS`, `NEUTRAL` or `SKIPPED`,
   and every commit status `SUCCESS`. A confirmed empty set (commit found, rollup `null` or `totalCount` 0) refuses
   unless `--allow-no-checks` is given; any query error, a page that names another commit or another total, or
   fewer checks than the total refuses.
9. **Merge:** `gh pr merge <pr> --<method> --match-head-commit H [--delete-branch] [--subject=S] [--body=B]`; GitHub
   rejects the merge when the head moved after step 8. Then, whatever its exit code, `pr merge` reads back
   `gh pr view <pr> --json state,headRefOid,mergeCommit` on a 30 s deadline of its own, also after a stop signal:
   - `MERGED`, `headRefOid` equal to `H` and a merge OID that is a full SHA (40 or 64 lower-case hex): stdout
     `MERGED <H> <merge-oid>`, exit 0. When `gh pr merge` did not exit cleanly (for example the branch deletion
     failed after the merge), stderr adds a note ending `do not retry`.
   - `OPEN`: exit 1, not merged.
   - A failed read-back or any other answer (another head, `CLOSED`, a missing or short merge OID): exit 1 with
     `result unknown for PR <pr> — check the PR before retrying`, never an invitation to retry.
10. With `--auto`, step 9 is replaced by [`--auto`](#--auto).

When writing the `MERGED` line to stdout fails, it goes to stderr as
`stack pr merge: MERGED <H> <merge-oid> (writing stdout failed: <error>)` and the run still exits 0.

## `--auto`

For repositories whose rules let GitHub merge only after merge intent, for example a required status that an
automerge gate posts on `auto_merge_enabled`. No admin bypass is used.

- Steps 1–8 run unchanged; step 3 also reads `autoMergeRequest` and refuses a PR whose auto-merge is already
  enabled (the cleanup below disables auto-merge, so it must never meet a request this run did not make). A missing
  or unexpected `autoMergeRequest` is unreadable and refuses.
- Submission: `gh pr merge <pr> --<method> --auto --match-head-commit H …`. `gh` either merges at once (merge state
  `CLEAN`, `HAS_HOOKS` or `UNSTABLE`) or enables auto-merge, both with `expectedHeadOid: H`, so GitHub rejects a
  submission when the head is no longer `H`. A `gh` that never started exits 1 as not merged, with nothing to read
  back or disable. Outside `pr merge`, the raw-merge rule denies `gh pr merge --auto` and
  `enablePullRequestAutoMerge` ([`guard.md`](guard.md#raw-merge)).
- **Wait:** the read-back, not `gh`'s exit code, decides. Every read fetches `state`, `headRefOid`, `mergeCommit`
  and `autoMergeRequest` (an explicit `null` is no request; a missing field is unreadable). The first read follows
  `gh` immediately, whatever its exit code and also after a stop signal; then one read every 20 s. One deadline of
  15 min, starting when `gh` returns, bounds the wait and every read in it; an unreadable or malformed read is
  retried within it. stderr says `stack pr merge: waiting up to 15m0s for GitHub to merge PR <pr> on <H>` once,
  at the first read that finds the PR still open on `H` with auto-merge enabled.
- `MERGED` on `H` with a full merge OID: `MERGED <H> <merge-oid>`, exit 0, with the step 9 note when `gh` did not
  exit cleanly. `MERGED` on another full head: exit 1 naming both SHAs (inspect the PR; a merge cannot be undone).
- **Stop conditions**, checked after each read that is not a merge: `gh` exited non-zero or timed out; `OPEN` on
  `H` with no `autoMergeRequest` (nothing will merge it); `OPEN` on another full head; `CLOSED`; the 15 min deadline;
  a stop signal. Each stop runs `gh pr merge <pr> --disable-auto` on a fresh 30 s deadline, then one more read-back
  on its own 30 s deadline, whatever the disable returned. That read decides:
  - `MERGED` is judged as above, so a merge found after the deadline succeeds and runs the `merged` stage;
  - `OPEN` with no `autoMergeRequest`: exit 1 `not merged; auto-merge disabled`, unless an earlier read showed
    `MERGED` on `H` without a usable merge OID;
  - anything else, including a failed read: exit 1
    `result unknown for PR <pr> — auto-merge may still be enabled; check the PR before retrying`.
- `--delete-branch` acts only when `gh` merges at once; after a deferred merge the branch is left to the
  repository's auto-delete setting.
- There is no lock: callers must not run concurrent `--auto` attempts on the same PR.

## Message checks

`[merge].message_checks` (core configuration, default `[]`) lists the outbound extensions the owner requires for a
merge message. It is separate from `[stages].outbound`, the selection for push hooks, CI and skills, which
`pr merge` never reads.

- **When:** `--subject` or `--body` is given (an empty value included) and the list is not empty. With the default
  `[]`, or without a message flag, nothing runs.
- **How:** after step 2 and before the first `gh` call, `pr merge` runs the listed extensions in list order as one
  `outbound` stage run under its 120 s deadline, which starts after the names are looked up and is shared by the
  listed extensions. The request is the `outbound` request of [`extensions.md`](extensions.md#request): `repo` is
  the top level of step 2, `title` and `body` are `--subject` and `--body` (`""` for one not given), `range` and `branch` are `""`.
- **Every listed extension is required.** `pr merge` exits 1 before any `gh` call, with one stderr line per listed
  position that did not pass, in list order (a name listed twice is judged at each position):
  - a `block`: `stack pr merge: outbound blocked: <name>: <context>`, the context trimmed;
  - an extension that could not answer: `stack pr merge: outbound could not check the message: <name>: <reason>`.
    That covers missing (`not installed (stack-<name> not found on PATH)`), not runnable, failing to start, timed
    out, left unstarted at the deadline, and invalid or oversized output.
- A valid `pass` or `warn` from every listed extension continues; each `warn` prints its marker
  `[extension <name>: warn: <reason>]` to stderr, also when another listed extension refuses the merge.
- **Private terms.** Core reads no private terms; only a message check that uses them does. A broken private-terms
  file therefore never refuses a merge without message flags; with message flags, `stack-public` answers `block` on
  an unreadable file ([`public-check.md`](public-check.md#private-terms)), which refuses.

The owner's configuration lists `public`, so every merge message gets the local-path and private-term check of
[`public-check.md`](public-check.md).

## The `merged` stage at `pr merge`

**Success point.** The stage runs only after a read-back shows `MERGED` on `H` with a full merge OID: the read-back
of step 9, and with `--auto` any read of the wait or the final read-back after a stop. There `pr merge` writes the
`MERGED` line first, then the note of a `gh pr merge` that did not exit cleanly, then runs `[stages].merged`, unless
the run was cancelled by a stop signal (the owner asked to stop; the merge stands and `merged` is not run). A stop by
the `--auto` deadline is not a cancel. Refusals and "result unknown" outcomes never run `merged`.

**Request.** It reuses what `pr merge` verified, with no further `git` or `gh` call: `repo` is the top level of
step 2, `merge` is `{"pr":<pr>,"head":"<H>","oid":"<merge-oid>"}`, and `kits` is read as
[`extensions.md`](extensions.md#request) states.

**Nothing to run.** `pr merge` first looks up the selected names on `PATH`.

- When the selection is empty or every name is missing, it does nothing more: no `.kits` read, no stage run, and
  stdout, stderr and the exit code are those of a run without the stage.
- When a name is found but not runnable (no execute permission, a lookup error) and no name is runnable, it prints
  each such name's `warn` marker after the `MERGED` line, reads no `.kits` and exits 0.

**Window.** Otherwise the stage's window opens once the lookup is done and ends 10 s later:

- The runner's deadline is that end less the pipe-reaping allowance (2 s), so an extension that runs to its
  deadline and leaves a pipe open to a grandchild is reaped about at the end, later by the operating system's kill
  and wait latency.
- The `.kits` read waits for the session's lock until the earlier of 1 s and the runner's deadline; when the runner's
  deadline has passed before the read or during it, no extension starts. A single lock attempt's own file I/O, the
  synchronous read of the list and the kit-dir checks after it are not interrupted.
- An extension not started by the runner's deadline is left unstarted with a `warn` result
  (`not started: stage deadline of 10s exceeded`).
- The 10 s bounds the stage's deadlines, not the completion of its synchronous file I/O. It assumes that the caller
  reads `pr merge`'s stdout and stderr and that the session's `.kits` file is a regular file.

**Output.** After the stage returns, for each result that is not `pass` or has a non-empty context, `pr merge`
prints to stdout, after the `MERGED` line, the marker `[extension <name>: warn: <reason>]` when it warned (a `block`
is demoted to `warn` at this stage, [`extensions.md`](extensions.md#stages)), then its trimmed context. Printing
follows the window and is not counted in it. The exit code is 0 whatever the results, also when stdout is closed and
those writes fail.

**`stack run merged`** prepares its request (Git discovery, up to 30 s per Git call) before the 10 s start, as every
`stack run` stage does, and sends no `merge` field.

## Decisions

- **Settled: no caller policy.** `pr merge` checks the PR, its head and its checks, not who asks: it keeps no
  owner-only merge list, which the safety policy of [`architecture.md`](../architecture.md) drops, and does not
  refuse in agent worktrees. A repository states what its merges need in its own rules and `.claude/merge-check`.
- **Settled: one GraphQL checks query pinned to `H`.** `gh pr checks` reads whatever head the PR has at that moment
  and returns no SHA; the REST check-runs and statuses endpoints need two paginated calls. One query names `H` and
  covers check runs and commit statuses.
- **Settled: a placed `.claude/merge-check` is required.** A check that cannot run refuses instead of being skipped.
- **Settled: the read-back decides, never `gh`'s exit code.** A merge can succeed while `gh` fails later (branch
  deletion) or is killed; a result the read-back cannot confirm tells the caller to look at the PR, never to retry.
- **Settled: `--auto` exists** for repositories that require merge intent, where the owner cannot approve their own
  PR and the required gate status appears only once auto-merge is enabled.
- **Settled: message checks are a separate, required list.** Gating the merge with `[stages].outbound` was rejected:
  that selection skips missing extensions and holds optional ones such as `jev-semantic`, so making each required at
  `pr merge` would refuse every merge message until all are installed, and dropping them from the default would
  silence them for `stack run outbound`. Running `stack-public` directly from `pr merge` was rejected: the core
  would know a named extension. Dropping the check and leaving callers to run `stack-public` first was rejected: a
  forgotten call would publish the message unchecked.
- **Settled: `message_checks` defaults to `[]`.** With no extension installed, a default of `["public"]` would refuse
  every merge message; the checked merge works with nothing installed, and the owner opts in through the
  configuration.
- **Settled: a listed check that cannot answer refuses.** Treating it as `warn`, as `stack run outbound` does, would
  let an irreversible merge publish the message unchecked.
- **Settled: the `merged` stage never changes the exit code.** The merge is irreversible; its observers report, and
  a cancel skips them because the owner asked to stop.

## Accepted gaps

| Gap | Why it is accepted |
|---|---|
| While auto-merge is active, GitHub can merge a later head that a writer pushed; GitHub disables auto-merge only on a push by a user without write access, and the gate re-evaluates the new head | only the owner, their agents and their bots push to the owner's PR branches; the first read that sees a moved head triggers a disable, and a merge of any other head is reported as a failure |
| Step 8 is a snapshot of the contexts already on `H`; GitHub enforces the required contexts at merge time | when a gate run already posted failure on `H`, rerun the failed CI and the gate for `H` (or push a new head) before retrying |
| On Windows, cancellation is tested by cancelling the run's context; delivery of a console Ctrl+C is not claimed | what happens after the cancel (the child killed, the read-back, the disable) is tested on every OS; how a console delivers Ctrl+C is the operating system's |
| A merge outside `pr merge` (the GitHub UI, another machine, a `gh` alias outside the guard's static scope) does not fire `merged` | the stage observes the agent's own work ([`extensions.md`](extensions.md#stages)) |

## Contract checks

| ID | Claim (EARS) | Tests |
|---|---|---|
| MRG-1 | If any pre-merge step fails, then `pr merge` shall not invoke `gh pr merge`; a checks answer for a commit other than `H` shall refuse, and a confirmed empty set shall be told apart from a query error. | `internal/merge.TestRefusals`, `internal/merge.TestInvalidArguments` and `internal/cli.TestPrMerge` (step 1, exit 2), `internal/github.TestCommitChecksPaging` (inconsistent pages) |
| MRG-2 | On success `pr merge` shall merge the full checked SHA with the chosen method, query the checks of `H`, and print `MERGED <H> <merge-oid>`. | `internal/merge.TestMerge` |
| MRG-3 | `pr merge` shall treat an absent `.claude/merge-check` as passing, and one that is not runnable or exits non-zero as a refusal. | `internal/merge.TestMergeCheck` |
| MRG-4 | Whatever `gh pr merge` exits with, `pr merge` shall read back and report merged only for `MERGED` on `H` with a full merge OID; a merge after a non-zero exit shall exit 0 with a stderr note, and an empty or non-SHA merge OID shall exit 1; when stdout cannot be written, the `MERGED` line shall go to stderr and the run exit 0. | `internal/merge.TestReadback`, `internal/merge.TestStopDuringMerge` (a stop during the merge call still reads back), `internal/merge.TestMergedWithBrokenStdout` (the line goes to stderr) |
| MRG-5 | When `--auto` is given, `pr merge` shall send `--auto --match-head-commit <H>` only after steps 1–8 pass and no auto-merge request is active, report success only for a read-back of `MERGED` on `H` with a full merge OID, and on every stop condition attempt to disable auto-merge and decide by a final read-back. | `internal/merge.TestAuto` |
| MRG-6 | When `pr merge` verifies a merge, it shall write the `MERGED` line before starting `merged`, print each result's warn marker and context after it, and exit 0 whatever the results; the runner's deadline shall be the window's 10 s end less the pipe-reaping allowance, and no extension shall start after it. | `internal/merge.TestMergedStage`, `internal/merge.TestMergedStageDeadline` (the reaping bound in a window widened to 20 s for a loaded machine), `internal/merge.TestMergedStageRunnerDeadline`, `internal/cli.TestPrMergeMergedStage` |
| MRG-7 | If `pr merge` refuses or cannot confirm the merge, or is cancelled before its success point, it shall not run `merged`. | `internal/merge.TestMergedStageNotRun` |
| MRG-8 | When no `merged` extension is runnable, `pr merge` shall read no `.kits` and its output and exit code shall be those of a run without the stage; a found but not runnable name shall add only its `warn` marker after the `MERGED` line. | `internal/merge.TestMergedNoExtension`, `internal/cli.TestPrMergeMergedStage` (with the `.kits` lock held) |
| MRG-9 | When `--subject` or `--body` is given and `[merge].message_checks` is not empty, `pr merge` shall run the listed extensions at `outbound` before any `gh` call and refuse unless each answered without `block` or error; it shall validate `config.toml` before any `gh` call in every case. | `internal/merge.TestOutboundMessage`, `internal/merge.TestOutboundMessageRequest`, `internal/merge.TestOutboundMessageRepeatedName`, `internal/merge.TestOutboundMessageDeadline`, `internal/cli.TestPRMergeConfig` |
