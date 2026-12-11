# Audit due

`stack-audit-due` (`extensions/auditdue`) is a `merged` stage extension and the default of `[stages].merged`. After
each merge `stack pr merge` verifies, it counts the merge per open kit and prints a due line when the kit is due an
audit. This doc covers its rule, its state file, the due line, what `shuymn/dotfiles` owns and the limits of the
signal. How the stage runs and where its output is printed is in [`merge.md`](merge.md#the-merged-stage-at-pr-merge);
the request and response are in [`extensions.md`](extensions.md).

## Behaviour

`stack-audit-due` is deterministic and makes no model or network call. It answers `pass`, or `warn` on its own errors,
and never `block`.

- **Silent without a kit.** A request with no `merge` field (a manual `stack run merged`) or with empty `kits` gets
  `pass` with an empty context; no file is read, created or changed.
- **State file** `<kit dir>/audit-due.json`, one per kit:
  `{"merges": <merges since the last due signal>, "state": "<kit state hash at the previous counted merge>", "oid": "<last counted merge OID>"}`.
  It is written to a temporary file in the kit dir and renamed over the old one, so on Unix a reader sees the whole
  old or the whole new file; other platforms do not guarantee an atomic rename.
- **Kit state hash:** SHA-256 over, for `NORTH.md` then `state.md`, the file name, NUL, its bytes or `absent`, NUL.
  Both files are the kit state the kit context shows and the steward reads, so editing either is a state update; a
  kit that keeps its essence in `NORTH.md` is judged the same way. A missing file created with exactly the bytes
  `absent` leaves the hash unchanged.
- **Per kit, in `kits` order, each on its own:** the hash and the state file are read first (a failure there is an
  error below, also for a retried merge), then:
  - When `merge.oid` equals the stored `oid`, nothing changes: a retry of the same merge does not count twice. Only
    the previous OID is remembered.
  - Otherwise `n` is the stored `merges` plus 1 and `h` the current hash. The kit is due when `n >= K` (reason
    `<n> merges since the last due signal`), or else when the state file existed and `h` equals its `state` (reason
    `merged without a state update since the previous merge`).
  - Due: write `{0, h, oid}` and add the kit's [due line](#the-due-line) with that reason. Not due: write
    `{n, h, oid}`.
  - The first merge of a kit (no state file) starts the count at 1 and is never due by the second reason; with
    `K = 1` it is due by the first.
- **K:** default 5. `~/.config/stack/audit-due.toml` sets it with `merges = <integer >= 1>`; other keys are ignored.
  An absent file or key means the default. An unknown home, an unreadable file, invalid TOML, or a `merges` that is
  not an integer of at least 1 (or is too large for the platform) gives a `warn` with one finding and the default.
- **Errors per kit:** a kit without a `dir` in the request, an unreadable `NORTH.md` or `state.md`, an unreadable
  state file, or a state file that cannot be written gives a `warn` with one finding naming the kit; the other kits
  are still processed and their due lines still printed. A state file that is not one JSON object with an integer
  `merges` of at least 0 and string `state` and `oid` (a corrupt file) is treated as absent: this merge counts as
  the kit's first. When the fresh file is written, the one finding says the corrupt file was replaced, so the next
  merge does not warn about it again; when the write fails, the finding is the write failure, the corrupt file
  stays, and the next merge warns again.
- **Response:** `context` holds one due line per due kit, in `kits` order, joined by LF, and is empty when none is
  due. Each finding is `{"kind","where","detail"}`. Any finding makes the status `warn`; the due lines stay in the
  context. A request that cannot be read or decoded gives a `warn` with one finding and no due line.
- **Process:** it reads one request from stdin, writes one response to stdout and exits 0; when the write returns an
  error it says so on stderr and exits 1. On Unix, a write to a closed pipe can end the process by SIGPIPE before
  that; core treats either as a failed extension.
- **Approximate counting, no lock.** One orchestrator per kit merges one PR at a time, the normal case. Two merges on
  one kit at the same time may read the same count, so the count may rise by one instead of two, and a due line may
  come late or twice; on Unix the file stays valid JSON (see the rename note above for other platforms).
- **Best effort.** The reset is written before core accepts the response; when the stage deadline passes, stdout is
  lost or core rejects the response after that, the count restarts without a line shown.
- **When a line is shown.** The rule above yields exactly one due line at the merge that reaches K, or that follows
  the previous counted merge without a state update, only while the kit's merges are processed one at a time, each
  state write succeeds, core accepts each response and the output reaches the caller. Without those conditions the next shown line can come later
  than K merges after the last one.
- **Replay.** A `--replay` fixture is sent as is, so a fixture that names a real kit's `dir` and a `merge` changes
  that kit's state: replay fixtures use a throwaway kit directory.

## The due line

```text
audit due (<reason>): run steward on kit <slug>
```

The line is the whole signal. Consumers match its text, so changing it is a breaking change. It means that, by the
rule above, the orchestration recorded in kit `<slug>` is due an audit now. It is advisory: `stack` starts nothing
on it. "steward" names the auditor of the owner's setup; which agent runs, with what request and what report,
belongs to that setup ([What `shuymn/dotfiles` owns](#what-shuymndotfiles-owns)). `stack pr merge` prints the line
after its `MERGED` line ([`merge.md`](merge.md#the-merged-stage-at-pr-merge)).

- **Which kit (live merge):** `<slug>` and the `dir` the extension counted come from one entry of the request's
  `kits`: a kit recorded in the merging session's kit list whose dir `<kit root>/<slug>` exists, under the
  `[kit].root` of the configuration that `stack pr merge` loaded, resolved as [`kits.md`](kits.md#kit) states.
- **How a consumer finds that dir:** it resolves the current configuration the same way, on the premise that
  `[kit].root` is not edited from the start of `pr merge` until the consumer has resolved the dir. It does not reuse
  a dir seen in earlier output (`kit open`, a compact restore), which may predate a root change, and never assumes
  the default root; when no dir can be established, it reports the slug as unresolved instead of guessing.
- **Replay:** with `stack run merged --replay`, the request is the fixture's, so the line's slug names the fixture's
  `kits` entry and its `dir`, not anything under the kit root.

## What `shuymn/dotfiles` owns

`stack` owns only the due line. How the owner's setup reacts to it (the auditor, its request, its report format and
when it is started) is specified in `shuymn/dotfiles`, in the hiden skill and `agents/steward.md`.

## Decisions

- **Settled: the stage is named `merged`.** It names the position (after the verified merge) the way `entry` and
  `outbound` do.
- **Settled: the state file lives in the kit dir.** The signal belongs to the kit, and the kit dir is already the
  place extensions see for kit state (`kits[].dir`).
- **Settled: K defaults to 5**, which the owner can change in `audit-due.toml`.
- **Settled: "kit state not updated" is judged by content hash, not mtime.** A hash compares what the steward cares
  about; mtime changes on saves without changes, on checkouts and syncs, and has filesystem-dependent resolution, so
  tests would need sleeps. The files are small, so hashing costs nothing measurable. Both `NORTH.md` and `state.md`
  are hashed because both are the kit state.
- **Settled: the comparison point is the previous counted merge.** The orchestrator updates the kit state after each
  merge, so two merges with no update between them are the drift signal. Comparing with the state at the last due
  signal was rejected: after one update the rule would stay silent for the rest of the K window, however many merges
  followed without an update. The consequence: one update after a due signal, then a merge without an update, is
  due at that merge although fewer than K merges passed.
- **Settled: counting is approximate.** A per-kit lock for an exact count was rejected: the line is advisory and one
  orchestrator per kit is the normal case. An OID history or a delivery acknowledgement was rejected too: the
  previous OID covers retries of the same merge, and a lost line costs one late audit.
- **Settled: the due line names no dir.** Its consumer matches the text, so adding the kit dir would break it, and
  it would put a local absolute path into merge output that may be pasted into public text. The consumer resolves
  the dir as [The due line](#the-due-line) states.

## Accepted limits

| Limit | Why it does not harm the purpose |
|---|---|
| The due line names a `shuymn/dotfiles` agent (steward) | it is matched text; its meaning is stated without depending on that agent |
| Two merges on one kit at the same time can show a due line one merge late or twice | the line is advisory, and one orchestrator per kit merges one PR at a time |
| A line lost after the reset was written (stage deadline, closed stdout, a rejected response) is not shown again | the count restarts; while merges are processed one at a time, each state write succeeds, core accepts each response and the output is written, the next due line comes at most K merges later |

## Manual check for AUD-6

Run it when kit-root resolution or the `merged` request changes: with `stack-audit-due`
installed and selected in `[stages].merged`, `[kit].root` set to a scratch dir, a fresh valid `STACK_SESSION_ID`
that no live session uses, set for every command, and a test slug `demo` absent from the default root (the home
`gh` is authenticated in may stay): run `stack kit open demo`, write `state.md`, then merge two scratch PRs with
distinct merge OIDs and no state change.
It passes when the second merge prints the line naming `demo`, `<scratch root>/demo/audit-due.json` holds the second
OID, and the default root has no `demo`.

## Contract checks

| ID | Claim (EARS) | Tests |
|---|---|---|
| AUD-1 | While the request has no `merge` field or `kits` is empty, `stack-audit-due` shall answer `pass` with an empty context and write nothing. | `extensions/auditdue.TestSilent` |
| AUD-2 | When K merges have been counted since the last due line, `stack-audit-due` shall print one due line and reset the count; K shall come from `audit-due.toml` or default to 5, and an invalid K shall give a `warn` and the default. | `extensions/auditdue.TestK` |
| AUD-3 | When a merge follows the previous counted merge with an unchanged kit state hash, `stack-audit-due` shall print one due line; the first merge of a kit shall not be due by this rule (with `K = 1` it is due by count, AUD-2). | `extensions/auditdue.TestStateUnchanged`, `extensions/auditdue.TestHash` (the hash input); not asserted: a retried merge whose kit state cannot be read, a `NORTH.md` or `state.md` created with the bytes `absent` |
| AUD-4 | If a kit's state file is corrupt or unwritable, `stack-audit-due` shall answer `warn` with one finding for that kit and still process the other kits; when the fresh state can be written, a corrupt file shall be replaced and the finding shall say so. | `extensions/auditdue.TestErrors` |
| AUD-5 | The context shall hold one due line `audit due (<reason>): run steward on kit <slug>` per due kit, in `kits` order. | `extensions/auditdue.TestK`, `extensions/auditdue.TestStateUnchanged` |
| AUD-6 | When a due line appears after a live merge, its `<slug>` shall name the kit whose dir `<kit root>/<slug>`, under the `[kit].root` that merge loaded, the extension counted. | `extensions/auditdue.TestK` (the line names the slug of the `kits` entry counted); `internal/cli.TestPrMergeMergedStage` (a `pr merge` request carries the session's kits, under the default root); `internal/cli.TestRequestKits` (`stack run`, default root); `internal/cli.TestRelativeKitRoot` (a relative root, through `kit open` and the compact restore only); `manual` ([Manual check for AUD-6](#manual-check-for-aud-6)) for the contract itself: no automated test gives `pr merge` a custom root |
| AUD-7 | `stack-audit-due` shall read one request from stdin and write one response to stdout. | `extensions/auditdue/cmd/stack-audit-due.TestRun` |
