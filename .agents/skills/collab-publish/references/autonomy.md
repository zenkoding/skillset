# Autonomy

What an agent may do when no person is watching, and when it must stop. Every skill that can run unattended links this file, so every unattended run follows the same rules.

## Unattended runs

A run is **unattended** when no person can answer in time:

- a routine started it (a scheduled task, a loop, a CI job);
- the skill was called with a flag that says so (`post`, `--sweep`);
- `development-build` is working a plan the user signed off in `base-brief`: the sign-off is the user's go-ahead for everything below, and they may have left.

Every other run is **attended**: ask the user as the skill says.

## What sign-off authorizes

Within the plan's scope, an unattended run may:

- create the plan's branch, commit, and push to that branch;
- open and update the plan's PR, and run a fresh-subagent review of it;
- run `development-address` on that PR's review findings, reply on its threads and resolve the ones it fixed;
- file follow-up issues (below) and set the labels the repo's tracker doc defines;
- answer the plan's **Open questions** and tick its **Done when** boxes.

It never merges, approves, force-pushes, pushes to the default branch, closes an issue or PR, changes repository settings, or edits another PR. Merging belongs to a person, or to a merge gate the repo runs on purpose.

## Stop conditions

Answer every other question yourself from the code, the docs and the history, and write the answer and its source under the plan's **Open questions**. Stop only when:

1. the answer would change the plan's **What to build** or **Done when**;
2. a check fails on code the work didn't touch, or CI is red on the base branch too;
3. a fix would raise a [work sizing](work-sizing.md) axis the plan didn't settle;
4. the round cap is reached, or the same failure comes back twice with no progress;
5. the PR or issue carries the `hold` label.

To stop: leave the work as it is (commit, never discard), release the claim, comment on the PR (or the ticket, before a PR exists) with what stopped the run and what a person needs to decide, and swap its `ready-for-agent` label for `ready-for-human`, so the review routine leaves it alone.

## Judgement findings

A review finding that needs a person's call (the **Ask** route in `development-address`) is split by its [semantic label](semantic-labels.md):

- **`Crucial` or `Important`**: leave the code as it is, list the finding in the PR's **Reviewer notes** with the action you would take, and swap the PR's `ready-for-agent` label for `ready-for-human`, which keeps it with a person.
- **`Suggestion`, `Hint` or `Remark`**: file it as a follow-up issue, reply on its thread with the issue link, and let the PR go on.

## Follow-up issues

File a finding outside the PR's scope as an issue instead of losing it in a thread:

1. Search open and recently closed issues for the same location or symptom. A match gets a comment with the new evidence; a match closed as `wontfix` is not filed again.
2. File through `docs/agents/issue-tracker.md` with the needs-triage label. The body says what the problem is, where (the PR link and `path:line`), and the smallest fix you would try.
3. File at most 5 per run; list the rest in the run's report.

Triage (`triage-issues` when installed) judges what you filed; don't label follow-ups ready yourself.

## Claims

Before acting on a PR or issue, an unattended run claims it with the `agent-working` label, and removes the label when it finishes or stops. Skip anything another run holds. A skill called by another skill in the same run (`development-build` calling `development-address`) works under its caller's claim; a restarted run waits for the stale rule below. A claim older than 2 hours (the time the label was added, from the issue's events) is stale: take it over and say so in your comment.

## Budgets

Defaults per run, unless the repo's routines doc sets others:

| Run | Budget |
| --- | --- |
| `development-address` on one PR | 3 rounds of review and fixes, counted across runs as the `<!-- agent-undo -->` comments on the PR |
| a review sweep | 5 PRs |
| an address sweep | 5 PRs |
| follow-up issues | 5 |

## The `hold` label

A person adds `hold` to a PR or issue to stop every unattended run from touching it. Runs skip it without comment. Only a person removes it.

## Undo note

After every unattended push, comment on the PR once, starting with the `<!-- agent-undo -->` marker: the commits pushed, the findings or failures they answer, and how to undo them (`git revert <first>^..<last>`). A person reading the PR later can see what the agent did without reading the history.

## Labels

The label strings in the repo's tracker doc (`docs/contributing/issues.md`) win over these defaults: `ready-for-agent`, `ready-for-human`, `needs-triage`, `agent-working`, `hold`. When `agent-working` or `hold` doesn't exist in the repo yet, create it once and say so in the run's report.
