# Local development

Run the CLI against the working tree with a scratch home. This keeps the test config and installed files separate from the setup you use every day.

## Prerequisites

- Go at the version set in `go.mod`.
- `jq`, which the JSON config check uses.
- `curl`, which `make lint` uses to download a pinned golangci-lint into `target/`.

## Try the CLI

From the repository root:

```sh
make install
scratch=$(mktemp -d)
skillset init "$PWD" --home "$scratch" --host claude,codex
skillset install --home "$scratch" --dry-run
skillset install --home "$scratch" --auto-apply
skillset uninstall --home "$scratch" --dry-run
skillset uninstall --home "$scratch"
```

`init` saves the checkout as a local source and selects all sets in a fresh config when you pass only `--host`. `install` copies assets from `config/`; run it again after changing a set because the installed files are not live links into the source. Run `make install` again after changing Go code.

To regenerate just this checkout's committed skills, instructions and hook scripts, run `make repo-skills`. This reads the working tree and does not create an install config or lockfile. With Go dependencies already cached, it runs offline. `make validate` checks the generated files for drift.
