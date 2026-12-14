---
name: development-build
description: "Build one tracker ticket from its plan to a reviewed local branch (`delivery: local`) or an addressed PR (`delivery: pr`) a reviewer can check, unattended once the plan is signed off. Run as /development-build <ticket ID, URL or description>, or from brief after sign-off."
---

Build one **ticket** (whatever the tracker calls a unit of work: a feature, task, story or bug) from its **plan** to a reviewed branch that lands on the default branch: locally (`delivery: local`) or through a PR (`delivery: pr`).

**Delivery mode.** Read `Delivery:` in `AGENTS.md` or `CONTRIBUTING.md` (`/base-setup-repo` writes it). `local` is the default when neither names one: no forge PR is needed, and the delivery steps below use `development-review`, `development-address` and `development-land`. `pr` publishes through `collab-publish` when installed and continues the PR flow; when it is not installed, stop at the reviewed branch and say so.

A plan the user signed off in `base-brief` makes this run **unattended**: follow the [autonomy rules](references/autonomy.md) for what you may do without asking, when to stop and how. An attended run asks the user as the steps say.

`docs/agents/issue-tracker.md` says how to read and change the ticket and which plan sections you may edit; `docs/contributing/issues.md` says where the plan lives and the delivery rules. Use the agent doc's operations for every tracker step below.

## Steps

1. **Find the ticket.** The argument can be:
   - **an identifier or a tracker URL**: read that ticket;
   - **free text**: search the tracker for matching tickets and show the best few. Ask the user to confirm which one they meant. When nothing matches, ask what they meant and whether it is new work; for new work, create the ticket first, then go on with it.
   - **nothing**: ask for one of the above.

   Done when exactly one ticket is confirmed.

2. **Claim.** Read the ticket. State its title and its parent epic when it has one. Go on when it is buildable work (a feature, task, story or bug); for anything else, such as an epic, stop and say what it is. Go on when the parent epic is out of Backlog (its spec is approved); while it is in Backlog, stop and report that. Assign yourself. When the tracker moves the ticket to In Progress once a branch carrying the identifier exists (step 3), check it moved and set it by hand only if it didn't. Done when the tracker shows In Progress.

3. **Branch.** Work on a branch whose name carries the identifier in lower case (the tracker's suggested branch name works). Keep the current branch if it already carries the identifier (a worktree session often starts on one); otherwise cut one from the current default branch. Done when `git branch --show-current` contains the identifier.

4. **Read the plan.** Find it through the issue: the plan in the ticket body, or a plan doc linked from it (`base-brief` writes one in the [plan template](references/plan-template.md)). A plan with nowhere to be published sits at `<store>/notes/<objective>/plan.md`. Find its companion at `<store>/notes/<objective>/companion.md`. Warn when either is missing. With no plan, offer `base-brief` to write one; the user may say go on without it, and then the review and the landing note say the work had no plan. With no companion, rebuild the code pointers yourself and say so. When the plan and the companion disagree, the plan wins. Read every section of the plan, the parent epic's description and the docs it links. Then open the repo docs that apply to this change from `CONTRIBUTING.md`: usually `ARCHITECTURE.md` (or `docs/architecture/`), `CONTEXT.md` for names, and the history of decisions in the area (`git log -S '<term>'`). Done when each **Done when** item maps to a check you know how to run.

5. **Resolve open questions.** Every item under the plan's **Open questions**, and every gap step 4 found, gets an answer before code:
   - Answer it from the code, the repo docs or the epic's spec when they settle it. Write the answer and its source under **Open questions**.
   - Unattended, answer everything else yourself from the code, docs and history, and log the answer and its source. Stop only for a question the autonomy rules name as a stop condition.
   - When only a person can answer it, or the answer would change **What to build** or **Done when**, add it under **Open questions**, comment the question on the ticket, and stop. The ticket stays In Progress and assigned to you, with the question as its last comment. Report the question.

   Done when every item under **Open questions** has an answer.

6. **Build test-first.** Read the plan's **Flags**; if it names a flag, put unfinished work behind it. Otherwise keep unfinished UI unlinked, so the default branch stays deployable after every PR. Work test-first with `development-tdd`. The **Done when** checks are the pre-agreed seams; a seam the plan does not name goes through step 5 first. Tick each **Done when** item on the ticket once its check passes. Done when every item is ticked, or noted for the step 10 report with why it can't be checked from the branch.

7. **Check.** Run the check command that `docs/contributing/testing.md` names (lint, tests, build; `AGENTS.md` when the repo has no testing doc yet) and fix what it reports until it exits 0. When it fails on code this ticket didn't touch, stop and report the failure instead of fixing it. Done when the last run exits 0.

8. **Review with a fresh reader.** Your own review is anchored on everything this session believes, so a subagent that knows none of it reviews the branch first.
   1. Commit the work locally; the reviewer reads commits, not your working tree. Don't push.
   2. Spawn a fresh subagent that inherits none of this session's context: not a fork, and not a read-only search agent, since it must run the checks. Its prompt holds only the repo path, the branch, the base (the default branch, or the branch below in a stack) and the ticket (the plan's path when there is no ticket), plus the instruction to run `development-review branch <base> <ticket>` and return the review as its final message. Give it no summary of the work, no plan excerpt and no opinion.
   3. The review is saved to `<store>/notes/<objective>/review.md` with its `reviewed_head` front-matter; save the returned text there yourself when the subagent could not write it.
   4. Run `address branch` on that file: it fixes and commits locally, and brings the findings that need judgement to the user (unattended, it routes them by label instead).
   5. Re-run step 7's check.

   When the host cannot spawn a subagent, stop before delivering and ask the user how to get a fresh reviewer; never fall back to reviewing it yourself. Done when every finding in the review has a route and the check exits 0 on the final commit.

9. **Deliver.** Branch on the delivery mode.

   **`local`.** The fresh-reader review of step 8 is the gate. Confirm `<store>/notes/<objective>/review.md` says `verdict: merge` at `git rev-parse HEAD` (loop `development-address branch` and `development-review branch` until it does). Then run `development-land`, which re-checks the gate and the repo's checks, lands the branch with the merge strategy the repo configures (`--ff-only` by default), and removes the worktree. Add the landed commit to the ticket. When the user prefers to merge themselves, stop at the ready, reviewed branch and report its name and `reviewed_head`. Never push to a remote unless asked. Done when the branch is landed, or reported ready with a `merge` verdict at HEAD.

   **`pr`.** Push, and open one PR with `collab-publish` when installed. Its **How to test** lists the fresh-reader review among the checks that ran, with its finding counts. Hand it the report `address branch` wrote under the review: its answers and any findings still open go in the **Reviewer notes**. It writes the title; its **Why** links the ticket, and its **How to test** starts from the plan's. The branch name carries the identifier, so trackers that link by branch still link the PR. Add the PR link to the ticket. Done when the PR is open and its Why links the ticket.

   A ticket whose plan's Approach has more than one step, or whose diff would be large ([work sizing](references/work-sizing.md)), becomes a stack that follows the Approach: one branch per step (one PR each in `pr` mode, each into its own base), each leaving the default branch working, each linked on the ticket. The ticket goes In Review when the first lands or opens and Done when the last merges.

10. **Hand over.** `local`: move the ticket to Done when the tracker doesn't, and report the landed commit, any **Done when** item still unticked and why, and anything not tested. `pr`: `collab-publish` when installed opens the PR as a draft and flips it to ready, with its review label, once it checks out and CI is green; when the tracker moves the ticket to In Review as the PR opens, check it moved and set it by hand only if it didn't, and report the PR URL with the same items. Done when the tracker shows Done (`local`) or In Review (`pr`).

11. **Watch** (`pr` only). Unattended runs, and attended ones when the user asks, stay with the PR until a review on its head is clean. Each round:
    1. Wait for a `<!-- review-pr -->` review on the PR's head commit, or a person's review or comment. Where the host can wake you on PR events (a review, a comment, a check run), subscribe and end the turn; otherwise check every 10 minutes for up to 2 hours, then stop and leave the PR to the address routine.
    2. A person's review or comment always goes to `development-address` as an owner request. When an agent review has no `Crucial` or `Important` finding and no thread is unresolved, you are done: the PR waits for a person or the repo's merge gate.
    3. Otherwise run `address <PR>` unattended. It fixes, pushes, posts the undo note and re-adds the review label, so the review routine reviews the new head.

    Hold no claim while you wait; `development-address` claims the PR for each round. When the address routine already holds it, skip that round and wait for the next review. At the round cap (3, counted on the PR by `development-address`) `development-address` takes the autonomy stop path and labels the PR `ready-for-human`; that, or a `ready-for-human` label for any other reason, ends the watch. When the session ends first, the address routine (`address --sweep`) picks the PR up. Done when the latest review on the head is clean, or the PR is with a person and the report says why.
