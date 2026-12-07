# Agent instructions: <project>

Read [CONTRIBUTING.md](CONTRIBUTING.md) first: it indexes the dev docs, and everything a human contributor needs applies to you too.

Tracker commands and the rule on which plan sections you may edit are in [docs/agents/issue-tracker.md](docs/agents/issue-tracker.md).

## Delivery

Delivery: `<local | pr>`. Merge strategy: `<--ff-only | --squash>`. <`local`: after `development-review` when installed returns `verdict: merge` at HEAD in branch mode, land with `development-land` when installed; never open a PR or push unless asked. `pr`: publish with `collab-publish` when installed.>

## Agent-only rules

- <rules only an agent needs, e.g. which skills to use, what never to run>
- <when the docs store is Notion or Google Docs: reach it through that connector's tools>
