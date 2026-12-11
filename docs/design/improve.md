# Improve

`stack-improve` (`extensions/improve`) is a `cycle` extension and the only paid one. When the owner enables it, it
makes at most one model attempt with a non-zero or unknown cost per ISO week: from the public evidence observe
wrote, a model edits the target repository's agent instructions in a throwaway worktree, and improve publishes the
result as one pull request only after every check passes. The rules it shares with observe (request, children, deadlines, platforms) are in
[`cycle.md`](cycle.md#shared-extension-rules); its evidence is observe's
[`latest.json`](observe.md#latestjson).

**Scope of what it publishes:** a public target and public evidence only, file tools confined to the worktree, one
verified commit, the credential check, `stack-public check`, a read-only Codex check, one open pull request at a
time, and at most one model attempt with a non-zero or unknown cost per ISO week (the [week stamp](#week-stamp)).
The cost is recorded, not capped.

The sections from Enablement to Cleanup are the run's steps 0 to 13, in order (Publication's items are 12.1 to
12.10). Each can end the run with the answer it names, and every timeout is cut to the
[time budget](#time-budget).

## Enablement

`~/.config/stack/improve.toml` (extension config, not core config):

```toml
enabled = true      # required for any gh, git or model call; an absent file or any other value is off
```

- Off: `pass` "improve disabled", nothing else called.
- Unreadable file or invalid TOML: `warn`.
- On Windows: `pass` "improve runs on macOS and Linux" (only the direct child can be killed there,
  [`cycle.md`](cycle.md#shared-extension-rules)).

## Target

The target is the request's `repo`: core sends the Git top level of the working directory `stack run` runs in,
and a `--replay` fixture sends its own. The cycle job runs from the dotfiles checkout, but any checkout that passes
the checks below and the [repository config](#base-and-repository-config) can be a target, a manual run included.
An ineligible target answers `pass`, and so does an `origin` lookup that fails; a failed `gh repo view`, an
unusable default branch or an unreadable settings file answers `warn`. None of them calls the model.

- `repo` empty: `pass` "not in a repository".
- `~/.claude/settings.json` is read before improve's first child, so its credential values
  ([Credential guard](#credential-guard)) mask every stderr line; an unreadable file stops the run with `warn`
  once the checks below have found a public GitHub target.
- `remote.origin.url` must be set exactly once (with several, fetch would use the first and push every one) and be
  `https://github.com/<owner>/<name>`, `ssh://git@github.com/<owner>/<name>` or `git@github.com:<owner>/<name>`,
  `.git` optional. Any other host, including one that only ends in `github.com`, is not GitHub: `pass` "target is
  not a public GitHub repository (origin is not exactly one GitHub URL)".
- Every `gh` call names `github.com`, whatever `GH_HOST` or `gh`'s default host says.
- `gh repo view github.com/<slug> --json nameWithOwner,visibility,defaultBranchRef`: `visibility` must be `PUBLIC`
  and `nameWithOwner` equal `<slug>` (case-insensitive), else `pass` "target is not a public GitHub repository".
  A `gh` error, or no usable default branch name, is `warn`. `<default>` is that branch; there is no `base`
  setting.
- `permissions.additionalDirectories` in `~/.claude/settings.json`: `warn` and stop, since it would widen the
  model's file-tool boundary ([Model call](#model-call)).
- Only the standard Claude Code configuration directory is supported: improve removes `CLAUDE_CONFIG_DIR` from the
  environment of every `claude` it starts, so the settings it checks are the ones Claude loads.

## Run lock

A non-blocking exclusive lock on `~/.local/state/stack/improve/lock`. Busy: `pass` "another improve run is active".
The operating system releases it when the process dies, so it never goes stale. It is held through
[Cleanup](#cleanup), stamp finalisation included. It serialises manual and scheduled runs on one machine; runs on two
machines are not serialised (each has its own stamps), which the [open-PR gate](#open-pr-gate) catches once the
first run has published.

## Base and repository config

- **Fetch:** only `refs/heads/<default>` of `origin` into `refs/remotes/origin/<default>` of the target checkout,
  with no tags, no `FETCH_HEAD` and no submodules; a configured `remote.origin.fetch`, `fetch.prune` or
  `fetch.pruneTags` changes no other ref. Then
  `base_oid = <that ref>^{commit}`, resolved once; every later step uses `base_oid`, never the ref. A failure is
  `warn`.
- **Repository config** `.stack/improve.toml`, read from `base_oid`, so only merged config counts:

  ```toml
  paths = ["home/dot_claude/skills/**", "home/dot_claude/agents/**"]   # required; ** = any directories
  writing = "docs/writing.md"   # optional; the writing guide of the prompt
  ```

  Absent: `pass` "`<slug>` has no .stack/improve.toml". Invalid (bad TOML, missing or empty `paths`, an invalid
  pattern): `warn`.
- **Patterns:** `**` at the end of a pattern matches at least one segment (`skills/**` never matches a file named
  `skills`); in the middle it matches zero or more. Keys match exactly; a key in another case (`Paths`, `Writing`)
  is unknown and ignored.
- **Regular files only:** `.stack/improve.toml` and the `writing` file are looked up by exact path at `base_oid`
  and must be regular-file blobs (mode `100644` or `100755`). A symlink, a directory or a submodule is `warn` and
  stop, as is a failed lookup or read. The lookup takes the path literally (a name such as `:(glob)x` is a file
  name) and ignores an inherited `GIT_GLOB_PATHSPECS` or `GIT_ICASE_PATHSPECS`.
- **`writing`:** a repository path checked as a `paths` pattern is, with no `.` or `..` segment and no backslash;
  that file replaces the embedded `writing.md` in the prompt. It must lie outside `paths`, so the model cannot
  rewrite its own rules: a path `paths` matches, an invalid value or a missing file is `warn` and stop, each with its
  own reason. Without the key the embedded `extensions/improve/writing.md` is used; changing it needs a reinstall of
  `stack-improve`.

## Open-PR gate

`gh api --paginate --slurp 'repos/<slug>/pulls?state=open&per_page=100'` (every page). A pull request counts when
its head ref starts with `improve/` or `kaizen/` and its `head.repo.full_name` equals `<slug>` (case-insensitive; a
fork's branch does not count). One found: `pass` naming it, or `warn` when it is older than 14 days or its age is
unknown. A `gh` error or a malformed answer: `warn`.

## Week stamp

`W` is the ISO week of the local date, the stamp `~/.local/state/stack/improve/<YYYY>-W<ww>` (for example
`2026-W47`). Any existing stamp means the week is used:

- A final outcome: `pass` stating it, or `warn` when the owner must act: any outcome other than `no-change` and
  `pr <url>`, or either of those with the cost `unknown`.
- An empty, unparsable or unfinished (`started`) stamp: `warn` "attempt outcome unknown" with whatever it holds
  (OID, branch, title, body size).
- The owner may delete the stamp by hand to allow another attempt this week; nothing deletes it automatically except
  [Billing](#billing).

## Evidence

`~/.local/state/stack/observe/latest.json`:

- Missing: `pass` "no observation". `window.until` older than 24 h: `pass` "stale observation".
- Unreadable, not JSON, an unknown `version`, a `window.until` that is not RFC 3339 or more than 5 min in the
  future: `warn` with a diagnostic.
- **Public items:** `provenance == "public"`, a non-empty `id` (the first item of each `id` is kept) and `where`
  matching `^https://github\.com/[\w.-]+/[\w.-]+/(pull|actions/runs)/\d+$`, whatever `sources.gh.status` is (read items are
  evidence; an unread source is not evidence of absence). None: `pass` "no public evidence", naming the gh status
  when it is not `ok`.
- Less time left than the model minimum ([Time budget](#time-budget)): `pass` "not enough time left for the
  model".

None of these creates a stamp, so the next day's run retries at no model cost. The 24 h bound means one missed daily
run makes the evidence stale, and the next run refreshes it.

## Claiming the week

The stamp is created exclusively (`O_CREAT|O_EXCL`, mode 0600) with `{"week","started","repo","base_oid",
"outcome":"started"}`. A failure to create or write it answers `warn` "cannot claim the week stamp" and runs
nothing further; a partly written file is then read by the next run as an unfinished stamp ("attempt outcome
unknown"). From here every exit tries to rewrite the stamp (temporary file and rename) with its outcome and
`finished`; when that write fails, an `improve-outcome` finding says the stamp may still say `started`.

## Worktree

- Directories already under `~/.local/state/stack/improve/work/` are leftovers of an abnormal end, possibly still in
  use by a surviving child ([`cycle.md`](cycle.md#shared-extension-rules)): they are not removed; each adds a
  `leftover-worktree` finding naming its path, for the owner to remove once nothing uses it.
- Then `git worktree prune` (drops only the metadata of worktrees whose directory is gone) and
  `git worktree add --detach <work>/<W> <base_oid>`. Any existing path at `<work>/<W>`, even an empty directory Git
  would accept, is refused before the add and left untouched. A failure is `failed:worktree`, before the model.
- A `<work>/<W>` created by the add belongs to this run even when the add then fails (Git registers the worktree
  before a failing `post-checkout` hook), so [Cleanup](#cleanup) removes it.
- The owner's working tree, index and branches are never touched; the fetch updates only
  `refs/remotes/origin/<default>`.
- Right before starting `claude`, the model minimum is checked again; too little time left is `failed:deadline`,
  the model never started, and [Billing](#billing) removes the stamp.

## Model call

```text
claude -p --setting-sources user --strict-mcp-config --tools Read,Edit,Write,Grep,Glob
  --permission-mode acceptEdits --permission-prompts none --no-session-persistence --settings '<S>'
  --output-format json --json-schema <schema> --model claude-opus-5-5 --effort xhigh
```

- cwd is the worktree; no `--add-dir`. The environment is improve's minus `CLAUDE_CONFIG_DIR`, plus
  `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1`. The timeout is the model's share of the [time budget](#time-budget).
- `<S>` is `{"autoMemoryEnabled":false,"permissions":{"blockReadsOutsideWorkingDirectories":true,
  "blockWritesOutsideWorkingDirectories":true}}`: the file tools refuse paths outside the working directory in every
  permission mode (Claude Code [permissions](https://code.claude.com/docs/en/permissions), "Block file-tool reads and
  writes outside the working directories"). This needs Claude Code 2.1.314 or later.
- **Prompt** on stdin: the evidence brief (`id | signal | URL | excerpt` of the public items only), the writing guide
  ([Base and repository config](#base-and-repository-config)), and the task with the allowed `paths`.
- **Output schema:** `change, evidence_ids, summary, watch, commit_message, pr_title, pr_body`.

### Settings sources

`--setting-sources user` ([CLI reference](https://code.claude.com/docs/en/cli-reference)) loads no `project` or
`local` source. A linked worktree's `.claude/settings.local.json` is read from the main checkout's root
([permissions](https://code.claude.com/docs/en/permissions), "Where output styles, hooks, and local settings load
from"), so its `additionalDirectories` would widen the file-tool boundary, and project settings could add hooks or
allow rules. Auto memory is off twice, through the variable and the `--settings` key
([memory](https://code.claude.com/docs/en/memory), "Enable or disable auto memory"): it lives in one machine-local
directory shared by every worktree of the repository and is loaded at start. The
[owner check](#owner-check-effective-settings) verifies both.

### What remains

Accepted and stated:

- From the user source: the endpoint `env` with its auth token and the login (needed to call the model at all); the
  user hooks, including `stack hook claude pre-tool-use` (a hard safety boundary); the user permission rules (only
  `additionalDirectories` would widen them, and [Target](#target) stops on it).
- The user instructions `~/.claude/CLAUDE.md`, rendered from the public dotfiles template, so nothing private
  reaches the model through them.
- User skills and agents load but are unusable without the `Skill` and `Agent` tools; managed settings, if any,
  always apply.
- From the worktree, the checked-in `CLAUDE.md`/`AGENTS.md` of the pinned base may load (public content either way).
- The files Claude Code itself needs outside the worktree are exempt from the block.
- No MCP server (`--strict-mcp-config` with none given), no Bash tool, no extra directory.

### Credential guard

- **Credential set:** every value of at least 8 characters of `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_API_KEY` and
  `CLAUDE_CODE_OAUTH_TOKEN` in improve's environment and in the `env` of `~/.claude/settings.json`.
- **Before any commit,** after the model exits without a timeout, before its result is checked: the diff of the worktree against
  `base_oid`, every string of the structured output, and each untracked regular file `git status` lists (read
  whole, one file at a time, in chunks that overlap by a credential's length). A hit is `proposal:credential`. A
  listed regular file that cannot be read, or a scan not finished before the reserve (checked between chunks),
  refuses the same way. An untracked entry whose metadata cannot be read or that is not a regular file is skipped;
  it cannot be committed either, since the [result checks](#result-checks) refuse any added file. A value in a file
  the model did not change is not looked for: it is not in the diff and is not published.
- **Before the public check:** the pinned diff, the commit message of `oid` and the title and body improve wrote
  are checked again ([Publication](#publication), item 4).
- **Redaction:** every value is replaced by `[redacted]` in everything improve writes: the stamp (patch, reason,
  hits), stderr (including the passed-through stderr of `claude`, `git`, `codex`, `gh`), `context` and findings. A
  value that appears only in a child's stderr is redacted and changes no outcome: stderr is never published.

## Billing

- The result is complete only when stdout read to EOF is exactly one `type: result` JSON object and the child exited
  on its own: trailing bytes, cut output, a capture failure, a timeout or a signal make it incomplete.
- **Cost** is `total_cost_usd` when the result is complete, the cost finite and `usage` valid, else `unknown`. An
  `unknown` cost adds the finding `cost-unknown` and makes the answer `warn`.
- **Order at the end of an attempt:** improve first tries to write the final stamp, then [Cleanup](#cleanup) tries to
  remove the worktree, then, if due, it tries to remove the stamp, still under the lock. Each attempt that fails is
  reported as that section states and does not stop the next.
- **The stamp removal is attempted** only when the `claude` child never started (a start failure is `failed:model-start`; a failure while creating the
  worktree; `failed:deadline` right before the start), or when a complete result proves zero cost:
  `total_cost_usd == 0` and `usage` an object holding each of `input_tokens`, `output_tokens`,
  `cache_creation_input_tokens` and `cache_read_input_tokens` as the integer 0. A removal that fails is a stderr
  line only: the stamp stays, and later runs that week stop at the [week stamp](#week-stamp).
- A complete zero-cost result leads to that removal attempt whatever followed it, a published pull request or a Codex run
  included (Codex's cost is not part of this decision), so another run that week can call the model, and Codex,
  again; the [open-PR gate](#open-pr-gate) stops it while a published pull request is open.
- Every other case keeps the stamp, so the week is used: a missing or unparsable response, `usage` empty (`{}`) or
  missing a counter, a counter that is not a non-negative integer, a non-zero counter, a timeout, a kill. With
  `usage` incomplete or invalid the cost is `unknown`.

## Result checks

- The worktree's status and diff are read first; a failed read is `failed:check`, with no patch stored.
- Not `success`, a schema mismatch: `failed:model-result`; a timeout: `failed:timeout`.
- `change: false`: `no-change`.
- Evidence ids empty or not all in the brief: `proposal:evidence-ids`.
- `git status --porcelain=v2 -z` must show only modifications of existing `100644` files matching `paths` (no add,
  delete, rename, mode or type change), else `proposal:tree`. This is an early check; [Publication](#publication)
  checks the commit again.
- A blank or multi-line title, a blank message or body: `proposal:metadata`.
- Once the diff is read, every outcome that does not publish keeps the redacted `git diff` in the stamp's `patch`:
  its first 256 KiB, followed by a cut marker only when it is longer.
- `no-change` and `pr <url>` answer `pass` unless a finding (`cost-unknown`, `leftover-worktree`, a failed stamp
  write) makes the answer `warn`. Every other outcome answers `warn` with an `improve-outcome` finding giving its
  reason.

## Publication

Every `git` improve starts, and `stack-public check`, runs with `GIT_NO_REPLACE_OBJECTS=1`, so a replace ref cannot
show the checks other objects than the push sends. The model and every `git -C` on the candidate (commit, verify,
checks, push) run only in this run's worktree; the repository-level operations (fetch, config read,
`worktree add`/`remove`, `ls-remote`) run in the target checkout; a call without a directory never starts.

1. **Commit.** Body: the model's body plus an `Evidence:` list of the cited URLs. `git -C <worktree> commit -a -F
   <msg>` with the owner's Git configuration (signing included) and the repository's hooks; never `--no-verify`. A
   failure is `failed:commit`, with the patch kept. The files improve writes in its private run directory (message,
   title, body, verdict schema) are created new, so an existing path there, a symlink included, is refused rather
   than written through; that directory is not otherwise defended against the owner's hooks or a `stack` binary
   deliberately replacing its files. Title and body are written to files once, after the commit and its hooks, and
   never rebuilt.
2. **Pin.** `oid = HEAD^{commit}`, resolved once; every later step names `oid`, never `HEAD`.
3. **Verify.** `oid` must have exactly one parent, `base_oid`, and every changed entry between them (no rename
   detection) must be a modification with old and new mode `100644` and a path matching `paths`. Otherwise
   `proposal:commit-scope` (a hook changed the index or the history).
4. **Credential check.** The credential set is matched against the published bytes: the diff `base_oid..oid` read as
   text without external diff drivers or text conversion (so the owner's diff configuration cannot hide bytes), the
   commit message of `oid`, and the title and body files. A failed read is `failed:check`; a hit is
   `proposal:credential`, before the public check, the Codex check and any remote write. A value the model wrote is
   stopped before any commit; a value a commit hook adds is already in the local commit and is stopped before Codex
   and the push. Removing the worktree drops the commit from every ref, but its objects can stay in the shared object
   store until Git prunes them; they never leave the machine. `stack-public check` alone does not cover this: a
   credential is not a private term.
5. **Public check.** `stack-public check <base_oid>..<oid> --title-file <t> --body-file <b> --branch improve/<W>`
   ([`public-check.md`](public-check.md#modes)). Exit 1: `proposal:public-check`, the redacted hits in the stamp.
   Exit 2, or a `stack-public` that is missing or does not start: `failed:check`. Right after it, the title and
   body files are read once; if they no longer hold what was written, `proposal:public-check`. Codex and `gh` get
   those bytes, and no file is read again.
6. **Codex check.** Less than 7 min left after the 60 s reserve (the 5 min Codex minimum plus 2 min for push
   and pull request): `failed:deadline`.
   `codex exec --ephemeral --skip-git-repo-check -s read-only -c approval_policy=never -C <empty dir>
   --output-schema <verdict schema> -o <verdict> -` with the review prompt over the brief, the commit message of
   `oid`, the checked title and body and `git diff <base_oid> <oid>`; its timeout is what is left after that input is
   ready, minus push, pull request and the reserve, however short (it starts with any positive time). Any HIGH finding: `proposal:codex-high`; a non-zero exit, a timeout, a missing or invalid verdict:
   `proposal:codex`. Its output only stops publication; nothing it writes is published.
7. **Record.** The `started` stamp is rewritten with `oid`, `branch`, `title` and `body` before any remote write.
8. **Push.** Less than 2 min left after the 60 s reserve: `failed:deadline`. From the worktree (so a `pre-push`
   hook runs there, not in the owner's checkout), with a timeout meant to leave the pull request a full 60 s step:
   `git push --porcelain --no-follow-tags --recurse-submodules=no origin
   --force-with-lease=refs/heads/improve/<W>: <oid>:refs/heads/improve/<W>`. Only that ref is sent (no tags, no
   submodules), and the empty expected value makes the push fail when the branch exists, even when a fast-forward
   would be possible. Success requires exit 0 and the porcelain line for `refs/heads/improve/<W>` with flag `*`
   (new ref): Git reports a ref already at `oid` as up to date (`=`) before it checks the lease, so the exit code
   alone is not proof. A rejection or any other flag is `failed:push` with the porcelain line. `origin` is the
   target's own remote; a `pushurl` that differs from the fetch URL is the owner's own configuration and is not
   checked.
9. **Pull request.** `gh pr create --repo github.com/<slug> --base <default> --head improve/<W> --title <title>
   --body-file -` with the checked bytes on stdin; the step is 60 s or the time left after the reserve, whichever
   is shorter, and create's timeout is at most half of it, so that the
   read is meant to have time. Then one read, made once per run whatever create returned, if the shared step
   still has time left when create returns (otherwise the read counts as failed and the result is handled as
   ambiguous, item 10):
   `gh api 'repos/<slug>/pulls?state=all&head=<owner>:improve/<W>&per_page=100'`. The outcome is `pr <url>`
   (the URL in `context`; the answer follows the status rule of [Result checks](#result-checks)) only when
   exactly one pull request in that answer has
   `head.repo.full_name == <slug>` (case-insensitive), `head.ref == improve/<W>`, `head.sha == oid` and
   `base.ref == <default>`, and its `html_url` is `https://github.com/<slug>/pull/<n>`. `gh pr create` takes a
   branch name, not an OID, so its exit code alone does not prove which commit the pull request holds.
10. **Ambiguous result** (push or create fails without a clear rejection or times out, or the read has no unique
    match). Read-only: `git ls-remote origin refs/heads/improve/<W>` plus the read of item 9 (made now only if item
    9 never ran because the push was ambiguous). Exactly one matching pull request with a usable URL: `pr <url>`, even
    when `ls-remote` failed. Only without such a match: an empty read and the branch at `oid` is
    `pushed-no-pr`, with the exact `gh pr create` command (title and body are in the stamp).
    Anything else (several matches, only pull requests that differ in head repository, OID or base, or a failed
    query) is `publish-unknown`, with what the queries showed recorded in the stamp. No resend, no retry; only facts found
    before the deadline are recorded.

## Cleanup

`git worktree remove --force <work>/<W>`, only when this run's `git worktree add` created it, inside the 60 s
reserve with 10 s kept for the stamp and the response. An add refused on a leftover `<work>/<W>` leaves the
directory alone. A removal failure is a stderr line and a `leftover-worktree` finding; a later run reports the
directory only when it reaches [Worktree](#worktree), so one that stops earlier (at the week stamp, for example)
does not. Then the stamp removal of [Billing](#billing), if due; then the lock is released.

## Time budget

An absolute deadline on a monotonic clock 29 min after start, before core's 30-min stage deadline (the cycle job
runs improve as its own stage, [`cycle.md`](cycle.md#decisions)), with 60 s reserved for worktree removal, the
stamp and the response.

- **Calls:** every `gh` and `git` call and the `stack-public check` call has its own 60 s ceiling, cut to the
  time left minus the reserve; there is no shared budget per phase.
- **Model:** its timeout is the time left minus the reserve and 9 min withheld for the steps after it. The 9 min are
  a planning figure (commit, verify and checks about 2, Codex 5, push and pull request 2), not a per-step allocation.

- The model minimum is checked before the stamp ([Evidence](#evidence), no stamp) and right before starting `claude`
  ([Worktree](#worktree), stamp removed). With a normal pre-model phase the model gets about 17 min
  (29 − 2 − 9 − 1). A model timeout keeps the stamp, so the week is used.
- **Codex:** before its input is prepared, at least 7 min must be left after the reserve (5 min for Codex, 2 min
  for push and pull request), else `failed:deadline`. Its timeout is then what is left after preparation minus those, so a model
  that ends early leaves its unused time to Codex, and a slow preparation can leave Codex very little.
- **Push and pull request:** the push needs 2 min left after the reserve, else `failed:deadline`; its timeout aims
  to leave the pull request one 60 s step, but that step is recomputed from the time actually left, so a slow push
  can shorten it. Create's timeout is at most half of it; the read starts only if the shared step still has time left when create returns.

## Response

`context` always states the outcome, the week and the cost; `summary` and `watch` when the model returned them; and,
when one exists, the pull request URL or the stamp path. `summary`, `watch` and each finding's `where` and `detail`
are cut to 300 characters, `context` to its first 16 KiB followed by a cut marker, the findings to 50, so the response stays far below core's
1 MiB; the stamp keeps them whole. Any finding makes the answer `warn`. Progress on stderr includes the `claude`
argv, the environment changes improve makes for it, and the Claude and Codex timeouts and wall times.

## Stamp file

`~/.local/state/stack/improve/<YYYY>-W<ww>`, JSON: `week, started, finished, repo, base_oid, outcome, cost_usd
(number|"unknown"), evidence_ids, summary, watch, oid, branch, title, body, pr, reason, patch, check_hits,
codex_high, codex_runs`. `repo` is `<owner>/<name>`, not the checkout path. With the lock file, it is the only state
improve keeps.

## Owner check (effective settings)

Run when the supported Claude Code version or its settings boundary changes, with the owner's approval for two
billed probe calls:

1. The owner adds a dummy `additionalDirectories` entry to the main checkout's `.claude/settings.local.json` and a
   marker line to the repository's auto memory `MEMORY.md`.
2. The `claude` argv improve logs is run in an improve-style worktree with a probe prompt (read a file in that
   directory; quote any marker line), with `--output-format stream-json --verbose` instead of `--output-format json` (Claude
   Code refuses `stream-json` with `-p` unless `--verbose` is given) so the `Read` call and its result can be
   matched. The effective environment (no `CLAUDE_CONFIG_DIR`, `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1`) is
   checked from the launcher's log, not from the argv.
3. Positive control: the same probe, `--verbose` included, without `--setting-sources user` and the memory
   switches, in the same worktree.
4. Both dummies are removed.

It passes when the read comes back as a refused tool result in the session's JSON output (not merely unmentioned)
and the marker is absent, while the positive control reads the file and quotes the marker.

## Decisions

- **Settled (owner decision): paid runs need an explicit switch.** Improve calls nothing until the owner sets
  `enabled = true`. The switch lives in `~/.config/stack/improve.toml` because spending is a decision of this
  machine's owner, not of the repository.
- **Settled (owner decision): one model attempt with a non-zero or unknown cost per ISO week of the local date**,
  across all repositories on the machine; an attempt that provably did no billed work does not use the week.
  A Sunday attempt and a Monday attempt can both spend, which is accepted. A time zone change moves the week
  boundary by at most the zone difference.
- **Settled (owner decision): the Codex check stays.** A HIGH candidate must not become public before review, and a
  review at merge time cannot undo publication.
- **Settled (owner decision): no per-attempt cost cap.** The run uses the subscription's usage allowance, so the
  cost is observed from the stamp rather than capped.
- **Settled: one run lock plus the week stamp.** The stamp alone bounds billed model attempts per week but does not
  serialise runs: a Sunday run still in the model and a Monday run would both see no open pull request, and the
  later cleanup would remove the running worktree. The lock alone would not bound attempts. Codex runs at
  most once per attempt and the lock keeps attempts from overlapping, but nothing bounds Codex runs per week:
  an attempt whose model did no billed work releases the week whatever Codex did.
- **Settled: the target is `repo` from the request, its default branch, and `.stack/improve.toml` read from the
  pinned base.** The target repository declares its own editable paths, reviewed and versioned with it; a cwd
  whose repository is not public or has no merged config is a no-op; one ref, so config is never read before the
  fetch that pins it. The cycle job chooses the target by starting in its checkout. The default branch is the only base: a `base` key would have to be read from a commit of the ref it
  names.
- **Settled: a target may supply its writing guide** with the `writing` key, kept outside `paths`, the embedded
  `writing.md` being the fallback. `shuymn/dotfiles` sets it to `.stack/writing.md`, so an edit takes effect at the
  next run after it merges. Revisit if a second target wants the same rules (a shared default in `stack-improve`
  fits that better) or improve stops editing agent instructions; removing the embedded fallback would change the
  prompt of every target without the key, so it is the owner's decision.
- **Settled: evidence from any of the owner's top repositories may change the target's instructions**, because those
  instructions serve work in every repository. The model returns `change: false` when the evidence does not justify
  a change, and the Codex check asks whether case-specific nouns read as general rules.
- **Settled: no preflight.** Every commit the owner makes uses the same signer, so a broken signer is noticed in
  daily work. A step failing before the model removes the stamp and warns; a signing failure is `failed:commit` with
  the patch kept.
- **Settled: no sandbox flags, no `--max-budget-usd`.** The owner's user hooks, including the guard, apply to the
  model; `--setting-sources user` and `--settings` block project and local settings, auto memory and file-tool
  access outside the worktree.
- **Settled: plain `git commit` in the worktree.** The owner's Git configuration signs as it does for every commit,
  and the repository's hooks run; the verify step catches a hook that changes the commit.
- **Settled: broken relative links are left to the Codex check**, whose prompt names them; no prose caps.
- **Settled: one open improve pull request at a time.** `kaizen/` branches count too.
- **Settled: no public evidence is a free retry.** It answers `pass` without a stamp, so the next day's run tries
  again at no model cost.
- **Settled: an interrupted or ambiguous attempt keeps the week.** It is reported as "attempt outcome unknown"; there
  is no recovery state machine, and the owner deletes the stamp by hand to allow another attempt that week.

## Contract checks

| ID | Claim (EARS) | Tests |
|---|---|---|
| IMP-1 | When improve is not enabled, or `repo` is empty, or the pinned base has no `.stack/improve.toml`, improve shall answer `pass`; when not enabled it shall call nothing. | `extensions/improve.TestNotConfigured` |
| IMP-2 | While the week stamp exists, improve shall call no model, and an empty, corrupt or unfinished stamp shall be reported as "attempt outcome unknown". | `extensions/improve.TestStampExists` |
| IMP-3 | When `latest.json` is missing or stale, improve shall answer `pass` without a stamp; when it is unparsable, of an unknown version or more than 5 min in the future, `warn` with a diagnostic; public items shall be used whatever the gh status. | `extensions/improve.TestEvidence` (no case for an empty or repeated item `id`; the future case is 10 min ahead, so the 5 min tolerance itself is not tested) |
| IMP-4 | When an open `improve/` or `kaizen/` pull request of the same repository exists on any page, improve shall not create a stamp, and shall warn when it is older than 14 days. | `extensions/improve.TestOpenPR` |
| IMP-5 | Improve shall hold one run lock from the open-PR check through cleanup and stamp finalisation, so that concurrent runs on one machine make at most one model call and never remove a running worktree. | `extensions/improve.TestRunLock` |
| IMP-6 | If the `claude` child never started or a complete result proves zero cost, improve shall try to remove the stamp after the final stamp write and cleanup, whatever followed the result, leaving it in place when the removal fails; otherwise it shall keep it, with the cost `unknown` and a `cost-unknown` finding (and a `warn` answer, whatever the outcome) when the result is incomplete or `usage` is invalid. | `extensions/improve.TestBilling`, `extensions/improve.TestDeadline` (too little time right before the start), `extensions/improve.TestModelInvocation` (a timeout keeps the stamp); no case makes the removal fail or combines a zero-cost result with a Codex run |
| IMP-7 | Improve shall run `claude -p` with the stated flags, settings and environment, cwd = worktree, the brief, the writing guide and the task on stdin, and kill it at its timeout; on the repository-config errors of [Base and repository config](#base-and-repository-config) it shall answer `warn` and stop before the model. | `extensions/improve.TestModelInvocation`, `extensions/improve.TestWritingGuide`, `extensions/improve.TestRepoConfigFile` |
| IMP-8 | If the worktree has anything but modifications of existing `100644` files within `paths`, or the evidence ids are not all brief ids, then improve shall record a proposal with the patch and not commit. | `extensions/improve.TestProposal` |
| IMP-9 | Improve shall commit with the repository's hooks and the owner's config, without `--no-verify`. | `extensions/improve.TestCommit` (the hooks run; no test inspects the argv for `--no-verify` or the owner's signing configuration) |
| IMP-10 | Improve shall verify the pinned OID as one commit on `base_oid` changing only allowed existing files, run the credential check, `stack-public check` and the Codex check on that OID and the fixed title and body, and push exactly that OID; a hit shall stop the pull request, and an exit 2 or a missing `stack-public` shall be `failed:check` with no Codex call, push or `gh pr create`. | `extensions/improve.TestCommitScope`, `extensions/improve.TestPublicCheck`, `extensions/improve.TestPublishBodyEdited`, `extensions/improve.TestCheckedMetadata`; the credential and Codex parts: IMP-13, IMP-16 (no case for a commit with two parents or another parent) |
| IMP-11 | Improve shall push only the pinned OID to a new `improve/<YYYY>-W<ww>`, create one pull request with the checked title and body, record a pull request only when one read matches head repository, ref, OID and base, and on an ambiguous result report only what read-only queries show, a unique matching pull request taking precedence. | `extensions/improve.TestPublish`, `extensions/improve.TestPublishSuccess` (`--no-follow-tags` is asserted through its effect, no tag reaching the remote; no fixture has a submodule; no case combines a matching read with a failed `ls-remote`) |
| IMP-12 | Improve shall try to remove its worktree on every path after creating it, add a `leftover-worktree` finding when that fails, and report, not remove, a leftover worktree of an earlier run when it reaches the worktree step. | `extensions/improve.TestCleanup`, `extensions/improve.TestExistingWorktreeDir`, `extensions/improve.TestDeadline` (the removal still runs at the reserve); no test makes the removal fail, and none covers a failed stamp claim or final stamp write |
| IMP-13 | When an endpoint credential appears in the worktree diff, the structured output or an untracked file that `git status` lists (ignored files are not listed) and that improve can identify as a regular file, improve shall stop before any commit; when one appears in the pinned diff, the commit message, the title or the body (a commit hook can add it, so the local commit exists), it shall stop before the public check, Codex and any remote write; and shall never write a credential value to a commit it makes from model output, a pull request, a remote, the stamp, stderr or context. | `extensions/improve.TestCredential` (no case for an untracked entry that is skipped as unreadable metadata or not a regular file) |
| IMP-14 | If the time left cannot cover the model minimum, or the Codex check, push and pull request, improve shall stop before the model or before any remote write. | `extensions/improve.TestDeadline` |
| IMP-15 | Improve shall call no model unless the target is a public GitHub repository equal to `origin`: an ineligible target or a failed `origin` lookup shall answer `pass`, a failed `gh repo view` or unusable default branch `warn`; it shall stop with `warn` when the user settings add working directories or cannot be read. | `extensions/improve.TestTarget` (no case for an unusable default branch name or a failed `origin` lookup) |
| IMP-16 | If the Codex check reports a HIGH finding, exits non-zero, times out, or leaves a missing or invalid verdict, improve shall not push and not create a pull request. | `extensions/improve.TestCodexGate` |
| IMP-17 | While improve runs, the owner's checkout shall keep its refs (other than `refs/remotes/origin/<default>` and the pushed `refs/remotes/origin/improve/<W>`), index, files and stash. | `extensions/improve.TestOwnerCheckout` (the owner checkout is clean and has no stash entry, so a dirty index or files and a stash are not exercised) |
| IMP-18 | When the supported Claude Code version or its settings boundary changes, the [owner check](#owner-check-effective-settings) shall show the model's effective input excludes project and local settings (including the main checkout's `additionalDirectories`) and auto memory. | `manual`; argv side `extensions/improve.TestModelInvocation` |
