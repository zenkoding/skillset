// Command skillset installs sets from a configured source into the user's
// home directory or a Git repository.
//
//	skillset init      choose a source, hosts and sets
//	skillset install   render the chosen sets (use --dry-run to preview)
//	skillset upgrade   refresh the configured source and install its sets
//	skillset doctor    check config and installation for issues
//	skillset setup     add a first-time repository setup block
//	skillset uninstall remove what the lockfile records
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/zenkoding/skillset/internal/catalog"
	"github.com/zenkoding/skillset/internal/render"
)

// CatalogDir is the catalog inside the source repository.
const CatalogDir = "config"

// silentError signals command failure after it has already been reported.
type silentError struct{ err error }

func (e silentError) Error() string { return e.err.Error() }
func (e silentError) Unwrap() error { return e.err }

func main() {
	if err := newRootCmd(os.Stdin, os.Stdout).Execute(); err != nil {
		var silent silentError
		if !errors.As(err, &silent) {
			fmt.Fprintln(os.Stderr, "error:", err)
		}
		os.Exit(1)
	}
}

type options struct {
	home string
	sets []string

	isTTY    func(io.Reader) bool
	pickSets func(*catalog.Catalog, []string, io.Reader, io.Writer) ([]string, error)
	confirm  func(string, io.Reader, io.Writer) (bool, error)
}

func newRootCmd(in io.Reader, out io.Writer) *cobra.Command {
	return newRootCmdWithOptions(in, out, &options{isTTY: isTerminal, pickSets: pickSets, confirm: confirm})
}

func newRootCmdWithOptions(in io.Reader, out io.Writer, opts *options) *cobra.Command {
	root := &cobra.Command{
		Use:           "skillset",
		Short:         "Install agent instructions, skills and settings from composable sets",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(out)
	root.PersistentFlags().StringVar(&opts.home, "home", os.Getenv("HOME"), "home directory to install into")
	root.PersistentFlags().StringSliceVar(&opts.sets, "set", nil, "sets to install, with what they require (default: config, else all for init)")

	root.AddCommand(newInitCmd(opts, in), newInstallCmd(opts, in), newUpgradeCmd(opts, in), newSetupCmd(opts), newDoctorCmd(opts), newUninstallCmd(opts))
	return root
}

func newUninstallCmd(opts *options) *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove installed entries, links and unedited files recorded in the lockfile",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scope, gitRoot, err := opts.commandScope(cmd, true)
			if err != nil {
				return err
			}
			if err := requireHome(scope); err != nil {
				return err
			}
			if scope.Kind == catalog.ScopeHome && gitRoot != "" {
				// A repo whose config was removed no longer auto-selects repo
				// scope. Don't silently uninstall the user's home setup.
				if _, err := os.Lstat(filepath.Join(gitRoot, catalog.RepoLockName)); err == nil {
					return errors.New("repo lockfile exists without skillset.toml: use --repo to remove that install or --home <dir> to remove a home install")
				} else if !errors.Is(err, fs.ErrNotExist) {
					return err
				}
			}
			removed, kept, err := render.UninstallScoped(scope, dryRun)
			// UninstallScoped returns the bare sentinel when the lockfile is
			// absent. A path error during removal still needs to be reported.
			if err == fs.ErrNotExist {
				cmd.Printf("nothing installed (no lockfile at %s)\n", scope.LockPath())
				init := "skillset init"
				if scope.Kind == catalog.ScopeRepo {
					init += " --repo"
				}
				cmd.Printf("If you haven't configured skillset, run %s.\n", init)
				return nil
			}
			if err != nil {
				return err
			}
			verb := "removed"
			if dryRun {
				verb = "would remove"
			}
			for _, p := range removed {
				cmd.Printf("%s %s\n", verb, p)
			}
			for _, p := range kept {
				cmd.Printf("kept %s (changed or not ours)\n", p)
			}
			return nil
		},
	}
	bindRepoFlag(cmd)
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "only list what would be removed")
	return cmd
}

func short(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	return ok && term.IsTerminal(f.Fd())
}
