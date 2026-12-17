package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/zenkoding/skillset/internal/render"
)

func newDoctorCmd(opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check config and installed sets for problems without fetching sources",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scope, root, err := opts.commandScope(cmd, true)
			if err != nil {
				return err
			}
			// With --home, only the install checks switch to HOME. The
			// setup block is still checked in the current Git worktree.
			if cmd.Flags().Changed("home") {
				if repo, inGit, err := repoLocation(cmd.Context(), ""); err != nil {
					return err
				} else if inGit {
					root = repo
				}
			}
			findings := render.Doctor(render.DoctorOptions{Scope: scope, RepoRoot: root})
			for _, f := range findings {
				label := f.Check
				if f.Path != "" {
					label += " (" + f.Path + ")"
				}
				cmd.Printf("%s: %s\n  Fix: %s\n", label, f.Message, f.Fix)
			}
			if len(findings) > 0 {
				return silentError{err: fmt.Errorf("doctor reported %d finding(s)", len(findings))}
			}
			cmd.Println("skillset doctor: no issues found")
			return nil
		},
	}
	bindRepoFlag(cmd)
	return cmd
}
