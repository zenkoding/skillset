package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/zenkoding/skillset/internal/render"
)

func newDoctorCmd(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check config and installed sets for problems without fetching sources",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, inGit, err := repoLocation(cmd.Context(), "")
			if err != nil {
				return err
			}
			if !inGit {
				root = ""
			}
			findings := render.Doctor(render.DoctorOptions{Home: opts.home, RepoRoot: root})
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
}
