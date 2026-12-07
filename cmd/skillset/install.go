package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zenkoding/skillset/internal/catalog"
	"github.com/zenkoding/skillset/internal/render"
)

func newInstallCmd(opts *options, in io.Reader) *cobra.Command {
	var hosts []string
	var autoApply, force, dryRun bool
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Render the chosen sets for each host into HOME",
		Long: `Render the sets in ~/.config/skillset/config.toml for each host: skills into
~/.agents/skills (linked from ~/.claude/skills for Claude), merged
instructions, hook scripts, dcg packs, MCP servers and output styles. Entries
in files you also edit (settings.json, hooks.json, config.toml, CLAUDE.md,
AGENTS.md) are added and removed one by one, never rewritten. What was
installed is recorded in ~/.config/skillset/skillset.lock.json.

With --set or --host, the config is updated first. Run skillset init before
the first install.`,
		Example: `  skillset install
  skillset install --host claude,pi --set base --dry-run
  skillset install --auto-apply`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed("catalog") || cmd.Flags().Changed("url") {
				return errors.New("install reads its source from the config: to use a local catalog, run skillset init <dir>")
			}
			if opts.home == "" {
				return errors.New("no home directory: set HOME or --home")
			}
			cfg, ok, err := catalog.ReadConfig(opts.home)
			if err != nil {
				return err
			}
			if !ok || len(cfg.Sources) != 1 {
				return fmt.Errorf("no source in %s: run skillset init first", catalog.ConfigPath(opts.home))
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
			src := cfg.Sources[0]
			c, commit, err := opts.openSource(cmd, src)
			if err != nil {
				return err
			}
			local, err := c.LoadLocal(opts.home)
			if err != nil {
				return err
			}
			sel, err := c.Select(cfg.Sets, cfg.Hosts, local)
			if err != nil {
				return err
			}
			spec, err := render.Render(opts.home, src.Name, commit, sel)
			if err != nil {
				return err
			}
			p, err := render.PlanInstall(opts.home, spec, force)
			if err != nil {
				return err
			}
			cmd.Print(p)
			if err := p.Err(); err != nil {
				return err
			}
			if dryRun {
				return nil
			}
			if p.HasChanges() && !autoApply {
				if !isTerminal(in) {
					return errors.New("no terminal to confirm on: pass --auto-apply")
				}
				cmd.Print("Install? [y/N] ")
				line, _ := bufio.NewReader(in).ReadString('\n')
				if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
					return errors.New("cancelled")
				}
			}
			if err := p.Apply(); err != nil {
				return err
			}
			if changed {
				if err := catalog.WriteConfig(opts.home, cfg); err != nil {
					return err
				}
			}
			cmd.Printf("installed %s into %s\n", strings.Join(p.Sets, ", "), filepath.Clean(opts.home))
			for _, n := range spec.Notes {
				cmd.Println(n)
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&hosts, "host", nil, "hosts to install for: "+strings.Join(catalog.Hosts, ", "))
	cmd.Flags().BoolVar(&autoApply, "auto-apply", false, "install without asking")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite files changed since skillset installed them")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show the plan and change nothing")
	return cmd
}
