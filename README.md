# skillset

Build your own agent setup for supported agents (Claude Code, Codex and pi) from composable **sets**: instructions, skills, hooks and dcg packs. Built for solo developers on local machines first, with team and forge collaboration as an opt-in layer (see [VISION.md](VISION.md)). Runtime state and credentials stay local.

## Quick start

```sh
go install github.com/zenkoding/skillset/cmd/skillset@latest

skillset init                 # choose hosts and sets; default source is zenkoding/skillset@main
skillset install --dry-run    # preview the saved selection
skillset install --auto-apply # install the saved selection
```

`init` takes a Git URL or `owner/repo` with an optional `@ref` (a branch, tag or full commit hash). It also accepts a local directory containing `config/`. It saves the source, hosts and sets in `~/.config/skillset/config.toml`. Use `skillset install` to pick a different set selection, or pass `--set` and `--host` to supply choices directly.

The dcg binary is separate. Skillset installs the packs and config entries declared by the sets, but it does not install dcg itself:

```sh
curl -fsSL "https://raw.githubusercontent.com/Dicklesworthstone/destructive_command_guard/main/install.sh" | bash -s -- --no-configure --easy-mode
```

## How it works

`skillset install` reads the saved config, loads the selected sets and includes any sets they require. For Git sources, it records the resolved commit in `~/.config/skillset/skillset.lock.json` and reuses that commit on subsequent installs of the same source and ref. Local sources are read from disk on each run.

Run `skillset upgrade` to refresh a branch, advance a stable `vX.Y.Z` tag to the newest stable release, or pick up edits in a local source. A source pinned to a full commit stays fixed. To switch refs yourself, run `skillset init <source>@<ref>` and then install.

Run `skillset doctor` to check for missing files, edits to installed files, or state left by an older installer. It reports what to fix without fetching or writing files. `skillset uninstall --dry-run` previews removal; `skillset uninstall` removes only the files, links and entries recorded in the lockfile and leaves edited files in place. If you have an older install, review and back up any personal additions before following the cleanup advice from `doctor`.

### Repository scope

Run `skillset init --repo <git-source>` to save a team setup in `skillset.toml` at the Git root. Local directory sources are supported only at home scope. Inside a repository with `skillset.toml`, `install`, `upgrade`, `doctor` and `uninstall` use repo scope by default. Pass `--home <dir>` to select a home install instead. Commit the repo config, `.skillset.lock.json` and the files it tracks so teammates get the same setup on a fresh checkout.

`skillset setup` is separate from repo-scope install. With a home config in place, it adds first-time setup instructions to a repository's `AGENTS.md` or `CLAUDE.md`.

### Sets

A set holds skills, hooks, MCP servers, instructions, output styles and dcg packs, and nothing else. Loading a set that holds any other file or manifest key, or a symlink, fails.

```
config/sets/<name>/
  set.toml                  name, version, description, requires, hooks, mcp, dcg
  instructions.md           instructions for every host
  instructions.claude.md    optional, Claude only
  instructions.codex.md     optional, Codex only
  skills/<name>-<skill>/    one directory per skill
  hooks/                    scripts the manifest's hooks run
  dcg/*.yaml                dcg packs
  output-styles/*.md        Claude output styles
```

```toml
# example
name = "development"
version = "1.0.0"
description = "Build loop skills"
requires = ["base"]

[[hooks]]
event = "PreToolUse"              # Claude's event names, which Codex accepts
matcher = "Bash|PowerShell|Monitor"
command = "hooks/guard.sh"        # a file in the set's hooks/

[mcp.docs]                        # installed as development-docs
command = "docs-mcp"
args = ["--stdio"]

[dcg]
enabled = ["kubernetes.kubectl"]  # built-in packs to turn on
```

Every skill carries its set's name as a prefix, in its directory, its frontmatter `name` and every mention of it: `/development-build` on Claude, `$development-build` on Codex. A skill without the prefix fails the checks.

Each set has a semantic version: patch for wording, minor for a new skill, hook or MCP server, major for a removed or renamed one. `make validate` fails when a set changed since its merge base with `main` and its version did not go up.

Reference files that skills in several sets read (the planning loop, the plan template, work sizing) have one canonical copy in `config/shared/`. `make shared` copies each into the skills that link it; the copies are committed, and the checks fail when one differs from its original.

Requires point one way:

```
base  <-  development  <-  product
  ^                    <-  collab
  |                    <-  architecture
  |                    <-  quality
  └── productivity
```

| Set | Holds |
| --- | --- |
| `base` | shared, Claude and Codex instructions; the project knowledge and dcg hooks; dcg packs and pack list; the Dry output style; skills `base-brief`, `base-grill`, `base-debrief`, `base-research`, `base-project-knowledge`, `base-setup-repo`, `base-guide` |
| `development` | when-to-use instructions for its skills; the build loop: `development-build`, `development-tdd`, `development-review`, `development-test`, `development-address`, `development-land`, `development-codify` |
| `collab` | forge PR delivery and PR triage for collaborative repos (requires `base` and `development`): `collab-publish`, `collab-triage-prs` |
| `architecture` | when-to-use instructions for its skills; `architecture-optimize` |
| `quality` | when-to-use instructions for its skills; `quality-fix-bug` |
| `product` | when-to-use instructions for its skills; `product-envision`, `product-scope-milestone`, `product-shape-epic`, `product-retrospect`, `product-build-poc`, `product-create-rfc`, `product-update-rfc` |
| `productivity` | `productivity-i-have-adhd` and the session-start instruction that invokes it; the writing style for docs people read |

A skill names only skills in its own set or a set it requires; a link into any other set says "when installed" right after the name (a test enforces this). The same rule holds for each set's instructions.

Each set's instructions say when to reach for its skills on their own: events and loop order only, since skill descriptions already say what each skill does. A skill a person runs by hand stays out of them.

### What install writes

- Skillset copies each skill into `~/.agents/skills` and links it from `~/.claude/skills` if you selected Claude Code.
- At home scope, merged instructions, hook scripts and dcg packs live under `~/.local/share/skillset`. At repo scope they live under `.agents/skillset`.
- Skillset adds references to the merged instructions and registers supported hooks, MCP servers and dcg packs in the relevant host config. It preserves entries it does not own. Codex may ask you to trust hooks in `/hooks`.
- If you edit a file skillset owns, install reports the change. Review the diff before using `--force` to replace it.
- At home scope, skillset adds `.docs/` to Git's global excludes file so links to private project knowledge are not committed.

## Developing

Run `make repo-skills` to regenerate the checkout's committed skills, instructions and hook scripts from `config/`. It doesn't install into your home directory. To try the CLI against the working tree, see [local development](docs/contributing/local-dev.md) for a scratch-home workflow.

See [CONTRIBUTING.md](CONTRIBUTING.md) for the workflow.
