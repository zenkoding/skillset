# Contributing to <project>

<One paragraph: what the project is and who works on it.>

## Start here

```sh
<clone and first-run commands>
```

## Dev docs

| Doc | Read it when |
| --- | --- |
| [Local development](docs/contributing/local-dev.md) | running the project on your machine |
| [Testing](docs/contributing/testing.md) | running or writing tests, or running the app as a reviewer would |
| [Issues](docs/contributing/issues.md) | filing, triaging or picking up work |
| [Docs](docs/contributing/docs.md) | writing or finding a plan, spec or other doc |
| <`ARCHITECTURE.md`, `CONTEXT.md`, `VISION.md`, `REVIEW.md`, `docs/rfcs/` when present> | <when to read each> |

## Making a change

- **Delivery**: `<local | pr>`. <`local` (solo and private repos): work on a branch or worktree, review it locally, and land it on `<default branch>` with `<--ff-only | --squash>`; no forge PR is required. `pr` (collaborative repos): open a PR from the branch and merge it through the forge.>
- Branch from `<default branch>`; one change per branch.
- <With `pr`: PRs merge by squash.> <With `local` and `--squash`: a branch lands as one commit.> The PR title and body become the commit message, so the body's **Why** records any decision the change makes: "Chose X over Y because Z".
- <commit or PR conventions the repo already uses>
