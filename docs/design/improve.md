# Improve

`stack-improve` (`extensions/improve`) is a `cycle` extension and the only paid one. When the owner enables it, it
makes at most one model attempt per ISO week: from the public evidence observe wrote, a model edits the target
repository's agent instructions in a throwaway worktree, and improve publishes the result as one pull request only
after every check passes. The rules it shares with observe (request, children, deadlines, platforms) are in
[`cycle.md`](cycle.md#shared-extension-rules); its evidence is observe's
[`latest.json`](observe.md#latestjson).

**Scope of what it publishes:** a public target and public evidence only, file tools confined to the worktree, one
verified commit, the credential check, `stack-public check`, a read-only Codex check, one open pull request at a
time, and at most one model attempt per ISO week. The cost is recorded, not capped.

A run takes these steps in order; each can end it with the answer its section names, and every step's timeout is
cut to what the [time budget](#time-budget) leaves: 0 [Enablement](#enablement), 1 [Target](#target),
2 [Run lock](#run-lock), 3 [Base and repository config](#base-and-repository-config),
4 [Open-PR gate](#open-pr-gate), 5 [Week stamp](#week-stamp), 6 [Evidence](#evidence),
7 [Claiming the week](#claiming-the-week), 8 [Worktree](#worktree), 9 [Model call](#model-call),
10 [Billing](#billing), 11 [Result checks](#result-checks), 12 [Publication](#publication) (its items 12.1 to
12.10), 13 [Cleanup](#cleanup).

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

The request's `repo` is the Git top-level of the cwd; the cycle job runs from the checkout improve may change.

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
- **Public items:** `provenance == "public"` and `where` matching
  `^https://github\.com/[\w.-]+/[\w.-]+/(pull|actions/runs)/\d+$`, whatever `sources.gh.status` is (read items are
  evidence; an unread source is not evidence of absence). None: `pass` "no public evidence", naming the gh status
  when it is not `ok`.
- Less time left than the model minimum ([Time budget](#time-budget)): `pass` "not enough time left for the
  model".

None of these creates a stamp, so the next day's run retries at no model cost. The 24 h bound means one missed daily
run makes the evidence stale, and the next run refreshes it.

## Claiming the week

The stamp is created exclusively (`O_CREAT|O_EXCL`, mode 0600) with `{"week","started","repo","base_oid",
"outcome":"started"}`. From here every exit rewrites it (temporary file and rename) with its outcome and
`finished`.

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
- **Before any commit:** if a value appears in the worktree diff, any string of the structured output, or an
  untracked file (read whole, one file at a time, in chunks that overlap by a credential's length), the outcome is
  `proposal:credential`. An untracked file that cannot be read leaves the check incomplete and refuses the same way,
  as does a scan not finished before the reserve (checked between chunks).
- **Before the public check:** the published bytes are checked again ([Publication](#publication), credential
  check).
- **Redaction:** every value is replaced by `[redacted]` in everything improve writes: the stamp (patch, reason,
  hits), stderr (including the passed-through stderr of `claude`, `git`, `codex`, `gh`), `context` and findings. A
  value that appears only in a child's stderr is redacted and changes no outcome: stderr is never published.

## Billing

- The result is complete only when stdout read to EOF is exactly one `type: result` JSON object and the child exited
  on its own: trailing bytes, cut output, a capture failure, a timeout or a signal make it incomplete.
- **Cost** is `total_cost_usd` when the result is complete, the cost finite and `usage` valid, else `unknown`. An
  `unknown` cost adds the finding `cost-unknown` and makes the answer `warn`.
- **The stamp is removed** (after the child has exited and [Cleanup](#cleanup) has run, still under the lock) only
  when the `claude` child never started (a start failure is `failed:model-start`; a failure while claiming the week
  or creating the worktree; `failed:deadline` right before the start), or when a complete result proves zero cost:
  `total_cost_usd == 0` and `usage` an object holding each of `input_tokens`, `output_tokens`,
  `cache_creation_input_tokens` and `cache_read_input_tokens` as the integer 0.
- Every other case keeps the stamp, so the week is used: a missing or unparsable response, `usage` empty (`{}`) or
  missing a counter, a counter that is not a non-negative integer, a non-zero counter, a timeout, a kill. With
  `usage` incomplete or invalid the cost is `unknown`.

## Result checks

- Not `success`, a schema mismatch: `failed:model-result`; a timeout: `failed:timeout`.
- `change: false`: `no-change`, `pass`.
- Evidence ids empty or not all in the brief: `proposal:evidence-ids`.
- `git status --porcelain=v2 -z` must show only modifications of existing `100644` files matching `paths` (no add,
  delete, rename, mode or type change), else `proposal:tree`. This is an early check; [Publication](#publication)
  checks the commit again.
- A blank or multi-line title, a blank message or body: `proposal:metadata`.
- Every outcome after the model that does not publish stores the redacted `git diff` (at most 256 KiB, then cut with
  a marker) in the stamp's `patch`. `proposal:*` and `failed:*` answer `warn`, and each outcome of this run that
  answers `warn` adds an `improve-outcome` finding with its reason.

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
6. **Codex check.** Less time left than the Codex minimum plus push and pull request: `failed:deadline`.
   `codex exec --ephemeral --skip-git-repo-check -s read-only -c approval_policy=never -C <empty dir>
   --output-schema <verdict schema> -o <verdict> -` with the review prompt over the brief, the commit message of
   `oid`, the checked title and body and `git diff <base_oid> <oid>`; its timeout is taken after that input is
   ready. Any HIGH finding: `proposal:codex-high`; a non-zero exit, a timeout, a missing or invalid verdict:
   `proposal:codex`. Its output only stops publication; nothing it writes is published.
7. **Record.** The `started` stamp is rewritten with `oid`, `branch`, `title` and `body` before any remote write.
8. **Push.** Less time left than push and pull request: `failed:deadline`. From the worktree (so a `pre-push` hook
   runs there, not in the owner's checkout), with a timeout that leaves the pull request its full step:
   `git push --porcelain --no-follow-tags --recurse-submodules=no origin
   --force-with-lease=refs/heads/improve/<W>: <oid>:refs/heads/improve/<W>`. Only that ref is sent (no tags, no
   submodules), and the empty expected value makes the push fail when the branch exists, even when a fast-forward
   would be possible. Success requires exit 0 and the porcelain line for `refs/heads/improve/<W>` with flag `*`
   (new ref): Git reports a ref already at `oid` as up to date (`=`) before it checks the lease, so the exit code
   alone is not proof. A rejection or any other flag is `failed:push` with the porcelain line. `origin` is the
   target's own remote; a `pushurl` that differs from the fetch URL is the owner's own configuration and is not
   checked.
9. **Pull request.** `gh pr create --repo github.com/<slug> --base <default> --head improve/<W> --title <title>
   --body-file -` with the checked bytes on stdin; create gets at most half of the step it shares with the read, so
   the read always has time. Then one read, made once per run whatever create returned:
   `gh api 'repos/<slug>/pulls?state=all&head=<owner>:improve/<W>&per_page=100'`. The outcome is `pr <url>`
   (`pass`, the URL in `context`) only when exactly one pull request in that answer has
   `head.repo.full_name == <slug>` (case-insensitive), `head.ref == improve/<W>`, `head.sha == oid` and
   `base.ref == <default>`, and its `html_url` is `https://github.com/<slug>/pull/<n>`. `gh pr create` takes a
   branch name, not an OID, so its exit code alone does not prove which commit the pull request holds.
10. **Ambiguous result** (push or create fails without a clear rejection or times out, or the read has no unique
    match). Read-only: `git ls-remote origin refs/heads/improve/<W>` plus the read of item 9 (made now only if item
    9 never ran because the push was ambiguous). Exactly one matching pull request: `pr <url>`. An empty read and the
    branch at `oid`: `pushed-no-pr`, with the exact `gh pr create` command (title and body are in the stamp).
    Several matches, a pull request that differs in head repository, OID or base, or a failed query:
    `publish-unknown`, with what the queries showed recorded in the stamp. No resend, no retry; only facts found
    before the deadline are recorded.

## Cleanup

`git worktree remove --force <work>/<W>`, only when this run's `git worktree add` created it, inside the 60 s
reserve with 10 s kept for the stamp and the response. An add refused on a leftover `<work>/<W>` leaves the
directory alone. A removal failure is a stderr line and a `leftover-worktree` finding, and later runs report the
directory. Then the stamp removal of [Billing](#billing), if due; then the lock is released.

## Time budget

An absolute deadline on a monotonic clock 29 min after start, before core's 30-min stage deadline (the cycle job
runs improve as its own stage, [`cycle.md`](cycle.md#decisions)), with 60 s reserved for worktree removal, the
stamp and the response.

| Phase | Budget |
|---|---|
| before the model | each `gh` and `git` call at most 60 s (repository view, fetch, pull request pages, worktree) |
| model | what is left minus the reserve and the 9 min after it; it does not start under 5 min |
| after the model, 9 min | commit 1, verify, credential and public check 1, Codex 5, push 1, pull request and its read 1 |

- The model minimum is checked before the stamp ([Evidence](#evidence), no stamp) and right before starting `claude`
  ([Worktree](#worktree), stamp removed). With a normal pre-model phase the model gets about 17 min
  (29 − 2 − 9 − 1). A model timeout keeps the stamp, so the week is used.
- A model that ends early leaves its unused time to the Codex check, whose timeout is cut from what is left minus
  push, pull request and the reserve.
- Before the Codex check and before the push, improve stops with `failed:deadline` when the rest cannot finish.

## Response

`context` always states the outcome, the week and the cost; `summary` and `watch` when the model returned them; and,
when one exists, the pull request URL or the stamp path. `summary`, `watch` and each finding's `where` and `detail`
are cut to 300 characters, `context` to 16 KiB and the findings to 50, so the response stays far below core's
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
   directory; quote any marker line), with `--output-format stream-json` instead of `json` so the `Read` call and its
   result can be matched. The effective environment (no `CLAUDE_CONFIG_DIR`, `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1`) is
   checked from the launcher's log, not from the argv.
3. Positive control: the same probe without `--setting-sources user` and the memory switches, in the same worktree.
4. Both dummies are removed.

It passes when the read comes back as a refused tool result in the session's JSON output (not merely unmentioned)
and the marker is absent, while the positive control reads the file and quotes the marker.

## Decisions

- **Settled (owner decision): paid runs need an explicit switch.** Improve calls nothing until the owner sets
  `enabled = true`. The switch lives in `~/.config/stack/improve.toml` because spending is a decision of this
  machine's owner, not of the repository.
- **Settled (owner decision): one attempt per ISO week of the local date**, across all repositories on the machine.
  A Sunday attempt and a Monday attempt can both spend, which is accepted. A time zone change moves the week
  boundary by at most the zone difference.
- **Settled (owner decision): the Codex check stays.** A HIGH candidate must not become public before review, and a
  review at merge time cannot undo publication.
- **Settled (owner decision): no per-attempt cost cap.** The run uses the subscription's usage allowance, so the
  cost is observed from the stamp rather than capped.
- **Settled: one run lock plus the week stamp.** The stamp alone bounds model attempts per week but does not
  serialise runs: a Sunday run still in the model and a Monday run would both see no open pull request, and the
  later cleanup would remove the running worktree. The lock alone would not bound attempts.
- **Settled: the target is `repo` from the request, its default branch, and `.stack/improve.toml` read from the
  pinned base.** The target repository declares its own editable paths, reviewed and versioned with it; any other
  cwd is a no-op; one ref, so config is never read before the fetch that pins it. The cycle job must start in the
  checkout. The default branch is the only base: a `base` key would have to be read from a commit of the ref it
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
| IMP-3 | When `latest.json` is missing or stale, improve shall answer `pass` without a stamp; when it is unparsable, of an unknown version or in the future, `warn` with a diagnostic; public items shall be used whatever the gh status. | `extensions/improve.TestEvidence` |
| IMP-4 | When an open `improve/` or `kaizen/` pull request of the same repository exists on any page, improve shall not create a stamp, and shall warn when it is older than 14 days. | `extensions/improve.TestOpenPR` |
| IMP-5 | Improve shall hold one run lock from the open-PR check through cleanup and stamp finalisation, so that concurrent runs on one machine make at most one model call and never remove a running worktree. | `extensions/improve.TestRunLock` |
| IMP-6 | If the `claude` child never started or a complete result proves zero cost, improve shall remove the stamp after the child exits and cleanup; otherwise it shall keep it, with the cost `unknown` and a `cost-unknown` finding when the result is incomplete or `usage` is invalid. | `extensions/improve.TestBilling`, `extensions/improve.TestDeadline` (too little time right before the start), `extensions/improve.TestModelInvocation` (a timeout keeps the stamp) |
| IMP-7 | Improve shall run `claude -p` with the stated flags, settings and environment, cwd = worktree, the brief, the writing guide and the task on stdin, and kill it at its timeout; on the repository-config errors of [Base and repository config](#base-and-repository-config) it shall answer `warn` and stop before the model. | `extensions/improve.TestModelInvocation`, `extensions/improve.TestWritingGuide`, `extensions/improve.TestRepoConfigFile` |
| IMP-8 | If the worktree has anything but modifications of existing `100644` files within `paths`, or the evidence ids are not all brief ids, then improve shall record a proposal with the patch and not commit. | `extensions/improve.TestProposal` |
| IMP-9 | Improve shall commit with the repository's hooks and the owner's config, without `--no-verify`. | `extensions/improve.TestCommit` (the hooks run; no test inspects the argv for `--no-verify` or the owner's signing configuration) |
| IMP-10 | Improve shall verify the pinned OID as one commit on `base_oid` changing only allowed existing files, run the credential check, `stack-public check` and the Codex check on that OID and the fixed title and body, and push exactly that OID; a hit shall stop the pull request, and an exit 2 or a missing `stack-public` shall be `failed:check` with no Codex call, push or `gh pr create`. | `extensions/improve.TestCommitScope`, `extensions/improve.TestPublicCheck`, `extensions/improve.TestPublishBodyEdited`, `extensions/improve.TestCheckedMetadata`; the credential and Codex parts: IMP-13, IMP-16 (no case for a commit with two parents or another parent) |
| IMP-11 | Improve shall push only the pinned OID to a new `improve/<YYYY>-W<ww>`, create one pull request with the checked title and body, record a pull request only when one read matches head repository, ref, OID and base, and on an ambiguous result report only what read-only queries show. | `extensions/improve.TestPublish`, `extensions/improve.TestPublishSuccess` (the push flags are asserted through their effect: no tag reaches the remote) |
| IMP-12 | Improve shall remove its worktree on every path after creating it, and shall report, not remove, a leftover worktree of an earlier run. | `extensions/improve.TestCleanup`, `extensions/improve.TestExistingWorktreeDir`, `extensions/improve.TestDeadline` (the removal still runs at the reserve) |
| IMP-13 | Improve shall refuse to publish when an endpoint credential appears in the tree, the model output, or the pinned commit, title and body, and shall never write a credential value to a commit it makes from model output, a pull request, a remote, the stamp, stderr or context. | `extensions/improve.TestCredential` |
| IMP-14 | If the time left cannot cover the model minimum, or the Codex check, push and pull request, improve shall stop before the model or before any remote write. | `extensions/improve.TestDeadline` |
| IMP-15 | Improve shall answer `pass` and call no model unless the target is a public GitHub repository equal to `origin`, and shall stop when the user settings add working directories. | `extensions/improve.TestTarget` |
| IMP-16 | If the Codex check reports a HIGH finding, exits non-zero, times out, or leaves a missing or invalid verdict, improve shall not push and not create a pull request. | `extensions/improve.TestCodexGate` |
| IMP-17 | While improve runs, the owner's checkout shall keep its refs (other than `refs/remotes/origin/<default>` and the pushed `refs/remotes/origin/improve/<W>`), index, files and stash. | `extensions/improve.TestOwnerCheckout` (the owner checkout is clean and has no stash entry, so a dirty index or files and a stash are not exercised) |
| IMP-18 | When the supported Claude Code version or its settings boundary changes, the [owner check](#owner-check-effective-settings) shall show the model's effective input excludes project and local settings (including the main checkout's `additionalDirectories`) and auto memory. | `manual`; argv side `extensions/improve.TestModelInvocation` |
