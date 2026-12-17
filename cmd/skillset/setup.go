package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zenkoding/skillset/internal/catalog"
	"github.com/zenkoding/skillset/internal/render"
	"github.com/zenkoding/skillset/internal/setupblock"
)

// SetupBlockStart and SetupBlockEnd delimit the first-time setup block.
const (
	SetupBlockStart = setupblock.SetupBlockStart
	SetupBlockEnd   = setupblock.SetupBlockEnd
)

func newSetupCmd(opts *options) *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Add first-time setup instructions to a repository",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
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
			root, _, err := repoLocation(cmd.Context(), dir)
			if err != nil {
				return err
			}
			target, err := findSetupTarget(root)
			if err != nil {
				return err
			}
			lock, _, err := render.ReadLock(opts.home)
			if err != nil {
				cmd.Printf("warning: could not check installed sets: %v\n", err)
			}
			if _, ok := lock.Sets["base"]; !ok {
				cmd.Println("warning: base is not recorded as installed; install the base set before running base-setup-repo")
			}
			if err := writeSetupBlock(target); err != nil {
				return err
			}
			cmd.Printf("wrote first-time setup block to %s\n", target)
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "directory to start from (default: current directory)")
	return cmd
}

// repoLocation returns the git root, or the given directory if git cannot
// identify a repository there. An empty dir means the working directory.
func repoLocation(ctx context.Context, dir string) (root string, inGit bool, err error) {
	root, err = filepath.Abs(dir)
	if err != nil {
		return "", false, err
	}
	fi, err := os.Stat(root)
	if err != nil {
		return "", false, err
	}
	if !fi.IsDir() {
		return "", false, fmt.Errorf("%s is not a directory", root)
	}
	git := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel")
	git.Dir = root
	if out, err := git.Output(); err == nil {
		return strings.TrimSuffix(string(out), "\n"), true, nil
	}
	return root, false, nil
}

var errSetupBlockPresent = errors.New("first-time setup block already exists")

func findSetupTarget(root string) (string, error) {
	target := filepath.Join(root, "AGENTS.md")
	claude := filepath.Join(root, "CLAUDE.md")
	fi, err := os.Lstat(target)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if other, otherErr := os.Lstat(claude); !errors.Is(otherErr, fs.ErrNotExist) {
			target, fi, err = claude, other, otherErr
		}
	case err == nil && fi.Mode()&fs.ModeSymlink != 0:
		// Write the regular file by its own name, never through the alias.
		if other, err := os.Lstat(claude); err == nil && other.Mode().IsRegular() {
			if actual, err := os.Stat(target); err == nil && os.SameFile(actual, other) {
				target, fi = claude, other
			}
		}
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if fi != nil && !fi.Mode().IsRegular() {
		return "", fmt.Errorf("refusing to write to %s: not a regular file (symlinks are not allowed)", target)
	}
	for _, doc := range setupblock.Documents(root) {
		if doc.Err != nil {
			return "", doc.Err
		}
		if setupblock.HasStart(doc.Text) {
			return "", fmt.Errorf("%w in %s", errSetupBlockPresent, doc.Path)
		}
	}
	return target, nil
}

func writeSetupBlock(target string) error {
	fi, err := os.Lstat(target)
	if errors.Is(err, fs.ErrNotExist) {
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return err
		}
		_, err = f.WriteString(setupblock.Text)
		return errors.Join(err, f.Close())
	}
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("refusing to write to %s: not a regular file (symlinks are not allowed)", target)
	}
	// Never truncate or create here. Verify the opened file is still the
	// regular file we inspected before reading or appending to it.
	f, err := os.OpenFile(target, os.O_RDWR|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil {
		return err
	}
	current, err := os.Lstat(target)
	if err != nil {
		return err
	}
	if !os.SameFile(fi, opened) || !os.SameFile(current, opened) {
		return fmt.Errorf("refusing to write to %s: target changed", target)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	text := string(data)
	if setupblock.HasStart(text) {
		return fmt.Errorf("%w in %s", errSetupBlockPresent, target)
	}
	sep := ""
	if text != "" && !strings.HasSuffix(text, "\n\n") {
		sep = "\n"
		if !strings.HasSuffix(text, "\n") {
			sep += "\n"
		}
	}
	_, err = f.WriteString(sep + setupblock.Text)
	return err
}

func offerSetup(cmd *cobra.Command, input *bufio.Reader) {
	root, inGit, err := repoLocation(cmd.Context(), "")
	if err != nil || !inGit {
		return
	}
	if _, err := os.Lstat(filepath.Join(root, "CONTRIBUTING.md")); !errors.Is(err, fs.ErrNotExist) {
		return
	}
	target, err := findSetupTarget(root)
	if err != nil {
		return // no safe or necessary write to offer
	}
	cmd.Printf("Write first-time setup block to %s? [y/N] ", target)
	if !confirmed(input) {
		return
	}
	// Recheck both docs and the target after waiting for the answer.
	current, err := findSetupTarget(root)
	if err == nil && current != target {
		err = fmt.Errorf("setup target changed from %s to %s", target, current)
	}
	if err == nil {
		err = writeSetupBlock(target)
	}
	if err != nil {
		cmd.Printf("warning: could not write setup block: %v\n", err)
		return
	}
	cmd.Printf("wrote first-time setup block to %s\n", target)
}
