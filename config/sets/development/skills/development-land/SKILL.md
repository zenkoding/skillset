---
name: development-land
description: "Land a reviewed local branch onto its base branch (default main) without a forge PR: check the review artifact's verdict and reviewed head, run the repo's checks, fast-forward or squash, and clean up the worktree and branch. Never pushes unless asked. Run as /development-land [branch] [--squash], after development-review branch returned verdict merge."
compatibility: Requires Git and project verification tools.
---

# Land a reviewed branch

Land one reviewed branch on its base branch locally, so `delivery: local` repos need no forge PR. The review is the gate; this skill never skips it.

Arguments: the branch (default: the current one) and `--squash`. The merge strategy is `--ff-only` unless the argument or the repo's `Delivery:` line in `AGENTS.md` or `CONTRIBUTING.md` says `--squash`. The base is the review's `base`, else `main` (the repo's default branch).

## Steps

1. **Find the review.** Read `<store>/notes/<objective>/review.md`, the artifact `development-review branch` writes (the objective is the plan's slug; the branch name usually carries it). Stop when there is none and say to run `development-review branch <base>` first.

2. **Gate on the verdict.** Land only when the front-matter has `verdict: merge`. Any other verdict: stop and name the next skill, `development-address branch`. Done when the verdict is `merge`.

3. **Gate on the head.** Compare `reviewed_head` with `git rev-parse <branch>`:
   - equal: go on;
   - different only because the branch needs a rebase onto the base (step 5): after the rebase, `git range-diff <reviewed_head>...<branch>` must show no semantic change (only context shifts). Then go on and record the new head;
   - anything else (new commits, or a changed patch): stop and run `development-review branch` again; land only after it saves `verdict: merge` at the new head.

4. **Check the work tree.** Stop when the branch's worktree has uncommitted changes: the review covered commits only. Never stash or discard anyone's work.

5. **Rebase onto the base.** `git rebase <base>` in the branch's worktree. Resolve conflicts only when the resolution is mechanical; otherwise stop and report them. After a rebase, redo step 3's range-diff check.

6. **Verify.** Run the check command `docs/contributing/testing.md` names (`AGENTS.md`'s when there is no testing doc) on the current SHA, unless a run you can point at already recorded it green on exactly this SHA. A failure stops the landing; report it. A large or high-Risk diff ([work sizing](references/work-sizing.md)) gets the full check even when a partial one was green.

7. **Land.** From the base branch's checkout:
   - **`--ff-only`** (default): `git merge --ff-only <branch>`. It keeps the branch's commits, so each already carries a Conventional Commit title. Record `Reviewed-head: <sha>` and `Plan: <objective>` in the objective's notes (`<store>/notes/<objective>/`), since the commits are not rewritten.
   - **`--squash`**: `git merge --squash <branch>`, then one commit whose title is a Conventional Commit and whose body says what changed and why, ending with the trailers `Reviewed-head: <sha>` and `Plan: <objective>`.

   When the base checkout is dirty or not on the base branch, stop; do not switch away other work.

8. **Clean up.** Remove the branch's worktree (`git worktree remove <path>`), then `git branch -d <branch>`. After a squash, `-d` refuses a branch that looks unmerged; use `-D` only after confirming the squash commit holds the same tree (`git diff <branch> HEAD` is empty). Mark the objective's notes `landed` with the landed SHA.

9. **Report.** The landed SHA, the strategy, the checks run, and the cleaned-up worktree and branch. Done when the base branch contains the work, the branch is gone, and the report says so.

## Never

- Force-push, or push to any remote, unless the user asks for it in this run. Landing is local; publishing the base branch is the user's call.
- Land without a `merge` verdict at the landed head, or skip the checks to save time.
- Rewrite history on the base branch.
