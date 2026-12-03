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

One ticket, from problem to merged PR.

```
brief ──> grill ──> build ──> publish ──> review ──> address ──> (merge) ──> debrief
plan      settled   tdd,      PR with     labelled   fixes,                  decisions,
file +    decisions checks,   reviewer    findings   re-review               friction
companion           fresh-    notes
                    reader
                    review
```

- `base-brief`: research, draft the plan as a file the user reads during the grill, grill and sign off; trivial work gets a short plan on the issue.
- `base-grill`: settle open decisions one question at a time, with a recommendation each.
- `development-build`: build one ticket test-first (`development-tdd`), have a fresh subagent review the branch (`review branch`), fix its findings (`address branch`), then open the PR.
- `development-publish`: open the PR with What, Why, How to test and Reviewer notes; mark it ready once CI is green.
- `development-review`: review a PR and post labelled findings (Crucial, Important, Suggestion, Question, Hint, Remark); in branch mode, review a branch and return the findings without posting.
- `development-address`: fix what review found and what CI reports, refresh the PR body, hand back for re-review; in branch mode, fix a branch review's findings locally. Never merges.
- `development-test`: run the plan's How to test steps against a fresh build and post a verdict per step.
- `base-debrief`: at the end, report decisions, lessons and friction, and file them.

## Development extras (development set)

- `development-codify`: turn a repeated mechanical mistake into a check.

## Triage (triage set)

- `triage-prs`: which open PRs need attention, and the command for each.

## Architecture lane (architecture set)

- `architecture-optimize`: measured performance work.

## Quality lane (quality set)

- `quality-fix-bug`: find the cause of a defect before anyone fixes it.

## Setup and knowledge (base set)

- `base-setup-repo`: write or migrate `CONTRIBUTING.md`, `docs/contributing/` and `docs/agents/issue-tracker.md`; `e2e` and `development-review` parts on demand.
- `base-research`: a source-backed report, saved privately.
- `base-project-knowledge`: set up or tidy the private store.
- `base-guide`: this map, and what to run next.
