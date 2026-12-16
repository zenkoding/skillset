package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/zenkoding/skillset/internal/catalog"
	"github.com/zenkoding/skillset/internal/render"
)

const inlineSetupMarker = "The start marker is `<!-- skillset:setup:start -->`."

const wantSetupBlock = "<!-- skillset:setup:start -->\n## First-time repository setup\n" +
	"Run the `base-setup-repo` skill to create this repository's `CONTRIBUTING.md`, `docs/contributing/`, `AGENTS.md`, and `docs/agents/issue-tracker.md`, then remove this `<!-- skillset:setup:start -->` ... `<!-- skillset:setup:end -->` block.\n" +
	"<!-- skillset:setup:end -->\n"

func setupHome(t *testing.T, installed bool) string {
	t.Helper()
	home := t.TempDir()
	cfg := catalog.Config{Sources: []catalog.Source{{Name: "local", Path: t.TempDir()}}, Sets: []string{"dev"}}
	if err := catalog.WriteConfig(home, cfg); err != nil {
		t.Fatal(err)
	}
	if installed {
		if err := render.WriteLock(home, render.Lock{Sets: map[string]render.SetLock{"base": {}}}); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestSetupWritesOnce(t *testing.T) {
	for _, tt := range []struct{ name, file, before, prefix string }{
		{"new", "AGENTS.md", "", ""},
		{"existing", "AGENTS.md", "keep me", "keep me\n\n"},
		{"inline marker mention", "AGENTS.md", inlineSetupMarker, inlineSetupMarker + "\n\n"},
		{"claude only", "CLAUDE.md", "keep me\n", "keep me\n\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home, dir := setupHome(t, true), t.TempDir()
			path := filepath.Join(dir, tt.file)
			if tt.before != "" {
				writeFile(t, path, tt.before)
			}
			args := []string{"setup", "--home", home, "--dir", dir}
			out, err := run(t, args...)
			if err != nil || !strings.Contains(out, path) || strings.Contains(out, "warning") {
				t.Fatalf("setup = %q, %v", out, err)
			}
			other := "CLAUDE.md"
			if tt.file == other {
				other = "AGENTS.md"
			}
			if exists(filepath.Join(dir, other)) {
				t.Fatalf("unexpected %s", other)
			}
			if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "already") {
				t.Fatalf("duplicate error = %v", err)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != tt.prefix+wantSetupBlock {
				t.Fatalf("doc = %q, %v", data, err)
			}
		})
	}
}

func TestSetupTargetsRegularClaudeThroughAgentsAlias(t *testing.T) {
	for _, tc := range []struct {
		name            string
		claudeIsSymlink bool
	}{
		{name: "regular CLAUDE.md"},
		{name: "symlinked CLAUDE.md is refused", claudeIsSymlink: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, dir := setupHome(t, true), t.TempDir()
			agents := filepath.Join(dir, "AGENTS.md")
			claude := filepath.Join(dir, "CLAUDE.md")
			file := claude
			if tc.claudeIsSymlink {
				file = filepath.Join(dir, "other.md")
				if err := os.Symlink(filepath.Base(file), claude); err != nil {
					t.Fatal(err)
				}
			}
			writeFile(t, file, "keep me\n")
			if err := os.Symlink("CLAUDE.md", agents); err != nil {
				t.Fatal(err)
			}
			args := []string{"setup", "--home", home, "--dir", dir}
			out, err := run(t, args...)
			want := "keep me\n"
			if tc.claudeIsSymlink {
				if err == nil || !strings.Contains(err.Error(), "symlink") {
					t.Fatalf("setup = %q, %v; want symlink refusal", out, err)
				}
			} else {
				if err != nil || !strings.Contains(out, claude) {
					t.Fatalf("setup = %q, %v; want write to %s", out, err, claude)
				}
				want += "\n" + wantSetupBlock
			}
			if data, err := os.ReadFile(file); err != nil || string(data) != want {
				t.Fatalf("doc = %q, %v; want %q", data, err, want)
			}
			if target, err := os.Readlink(agents); err != nil || target != "CLAUDE.md" {
				t.Fatalf("AGENTS.md alias changed: target = %q, %v", target, err)
			}
		})
	}
}

func TestSetupSafety(t *testing.T) {
	for _, tt := range []struct{ name, file, want string }{
		{"agents symlink", "AGENTS.md", "symlink"},
		{"claude symlink", "CLAUDE.md", "symlink"},
		{"unclosed in other doc", "CLAUDE.md", "already"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home, dir := setupHome(t, true), t.TempDir()
			path := filepath.Join(dir, tt.file)
			keep := filepath.Join(t.TempDir(), "keep.md")
			writeFile(t, keep, "keep me\n")
			if tt.want == "symlink" {
				if err := os.Symlink(keep, path); err != nil {
					t.Fatal(err)
				}
			} else {
				writeFile(t, filepath.Join(dir, "AGENTS.md"), "keep me\n")
				writeFile(t, path, "<!-- skillset:setup:start -->\nkeep me\n")
			}
			if _, err := run(t, "setup", "--home", home, "--dir", dir); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("setup error = %v, want %q", err, tt.want)
			}
			if data, err := os.ReadFile(keep); err != nil || string(data) != "keep me\n" {
				t.Fatalf("symlink target changed: %q, %v", data, err)
			}
		})
	}
}

func TestSetupFindsRepoRootAndWarnsWithoutBase(t *testing.T) {
	home, repo := setupHome(t, false), t.TempDir()
	isolateGit(t)
	gitRun(t, repo, "init")
	sub := filepath.Join(repo, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("AGENTS.md", filepath.Join(repo, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, "AGENTS.md"), "keep me\n")
	out, err := run(t, "setup", "--home", home, "--dir", sub)
	if err != nil || !strings.Contains(out, "warning: base") || !exists(filepath.Join(repo, "AGENTS.md")) || exists(filepath.Join(sub, "AGENTS.md")) {
		t.Fatalf("setup = %q, %v", out, err)
	}
	if data, err := os.ReadFile(filepath.Join(repo, "CLAUDE.md")); err != nil || string(data) != "keep me\n\n"+wantSetupBlock {
		t.Fatalf("aliased doc = %q, %v", data, err)
	}
}

func TestSetupRequiresConfig(t *testing.T) {
	for _, tt := range []struct{ config, want string }{
		{"", "skillset init"},
		{"schema = 1\n", "skillset init"},
		{"schema = 900\n", "newer"},
	} {
		home, dir := t.TempDir(), t.TempDir()
		if tt.config != "" {
			writeFile(t, catalog.ConfigPath(home), tt.config)
		}
		if _, err := run(t, "setup", "--home", home, "--dir", dir); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("config %q: setup error = %v, want %q", tt.config, err, tt.want)
		}
		if exists(filepath.Join(dir, "AGENTS.md")) {
			t.Fatal("setup wrote without valid config")
		}
	}
}

func TestOfferSetup(t *testing.T) {
	for _, tt := range []struct {
		name, answer, existing, body, target string
		inGit, writes                        bool
	}{
		{name: "create agents at repo root", inGit: true, answer: "yes\n", target: "AGENTS.md", writes: true},
		{name: "append to claude", inGit: true, answer: "Y\n", existing: "CLAUDE.md", body: "keep me", target: "CLAUDE.md", writes: true},
		{name: "decline by default", inGit: true, answer: "\n", target: "AGENTS.md"},
		{name: "contributing at repo root", inGit: true, existing: "CONTRIBUTING.md", body: "keep me"},
		{name: "block at repo root", inGit: true, existing: "CLAUDE.md", body: wantSetupBlock},
		{name: "not a repo"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := t.TempDir()
			isolateGit(t)
			if tt.inGit {
				gitRun(t, repo, "init")
			}
			sub := filepath.Join(repo, "sub")
			// These files must not influence the prompt from the repo root.
			writeFile(t, filepath.Join(sub, "CONTRIBUTING.md"), "not at root")
			writeFile(t, filepath.Join(sub, "AGENTS.md"), wantSetupBlock)
			t.Chdir(sub)
			if tt.existing != "" {
				writeFile(t, filepath.Join(repo, tt.existing), tt.body)
			}
			var out bytes.Buffer
			cmd := &cobra.Command{}
			cmd.SetContext(t.Context())
			cmd.SetOut(&out)
			offerSetup(cmd, bufio.NewReader(strings.NewReader(tt.answer)))
			if tt.target == "" {
				if out.Len() != 0 {
					t.Fatalf("unexpected prompt: %q", out.String())
				}
				return
			}
			path := filepath.Join(repo, tt.target)
			if !strings.Contains(out.String(), "Write first-time setup block to "+path+"? [y/N]") {
				t.Fatalf("missing repo-root prompt in %q", out.String())
			}
			if tt.writes {
				if data, err := os.ReadFile(path); err != nil || !strings.HasSuffix(string(data), wantSetupBlock) || !strings.HasPrefix(string(data), tt.body) {
					t.Fatalf("setup doc = %q, %v", data, err)
				}
			} else if exists(path) {
				t.Fatal("declining the prompt wrote a file")
			}
		})
	}
}
