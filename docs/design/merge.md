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
- Once its arguments are parsed (`--help` prints the usage and exits 0), **stdout** holds only the
  `MERGED <H> <merge-oid>` line and, after it, the results of the `merged` stage. **stderr** holds:
  - its notes and refusal reasons, each starting with `stack pr merge: ` (a multi-line `block` context continues on
    the following lines without the prefix);
  - configuration warnings and kit-list notes, starting with `stack: `;
  - the warn markers of the message checks and the extensions' stderr
    ([`extensions.md`](extensions.md#invocation));
  - the output of `gh pr merge` and `.claude/merge-check`.

| Exit | Meaning |
|---|---|
| `0` | merged on the checked head (also when stdout cannot be written, and whatever the `merged` stage answered); or `--help` |
| `1` | refused, not merged, or result unknown |
| `2` | invalid arguments or configuration, before any `gh` call ([`cli-config.md`](cli-config.md#failure-policy)) |

**Stop signals.** SIGINT and SIGTERM cancel the run instead of ending the process: the running child is killed.
A stop that makes any step of 2–8 fail refuses (exit 1), with no merge call and no read-back; a step that
completes despite the stop does not end the run, and a later step can still fail on the stop. Only when every step
of 2–8 passes does the run reach the merge call, which then does not start, and the direct path still reads the PR
back (step 9). A stop at the merge
call still reads the PR back (step 9); with `--auto`
it reads back first and disables auto-merge only when that read leaves the outcome open
([`--auto`](#--auto)). SIGPIPE is caught too, so a consumer that closed stdout or stderr cannot end
`pr merge` while auto-merge may be enabled: writes there fail and the cleanup still runs. Only `pr merge` catches
these signals; every other command keeps the default exit on signal.

**Time limits and failures**, per subprocess:

- **`gh` calls that read** (steps 3–8 and every read-back): bounded at 2 min each, and by a shorter deadline where
  one applies (the read-backs' 30 s, the `--auto` wait). One that cannot start, times out, exits non-zero, holds a
  pipe open past the pipe-reaping allowance, overflows the 1 MiB stdout cap of
  [`cli-config.md`](cli-config.md#executables) (captured stderr has its own cap and never fails a read), or prints
  JSON that does not decode or is followed by anything but
  white space is an error: in steps 3–8 its step refuses.
- **`git rev-parse --show-toplevel`** (step 2): bounded at 2 min; one that cannot start, times out, or holds a pipe
  open or overflows refuses, and a non-zero exit means "not inside a checkout".
- **`.claude/merge-check`** (step 6): bounded at 30 min; see step 6 for what refuses. Its stdout is not checked
  against the output cap, so a passing check whose stdout is cut at 1 MiB still passes.
- **`gh pr merge`** (5 min) and **`gh pr merge --disable-auto`** (30 s, run only in the `--auto` cleanup) are judged
  by the read-back after them, not by their exit code.
- **Message checks** follow the extension protocol: a valid response counts whatever the exit code
  ([`extensions.md`](extensions.md#response)).

## Steps

1. **Arguments** (exit 2): `<pr>` is decimal and fits the platform's `int`; `<head-sha>` is 7–40 lower-case hex;
   `GH_REPO` is empty; at most one method flag. Then `config.toml` is loaded and validated once, with or without message flags, and supplies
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
   non-executable file on Unix, a directory), failing to start, exiting non-zero, timing out, leaving its output
   open after it exits, or a failure to forward its stderr: refuse. Its stdout and stderr go to `pr merge`'s
   stderr.
7. **Merge queue:** the base must not merge through a merge queue (`gh api graphql` `isMergeQueueEnabled` is
   `false`); an unreadable answer refuses. This is read once; a base change after it is not rechecked
   ([Accepted gaps](#accepted-gaps)).
8. **Checks of `H`**, read last, right before the merge, so a rerun during the earlier steps is seen: one
   `gh api graphql` query of `H`'s `statusCheckRollup` contexts (check runs and commit statuses), paged to the end.
   The answer must name `H`. Every check run must be `COMPLETED` with conclusion `SUCCESS`, `NEUTRAL` or `SKIPPED`,
   and every commit status `SUCCESS`. A confirmed empty set (commit found, rollup `null` or absent, or `totalCount`
   0) refuses unless `--allow-no-checks` is given. Paging reads at most 100 pages of 100; more refuses, and so does
   any query error, a page that names another commit or another total, a cursor that does not advance, a node of an
   unknown kind, or a count of checks read that differs from the total.
9. **Merge:** `gh pr merge <pr> --<method> --match-head-commit H [--delete-branch] [--subject=S] [--body=B]`; GitHub
   rejects the merge when the head moved after step 8. Then, whatever its exit code, also when it failed to start,
   `pr merge` reads back `gh pr view <pr> --json state,headRefOid,mergeCommit` on a 30 s deadline of its own, also
   after a stop signal. The read-back is a snapshot, and it alone decides (so a merge of `H` by someone else that it
   finds is reported as merged):
   - `MERGED`, `headRefOid` equal to `H` and a merge OID that is a full SHA (40 or 64 lower-case hex): stdout
     `MERGED <H> <merge-oid>`, exit 0. When `gh pr merge` did not exit cleanly (for example the branch deletion
     failed after the merge), stderr adds a note ending `do not retry`.
   - `OPEN`: exit 1, not merged at the time of the read-back.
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
  and `autoMergeRequest` (an explicit `null` is no request; a missing field is unreadable). The clocks:
  - one wait deadline of 15 min starts when `gh` returns;
  - the first read follows `gh` at once, whatever its exit code; when a stop signal has already arrived, that read
    gets at most 30 s of its own;
  - every other read is bounded by the earlier of 2 min and the wait deadline;
  - after a read that leaves the outcome open and meets no stop condition, the next read starts after a delay of
    20 s, capped by the time left; when the wait deadline has passed by then, no further read runs and the stop
    follows.

  An unreadable or malformed read is retried within the wait only when no stop condition applies (after a failed
  submission, for example, it goes straight to the cleanup). stderr says `stack pr merge: waiting up to 15m0s for GitHub to merge PR <pr> on <H>` once,
  at the first read that finds the PR still open on `H` with auto-merge enabled.
- Any read, the first included, ends the run at once when it shows `MERGED`: on `H` with a full merge OID,
  `MERGED <H> <merge-oid>`, exit 0, with the step 9 note when `gh` did not exit cleanly; on another full head,
  exit 1 naming both SHAs (inspect the PR; a merge cannot be undone). Neither disables anything.
- **Stop conditions**, checked after each read that is not such a merge: `gh` exited non-zero or timed out; `OPEN`
  on `H` with no `autoMergeRequest` (nothing will merge it); `OPEN` on another full head; `CLOSED`; a stop signal;
  and, before the next read, the 15 min deadline or a stop signal. Each stop runs `gh pr merge <pr> --disable-auto`
  on a fresh 30 s deadline, then one more read-back on its own 30 s deadline, whatever the disable returned. That
  read decides:
  - `MERGED` is judged as above, so a merge found after the deadline succeeds and runs the `merged` stage;
  - `OPEN` with no `autoMergeRequest`: exit 1 `not merged; auto-merge disabled`, unless a read that kept the wait
    going (not one that met a stop condition) showed `MERGED` on `H` without a usable merge OID;
  - anything else, including a failed read: exit 1
    `result unknown for PR <pr> — auto-merge may still be enabled; check the PR before retrying`.
- `--delete-branch` acts only when `gh` merges at once; after a deferred merge the branch is left to the
  repository's auto-delete setting.
- There is no lock: callers must not run concurrent `--auto` attempts on the same PR.

## Message checks

`[merge].message_checks` (core configuration, default `[]`) lists the outbound extensions the owner requires for a
merge message. It is separate from the outbound selection `[stages].outbound`, used by push hooks, CI and skills,
which `pr merge` never reads.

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
prints to stdout, after the `MERGED` line:

- the marker `[extension <name>: warn: <reason>]` when it warned: `<reason>` is the failure core recorded, or `warn`
  for a valid `warn` response, and a `block` is demoted to `warn` at this stage
  ([`extensions.md`](extensions.md#stages));
- then its context, trimmed, when not empty.

Findings are not printed. Printing follows the window and is not counted in it. The exit code is 0 whatever the results, also when stdout is closed and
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
- **Settled: message checks are a separate, required list.** Gating the merge with the outbound selection was rejected:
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
| Step 7 reads the merge-queue setting once and the base is not rechecked: a PR retargeted to a base with a merge queue after step 7 can be queued by `gh pr merge`, and a read-back that comes before the queued merge completes shows `OPEN` (exit 1, `merged` not run) although GitHub may merge it later | a retarget in the short span between step 7 and the merge call is rare; exit 1 means "not merged at the read-back", and a caller should inspect the PR before retrying (this exit prints no such advice) |
| Step 8 is a snapshot of the contexts already on `H`; GitHub enforces the required contexts at merge time | when a gate run already posted failure on `H`, rerun the failed CI and the gate for `H` (or push a new head) before retrying |
| On Windows, cancellation is tested by cancelling the run's context; delivery of a console Ctrl+C is not claimed | what happens after the cancel (the child killed, the read-back, the disable) is tested on every OS; how a console delivers Ctrl+C is the operating system's |
| A merge outside `pr merge` (the GitHub UI, another machine, a `gh` alias outside the guard's static scope) does not fire `merged` | the stage observes the agent's own work ([`extensions.md`](extensions.md#stages)) |

## Contract checks

| ID | Claim (EARS) | Tests |
|---|---|---|
| MRG-1 | If any pre-merge step fails, then `pr merge` shall not invoke `gh pr merge`; a checks answer for a commit other than `H` shall refuse, and a confirmed empty set shall be told apart from a query error. | `internal/merge.TestRefusals`, `internal/merge.TestInvalidArguments` and `internal/cli.TestPrMerge` (step 1, exit 2), `internal/merge.TestMergeCheck` (step 6), `internal/cli.TestPRMergeConfig` (configuration and message checks), `internal/github.TestCommitChecksPaging` (a cursor that does not advance, a changing total, an unknown node kind); not asserted: the 100-page ceiling, an absent rollup, a merge check whose stdout overflows the cap |
| MRG-2 | On success `pr merge` shall merge the full checked SHA with the chosen method, query the checks of `H`, and print `MERGED <H> <merge-oid>`. | `internal/merge.TestMerge` |
| MRG-3 | `pr merge` shall treat an absent `.claude/merge-check` as passing, and one that is not runnable or exits non-zero as a refusal. | `internal/merge.TestMergeCheck` |
| MRG-4 | On the direct path (without `--auto`), whatever `gh pr merge` exits with, `pr merge` shall read back and report merged only for `MERGED` on `H` with a full merge OID; a merge after a non-zero exit shall exit 0 with a stderr note, and an empty or non-SHA merge OID shall exit 1; when stdout cannot be written, the `MERGED` line shall go to stderr and the run exit 0. | `internal/merge.TestReadback`, `internal/merge.TestStopDuringMerge` (a stop during the merge call still reads back), `internal/merge.TestMergedWithBrokenStdout` (the line goes to stderr); not asserted: a merge call that fails to start |
| MRG-5 | When `--auto` is given, `pr merge` shall send `--auto --match-head-commit <H>` only after steps 1–8 pass and no auto-merge request is active, report success only for a read-back of `MERGED` on `H` with a full merge OID, and on every stop condition met while the outcome is open attempt to disable auto-merge and decide by a final read-back. | `internal/merge.TestAuto` (the order of reads, disable and final read, and the 20 s waits); not asserted: the 2 min and 30 s per-read bounds, a first read showing `MERGED` without a usable OID together with a stop condition |
| MRG-6 | When `pr merge` verifies a merge, it shall write the `MERGED` line before starting `merged`, print each result's warn marker and context after it, and exit 0 whatever the results; the runner's deadline shall be the window's 10 s end less the pipe-reaping allowance, and no extension shall start after it. | `internal/merge.TestMergedStage`, `internal/merge.TestMergedStageDeadline`, `internal/merge.TestMergedStageRunnerDeadline`, `internal/cli.TestPrMergeMergedStage` |
| MRG-7 | If `pr merge` refuses or cannot confirm the merge, or is cancelled before its success point, it shall not run `merged`. | `internal/merge.TestMergedStageNotRun` |
| MRG-8 | When no `merged` extension is runnable, `pr merge` shall read no `.kits` and its output and exit code shall be those of a run without the stage; a found but not runnable name shall add only its `warn` marker after the `MERGED` line. | `internal/merge.TestMergedNoExtension`, `internal/cli.TestPrMergeMergedStage` (with the `.kits` lock held) |
| MRG-9 | When `--subject` or `--body` is given and `[merge].message_checks` is not empty, `pr merge` shall run the listed extensions at `outbound` before any `gh` call and refuse unless each answered without `block` or error; it shall validate `config.toml` before any `gh` call in every case. | `internal/merge.TestOutboundMessage`, `internal/merge.TestOutboundMessageRequest`, `internal/merge.TestOutboundMessageRepeatedName`, `internal/merge.TestOutboundMessageDeadline`, `internal/cli.TestPRMergeConfig`, `internal/cli.TestPrMergeMergedStage` (an invalid name before any `gh` call); the refusal cases assert no `gh` call, but no test logs passing checks against the first `gh` call |
