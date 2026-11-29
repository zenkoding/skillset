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

- `envision`: turn a rough idea into a `VISION.md` change, with research and a mockup or PoC (`build-poc`).
- `scope-milestone`: pick the next milestone from the gap between today and the vision.
- `shape-epic`: turn one epic into a spec and vertical-slice feature tickets.
- `retrospect`: after an epic or milestone, turn friction into skill, doc and check fixes; runs `codify` for repeated mistakes.
- `create-rfc`, `update-rfc`: write or revise an RFC for a contract other code depends on.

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

- `brief`: research, draft the plan as a file the user reads during the grill, grill and sign off; trivial work gets a short plan on the issue.
- `grill`: settle open decisions one question at a time, with a recommendation each.
- `build`: build one ticket test-first (`tdd`), have a fresh subagent review the branch (`review branch`), fix its findings (`address branch`), then open the PR.
- `publish`: open the PR with What, Why, How to test and Reviewer notes; mark it ready once CI is green.
- `review`: review a PR and post labelled findings (Crucial, Important, Suggestion, Question, Hint, Remark); in branch mode, review a branch and return the findings without posting.
- `address`: fix what review found and what CI reports, refresh the PR body, hand back for re-review; in branch mode, fix a branch review's findings locally. Never merges.
- `test`: run the plan's How to test steps against a fresh build and post a verdict per step.
- `debrief`: at the end, report decisions, lessons and friction, and file them.

## Development extras (development set)

- `codify`: turn a repeated mechanical mistake into a check.

## Triage (triage set)

- `triage-prs`: merge the PRs that pass the merge gate, send the rest to a person or to the next skill.
- `triage-issues`: validate open issues, label them, ask for missing facts, and close the ones evidence settles.

## Architecture lane (architecture set)

Finds drift from the documented architecture and performance hotspots, and fixes them through the build loop.

```
find-drift    ──> triage-issues ──> fix-drift ──> publish ──> review ──> triage-prs
find-hotspots                       optimize      (build loop)
issues           ready-for-agent    trivial: PR, else: brief
```

- `find-drift`: compare the code against `ARCHITECTURE.md` and recorded decisions; file each deviation.
- `fix-drift`: bring one drift issue back in line, behaviour unchanged; trivial moves get a PR, others go to `brief`.
- `find-hotspots`: find where time, memory or money goes, from the telemetry store in `docs/contributing/performance.md`; file each hotspot with baseline numbers.
- `optimize`: take one hotspot to a measured improvement; trivial changes get a PR, larger ones go to `brief`.

## Quality lane (quality set)

Finds bugs and security problems and fixes them through the build loop.

```
find-bugs / find-vulns ──> triage-issues ──> fix-bug ──> publish ──> review ──> triage-prs
issues or private          ready-for-agent   trivial: test + PR       (build loop)
advisories                                   else: brief
```

- `find-bugs`: hunt for defects in an area, prove each with a failing check, file the proven ones.
- `find-vulns`: hunt for vulnerabilities; on public repos report them as private security advisories.
- `fix-bug`: find the cause of a defect; fix it test-first when trivial, otherwise hand it to `brief`.

## Setup and knowledge (base set)

- `setup-repo`: write or migrate `CONTRIBUTING.md`, `docs/contributing/` and `docs/agents/issue-tracker.md`; `e2e`, `review` and `performance` parts on demand.
- `research`: a source-backed report, saved privately.
- `project-knowledge`: set up or tidy the private store.
- `guide`: this map, and what to run next.
