---
name: development-review
description: "Review a GitHub pull request for product fit, rationale, approach, security and bugs, show the summary, and post it to the PR as one GitHub review once confirmed. Use when asked to review a PR, or from a PR review routine (/development-review --sweep post reviews every PR waiting for one). Branch mode (/development-review branch <base> [ticket]) is the local-first review: it reviews committed work with no PR needed, saves the review to the project knowledge store and returns it without posting; build runs it in a fresh subagent. Not for uncommitted changes."
compatibility: Requires Git and a readable checkout; authenticated gh for pull requests. Parallel subagents are optional.
---

# Review PR

Produce a review whose every finding is real, located, and worth the author's time. Be pragmatic: perfect is the enemy of good. A short review with three confirmed defects beats a long one padded with style notes, and "no findings" is a valid result.

Arguments, in one of three modes:

- **PR mode**: the PR number or URL, then `post` for an unattended run (a routine) that posts without asking. Without `post`, show the review and post it only after the user confirms.
- **Sweep mode**: `--sweep post` (`--sweep` alone means the same), the review routine's one command. It picks the PRs that wait for a review and runs PR mode with `post` on each (see [Sweep mode](#sweep-mode)).
- **Branch mode** (the local-first review, and the gate `development-land` reads): `branch <base> [ticket]`, where the ticket is an identifier, URL or plan file path. It reviews the current branch's commits against the base, with no PR needed (`development-build` runs it in a fresh subagent). It posts nothing, changes no label and asks the user nothing; its only write is the review artifact in the private project knowledge store (see [Review artifact](#review-artifact)). The steps below say where it differs.

PR mode, sweep mode and branch mode share one set of review criteria, so they live in this one skill.

## Sweep mode

A sweep is unattended and follows the [autonomy rules](references/autonomy.md) for claims, the `hold` label and its budget.

1. Find the review label. It is the label `docs/contributing/issues.md` names for agent work, else `ready-for-agent` when the repo has it (`gh api repos/{owner}/{repo}/labels/ready-for-agent` answers instead of 404). When neither exists, the repo uses no review label.
2. List open PRs over REST, which works where GraphQL is blocked: `gh api --paginate 'repos/{owner}/{repo}/pulls?state=open&per_page=100' --jq '.[] | {number, draft, updated_at, sha: .head.sha, labels: [.labels[].name]}'`. Keep those that carry the review label; without one, keep them all. `development-address` re-adds the label after it pushes fixes, so a PR that needs a re-review is back in this list.
3. Drop a draft, a PR labelled `hold` or claimed by another run, and one that already has a `<!-- review-pr -->` review on its head SHA (remove its stale review label).
4. Take them oldest update first, up to the sweep budget (5 PRs by default). Claim each, run steps 1 to 6 in PR mode with `post`, and release the claim.

A sweep never merges, approves, requests changes or pushes. It changes labels only as these rules say: the `agent-working` claim, removing the review label after posting or when it is stale, and `ready-for-human` when a run stops. Merging stays with a person or the repo's merge gate.

End with one line per PR: posted (with the counts line and verdict), skipped and why, or failed with the error. PRs over budget are listed for the next run.

## Review artifact

In branch mode, when a private store and an objective exist (`<store>/notes/<objective>/`), the review is saved to `<store>/notes/<objective>/review.md`, starting with YAML front-matter:

```yaml
---
reviewed_head: <full sha of HEAD when reviewed>
base: <base branch>
verdict: <merge | merge-after-important | needs-changes>
---
```

`verdict: merge` means the review's verdict is `merge`; the other two values map to the other verdicts in step 5. `development-land` when installed refuses to land unless this file says `merge` at the current HEAD.

Before reviewing, read an existing `review.md` for the same branch:

- `reviewed_head` equals `git rev-parse HEAD` and `base` matches: nothing changed. Return the saved review and skip the review.
- `reviewed_head` is an ancestor of HEAD and `base` matches: review only the delta, `git diff <reviewed_head>..HEAD`, plus whatever it touches. Carry forward findings the delta did not resolve, drop those it did, never repeat one already addressed, and rewrite the file with the new `reviewed_head`.
- Anything else (history rewritten, base changed): review in full.

Without a store or objective, return the review and write no file.

## 1. Scope the change

**Branch mode.** Diff the current branch against the merge base with `<base>` (`git diff <base>...HEAD`), and record the head SHA. Stop and say so when the diff is empty. Review only what is committed, and say in the review when the working tree had uncommitted changes. Skip the PR checks in the next two paragraphs (draft, state, marker and re-review) and continue from the RFC check. First apply the artifact rules above to skip the review or narrow it to the delta.

**PR mode.** Resolve the PR (`gh pr view`, `gh pr diff`); a URL resolves to its number first. Diff against the PR's own base: in a stack that is the PR below it, so review only this slice. Record the head SHA and check it out (`gh pr checkout <pr>`, in a worktree when the checkout has other work) so you can read whole files. Without a PR, stop and say so, and name branch mode for work that has no PR yet.

Stop without reviewing when the PR is a draft, closed or merged, or the diff is empty. Also stop when a review carrying the `<!-- review-pr -->` marker already exists on the head SHA. A review on an older head means this is a re-review: review only the commits since that head, and never repeat a finding already posted.

When the change adds or changes an RFC, review its design with the [RFC checklist](references/rfc-checklist.md) in step 3 instead of the code checks.

Size the change with [work sizing](references/work-sizing.md): judge Risk, Complexity and Taste on the diff and the PR's What (the commit messages in branch mode), note its door (one-way or two-way), and count its lines.

Done when you can state in two sentences what the change is meant to do and which files carry the risk.

## 2. Gather context

Read, before judging anything:

- **The PR body** (PR mode; branch mode has none, and the commit messages stand in for it). Its `### Reviewer notes` (written by `collab-publish` when installed): start from the Merge danger and, when present, the Verdict, Must check items and High files, then verify the rest of the diff rather than trusting the notes. Its How to test steps are what a reviewer would run.
- **The intent.** In branch mode, the ticket or plan file from the arguments, read in full; without one, say the review has no stated intent. In PR mode, the linked issue, or the tracker's plan when the repo uses one: `docs/contributing/issues.md` says where plans live and how to find one from a branch name, PR title or body, and `docs/agents/issue-tracker.md` has the commands to read one. Its acceptance criteria (**Done when** or similar) are what the change is judged against.
- **The rules.** `REVIEW.md` at the repo root, else the [default rules](references/review-rules.md) (and suggest `/base-setup-repo review` to write a `REVIEW.md` from them). Then `AGENTS.md`, `CONTRIBUTING.md` and the docs it points to for the touched area, `CONTEXT.md`, `VISION.md` when the repo has one, and the decision history of the area (`git log -S '<term>'`; PR bodies record each decision's why).
- **The code.** Each touched file around the changed lines, not only the hunks; callers of changed interfaces; recent history. Run the project's build, lint and tests when that is cheap and safe; record what ran and the result.

Done when every changed file is matched to the rules that govern it and you hold the intent, or a stated reason there is none.

## 3. Review, in order of importance

Judge the change against the [review criteria](references/review-criteria.md), in their order: product fit, rationale, approach, then security and bugs. When Taste is high and nobody says who picked the option, ask with a `Question`.

Skip what `REVIEW.md` or the defaults say not to report.

For a large diff, when the host supports subagents, run the four areas as parallel finders, each given the scope summary, the intent, the rules and the touched files. Then hand all candidates to one verifier subagent for step 4. Smaller diffs run one pass yourself.

Done when every touched file has been read under every area that applies to it.

## 4. Validate

Reopen the code for every candidate finding: the line exists, the claim holds, the fix is plausible. Drop what you cannot point at with a file and line. Merge findings on the same symbol into one. Tag a defect the PR did not introduce as **pre-existing**, so the author isn't blamed for it.

Label each finding with the [semantic label](references/semantic-labels.md) that fits:

| Label | Means | Blocks merge |
| --- | --- | --- |
| `Crucial` | Severe: must change before merge | yes |
| `Important` | A change is expected; discuss if the author disagrees | no |
| `Suggestion` | Worth considering; the author decides | no |
| `Question` | An honest question that needs an answer; never rhetorical | no |
| `Hint` | Useful for the future; no change expected | no |
| `Remark` | An observation; no change or answer expected | no |

Use `Crucial` only for wrong behaviour, a security hole, data loss, a regression to shipped behaviour, or a change that doesn't belong. One inflated label teaches the author to ignore every label. Each `Crucial` finding says what would overturn it, as a question the author can answer.

When a finding is **codifiable** ([work sizing](references/work-sizing.md)), end it with a `Codify: <the rule, one line>` line. It marks a Codify candidate for a later retro (`product-retrospect` when installed); don't build the check here. A mistake the repo's existing checks already catch is not a finding at all.

## 5. Write the review

```markdown
<!-- review-pr -->
**<n> findings**: Crucial <n> · Important <n> · Suggestion <n> · Question <n> · Hint <n> · Remark <n>

**Intent**: <one or two sentences: the problem and how the change solves it>

**Verdict**: <merge | merge after the Important findings | needs changes>. <the findings that decide it>

**Product fit**
<findings, or "Fits.">

**Rationale**
- [x] <criterion or Must check item>: <evidence>
- [ ] <criterion>: <what is missing, or "not checkable from the diff">

**Approach**
<findings, or "No concerns.">

**Security and bugs**
<findings, or "No issues found.">

<what ran; what was not checked>
```

Branch mode leaves out the `<!-- review-pr -->` marker line, since the review is never posted, and starts the saved file with the front-matter from [Review artifact](#review-artifact).

Each finding is `Label: <mechanism, then the ask>` with its `path:line`, in two to four sentences. Use a `suggestion` block for a concrete one-line change. State conclusions, not process. A clean change gets the counts line, the intent and a one-line verdict.

**Verdict** is `merge` only when nothing is `Crucial`, every checkable criterion is met, and a one-way door has a stated rollback or migration plan. It is a recommendation: never merge, approve or request changes yourself.

## 6. Deliver

**Branch mode.** Save the review as the [review artifact](#review-artifact) when a store and objective exist, then return the whole review from step 5 as your final message, with every finding's label and `path:line`: the caller sees only that message. Post nothing, change no label and ask nothing; findings you could not verify are dropped, as in a `post` run. Done when the review is saved (when it can be) and returned.

**PR mode.** Publishing follows the [posting guide](references/posting.md): one `COMMENT` review on the head SHA, then remove the `ready-for-agent` label when the PR has it.

**With a person.** Show the summary: the counts, the verdict and every `Crucial` and `Important` finding with its `path:line`. Ask whether to post it. Post on a yes, applying any edits the user asks for first; on a no, post nothing. Nothing is saved to the repo either way.

**`post`** (a routine runs this). Post without asking. Nobody can answer follow-ups, so the run also:

- drops findings it could not verify, instead of marking them unverified;
- caps the review at three `Crucial` findings and eight comments, dropping the lowest-ranked;
- says so plainly when its review could not complete, and posts nothing rather than a clean review that didn't happen.

Done when exactly one `<!-- review-pr -->` review exists on the head SHA, or the user declined to post.
