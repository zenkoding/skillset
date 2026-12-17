package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/zenkoding/skillset/internal/catalog"
	"github.com/zenkoding/skillset/internal/render"
	"github.com/zenkoding/skillset/internal/source"
)

func newInstallCmd(opts *options, in io.Reader) *cobra.Command {
	var hosts []string
	var flags installFlags
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Render the chosen sets for each host into HOME or the current repository",
		Long: `Render the sets in ~/.config/skillset/config.toml for each host: skills into
~/.agents/skills (linked from ~/.claude/skills for Claude), merged
instructions, hook scripts, dcg packs, MCP servers and output styles. Entries
in files you also edit (settings.json, hooks.json, config.toml, CLAUDE.md,
AGENTS.md) are added and removed one by one, never rewritten. What was
installed is recorded in ~/.config/skillset/skillset.lock.json.

Inside a Git worktree with skillset.toml at its root, install uses that config
and writes to the repository instead. Use --home <dir> to override detection.

Without flags, choose sets in an interactive picker. With --set or --host,
supply your choices directly. The config is updated only after installing.
Run skillset init before the first install.`,
		Example: `  skillset install
  skillset install --host claude,pi --set base --dry-run
  skillset install --auto-apply`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scope, _, err := opts.commandScope(cmd, true)
			if err != nil {
				return err
			}
			cfg, err := readInstallConfig(cmd, scope)
			if err != nil {
				return err
			}
			wizard := true
			for _, name := range []string{"set", "host", "auto-apply", "dry-run", "force"} {
				wizard = wizard && !cmd.Flags().Changed(name)
			}
			if wizard && !opts.isTTY(in) {
				return errors.New("no terminal for the set picker: pass --auto-apply or --dry-run")
			}
			changed := false
			if len(hosts) > 0 {
				for _, h := range hosts {
					if !contains(catalog.Hosts, h) {
						return fmt.Errorf("unknown host %q; use one of %s", h, strings.Join(catalog.Hosts, ", "))
					}
				}
				cfg.Hosts, changed = hosts, true
			}
			if len(opts.sets) > 0 {
				cfg.Sets, changed = opts.sets, true
			}
			lock, _, err := render.ReadScopedLock(scope)
			if err != nil {
				return err
			}
			src := cfg.Sources[0]
			c, commit, err := openSource(cmd, scope, src, installRevision(src, lock.Sources[src.Name]))
			if err != nil {
				return err
			}
			if wizard {
				picked, err := opts.pickSets(c, slices.Clone(cfg.Sets), in, cmd.OutOrStdout())
				if err != nil {
					return err
				}
				changed = !slices.Equal(slices.Sorted(slices.Values(picked)), slices.Sorted(slices.Values(cfg.Sets)))
				cfg.Sets = picked
			}
			confirmImport := opts.confirmClaudeImport(cmd, in, scope, flags)
			_, p, err := planInstall(scope, c, cfg, src, commit, flags.force, confirmImport)
			if err != nil {
				return err
			}
			if err := opts.runInstallPlan(cmd, in, p, flags, "Install?", p.HasChanges(), p.Apply); err != nil || flags.dryRun {
				return err
			}
			if changed {
				if err := scope.WriteConfig(cfg); err != nil {
					return err
				}
			}
			reportInstalled(cmd, scope, p)
			if scope.Kind == catalog.ScopeHome && !flags.autoApply && opts.isTTY(in) {
				offerSetup(cmd, bufio.NewReader(in))
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&hosts, "host", nil, "hosts to install for: "+strings.Join(catalog.Hosts, ", "))
	flags.bind(cmd)
	return cmd
}

// installRevision reuses a moving ref's lock only for the same Git source.
// A full SHA in the config always wins, and legacy locks without identity
// must resolve the ref again before it can be pinned.
func installRevision(src catalog.Source, locked render.SourceLock) sourceRevision {
	if src.URL == "" {
		return sourceRevision{}
	}
	if commit := source.CommitRef(src.Ref); commit != "" {
		return sourceRevision{commit: commit}
	}
	if locked.Commit != "" && locked.URL == src.URL && locked.Ref == src.Ref {
		return sourceRevision{commit: locked.Commit, locked: true}
	}
	return sourceRevision{}
}

type installFlags struct {
	autoApply, force, dryRun bool
}

func (f *installFlags) bind(cmd *cobra.Command) {
	bindRepoFlag(cmd)
	cmd.Flags().BoolVar(&f.autoApply, "auto-apply", false, "install without asking")
	cmd.Flags().BoolVar(&f.force, "force", false, "overwrite files changed since skillset installed them")
	cmd.Flags().BoolVar(&f.dryRun, "dry-run", false, "show the plan and change nothing")
}

func readInstallConfig(cmd *cobra.Command, scope catalog.Scope) (catalog.Config, error) {
	if cmd.Flags().Changed("catalog") || cmd.Flags().Changed("url") {
		return catalog.Config{}, fmt.Errorf("%s reads its source from the config: to use a local catalog, run skillset init <dir>", cmd.Name())
	}
	if err := requireHome(scope); err != nil {
		return catalog.Config{}, err
	}
	cfg, ok, err := scope.ReadConfig()
	if err != nil {
		return cfg, err
	}
	if !ok || len(cfg.Sources) != 1 {
		init := "skillset init"
		if scope.Kind == catalog.ScopeRepo {
			init += " --repo"
		}
		return cfg, fmt.Errorf("no source in %s: run %s first", scope.ConfigPath(), init)
	}
	return cfg, nil
}

func planInstall(scope catalog.Scope, c *catalog.Catalog, cfg catalog.Config, src catalog.Source, commit string, force bool, confirmImport func() (bool, error)) (*render.Spec, *render.Plan, error) {
	var local *catalog.Set
	if scope.Kind == catalog.ScopeHome {
		var err error
		local, err = c.LoadLocal(scope.Root)
		if err != nil {
			return nil, nil, err
		}
	}
	sel, err := c.Select(cfg.Sets, cfg.Hosts, local)
	if err != nil {
		return nil, nil, err
	}
	spec, err := render.RenderScoped(scope, src, commit, sel, confirmImport)
	if err != nil {
		return nil, nil, err
	}
	p, err := render.PlanScopedInstall(scope, spec, force)
	return spec, p, err
}

func (o *options) confirmClaudeImport(cmd *cobra.Command, in io.Reader, scope catalog.Scope, flags installFlags) func() (bool, error) {
	if scope.Kind != catalog.ScopeRepo || flags.dryRun || flags.autoApply || !o.isTTY(in) {
		return nil
	}
	return func() (bool, error) {
		return o.confirm("Prepend @AGENTS.md to CLAUDE.md?", in, cmd.OutOrStdout())
	}
}

func (o *options) runInstallPlan(cmd *cobra.Command, in io.Reader, p *render.Plan, flags installFlags, prompt string, needsConfirm bool, apply func() error) error {
	cmd.Print(p)
	if err := p.Err(); err != nil {
		return err
	}
	if flags.dryRun {
		return nil
	}
	if needsConfirm && !flags.autoApply {
		if !o.isTTY(in) {
			return errors.New("no terminal to confirm on: pass --auto-apply or --dry-run")
		}
		ok, err := o.confirm(prompt, in, cmd.OutOrStdout())
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("cancelled")
		}
	}
	notes := len(p.Notes)
	err := apply()
	for _, n := range p.Notes[notes:] {
		cmd.Println(n)
	}
	return err
}

func reportInstalled(cmd *cobra.Command, scope catalog.Scope, p *render.Plan) {
	cmd.Printf("installed %s into %s\n", strings.Join(p.Sets, ", "), scope.Root)
}

func confirm(prompt string, in io.Reader, out io.Writer) (bool, error) {
	var ok bool
	form := huh.NewForm(huh.NewGroup(huh.NewConfirm().Title(prompt).Value(&ok))).WithInput(in).WithOutput(out)
	err := form.Run()
	return ok, err
}

func confirmed(input *bufio.Reader) bool {
	line, _ := input.ReadString('\n')
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "y" || a == "yes"
}
