package main

import (
	"os"
	"path/filepath"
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
		if out, err := run(t, "install", "--home", home); err == nil || !strings.Contains(err.Error(), "--auto-apply") {
			t.Fatalf("err %v\n%s", err, out)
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
