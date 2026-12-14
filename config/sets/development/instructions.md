## Development skills

The local-first loop runs `base-brief`, `base-grill`, `development-build`, `development-tdd`, `development-review`, `development-address`, `development-test`, `development-land` and `base-debrief` on Git branches and worktrees, with no forge PR as a gate, one ticket at a time. Repos that deliver through pull requests (`delivery: pr`) add `collab-publish` when installed. Reach for these on your own:

- I sign off a plan in `base-brief`: run `development-build` on its ticket, unattended.
- Writing code for a feature or a fix: work test-first with `development-tdd`.
- I ask to review a branch or a PR: run `development-review` (`branch` mode needs no PR).
- A branch or PR has review findings, failing CI or a conflict with its base: run `development-address`.
- A branch is reviewed with `verdict: merge` at its head and the repo delivers locally: run `development-land`.
- I ask to open or update a PR: run `collab-publish` when installed.
- The same mechanical mistake shows up twice: offer `development-codify`.
