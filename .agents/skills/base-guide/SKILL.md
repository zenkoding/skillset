---
name: base-guide
description: Explain how the installed skills fit together, or read the current branch, PR, ticket and notes and name the next skill to run, with the exact command. Run as /base-guide, /base-guide <question>, or /base-guide what next?
---

<!-- every skill named here: when installed -->
# Guide

Two jobs in one entry point: explain the workflow, and route to the next step. The guide only reads state; it never runs the skill it suggests.

## Which skills are installed

List the skill directories the host reads, in the repo and in the home directory (`.claude/skills/` and `~/.claude/skills/` for Claude Code; `.agents/skills/`, `~/.agents/skills/` or `~/.codex/skills/` for Codex). Every answer names only those skills; a loop with none installed is left out, or mentioned once as a set the user could add.

## Explain

`/base-guide`, or `/base-guide <question>` ("how does review work?"): answer from the [workflow map](references/workflow-map.md), filtered to what's installed. Lead with the loop the question is about, as the map's diagram, then the one or two skills it asks about in a few lines each. Point at a skill's own `SKILL.md` for detail rather than restating it.

## Route

`/base-guide what next?`: read the state, then name one next step and the exact command, with one line on why.

Read, without asking:

- whether `CONTRIBUTING.md` and `docs/contributing/` exist;
- the current branch, and whether it is the default branch;
- the repo's `Delivery:` line in `AGENTS.md` or `CONTRIBUTING.md` (`local` when absent) and, for `local`, the review artifact `<store>/notes/<objective>/review.md` (`reviewed_head`, `verdict`);
- the PR for this branch (`delivery: pr` only) (`gh pr view --json number,state,isDraft,reviewDecision,labels,statusCheckRollup`), its reviews and unresolved review threads;
- the ticket in scope: the identifier in the branch name or PR body, read as `docs/agents/issue-tracker.md` says;
- the objective's notes under `<store>/notes/<objective>/`: a companion, a grill log, a debrief.

Then take the first row that matches:

| State | Next |
| --- | --- |
| no `CONTRIBUTING.md`, `docs/contributing/` or `docs/agents/issue-tracker.md` | `/base-setup-repo` |
| a defect report, cause unknown | `/quality-fix-bug <issue>` |
| no ticket and no plan (default branch, or a fresh branch) | `/base-brief <problem>` |
| a ticket with no plan, or a plan not yet signed off | `/base-brief <ticket>` |
| a signed-off plan, no branch work yet | `/development-build <ticket>` |
| `delivery: local`: a branch with no review at its head | `/development-review branch <base>` |
| `delivery: local`: a review with findings, or a `verdict` other than `merge` | `/development-address branch` |
| `delivery: local`: `verdict: merge` at HEAD | `/development-land` (when installed) |
| `delivery: pr`: a reviewed branch with no PR | `collab-publish` (when installed) |
| `delivery: pr`: a draft PR, or a PR whose CI is red | `/development-address <n>` |
| `delivery: pr`: an open PR with no review on its head | `/development-review <n>` |
| `delivery: pr`: review findings or change requests not yet addressed | `/development-address <n>` |
| reviewed, and the plan has How to test steps not yet run | `/development-test <n>` |
| `delivery: pr`: approved and green | merge it (a person does); then `/base-debrief` |
| `delivery: local`: landed | `/base-debrief` |
| several open PRs and no clear first one | `/collab-triage-prs` (when installed) |
| merged, and it finished the last ticket of an epic or milestone | `/product-retrospect` |

When the skill a row names isn't installed, say what it would do and suggest the closest installed step, or doing it by hand.

Done when the user has the explanation they asked for, or one next step with its command and why.
