# Observe

`stack-observe` (`extensions/observe`) is a `cycle` extension. On every run it recomputes a fixed 7-day window of
evidence about the agent setup from local transcripts, T3 Code, Codex sessions, the review ledgers and GitHub,
replays recorded guard decisions through the installed hooks, writes the result to
`~/.local/state/stack/observe/latest.json` and answers with a digest. It leaves every source record unchanged, and
`latest.json` is its only persistent output (written through a temporary file beside it) (a T3 read can still create SQLite's side files,
[Decisions](#decisions)). The rules it shares with improve (request, children, deadlines, platforms) are in
[`cycle.md`](cycle.md#shared-extension-rules).

## Input, window and deadline

- **Input:** the request's `stage` only.
- **Window:** `[since, until) = [now − 7 d, now)` in UTC, `until` being the start time cut to the second. Review
  ledger days are local days ([Sources](#sources)).
- **Deadline:** an absolute deadline on a monotonic clock 5 min after start, the last 20 s reserved for writing
  `latest.json` and the response. A source not finished when the deadline minus the reserve passes is
  `status: "timeout"`, and the response is then `warn`. A source stops at its next cancellation check (between
  files, lines or calls; a running child is killed at once), so a synchronous file read already in progress
  finishes first and can use up part or all of the reserve. Each `gh` and `sqlite3` call has a 60 s timeout and each
  `git` call 10 s, all cut to the deadline; the replay uses whatever time is left.

## Sources

The sources run in this order: `transcripts`, `t3`, `codex`, `ledgers`, `gh`, then the [gh version](#gh-version)
check, then `replay`. Each is independent: a failure marks that source, and the others still run. A source records
a status (`ok`, `fail`, `timeout` or `off`), file and record counts, and an error summary.

| Source | Reads | Status |
|---|---|---|
| `transcripts` | `~/.claude/projects/*/*.jsonl` and `…/subagents/**/*.jsonl` (links below the root are not followed) that are regular files with mtime ≥ `since`, with no upper bound: a file appended during the scan keeps its in-window records. Only complete lines, each at most 16 MiB (a longer line is skipped and counted); a malformed line is skipped. A record counts only when its own `timestamp` is in the window. | `ok`; `fail` when any file is unreadable (the first five listed by their path under the root) or the root is not a directory; `off` when the directory is absent |
| `t3` | the T3 Code state database under `~/.t3`, through `sqlite3 -readonly -json <database> <query>`, with the window bounds formatted by observe | `off` when `~/.t3` does not exist; `fail` when the database is missing, unreadable or not a regular file, or `sqlite3` is missing, exits non-zero, writes a diagnostic on stderr at exit 0, or prints output that is not a JSON array; empty output at exit 0 is no rows, not a failure |
| `codex` | `~/.codex/sessions/**/rollout-*.jsonl` with mtime ≥ `since`, first line only (read up to about 16 MiB); a session that started in the window adds one to its cwd's weight | `ok`, `fail`, `off` when absent |
| `ledgers` | `~/.claude/review-ledgers/*.md`, each non-empty line a record (rules below) | `ok`, `fail`, `off` when absent |
| `gh` | `gh auth status`; then for the 10 repositories with the highest cwd weight: `gh repo view`, merged pull requests (`--search merged:>=<since date> --limit 200`) and failed runs of the default branch (`--created >=<since date> --limit 100`; `main` when `gh repo view` names no default branch) | `ok`; `fail` when `gh` is missing or at the first error of a repository call (non-zero exit, or empty or wrongly shaped JSON), keeping the items of the repositories read before it and recording `repos_read`. A failing `gh auth status` within the deadline only adds the finding `gh-auth`: the repository calls still run and the source can stay `ok` |
| `replay` | [Replay of PreToolUse decisions](#replay-of-pretooluse-decisions) | `ok`, `fail`, `timeout` (any record cut by the deadline), `off` when `stack` is not on `PATH` |

**cwd weights.** Each transcript scanned adds one to the weight of the first `cwd` among the records it parses
(user records and assistant records with a tool call; a text-only assistant record is skipped unread); each Codex session
started in the window adds one to its own. A cwd counts for the repository named by its `remote.origin.url` when
that is a `github.com` URL.

**Review ledgers.** Each line is checked on its own:

- A line is dated when it is a bullet matching `^\s*-\s*(\d{4}-\d{2}-\d{2})\b`, or a Markdown table row whose first
  cell is the date alone (`| YYYY-MM-DD |`; Go `\s`, that is space, tab, `\n`, `\f` or `\r`, allowed before the
  first pipe and around the date). Header and separator rows are skipped only because their first cell is not a
  date, so a dated line is read as a row whatever lines surround it; undated bullets under a dated heading are not
  read.
- A dated bullet records a miss when the whole line contains `見逃し` and no negation.
- A dated row records a miss when some cell after the date starts with `見逃し` and that cell has no negation. Cells
  are split on unescaped `|` only (`\|` is cell text, as in GFM) and trimmed of space, tab and U+3000, so a mention
  inside a summary cell is not a miss, and a negation applies to its own cell.
- A negation is `見逃し`, then any run of Go `\s` or U+3000 (no punctuation such as `:`), then `0`, `なし` or `無し`.
- The date's start in the local time zone must be in the window. `where` is `path:line`.

## Owner tally

The tally (context and `latest.json` `tally`) counts user turns:

- `owner`: typed human utterances of parent (not subagent) transcripts of sessions not run by T3 Code, and T3 rows
  created by the user from `web` or `mobile` in a root thread. A typed utterance is a string message that is not
  meta, a compaction summary, a tool result, or text starting `<command-`, `<task-notification>` or
  `<local-command`.
- `synthetic`: T3 user rows created by the system or by compaction (including text starting `/compact`).
- `unknown`: other T3 user rows (another source, or not a root thread). When `t3` is not `ok`, each T3 session with
  an in-window typed user turn in the transcripts (entrypoint `t3-code` within its first 50 lines) adds one, so unread
  owner turns are visible as unknown, not absent.

The transcripts source skips the owner turns of T3 sessions; they are read only from the database.

## Signals

Each signal occurrence is an item with `id` (the first 12 hex digits of the SHA-1 of `signal`, NUL, `where`),
`signal`, `kind` (`miss` or `waste`), `where`, `excerpt` (at most 160 characters), `provenance` (`owner`, `public` or
`synthetic`), `repo` and `ts`. Items with the same `id` are kept once.

| Signal | Kind | Rule | Provenance |
|---|---|---|---|
| `owner-reply` | miss | an owner utterance of at most 300 characters after an assistant turn: in a transcript, a typed human utterance (as in the tally) that is not the transcript's first user turn; in T3, an owner row whose thread has earlier rows including an assistant row. An unlabelled candidate: classifying corrections is `jev-classify`'s | `owner` |
| `revert` | miss | a pull request merged in the window whose title contains a word starting with `revert` (any case) | `public` for a public repository, else `synthetic` |
| `fix-pr` | miss | a pull request merged in the window whose title or body says it fixes (`fix`, `fixes`, `fixed`, then within 60 characters one or more `#<n>` or `<owner>/<name>#<n>` references of the same repository) another pull request merged in the window | as `revert` |
| `ci-fail-main` | miss | a failed workflow run of the default branch created in the window | as `revert` |
| `ledger-miss` | miss | a dated ledger line that records a miss ([Sources](#sources)) | `synthetic` |
| `meta-effort` | waste | one per transcript, at its first in-window tool call whose input names `review-ledgers/` or `retro.md`, with the count of such calls | `synthetic` |
| `hiden-in-worker` | waste | one per subagent transcript, at its first in-window `Skill` call of `hiden` or `Read` whose input names `skills/hiden/` | `synthetic` |
| `reference-unread` | waste | each file of the live `~/.claude/skills/hiden/references/*.md` that no in-window `Read` call names (`skills/hiden/references/<name>.md` in `file_path`); emitted only when `transcripts` is `ok`, with `ts` = `until` | `synthetic` |

## Replay of PreToolUse decisions

Replay compares the decision recorded in a transcript with what the installed hooks decide now. It considers every
in-window assistant `tool_use` of a tool the guards are wired for: `Bash`, `PowerShell`, `Read`, `NotebookRead`,
`Grep`, `Glob`, `mcp__pencil__execute` (the matchers of [`guard.md`](guard.md#two-hooks)).

**Recorded decision**, from the `tool_result` with the same `tool_use_id`:

- `deny:<rule>`: an error result whose text starts `PreToolUse:<tool> hook error: `, optionally followed by
  `[<hook command>]: `, then `stack guard (<rule>)` or `stack-guard (<rule>)`, with `<rule>` a guard rule id
  (lowercase letters, digits, `-`). Both prefixes name the same rule.
- `other-deny`: any other hook error result: another hook, a reason that is not a guard rule id, or several hooks
  in one result.
- `no-deny`: a result that is not an error, or an error result that is not a hook error (an ordinary command
  failure). Only an error result is a recorded deny; a successful result whose output reads like a hook error is the
  tool's own output.
- `unknown`: no result, a result whose content is missing, null or not text, or a user refusal or interruption.

Only `deny:<rule>` and `no-deny` records are compared.

**Selection.** A record whose `cwd` is not an existing directory, or whose `tool_input` lacks what the guard needs for its tool,
is `unrecoverable`: not run and not compared. The guards return without a decision or diagnostic when they cannot
decode the fields they read or the field they judge is empty ([`guard.md`](guard.md#input-encodings)), so a `Bash`
or `PowerShell` call needs a non-empty string `command`, `Read` a `file_path`, `NotebookRead` a `notebook_path` or
`file_path`, `Glob` a `pattern`, `mcp__pencil__execute` an `input` or `edits`; `tool_input` must be an object,
and every file-tool path field present (`file_path`, `notebook_path`, `path`, `glob`, `pattern`) must be a string
or `null` (`null` counts as absent).
`Grep` needs no field: it replays without `path` or `glob`, but a numeric `path` makes it unrecoverable. A `PowerShell` call is replayed like
a `Bash` call; one with no `command` is not replayable and reaches neither hook. Identical `(cwd, tool_name,
tool_input)` payloads run once, and that one replay is compared with each of their records.

**Run.** Payloads run newest first (full timestamp precision). Each payload
`{"session_id","transcript_path","cwd","hook_event_name":"PreToolUse","tool_name","tool_input"}` is built from its
newest record, with the input re-read from the transcript line (an input that no longer matches the scanned one is
`not-comparable`), and piped at once to `stack hook claude pre-tool-use` and `stack-guard hook claude pre-tool-use`,
the ones first on `PATH`, with `STACK_DEBUG=1` and a 5 s timeout each (the hooks' settings timeout). Four payloads
run at a time. The run stops at 100,000 payloads (`truncated_cap` counts the records of the rest) or when the
deadline minus the reserve passes (`truncated_time` counts the records of the rest); the time bound is the one that
applies in practice.

**Replayed decision of one hook:** exit 0 with a deny JSON whose reason starts `stack guard (<rule>)` or
`stack-guard (<rule>)` is `deny:<rule>`; exit 0 with empty stdout and no `stack hook:` line on stderr is `no-deny`
(the hook denied nothing; it does not say the input was understood). A start failure, timeout, non-zero exit,
unparsable stdout or another decision, a reason that is not a guard deny, output not read in full, or a
`stack hook:` stderr line (the hook failed open) is `not-comparable`.

**Comparison**, in order:

1. A recorded `deny:<rule>` that either hook denies now is unchanged (Claude Code denies when either hook denies).
2. A recorded deny that no hook made again is `not-comparable` when the hook that holds its rule failed or is
   missing: `stack` holds `raw-merge`, `stack-guard` every other rule.
3. Otherwise the replayed decision is the first deny (`stack`, then `stack-guard`), or `no-deny`; a `no-deny` is
   `not-comparable` when either hook failed.

With `stack-guard` not on `PATH`, calls replay through `stack` alone and the finding `replay-hook-missing` names it.

**Reported change** (finding `replay-change`; at most 20 listed, all counted in `replay.changed` and per kind in
`replay.changed_by_kind`): `no-deny → deny:<rule>` (`new_deny`: a false positive or a newly guarded call),
`deny:<rule> → no-deny` (`lost_deny`), `deny:<a> → deny:<b>` (`rule_changed`). `where` is `transcript:line`;
`detail` holds only the tool name and the two decisions. Deny reasons are never copied: they quote input paths
([`guard.md`](guard.md#gh-publish)) and globs ([`guard.md`](guard.md#secrets)).

The hooks themselves only read files (body files, symlink targets), so a replay writes nothing. A changed decision
can also come from a file that changed since the call (a body file, a `.git` directory), so a finding is a candidate
for the owner to read, not proof of a regression. Replay findings are never public evidence.

## gh version

The first line of `gh --version`, `gh version X.Y.Z …`, gives `vX.Y.Z`; `stack --version --json` gives `gh_model`
([`cli-config.md`](cli-config.md#version-json)). When they differ, the finding `gh-version` names both: the guard's
model of `gh` flags may lag the installed `gh`, and a flag the model lacks makes the guard scan the rest of a call as
literal text ([`guard.md`](guard.md#gh-publish)). `gh` missing, or a `stack` whose output is not the version
object, gives the finding `gh-version` with `unknown`.

## Response

- **`status`:** `warn` when a source is `fail` or `timeout`, or when any finding exists (`gh-auth`,
  `replay-change`, `replay-hook-missing`, `gh-version`, `latest-not-written`, `internal-error`); else `pass`.
- **`context`:** at most 4,000 characters of English. First the window, each source's status and counts, the owner
  tally, the count per signal, the replay totals (`compared`, `changed` with its three kinds, `not_comparable`,
  `unrecoverable`, `truncated_cap`, `truncated_time`), the installed and modelled `gh` versions and the
  `latest.json` path (or that it was not written); then up to 3 excerpts per signal fill the rest.
- **`findings`:** as above.
- An error in `findings`, `context` or `latest.json` is a fixed summary of its cause (`gh auth failed: exit 1`,
  `gh repo view failed: exit 1`, `sqlite3 failed: error on stderr`), never a child's stderr, which can quote local
  paths and inputs.

## `latest.json`

`~/.local/state/stack/observe/latest.json`, mode 0600, written to a temporary file in the same directory and
renamed over the old one, so a reader never sees a partial file:

```json
{"version": 1, "window": {"since": "…Z", "until": "…Z"},
 "sources": {"transcripts": {"status": "ok", "files": 0, "records": 0, "error": ""}, "t3": {}, "codex": {},
             "ledgers": {}, "gh": {"status": "ok", "repos_read": 0}, "replay": {}},
 "tally": {"owner": 0, "synthetic": 0, "unknown": 0},
 "items": [{"id": "…", "signal": "revert", "kind": "miss", "where": "https://github.com/o/r/pull/1",
            "excerpt": "…", "provenance": "public", "repo": "o/r", "ts": "…Z"}],
 "replay": {"compared": 0, "changed": 0, "not_comparable": 0, "unrecoverable": 0, "truncated_cap": 0,
            "truncated_time": 0, "changed_by_kind": {"new_deny": 0, "lost_deny": 0, "rule_changed": 0}},
 "gh": {"installed": "v…", "model": "v…"}}
```

- `version` is this file's schema. Timestamps are RFC 3339 UTC in whole seconds, so the cycle job's freshness check
  reads them with `jq`'s `fromdateiso8601` (rules in `shuymn/dotfiles` `docs/stack-cycle.md`).
- The deadline is checked again before encoding and right before the write starts; past it, observe writes nothing
  and adds the finding `latest-not-written`. A write already started (temp file, sync, rename) runs to completion:
  it is not interruptible, and the 20 s reserve covers it.
- When the write fails, or the home directory is unknown, observe answers `warn` with the finding
  `latest-not-written`, and the cycle job does not run improve: a file from an earlier run in the same second would
  otherwise pass its freshness check.
- Last writer wins: two overlapping runs (a manual one and the job's) can leave the older window as the file.
  Improve's freshness bound ([`improve.md`](improve.md#evidence)) still holds, so this is accepted.

## Decisions

- **Settled: the replay baseline is the decision recorded in the transcript.** It needs no state and compares what
  actually happened with what the installed hooks decide now, across `stack` upgrades. Files changed since the call
  can change a decision; that noise is stated, not filtered. A snapshot of the previous run's replay would isolate
  changes of `stack` itself, but needs a state file and sees changes only on overlap days.
- **Settled: T3 Code is read through the `sqlite3` command.** No Go database dependency, and `sqlite3` ships with
  macOS. It depends on that tool and on T3's internal schema. Like any read-only open, a read can create the
  `-wal`/`-shm` files beside a database in WAL mode, but it writes no rows. Dropping the source would lose every
  owner turn typed in T3 from `owner-reply` and the tally, since the transcripts source skips them.
- **Settled: the modelled `gh` version comes from `stack --version --json`.** The value comes from the installed
  `stack`, so it stays right when `stack` and `stack-observe` are built from different commits, and observe imports
  nothing from core.
- **Settled: window in UTC, ledger days and improve's week in local time.** No private time zone constant is
  needed in a public extension.
- **Settled: Codex sessions only weight repositories.** A repository worked on only through Codex stays a `gh`
  candidate.
- **Settled: the test data are anonymised excerpts of real transcripts** (paths, names and ids replaced, the JSON
  shape untouched), since the hook output specification does not fix how a transcript records a hook's deny.

## Contract checks

| ID | Claim (EARS) | Tests |
|---|---|---|
| OBS-1 | When a source fails, observe shall mark only that source, keep the other sources' results, and answer `warn`. | `extensions/observe.TestSourceIsolation` |
| OBS-2 | Observe shall select transcripts by mtime ≥ `since` without an upper bound, count only records in `[since, until)`, and read only complete lines of regular files. | `extensions/observe.TestWindow`, `extensions/observe.TestWindowUnreadable` (FIFO and symlink listed unreadable) |
| OBS-3 | Observe shall emit the eight signals by the rules of [Signals](#signals) and keep one item per id. | `extensions/observe.TestSignals`, `extensions/observe.TestReferenceUnreadNeedsTranscripts` (no positive `meta-effort` case for `retro.md`) |
| OBS-4 | When `~/.t3` does not exist, `t3` shall be `off`; when the T3 database under it is missing or unreadable, or `sqlite3` is missing, fails or writes a diagnostic at exit 0, `t3` shall be `fail`; otherwise observe shall query with `sqlite3 -readonly -json` and tally owner, synthetic and unknown rows. | `extensions/observe.TestT3`, `extensions/observe.TestT3RealSQLite`, `extensions/observe.TestT3Unavailable` (no case for a database that is unreadable or not a regular file, or for empty `sqlite3` output) |
| OBS-5 | Observe shall classify recorded decisions as `deny:<rule>`, `other-deny`, `no-deny` or `unknown` from the matching `tool_result`; the recorded reasons `stack guard (<rule>)` and `stack-guard (<rule>)` shall both give `deny:<rule>`. | `extensions/observe.TestRecordedDecision` |
| OBS-6 | Observe shall replay only guard-wired tools whose cwd exists and whose input carries what the guard needs (others are `unrecoverable`, not run), run identical payloads once and compare that replay with each record, send each payload to `stack` and `stack-guard` on `PATH`, and compare as [Replay of PreToolUse decisions](#replay-of-pretooluse-decisions) states; with `stack-guard` absent it shall add `replay-hook-missing`; a change finding shall name only the tool and the rule ids, never input paths. | `extensions/observe.TestReplay`, `extensions/observe.TestReplayHooks`, `extensions/observe.TestReplayRealHook`, `extensions/observe.TestReplayInputs` (the cap); not asserted: step 2 with the holder failed (not missing) while the other hook denies, and a start failure with both hooks present |
| OBS-7 | When `gh --version` differs from `gh_model`, observe shall add a `gh-version` finding and answer `warn`; equal versions shall add none. | `extensions/observe.TestGhVersion` |
| OBS-8 | Observe shall write `latest.json` by temp file and rename with mode 0600 and never answer `block`. | `extensions/observe.TestLatestFile`, `extensions/observe.TestLatestFileRun` |
| OBS-9 | When its deadline minus the reserve passes, observe shall stop each unfinished source at its next cancellation check (between files, lines or calls) and kill its running children, mark the source `timeout` (a `replay` source whose `stack` is not on `PATH` stays `off`), and keep the 20 s reserve for `latest.json` and the response; a synchronous file read already in progress (a ledger file, a transcript chunk) must return first and can use up the reserve, and a `latest.json` write already started runs to completion and is not bounded by the reserve. | `extensions/observe.TestDeadline`, `extensions/observe.TestDeadlineInSteps`, `extensions/observe.TestProtocol` (core adopts the response of a short work deadline); cancellation is exercised between lines, not inside a blocked read; the fixtures are bounded, so no test shows a slow write still fits core's deadline, and none checks that a killed child's group is gone at the deadline |
| OBS-10 | When observe replays a `PowerShell` call it selected for replay, it shall replay it like a `Bash` call, through both hooks (through `stack` alone with `replay-hook-missing` when `stack-guard` is absent); a `PowerShell` call with no `command` shall not be replayable and shall reach neither hook. | `extensions/observe.TestReplayRealHookPowerShell`, `extensions/observe.TestReplayPowerShellPayloads`; the absent-hook path: `extensions/observe.TestReplayHooks` (asserted for `Bash` only) |
| OBS-11 | Observe shall answer `warn` when a source failed or timed out, or when any finding exists (`gh-auth`, `replay-change`, `replay-hook-missing`, `gh-version`, `latest-not-written`, `internal-error`), and `pass` otherwise. | `warn` asserted with that cause alone: `extensions/observe.TestGhFailureKeepsReposRead` (one failed source), `extensions/observe.TestSourceIsolation` (failed sources, several at once), `extensions/observe.TestGhAuthFinding` (`gh-auth`, with `gh` still `ok`), `extensions/observe.TestGhVersion` (`gh-version`), `extensions/observe.TestLatestFileRun` (`latest-not-written`); `extensions/observe.TestDeadline` (a timed-out source, `warn`). The replay findings are generated in `extensions/observe.TestReplayRealHook` (`replay-change`, no status assertion) and `extensions/observe.TestReplayHooks` (`replay-hook-missing`, `warn` asserted alongside `replay-change` and other findings); no test isolates either as the only cause of `warn`, and no test covers `internal-error` |
