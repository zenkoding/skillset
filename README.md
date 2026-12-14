# skillset

Build your own agent setup for supported agents (Claude Code, Codex and pi) from composable **sets**: instructions, skills, hooks and dcg packs. Built for solo developers on local machines first, with team and forge collaboration as an opt-in layer (see [VISION.md](VISION.md)). Runtime state and credentials stay local.

## Quick start

```sh
go install github.com/zenkoding/skillset/cmd/skillset@latest

skillset init        # pick a source (default zenkoding/skillset@main), hosts and sets
skillset plan        # preview what changes in your home directory
skillset apply       # install
skillset update      # move to the newest release tag, then apply
skillset uninstall   # remove what apply installed (--dry-run to preview)
```

`init` takes a source: a git URL or `owner/repo`, with an optional `@ref` (a branch, a tag or a full commit hash), or a local directory. It writes `~/.config/skillset/config.toml` with the source, hosts and sets, and warns when dcg is missing. `plan`, `apply` and `update` do not read the source yet: they install from the release pin or `--catalog`.

`skillset update --ref <tag>` switches back to an older release, and `--ref main` follows main.

The dcg binary installs separately; `skillset apply` links each set's dcg packs into `~/.config/dcg/packs/`:

```sh
curl -fsSL "https://raw.githubusercontent.com/Dicklesworthstone/destructive_command_guard/main/install.sh" | bash -s -- --no-configure --easy-mode
```

## How it works

```
~/.config/skillset/config.toml  (hosts + sets) ─┐
~/.config/skillset/lock.toml    (pinned tag)  ──┼─> fetch this repo @tag -> ~/.cache/skillset/<tag>/
                                                │
chosen sets in dependency order + ~/.config/skillset/local/ (always last)
  ├─ instructions: instructions.md + instructions.<host>.md -> ~/.claude/CLAUDE.md, ~/.codex/AGENTS.md, and pi's instructions file
  └─ skills, hook scripts, dcg packs, output styles: symlinks into the cached catalog
```

- **Catalog**: the `config/` directory of this repo. `apply` and `update` fetch it at a release tag; the previous tag stays cached for rollback.
- **Sets** are self-contained directories under `config/sets/<name>/`, each with a `set.toml` and a version.
- **Local set**: personal additions go in `~/.config/skillset/local/`, in the same layout (`instructions.md`, `skills/local-<name>/`, optional `set.toml`), with real files rather than symlinks. It is applied last.
- Without a saved config, every set is installed for both hosts.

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

### What apply does

- Each skill directory is linked by its prefixed name into `~/.claude/skills`, and for Codex into `~/.codex/skills` and `~/.agents/skills`.
- Instructions are rendered into the catalog's gitignored `build/` and linked from `~/.claude/CLAUDE.md` and `~/.codex/AGENTS.md`.
- On Claude, each set's hook scripts are linked into `~/.claude/hooks/` and its output styles into `~/.claude/output-styles/`. Each set's dcg packs are linked into `~/.config/dcg/packs/`.
- `apply` does not yet register hooks or MCP servers, write Claude settings, or write the dcg config: sets declare them, and later releases install them as entries skillset owns. An existing `~/.claude/settings.json` is left as it is.
- Links are recorded in `~/.local/state/skillset/installed-links.json`. Recorded links that are no longer wanted are removed, only when they point into the catalog. Anything else in the way is a clash: nothing changes and every clash is listed. A real `~/.claude/CLAUDE.md` is a clash too: move it aside and rerun.
- `.docs/` is added once to git's global excludes file, so a `<repo>/.docs` link to a private project knowledge store is never committed.

## Developing

The Makefile is for local development. `make install` puts a binary built from this checkout on your Go bin path. Pass `--catalog` so it reads this checkout's `config/` instead of the pinned release: links point into the working tree and edits are live.

```sh
make install                                 # install the binary from this checkout
skillset init "$PWD"                         # pick hosts and sets from this checkout
skillset --catalog "$PWD/config" plan        # preview
skillset --catalog "$PWD/config" apply       # install from the working tree
skillset --catalog "$PWD/config" uninstall   # remove it (--dry-run to preview)
make validate                                # lint, build, test, doc-rot guard
make help                                    # everything else
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the workflow.
