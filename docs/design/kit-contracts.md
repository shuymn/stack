# Kit Contracts Design: One Owner per Kit and Session Artifact

The ownership rule and the artifact index moved to
[kits.md#artifacts-and-owners](kits.md#artifacts-and-owners).

## 1. Where the contracts live

Each contract is stated once, in the section that designed its code, beside its EARS claims and tests;
[kits.md](kits.md#artifacts-and-owners) lists them, as `powershell-guard.md` §8 lists its own.

## 2. Where each contract is stated

Moved to [kits.md#artifacts-and-owners](kits.md#artifacts-and-owners).

## 3. Decisions

### 3.1 `sessions/<id>.kits` is read directly

Moved to [kits.md#decisions](kits.md#decisions).

### 3.2 The audit-due line names no dir

Keep the line stable: its consumer matches the text, so adding the kit dir would break it, and would put a local
absolute path into merge output that may be pasted into public text. The consumer resolves the dir as
`core-stages.md` §4.7 states.

## 4. Warning about ignored attention items

Moved to [kits.md#attention-items](kits.md#attention-items) (the warning at `kit open`) and
[compaction.md#output](compaction.md#output) (no diagnostic at compaction). Its claims W1–W4 are
[kits.md](kits.md#contract-checks) KIT-6–KIT-9 and W5 is [compaction.md](compaction.md#contract-checks) CMP-6.

## 5. Related contracts

### 5.1 Improve writing guide

A target repository can supply the rules for editing its own files: `phase3-cycle.md` §3.4 step 3 and I7 state the
`writing` key of `.stack/improve.toml`, read from the pinned base commit, kept outside the editable `paths`, with the
embedded `writing.md` as the fallback when the key is absent. `shuymn/dotfiles` sets it to `.stack/writing.md`, so an
edit takes effect at the next run after it merges. Revisit the decision if a second target wants the same rules (a
shared default in `stack-improve` fits that better) or improve stops editing agent instructions; removing the
embedded fallback would change the prompt of every target without the key, so it is the owner's decision.

### 5.2 Cycle summary files

`shuymn/dotfiles` owns the cycle wrapper's summary files and their validation, freshness and display rules; see its
`docs/stack-cycle.md`. [`cli-config.md`](cli-config.md#file-locations) reserves the directory so no `stack` file lands there, and
`phase3-cycle.md` owns the extension protocol and the `observe/latest.json` contract. Revisit the decision if a
reader outside `shuymn/dotfiles` needs the summary or `stack` gains its own scheduled runner; having
`stack run cycle` write the files would be a public behaviour change for the owner to decide.

## 6. Accepted limits

The limits on ignored items and lockless reads moved to
[kits.md#accepted-limits](kits.md#accepted-limits).

| Limit | Why it does not harm the purpose |
|---|---|
| The due line names a dotfiles agent | it is matched text; its meaning is stated without depending on that agent |

## 7. Acceptance criteria

### 7.1 Purpose layer

| ID | Acceptance condition | Source | Observable result | Check on the real CLI |
|---|---|---|---|---|
| A1 | Moved to [kits.md](kits.md#contract-checks) KIT-4. | | | |
| A2 | Moved to [kits.md](kits.md#contract-checks) KIT-5 (`kit open`) and [compaction.md](compaction.md#contract-checks) CMP-4 (compaction). | | | |
| A3 | Moved to [kits.md](kits.md#contract-checks) KIT-1. | | | |
| A4 | The due line's `<slug>` names the kit dir under the root the merge used. | #69 item 4 | as `core-stages.md` P14 | `core-stages.md` P14 |
| A5 | `stack` docs carry no steward report format or dispatch rule. | #69 item 5 | the docs only point to `shuymn/dotfiles` for them | review the changed docs for a report length, a report or evidence format, or when and how steward is started |
| A6 | Each related artifact points to the contract maintained by its code owner, with when to revisit that decision and which changes need the owner's decision. | #69 open questions | §5 | follow the links in §5 and read each subsection's revisit and owner-decision sentence |

### 7.2 Plan layer

| ID | EARS claim | Source | Verified by |
|---|---|---|---|
| L1 | Moved to [kits.md](kits.md#contract-checks) KIT-4. | | |
| L2 | Moved to [kits.md](kits.md#contract-checks) KIT-5. | | |
| L3 | Moved to [compaction.md](compaction.md#contract-checks) CMP-4. | | |
| L4 | Moved to [kits.md](kits.md#contract-checks) KIT-1. | | |
| L5 | Verify the due-line context and its placement after `MERGED` as specified in `core-stages.md` §4.7. | §3.2 | `auditdue.TestK`, `auditdue.TestStateUnchanged` (the context), `merge.TestMergedStage` (printing after `MERGED`) |
| L6 | Moved to [extensions.md](extensions.md#contract-checks) EXT-3. | | |
| L7 | Each contract shall be stated once, and the docs shall add no local path (the `public-text` rule of this public repository). | [kits.md](kits.md#artifacts-and-owners); AGENTS.md | [kits.md](kits.md#artifacts-and-owners) read against the sections it names; `stack-public check <base>..<head>` on the review range passes (POSIX and Windows home paths, private terms) |
