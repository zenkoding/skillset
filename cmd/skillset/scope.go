package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/zenkoding/skillset/internal/catalog"
)

func bindRepoFlag(cmd *cobra.Command) {
	cmd.Flags().Bool("repo", false, "use repository scope (requires a Git working tree)")
}

// resolveScope also returns the Git root when probed, for doctor's setup check
// even when it defaults to home. Explicit home bypasses repo detection.
func resolveScope(ctx context.Context, home, cwd string, forceHome, forceRepo bool) (catalog.Scope, string, error) {
	if forceHome && forceRepo {
		return catalog.Scope{}, "", errors.New("--repo and --home cannot be used together")
	}
	if home != "" {
		var err error
		home, err = filepath.Abs(home)
		if err != nil {
			return catalog.Scope{}, "", err
		}
	}
	scope := catalog.HomeScope(home)
	if forceHome {
		return scope, "", nil
	}
	root, inGit, err := repoLocation(ctx, cwd)
	if err != nil {
		return catalog.Scope{}, "", err
	}
	if !inGit {
		if forceRepo {
			return catalog.Scope{}, "", errors.New("--repo requires a Git working tree")
		}
		return scope, "", nil
	}
	repo := catalog.Scope{Kind: catalog.ScopeRepo, Root: root}
	if home != "" {
		repo.CacheRoot = scope.CacheRoot
	}
	if !forceRepo {
		// Use Lstat so a broken/unsafe repo config is reported rather than
		// silently falling back to modifying HOME.
		if _, err := os.Lstat(repo.ConfigPath()); errors.Is(err, fs.ErrNotExist) {
			return scope, root, nil
		} else if err != nil {
			return catalog.Scope{}, "", err
		}
	}
	return repo, root, nil
}

func (o *options) commandScope(cmd *cobra.Command, auto bool) (catalog.Scope, string, error) {
	repo, err := cmd.Flags().GetBool("repo")
	if err != nil {
		return catalog.Scope{}, "", err
	}
	scope, root, err := resolveScope(cmd.Context(), o.home, "", cmd.Flags().Changed("home") || (!auto && !repo), repo)
	if err == nil && scope.Root != "" {
		cmd.Printf("scope: %s (%s)\n", scope.Kind, scope.Root)
	}
	return scope, root, err
}

func requireHome(scope catalog.Scope) error {
	if scope.Root == "" {
		return fmt.Errorf("no home directory: set HOME or --home")
	}
	return nil
}
