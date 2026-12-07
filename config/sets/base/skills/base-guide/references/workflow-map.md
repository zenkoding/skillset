<!-- every skill named here: when installed -->
# Workflow map

Every skill, by loop. Name a skill to the user only when it is installed; a loop with nothing installed is left out.

## Product loop (product set)

Where the project is going, a milestone at a time.

```
envision ──> scope-milestone ──> shape-epic ──> (build loop, per feature) ──> retrospect
VISION.md    milestone brief     epic spec +                                   lessons → skills,
                                 feature tickets                               docs, next milestone
```

- `product-envision`: turn a rough idea into a `VISION.md` change, with research and a mockup or PoC (`product-build-poc`).
- `product-scope-milestone`: pick the next milestone from the gap between today and the vision.
- `product-shape-epic`: turn one epic into a spec and vertical-slice feature tickets.
- `product-retrospect`: after an epic or milestone, turn friction into skill, doc and check fixes; runs `development-codify` for repeated mistakes.
- `product-create-rfc`, `product-update-rfc`: write or revise an RFC for a contract other code depends on.

## Build loop (base and development sets)

One ticket, from problem to landed work. The repo's `Delivery:` line (`local` or `pr`, written by `base-setup-repo`) picks the delivery steps; `local` is the default for solo and private repos.

```
brief ──> grill ──> build ──> review ──> address ──> land ──> debrief      (delivery: local)
plan      settled   tdd,      branch     fixes,      ff-only   decisions,
file +    decisions checks,   mode       re-review   or        friction
companion           fresh-               to merge    squash
                    reader

brief ──> grill ──> build ──> publish ──> PR review ──> address <pr> ──> merge ──> debrief   (delivery: pr)
```

- `base-brief`: research, draft the plan as a file the user reads during the grill, grill and sign off; trivial work gets a short plan on the issue.
- `base-grill`: settle open decisions one question at a time, with a recommendation each.
- `development-build`: build one ticket test-first (`development-tdd`), have a fresh subagent review the branch (`development-review branch`), fix its findings (`development-address branch`), then deliver by the repo's mode.
- `development-review`: review a branch or PR; in branch mode no PR is needed and the review is saved to the project knowledge store with its `reviewed_head` and `verdict`; in PR mode it posts labelled findings (Crucial, Important, Suggestion, Question, Hint, Remark).
- `development-address`: fix what review found and what CI reports; in branch mode, loop with the review until `verdict: merge` at HEAD; in PR mode, refresh the PR body and hand back for re-review. Never merges.
- `development-land` (`delivery: local`): land a reviewed branch on the base branch with `--ff-only` or `--squash`, after checking the review's verdict and head. Never pushes unless asked.
- `collab-publish` (`delivery: pr`, collab set): open the PR with What, Why, How to test and Reviewer notes; mark it ready once CI is green.
- `development-test`: run the plan's How to test steps against a fresh build and post a verdict per step.
- `base-debrief`: at the end, report decisions, lessons and friction, and file them.

## Development extras (development set)

- `development-codify`: turn a repeated mechanical mistake into a check.

## Collaboration (collab set)

- `collab-triage-prs`: which open PRs need attention, and the command for each.

## Architecture lane (architecture set)

- `architecture-optimize`: measured performance work.

## Quality lane (quality set)

- `quality-fix-bug`: find the cause of a defect before anyone fixes it.

## Setup and knowledge (base set)

- `base-setup-repo`: write or migrate `CONTRIBUTING.md`, `docs/contributing/` and `docs/agents/issue-tracker.md`; `e2e` and `development-review` parts on demand.
- `base-research`: a source-backed report, saved privately.
- `base-project-knowledge`: set up or tidy the private store.
- `base-guide`: this map, and what to run next.
