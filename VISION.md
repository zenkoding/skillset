# Vision

`skillset` is a portable, host-neutral agent setup built for **solo developers on local machines first**. Team and forge collaboration is an opt-in layer on top, never a prerequisite.

## The local-first inner loop

The core loop runs on Git branches and worktrees, with no remote pull request as a gate:

`base-brief` + `base-grill` → `development-build` (worktree or branch, with `development-tdd`) → `development-review` (branch mode) → `development-address` (branch mode) → `development-test` → `development-land` → `base-debrief`

Tasks stay in this core loop. Breaking down and prioritizing work matters solo too, so it is supported behind `base-setup-repo`'s tracker adapter: `beads`, local files, GitHub Issues or Linear.

## Pluggable delivery

A repo declares its delivery mode (`base-setup-repo` writes it into `CONTRIBUTING.md` and `AGENTS.md`):

- **`local`** (default for solo and private repos): worktree and branch, then a review artifact in the private project knowledge store at `<store>/notes/<objective>/review.md` (front-matter: `reviewed_head`, `base`, `verdict`), then `development-land`. Landing is `--ff-only` by default or `--squash` when the repo wants one commit per task, with `Reviewed-head:` and `Plan:` trailers.
- **`pr`** (collaborative and public repos): the same branch and review artifact, then `collab-publish`, the forge PR, CI and review, and `development-address <pr>`.

The review criteria are the same in both modes; only the delivery differs.

## Host-neutral and host-specific

`skillset` owns what is portable: skills, instructions, `dcg` packs and the plain-file renderers for `claude`, `codex` and `pi`. Host-specific extensions, TUI configuration, model routing and private or organisation configuration live outside `skillset`, in host-specific setups.

## Sets

```
base  <-  development  <-  collab
  ^                    <-  product
  |                    <-  quality
  |                    <-  architecture
  └── productivity
```

- `base`: shared instructions, project knowledge, dcg, planning and setup skills.
- `development`: the local-first build loop, ending in `development-land`.
- `collab`: forge PR delivery and PR triage, for repos that choose `delivery: pr`.
- `product`, `quality`, `architecture`: product, bug and performance lanes on top of `development`.
- `productivity`: personal workflow aids on top of `base`.

## Non-goals

- Requiring a forge, a remote or a team to get the full build loop.
- Shipping host-specific extensions, model routing or private and organisation configuration.
- Pushing, force-pushing or merging remotely on the user's behalf without being asked.
