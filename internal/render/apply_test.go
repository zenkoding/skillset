package render

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenkoding/skillset/internal/catalog"
)

func fixture(t *testing.T) *catalog.Catalog {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"sets/base/set.toml": `name = "base"
version = "1.0.0"
[[hooks]]
event = "PreToolUse"
matcher = "Bash"
command = "hooks/dcg.sh"
[dcg]
enabled = ["core.git", "platform.github"]
`,
		"sets/base/instructions.md":               "base\n",
		"sets/base/instructions.pi.md":            "base pi\n",
		"sets/base/hooks/dcg.sh":                  "#!/bin/sh\n",
		"sets/base/dcg/p.yaml":                    "pack\n",
		"sets/base/output-styles/dry.md":          "dry\n",
		"sets/base/skills/base-x/SKILL.md":        "---\nname: base-x\n---\n",
		"sets/base/skills/base-x/references/r.md": "ref\n",
		"sets/dev/set.toml":                       "name = \"dev\"\nversion = \"2.0.0\"\nrequires = [\"base\"]\n[mcp.srv]\ncommand = \"npx\"\nargs = [\"-y\", \"s\"]\n",
		"sets/dev/instructions.md":                "dev\n",
		"sets/dev/skills/dev-y/SKILL.md":          "---\nname: dev-y\n---\n",
		"sets/solo/set.toml":                      "name = \"solo\"\nversion = \"1.0.0\"\n",
		"sets/solo/skills/solo-z/SKILL.md":        "---\nname: solo-z\n---\n",
	}
	for p, body := range files {
		mustWrite(t, filepath.Join(root, p), body)
	}
	if err := os.Chmod(filepath.Join(root, "sets/base/hooks/dcg.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	c, err := catalog.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func doInstall(t *testing.T, home string, c *catalog.Catalog, sets, hosts []string, force bool) (*Plan, error) {
	t.Helper()
	sel, err := c.Select(sets, hosts, nil)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := Render(home, catalog.Source{Name: "src", URL: "https://example.com/sets", Ref: "main"}, "abc123", sel)
	if err != nil {
		t.Fatal(err)
	}
	p, err := PlanInstall(home, spec, force)
	if err != nil {
		return nil, err
	}
	return p, p.Apply()
}

func exists(home, rel string) bool {
	_, err := os.Lstat(filepath.Join(home, rel))
	return err == nil
}

func TestRenderHosts(t *testing.T) {
	c := fixture(t)
	t.Setenv("PATH", "") // no claude, codex or pi binary needed
	tests := []struct {
		name    string
		hosts   []string
		present []string
		absent  []string
		skipped []string
		notes   int
	}{
		{"claude", []string{"claude"},
			[]string{".agents/skills/base-x/references/r.md", ".claude/skills/base-x", ".claude/output-styles/dry.md", ".claude/CLAUDE.md", ".claude/settings.json", ".claude.json", ".local/share/skillset/instructions.claude.md", ".local/share/skillset/base/hooks/dcg.sh", ".local/share/skillset/base/dcg/p.yaml", ".config/dcg/config.toml"},
			[]string{".codex", ".pi"}, nil, 0},
		{"codex", []string{"codex"},
			[]string{".agents/skills/base-x/SKILL.md", ".codex/AGENTS.md", ".codex/hooks.json", ".codex/config.toml"},
			[]string{".claude", ".claude.json", ".pi"}, []string{"codex: skipped output-style dry.md"}, 1},
		{"pi", []string{"pi"},
			[]string{".agents/skills/base-x/SKILL.md", ".pi/agent/AGENTS.md", ".pi/agent/prompts/dry.md", ".pi/agent/mcp.json"},
			[]string{".claude", ".codex"}, []string{"pi: skipped hook dcg.sh"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			p, err := doInstall(t, home, c, []string{"dev"}, tt.hosts, false)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range tt.present {
				if !exists(home, f) {
					t.Errorf("missing %s", f)
				}
			}
			for _, f := range tt.absent {
				if exists(home, f) {
					t.Errorf("unexpected %s", f)
				}
			}
			if strings.Join(p.Skipped, "|") != strings.Join(tt.skipped, "|") || len(p.Notes) != tt.notes {
				t.Errorf("skipped %v notes %v", p.Skipped, p.Notes)
			}
			l, ok, err := ReadLock(home)
			if err != nil || !ok || l.Sets["base"].Version != "1.0.0" || l.Sources["src"].Commit != "abc123" {
				t.Fatalf("lock %+v %v %v", l, ok, err)
			}
			// Every placed file is in the lock.
			for _, s := range l.Sets {
				for f := range s.Files {
					if !exists(home, f) {
						t.Errorf("lock lists missing %s", f)
					}
				}
			}
			if _, ok := l.Sets["base"].Files[".local/share/skillset/instructions."+tt.hosts[0]+".md"]; !ok {
				t.Errorf("merged instructions not owned by base")
			}
		})
	}
}

func TestPiWithoutMCP(t *testing.T) {
	c := fixture(t)
	home := t.TempDir()
	if _, err := doInstall(t, home, c, []string{"base"}, []string{"pi"}, false); err != nil {
		t.Fatal(err)
	}
	if exists(home, ".pi/agent/mcp.json") {
		t.Fatal("mcp.json touched though no set declares MCP")
	}
	if got := mustRead(t, filepath.Join(home, ".pi/agent/AGENTS.md")); !strings.HasPrefix(got, "Read "+filepath.Join(home, ShareDir, "instructions.pi.md")) {
		t.Fatalf("AGENTS.md = %q", got)
	}
	if got := mustRead(t, filepath.Join(home, ShareDir, "instructions.pi.md")); got != "base\nbase pi\n" {
		t.Fatalf("merged = %q", got)
	}
}

func TestLockDeterministic(t *testing.T) {
	c := fixture(t)
	home := t.TempDir()
	hosts := []string{"claude", "codex", "pi"}
	if _, err := doInstall(t, home, c, []string{"dev"}, hosts, false); err != nil {
		t.Fatal(err)
	}
	first := mustRead(t, filepath.Join(home, LockPath))
	if _, err := doInstall(t, home, c, []string{"dev"}, hosts, false); err != nil {
		t.Fatal(err)
	}
	if second := mustRead(t, filepath.Join(home, LockPath)); first != second {
		t.Fatalf("lock changed:\n%s\n---\n%s", first, second)
	}
	if !strings.HasSuffix(first, "}\n") || strings.Contains(first, "\t") {
		t.Fatalf("format: %q", first[len(first)-5:])
	}
}

func TestUserEntriesSurvive(t *testing.T) {
	c := fixture(t)
	home := t.TempDir()
	seed := map[string]string{
		".claude/settings.json":   `{"model":"opus","hooks":{"Stop":[{"hooks":[{"type":"command","command":"mine"}]}]}}`,
		".claude.json":            `{"projects":{},"mcpServers":{"u":{"command":"u"}}}`,
		".codex/hooks.json":       `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"mine"}]}]}}`,
		".codex/config.toml":      "# mine\nmodel = \"o3\"\n",
		".pi/agent/mcp.json":      `{"mcpServers":{"u":{"command":"u"}}}`,
		".config/dcg/config.toml": dcgUser,
		".claude/CLAUDE.md":       "my claude notes\n",
		".codex/AGENTS.md":        "my codex notes",
		".pi/agent/AGENTS.md":     "my pi notes\n",
	}
	for p, body := range seed {
		mustWrite(t, filepath.Join(home, p), body)
	}
	if _, err := doInstall(t, home, c, []string{"dev"}, []string{"claude", "codex", "pi"}, false); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{".claude/settings.json", ".claude.json", ".codex/hooks.json", ".codex/config.toml", ".pi/agent/mcp.json", ".config/dcg/config.toml", ".claude/CLAUDE.md"} {
		if mustRead(t, filepath.Join(home, f)) == seed[f] {
			t.Errorf("%s unchanged by install", f)
		}
	}
	// The pack the user already had is not ours: uninstall keeps it.
	l, _, _ := ReadLock(home)
	for _, e := range l.Sets["base"].Entries {
		if e.Kind == KindDCGPack && e.Name == "core.git" {
			t.Errorf("core.git was already enabled, must not be owned")
		}
	}
	removed, kept, err := Uninstall(home, false)
	if err != nil || len(removed) == 0 || len(kept) != 0 {
		t.Fatalf("uninstall: %v %v %v", removed, kept, err)
	}
	for f, body := range seed {
		got := mustRead(t, filepath.Join(home, f))
		got = strings.ReplaceAll(got, "\"database.redis\",\n", "\"database.redis\"\n")
		if strings.TrimSpace(got) != strings.TrimSpace(body) && !jsonEqual(got, body) {
			t.Errorf("%s changed:\n%s\nwant:\n%s", f, got, body)
		}
	}
	for _, f := range []string{LockPath, ".agents/skills", ".local/share/skillset", ".claude/skills", ".claude/output-styles", ".pi/agent/prompts"} {
		if exists(home, f) {
			t.Errorf("%s left behind", f)
		}
	}
}

func jsonEqual(a, b string) bool {
	ma, err1 := loadJSON([]byte(a))
	mb, err2 := loadJSON([]byte(b))
	if err1 != nil || err2 != nil {
		return false
	}
	da, _ := dumpJSON(ma)
	db, _ := dumpJSON(mb)
	return string(da) == string(db)
}

func TestDrift(t *testing.T) {
	c := fixture(t)
	hosts := []string{"claude"}
	skill := ".agents/skills/base-x/SKILL.md"

	t.Run("modified owned file blocks, force overwrites", func(t *testing.T) {
		home := t.TempDir()
		if _, err := doInstall(t, home, c, []string{"base"}, hosts, false); err != nil {
			t.Fatal(err)
		}
		mustWrite(t, filepath.Join(home, skill), "mine\n")
		p, err := doInstall(t, home, c, []string{"base"}, hosts, false)
		if err == nil || len(p.Drift) != 1 || p.Drift[0] != skill {
			t.Fatalf("err %v drift %v", err, p)
		}
		if mustRead(t, filepath.Join(home, skill)) != "mine\n" {
			t.Fatal("blocked install changed the file")
		}
		if _, err := doInstall(t, home, c, []string{"base"}, hosts, true); err != nil {
			t.Fatal(err)
		}
		if mustRead(t, filepath.Join(home, skill)) == "mine\n" {
			t.Fatal("force did not overwrite")
		}
	})
	t.Run("unowned different file blocks, identical is adopted", func(t *testing.T) {
		home := t.TempDir()
		mustWrite(t, filepath.Join(home, skill), "---\nname: base-x\n---\n")
		mustWrite(t, filepath.Join(home, ".agents/skills/base-x/references/r.md"), "other\n")
		p, err := doInstall(t, home, c, []string{"base"}, hosts, false)
		if err == nil || len(p.Drift) != 1 {
			t.Fatalf("err %v drift %v", err, p.Drift)
		}
	})
	t.Run("uninstall keeps modified file", func(t *testing.T) {
		home := t.TempDir()
		if _, err := doInstall(t, home, c, []string{"base"}, hosts, false); err != nil {
			t.Fatal(err)
		}
		mustWrite(t, filepath.Join(home, skill), "mine\n")
		_, kept, err := Uninstall(home, false)
		if err != nil || len(kept) != 1 || kept[0] != skill {
			t.Fatalf("kept %v err %v", kept, err)
		}
		if mustRead(t, filepath.Join(home, skill)) != "mine\n" {
			t.Fatal("user file lost")
		}
	})
	t.Run("foreign symlink blocks", func(t *testing.T) {
		home := t.TempDir()
		if err := os.MkdirAll(filepath.Join(home, ".claude/skills"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("/elsewhere", filepath.Join(home, ".claude/skills/base-x")); err != nil {
			t.Fatal(err)
		}
		p, err := doInstall(t, home, c, []string{"base"}, hosts, false)
		if err == nil || len(p.Drift) != 1 {
			t.Fatalf("err %v", err)
		}
	})
}

func TestDeselect(t *testing.T) {
	c := fixture(t)
	home := t.TempDir()
	hosts := []string{"claude", "pi"}
	if _, err := doInstall(t, home, c, []string{"dev", "solo"}, hosts, false); err != nil {
		t.Fatal(err)
	}
	if !exists(home, ".claude/skills/solo-z") || !exists(home, ".claude.json") {
		t.Fatal("setup")
	}
	p, err := doInstall(t, home, c, []string{"base"}, hosts, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Stale) == 0 || len(p.StaleEnts) == 0 {
		t.Fatalf("nothing stale: %+v", p)
	}
	for _, f := range []string{".claude/skills/solo-z", ".claude/skills/dev-y", ".agents/skills/solo-z", ".agents/skills/dev-y", ".claude.json", ".pi/agent/mcp.json"} {
		if exists(home, f) {
			t.Errorf("%s left", f)
		}
	}
	if !exists(home, ".claude/skills/base-x") || !exists(home, ".local/share/skillset/base/dcg/p.yaml") {
		t.Error("base lost")
	}
	// Dropping a host drops its renderings.
	if _, err := doInstall(t, home, c, []string{"base"}, []string{"claude"}, false); err != nil {
		t.Fatal(err)
	}
	if exists(home, ".pi/agent") {
		t.Error(".pi/agent left")
	}
}

func TestUninstallWithoutLock(t *testing.T) {
	_, _, err := Uninstall(t.TempDir(), false)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v", err)
	}
}

func TestUninstallDryRun(t *testing.T) {
	c := fixture(t)
	home := t.TempDir()
	if _, err := doInstall(t, home, c, []string{"base"}, []string{"claude"}, false); err != nil {
		t.Fatal(err)
	}
	removed, _, err := Uninstall(home, true)
	if err != nil || len(removed) == 0 || !exists(home, LockPath) || !exists(home, ".claude/skills/base-x") {
		t.Fatalf("dry run changed things: %v %v", removed, err)
	}
}
