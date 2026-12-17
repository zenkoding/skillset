package main

import (
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/spf13/cobra"

	"github.com/zenkoding/skillset/internal/catalog"
	"github.com/zenkoding/skillset/internal/render"
	"github.com/zenkoding/skillset/internal/source"
)

func newUpgradeCmd(opts *options, in io.Reader) *cobra.Command {
	var flags installFlags
	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Refresh the configured source and install its sets",
		Long: `Re-render the configured sets from a local directory, the current head of a
branch, or the latest stable release when using a vX.Y.Z tag. Other tags are
reinstalled only if needed, not advanced to new tags. Commit pins stay fixed.`,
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
			if cmd.Flags().Changed("set") {
				return fmt.Errorf("upgrade uses the sets in the config: to change them, run skillset install --set <sets>")
			}
			prev := cfg.Sources[0]
			src, commit, kind, err := resolveUpgrade(cmd, prev)
			if err != nil {
				return err
			}
			if kind == source.KindCommit {
				cmd.Printf("source %s is pinned to commit %s; nothing to upgrade\n", src.Name, commit)
				return nil
			}
			old, hasLock, err := render.ReadScopedLock(scope)
			if err != nil {
				return err
			}
			c, commit, err := openSource(cmd, scope, src, sourceRevision{commit: commit})
			if err != nil {
				return err
			}
			spec, p, err := planInstall(scope, c, cfg, src, commit, flags.force, nil)
			if err != nil {
				return err
			}
			refChanged := src.Ref != prev.Ref
			if refChanged {
				cmd.Printf("ref: %s → %s\n", prev.Ref, src.Ref)
			}
			if src.URL != "" {
				before := short(old.Sources[src.Name].Commit)
				if before == "" {
					before = "(new)"
				}
				cmd.Printf("commit: %s → %s\n", before, short(commit))
			}
			versionsChanged := reportUpgradeVersions(cmd, old, spec)
			// Check the lock and ref as well as file changes: e.g. a new
			// tag may point to the same commit, or only set versions changed.
			changed := !hasLock || refChanged || !maps.Equal(old.Sources, spec.Sources) || versionsChanged || p.HasChanges()
			if !changed && p.Err() == nil {
				for _, n := range p.Notes {
					cmd.Println(n)
				}
				cmd.Printf("source %s is already up to date\n", src.Name)
				return nil
			}
			// Offer the optional import only after detecting an upgrade. It
			// should not turn an otherwise up-to-date install into a change.
			if confirmImport := opts.confirmClaudeImport(cmd, in, scope, flags); changed && p.Err() == nil && confirmImport != nil {
				_, p, err = planInstall(scope, c, cfg, src, commit, flags.force, confirmImport)
				if err != nil {
					return err
				}
			}
			apply := func() error {
				if err := p.Apply(); err != nil {
					if refChanged {
						return upgradeRecovery(err, src.Ref)
					}
					return err
				}
				if refChanged {
					cfg.Sources[0] = src
					if err := scope.WriteConfig(cfg); err != nil {
						return upgradeRecovery(err, src.Ref)
					}
				}
				return nil
			}
			if err := opts.runInstallPlan(cmd, in, p, flags, "Upgrade?", changed, apply); err != nil || flags.dryRun {
				return err
			}
			reportInstalled(cmd, scope, p)
			return nil
		},
	}
	flags.bind(cmd)
	return cmd
}

func resolveUpgrade(cmd *cobra.Command, src catalog.Source) (catalog.Source, string, source.RefKind, error) {
	if src.Path != "" {
		return src, "", 0, nil
	}
	ctx := cmd.Context()
	commit, kind, err := source.Resolve(ctx, src.URL, src.Ref)
	if err != nil || kind != source.KindTag {
		return src, commit, kind, err
	}
	current, ok := source.ParseSemver(src.Ref)
	if !ok {
		cmd.Printf("tag %s: non-semver/pre-release tags are not auto-bumped\n", src.Ref)
		return src, commit, kind, nil
	}
	latest, err := source.LatestTag(ctx, src.URL)
	if err != nil {
		return src, "", kind, err
	}
	next, _ := source.ParseSemver(latest) // LatestTag returns only strict release tags.
	if next.Compare(current) <= 0 {
		return src, commit, kind, nil
	}
	commit, kind, err = source.Resolve(ctx, src.URL, latest)
	if err == nil && kind != source.KindTag {
		err = fmt.Errorf("release tag %s no longer exists in %s", latest, src.URL)
	}
	src.Ref = latest
	return src, commit, kind, err
}

func upgradeRecovery(err error, ref string) error {
	return fmt.Errorf("%w; run skillset upgrade --auto-apply to finish moving to %s", err, ref)
}

func reportUpgradeVersions(cmd *cobra.Command, old render.Lock, spec *render.Spec) bool {
	changed := false
	for _, name := range spec.Order {
		prev, ok := old.Sets[name]
		next := spec.Sets[name].Version
		before := prev.Version
		if !ok {
			before = "(new)"
		}
		cmd.Printf("  %s: %s → %s\n", name, before, next)
		changed = changed || !ok || prev.Version != next
	}
	for _, name := range slices.Sorted(maps.Keys(old.Sets)) {
		if _, ok := spec.Sets[name]; !ok {
			cmd.Printf("  %s: %s → (removed)\n", name, old.Sets[name].Version)
			changed = true
		}
	}
	return changed
}
