package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zenkoding/skillset/internal/catalog"
	"github.com/zenkoding/skillset/internal/install"
	"github.com/zenkoding/skillset/internal/render"
)

// installFixture writes a local source and a config for it under a new home.
func installFixture(t *testing.T) (home, src string) {
	t.Helper()
	isolateGit(t)
	t.Setenv("PATH", "") // install needs no claude, codex or pi binary
	home, src = t.TempDir(), t.TempDir()
	for p, body := range map[string]string{
		"config/sets/base/set.toml":               "name = \"base\"\nversion = \"1.0.0\"\n[[hooks]]\nevent = \"Stop\"\ncommand = \"hooks/h.sh\"\n[dcg]\nenabled = [\"core.git\"]\n",
		"config/sets/base/instructions.md":        "base\n",
		"config/sets/base/hooks/h.sh":             "#!/bin/sh\n",
		"config/sets/base/output-styles/dry.md":   "dry\n",
		"config/sets/base/skills/base-x/SKILL.md": "---\nname: base-x\n---\n",
		"config/sets/dev/set.toml":                "name = \"dev\"\nversion = \"1.0.0\"\nrequires = [\"base\"]\n[mcp.s]\ncommand = \"npx\"\n",
		"config/sets/dev/skills/dev-y/SKILL.md":   "---\nname: dev-y\n---\n",
	} {
		writeFile(t, filepath.Join(src, p), body)
	}
	cfg := catalog.Config{Hosts: []string{"claude"}, Sets: []string{"dev"}, Sources: []catalog.Source{{Name: "local", Path: src}}}
	if err := catalog.WriteConfig(home, cfg); err != nil {
		t.Fatal(err)
	}
	return home, src
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestInstall(t *testing.T) {
	home, _ := installFixture(t)
	h := func(p string) string { return filepath.Join(home, p) }

	t.Run("no terminal and no auto-apply", func(t *testing.T) {
		if out, err := run(t, "install", "--home", home); err == nil || !strings.Contains(err.Error(), "--auto-apply") || !strings.Contains(err.Error(), "--dry-run") {
			t.Fatalf("err %v\n%s", err, out)
		}
	})
	t.Run("host or set flag still needs confirmation", func(t *testing.T) {
		for _, flag := range []string{"--host=claude", "--set=dev"} {
			if out, err := run(t, "install", "--home", home, flag); err == nil || !strings.Contains(err.Error(), "--auto-apply") || !strings.Contains(err.Error(), "--dry-run") {
				t.Fatalf("%s: err %v\n%s", flag, err, out)
			}
		}
	})
	t.Run("dry run changes nothing", func(t *testing.T) {
		out, err := run(t, "install", "--home", home, "--dry-run", "--host", "claude,codex,pi")
		if err != nil || !strings.Contains(out, "sets: base 1.0.0, dev 1.0.0") {
			t.Fatalf("err %v\n%s", err, out)
		}
		if exists(h(".agents")) || exists(h(render.LockPath)) {
			t.Fatal("dry run wrote")
		}
		cfg, _, _ := catalog.ReadConfig(home)
		if len(cfg.Hosts) != 1 {
			t.Fatalf("dry run saved config: %v", cfg.Hosts)
		}
	})
	t.Run("unknown host", func(t *testing.T) {
		if _, err := run(t, "install", "--home", home, "--host", "vim", "--auto-apply"); err == nil || !strings.Contains(err.Error(), `unknown host "vim"`) {
			t.Fatalf("err %v", err)
		}
	})
	t.Run("all hosts", func(t *testing.T) {
		out, err := run(t, "install", "--home", home, "--auto-apply", "--host", "claude,codex,pi")
		if err != nil || !strings.Contains(out, "codex: trust installed hooks in /hooks") {
			t.Fatalf("err %v\n%s", err, out)
		}
		for _, p := range []string{".agents/skills/base-x/SKILL.md", ".claude/skills/dev-y", ".claude/settings.json", ".codex/hooks.json", ".claude.json", ".codex/config.toml", ".pi/agent/mcp.json", ".pi/agent/prompts/dry.md", ".pi/agent/AGENTS.md", ".config/dcg/config.toml", render.LockPath} {
			if !exists(h(p)) {
				t.Errorf("missing %s", p)
			}
		}
		cfg, _, _ := catalog.ReadConfig(home)
		if len(cfg.Hosts) != 3 {
			t.Fatalf("config not saved: %v", cfg.Hosts)
		}
	})
	t.Run("same lock twice", func(t *testing.T) {
		before, _ := os.ReadFile(h(render.LockPath))
		if _, err := run(t, "install", "--home", home, "--auto-apply"); err != nil {
			t.Fatal(err)
		}
		after, _ := os.ReadFile(h(render.LockPath))
		if string(before) != string(after) {
			t.Fatalf("lock differs:\n%s\n%s", before, after)
		}
	})
	t.Run("drift needs force", func(t *testing.T) {
		skill := h(".agents/skills/base-x/SKILL.md")
		writeFile(t, skill, "mine")
		if _, err := run(t, "install", "--home", home, "--auto-apply"); err == nil || !strings.Contains(err.Error(), "--force") {
			t.Fatalf("err %v", err)
		}
		if _, err := run(t, "install", "--home", home, "--dry-run"); err == nil {
			t.Fatal("dry run hides drift")
		}
		if _, err := run(t, "install", "--home", home, "--auto-apply", "--force"); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(skill); string(b) == "mine" {
			t.Fatal("not overwritten")
		}
	})
	t.Run("deselect a set", func(t *testing.T) {
		if _, err := run(t, "install", "--home", home, "--auto-apply", "--set", "base"); err != nil {
			t.Fatal(err)
		}
		if exists(h(".claude/skills/dev-y")) || exists(h(".pi/agent/mcp.json")) || !exists(h(".claude/skills/base-x")) {
			t.Fatal("deselect left or lost files")
		}
	})
	t.Run("uninstall", func(t *testing.T) {
		out, err := run(t, "uninstall", "--home", home)
		if err != nil || !strings.Contains(out, "removed .claude/skills/base-x") {
			t.Fatalf("err %v\n%s", err, out)
		}
		if exists(h(render.LockPath)) || exists(h(".agents/skills")) || exists(h(".claude/settings.json")) {
			t.Fatal("left behind")
		}
	})
}

func TestInstallNeedsInit(t *testing.T) {
	_, err := run(t, "install", "--home", t.TempDir(), "--auto-apply")
	if err == nil || !strings.Contains(err.Error(), "skillset init first") {
		t.Fatalf("err %v", err)
	}
}

func TestInstallRejectsCatalogAndURL(t *testing.T) {
	home, src := installFixture(t)
	for _, args := range [][]string{{"--catalog", src}, {"--url", "https://example.com/x"}} {
		_, err := run(t, append([]string{"install", "--home", home, "--auto-apply"}, args...)...)
		if err == nil || !strings.Contains(err.Error(), "skillset init <dir>") {
			t.Fatalf("%v: err %v", args, err)
		}
	}
}

func TestInstallSavesConfigOnlyAfterApply(t *testing.T) {
	home, _ := installFixture(t)
	ext := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".agents/skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(ext, filepath.Join(home, ".agents/skills/base-x")); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "install", "--home", home, "--auto-apply", "--host", "claude,pi"); err == nil {
		t.Fatal("want symlink refusal")
	}
	cfg, _, _ := catalog.ReadConfig(home)
	if len(cfg.Hosts) != 1 {
		t.Fatalf("config saved despite failed install: %v", cfg.Hosts)
	}
}

func TestUninstallCleansLegacyManifestToo(t *testing.T) {
	home, _ := installFixture(t)
	if _, err := run(t, "install", "--home", home, "--auto-apply"); err != nil {
		t.Fatal(err)
	}
	legacyLink := filepath.Join(home, ".claude/skills/legacy")
	cache := filepath.Join(home, CacheDir, "legacy-src")
	writeFile(t, filepath.Join(cache, "x"), "x")
	if err := os.Symlink(cache, legacyLink); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(home, install.ManifestPath), `{"links":["`+legacyLink+`"]}`)
	if _, err := run(t, "uninstall", "--home", home); err != nil {
		t.Fatal(err)
	}
	if exists(legacyLink) || exists(filepath.Join(home, render.LockPath)) {
		t.Fatal("legacy link or lock left behind")
	}
}

func runWithOptions(opts *options, args ...string) (string, error) {
	var out bytes.Buffer
	cmd := newRootCmdWithOptions(strings.NewReader(""), &out, opts)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func ttyOptions() *options {
	return &options{isTTY: func(io.Reader) bool { return true }}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInstallWizard(t *testing.T) {
	for _, tt := range []struct {
		name       string
		start      []string
		pick       []string
		flags      []string
		decline    bool
		confirmErr string
		pickErr    string
		wantErr    string
		skip       bool
		wantPrompt bool
		wantDev    bool
	}{
		{name: "select dev and include required base", start: []string{"base"}, pick: []string{"dev"}, wantPrompt: true, wantDev: true},
		{name: "deselect dev", start: []string{"dev"}, pick: []string{"base"}, wantPrompt: true},
		{name: "decline", start: []string{"dev"}, pick: []string{"base"}, decline: true, wantErr: "cancelled", wantPrompt: true, wantDev: true},
		{name: "confirmation error", start: []string{"dev"}, pick: []string{"base"}, confirmErr: "confirm aborted", wantErr: "confirm aborted", wantPrompt: true, wantDev: true},
		{name: "picker error", start: []string{"dev"}, pickErr: "picker aborted", wantErr: "picker aborted", wantDev: true},
		{name: "reorder unchanged choices", start: []string{"base", "dev"}, pick: []string{"dev", "base"}, wantDev: true},
		{name: "force skips picker but still confirms", start: []string{"dev"}, flags: []string{"--force", "--set=base"}, skip: true, wantPrompt: true},
		{name: "explicit false still skips picker", start: []string{"dev"}, flags: []string{"--force=false"}, skip: true, wantDev: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home, _ := installFixture(t)
			cfg, _, err := catalog.ReadConfig(home)
			if err != nil {
				t.Fatal(err)
			}
			cfg.Sets = tt.start
			if err := catalog.WriteConfig(home, cfg); err != nil {
				t.Fatal(err)
			}
			if _, err := run(t, "install", "--home", home, "--auto-apply"); err != nil {
				t.Fatal(err)
			}
			// Check that a no-op or cancellation leaves even config comments alone.
			configPath, lockPath := catalog.ConfigPath(home), filepath.Join(home, render.LockPath)
			configBefore := "# keep this comment\n" + readFile(t, configPath)
			writeFile(t, configPath, configBefore)
			lockBefore := readFile(t, lockPath)
			opts := ttyOptions()
			picked, prompted := false, false
			opts.pickSets = func(c *catalog.Catalog, cur []string, _ io.Reader, _ io.Writer) ([]string, error) {
				picked = true
				if !slices.Equal(cur, tt.start) || !slices.Equal(c.Names(), []string{"base", "dev"}) {
					t.Fatalf("picker got %v in catalog %v", cur, c.Names())
				}
				if tt.pickErr != "" {
					return nil, fmt.Errorf("%s", tt.pickErr)
				}
				return tt.pick, nil
			}
			opts.confirm = func(prompt string, _ io.Reader, out io.Writer) (bool, error) {
				prompted = true
				if prompt != "Install?" || !strings.Contains(out.(*bytes.Buffer).String(), "files:") {
					t.Fatalf("confirmation without a printed install plan: %q, %v", prompt, out)
				}
				if tt.confirmErr != "" {
					return false, fmt.Errorf("%s", tt.confirmErr)
				}
				return !tt.decline, nil
			}
			out, err := runWithOptions(opts, append([]string{"install", "--home", home}, tt.flags...)...)
			var gotErr string
			if err != nil {
				gotErr = err.Error()
			}
			if gotErr != tt.wantErr {
				t.Fatalf("install: %v\n%s", err, out)
			}
			if picked == tt.skip || prompted != tt.wantPrompt {
				t.Fatalf("picker ran: %v; confirm ran: %v", picked, prompted)
			}
			unchanged := tt.wantErr != "" || !tt.wantPrompt
			if unchanged {
				if readFile(t, configPath) != configBefore || readFile(t, lockPath) != lockBefore {
					t.Fatal("cancelled/no-op install changed config or lock")
				}
			}
			cfg, _, err = catalog.ReadConfig(home)
			want := tt.start
			if !unchanged {
				want = tt.pick
				if tt.skip {
					want = []string{"base"}
				}
			}
			if err != nil || !slices.Equal(cfg.Hosts, []string{"claude"}) || !slices.Equal(cfg.Sets, want) {
				t.Fatalf("config = %+v, %v; want claude and %v", cfg, err, want)
			}
			if !exists(filepath.Join(home, ".claude/skills/base-x")) || exists(filepath.Join(home, ".claude/skills/dev-y")) != tt.wantDev {
				t.Fatal("installed skills do not match selection")
			}
		})
	}
}

func TestInstallKeepsLockedCommit(t *testing.T) {
	isolateGit(t)
	repo, home := t.TempDir(), t.TempDir()
	_, _, head := sourceRepo(t, repo)
	if _, err := run(t, "init", "file://"+repo+"@main", "--home", home, "--host=claude", "--set=base"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "install", "--home", home, "--auto-apply"); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(home, render.LockPath)
	lock, _, err := render.ReadLock(home)
	if err != nil || lock.Sources[filepath.Base(repo)].Commit != head {
		t.Fatalf("lock = %+v, %v", lock, err)
	}
	before := readFile(t, lockPath)
	writeFile(t, filepath.Join(repo, "config/sets/base/instructions.md"), "not installed yet\n")
	gitRun(t, repo, "commit", "-qam", "new instructions")
	opts := ttyOptions()
	opts.pickSets = func(c *catalog.Catalog, cur []string, _ io.Reader, _ io.Writer) ([]string, error) {
		if filepath.Dir(c.Root) != filepath.Join(home, CacheDir, head) {
			t.Fatalf("picker loaded %s, expected locked commit %s", c.Root, head)
		}
		return cur, nil
	}
	for _, args := range [][]string{{}, {"--auto-apply"}} {
		if out, err := runWithOptions(opts, append([]string{"install", "--home", home}, args...)...); err != nil {
			t.Fatalf("install %v: %v\n%s", args, err, out)
		}
		if after := readFile(t, lockPath); after != before {
			t.Fatalf("install %v changed lock:\n%s", args, after)
		}
	}
}

func TestInstallWithDevNullHasNoTerminal(t *testing.T) {
	home, _ := installFixture(t)
	in, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	var out bytes.Buffer
	cmd := newRootCmd(in, &out)
	cmd.SetArgs([]string{"install", "--home", home})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "no terminal for the set picker") {
		t.Fatalf("install: %v\n%s", err, out.String())
	}
}

func TestInstallFollowsChangedGitSource(t *testing.T) {
	for _, name := range []string{"branch to tag", "branch to commit", "same-name fork", "legacy lock"} {
		t.Run(name, func(t *testing.T) {
			repo, home, _ := installedGitSource(t, "main")
			ref := "main"
			const instructions = "from the changed source\n"
			configName := filepath.Base(repo)
			if name == "same-name fork" {
				repo = filepath.Join(t.TempDir(), configName)
				sourceRepo(t, repo)
			}
			writeFile(t, filepath.Join(repo, "config/sets/base/instructions.md"), instructions)
			gitRun(t, repo, "commit", "-qam", "change base instructions")
			want := revParse(t, repo, "HEAD")
			switch name {
			case "branch to tag":
				ref = "v2.0.0"
				gitRun(t, repo, "tag", ref)
			case "branch to commit":
				ref = strings.ToUpper(want)
			case "legacy lock":
				lock, _, err := render.ReadLock(home)
				if err != nil {
					t.Fatal(err)
				}
				lock.Sources[configName] = render.SourceLock{Commit: lock.Sources[configName].Commit}
				if err := render.WriteLock(home, lock); err != nil {
					t.Fatal(err)
				}
			}
			// Move main again to distinguish a tag or explicit commit from the head.
			if name == "branch to tag" || name == "branch to commit" {
				writeFile(t, filepath.Join(repo, "config/sets/base/instructions.md"), "not the requested commit\n")
				gitRun(t, repo, "commit", "-qam", "advance main again")
			}
			url := "file://" + repo
			if name != "legacy lock" {
				if out, err := run(t, "init", url+"@"+ref, "--home", home, "--host=claude", "--set=base"); err != nil {
					t.Fatalf("init: %v\n%s", err, out)
				}
			}
			if name == "branch to commit" {
				// init cached the exact object. Prove install needs no remote lookup.
				if err := os.Rename(repo, filepath.Join(t.TempDir(), "offline")); err != nil {
					t.Fatal(err)
				}
			}
			if out, err := run(t, "install", "--home", home, "--auto-apply"); err != nil {
				t.Fatalf("install: %v\n%s", err, out)
			}
			lock, _, err := render.ReadLock(home)
			wantLock := render.SourceLock{URL: url, Ref: ref, Commit: want}
			if err != nil || lock.Sources[configName] != wantLock {
				t.Fatalf("source lock = %+v, %v; want %+v", lock.Sources[configName], err, wantLock)
			}
			if got := readFile(t, filepath.Join(home, ".local/share/skillset/instructions.claude.md")); !strings.Contains(got, instructions) {
				t.Fatalf("installed instructions = %q; want %q", got, instructions)
			}
		})
	}
}

func TestInstallUnfetchableLockedCommitSuggestsUpgrade(t *testing.T) {
	repo, home, commit := installedGitSource(t, "main")
	// Force-move main to a replacement repository without the old commit,
	// simulating a force-push whose old objects are no longer fetchable.
	if err := os.Rename(repo, filepath.Join(t.TempDir(), "old")); err != nil {
		t.Fatal(err)
	}
	gitRun(t, filepath.Dir(repo), "init", "-q", "-b", "main", repo)
	writeFile(t, filepath.Join(repo, "config/sets/base/set.toml"), "name = \"base\"\nversion = \"1.1.0\"\n")
	writeFile(t, filepath.Join(repo, "config/sets/base/instructions.md"), "replacement source\n")
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-qm", "replacement history")
	if err := os.RemoveAll(filepath.Join(home, CacheDir, commit)); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(home, render.LockPath)
	before := readFile(t, lockPath)
	out, err := run(t, "install", "--home", home, "--auto-apply")
	want := "locked commit " + commit + " is no longer fetchable; run skillset upgrade"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("install: %v\n%s; want %q", err, out, want)
	}
	if readFile(t, lockPath) != before {
		t.Fatal("install rewrote the lock after a fetch failure")
	}
	if out, err := run(t, "upgrade", "--home", home, "--auto-apply"); err != nil {
		t.Fatalf("upgrade: %v\n%s", err, out)
	}
	assertUpgradeState(t, home, "main", revParse(t, repo, "HEAD"), "1.1.0")
}
