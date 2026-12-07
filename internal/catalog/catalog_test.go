package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenkoding/skillset/internal/install"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// catalogOf writes files (path -> body) under a temp catalog root.
func catalogOf(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for p, body := range files {
		write(t, filepath.Join(root, p), body)
	}
	return root
}

// skill returns a SKILL.md body with the given frontmatter name.
func skill(name string) string {
	return "---\nname: " + name + "\ndescription: test\n---\n"
}

// manifest returns a minimal valid set.toml for name, plus extra lines.
func manifest(name string, extra ...string) string {
	return "name = \"" + name + "\"\nversion = \"1.0.0\"\n" + strings.Join(extra, "\n") + "\n"
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"name differs from dir", map[string]string{"sets/a/set.toml": manifest("b")}, `name "b" differs`},
		{"missing name", map[string]string{"sets/a/set.toml": `version = "1.0.0"`}, "missing name"},
		{"missing version", map[string]string{"sets/a/set.toml": `name = "a"`}, "missing version"},
		{"version not semver", map[string]string{"sets/a/set.toml": "name = \"a\"\nversion = \"1.0\""}, `version "1.0" is not MAJOR.MINOR.PATCH`},
		{"version with leading zero", map[string]string{"sets/a/set.toml": "name = \"a\"\nversion = \"1.02.0\""}, "is not MAJOR.MINOR.PATCH"},
		{"unknown key", map[string]string{"sets/a/set.toml": manifest("a", `color = "red"`)}, "unknown keys"},
		{"old hosts key", map[string]string{"sets/a/set.toml": manifest("a", `hosts = ["claude"]`)}, "unknown keys"},
		{"old files table", map[string]string{"sets/a/set.toml": manifest("a", "[[files]]", `home = ".claude/x"`, `path = "x"`)}, "unknown keys"},
		{"unknown requirement", map[string]string{"sets/a/set.toml": manifest("a", `requires = ["x"]`)}, `requires unknown set "x"`},
		{"unknown file", map[string]string{"sets/a/set.toml": manifest("a"), "sets/a/settings.json": "{}"}, "settings.json is not part of a set"},
		{"unknown dir", map[string]string{"sets/a/set.toml": manifest("a"), "sets/a/claude/x.md": ""}, "claude is not part of a set"},
		{"host instructions for unknown host", map[string]string{"sets/a/set.toml": manifest("a"), "sets/a/instructions.vim.md": ""}, "instructions.vim.md is not part of a set"},
		{"file directly in skills", map[string]string{"sets/a/set.toml": manifest("a"), "sets/a/skills/README.md": ""}, "skills/README.md: a skill must be a directory"},
		{"skill without prefix", map[string]string{"sets/a/set.toml": manifest("a"), "sets/a/skills/build/SKILL.md": skill("build")}, `skill build must be named "a-<name>"`},
		{"skill that is only the prefix", map[string]string{"sets/a/set.toml": manifest("a"), "sets/a/skills/a-/SKILL.md": skill("a-")}, `skill a- must be named "a-<name>"`},
		{"skill without SKILL.md", map[string]string{"sets/a/set.toml": manifest("a"), "sets/a/skills/a-x/notes.md": ""}, "skills/a-x has no SKILL.md"},
		{"frontmatter name differs", map[string]string{"sets/a/set.toml": manifest("a"), "sets/a/skills/a-x/SKILL.md": skill("x")}, `frontmatter name "x" differs from directory a-x`},
		{"subdir in hooks", map[string]string{"sets/a/set.toml": manifest("a"), "sets/a/hooks/lib/x.sh": ""}, "hooks/lib: only files belong here"},
		{"non-yaml dcg pack", map[string]string{"sets/a/set.toml": manifest("a"), "sets/a/dcg/pack.toml": ""}, "dcg/pack.toml: expected a .yaml file"},
		{"non-markdown output style", map[string]string{"sets/a/set.toml": manifest("a"), "sets/a/output-styles/dry.txt": ""}, "output-styles/dry.txt: expected a .md file"},
		{"hook without event", map[string]string{"sets/a/set.toml": manifest("a", "[[hooks]]", `command = "hooks/x.sh"`), "sets/a/hooks/x.sh": ""}, "hook 1: unknown event"},
		{"hook with unknown event", map[string]string{"sets/a/set.toml": manifest("a", "[[hooks]]", `event = "BeforeBash"`, `command = "hooks/x.sh"`), "sets/a/hooks/x.sh": ""}, `hook 1: unknown event "BeforeBash"`},
		{"hook command outside hooks", map[string]string{"sets/a/set.toml": manifest("a", "[[hooks]]", `event = "Stop"`, `command = "command -v dcg && exec dcg"`)}, "hook 1: command must name a file in hooks/"},
		{"hook command missing", map[string]string{"sets/a/set.toml": manifest("a", "[[hooks]]", `event = "Stop"`, `command = "hooks/nope.sh"`)}, "hook 1: command must name a file in hooks/"},
		{"mcp without command", map[string]string{"sets/a/set.toml": manifest("a", "[mcp.docs]", `args = ["--stdio"]`)}, "mcp server docs: missing command"},
		{"mcp with bad name", map[string]string{"sets/a/set.toml": manifest("a", "[mcp.Docs_1]", `command = "d"`)}, `mcp server "Docs_1": use lowercase letters, digits and dashes`},
		{"empty dcg pack name", map[string]string{"sets/a/set.toml": manifest("a", "[dcg]", `enabled = [""]`)}, "dcg: empty pack name"},
		{"symlink in a set", map[string]string{"sets/a/set.toml": manifest("a")}, "is a symlink"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := catalogOf(t, tt.files)
			if tt.name == "symlink in a set" {
				outside := filepath.Join(t.TempDir(), "secret")
				write(t, outside, "")
				if err := os.Symlink(outside, filepath.Join(root, "sets/a/instructions.md")); err != nil {
					t.Fatal(err)
				}
			}
			_, err := Load(root)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Load error = %v, want %q", err, tt.want)
			}
		})
	}
}

// TestLoad reads a set that uses every part of the layout.
func TestLoad(t *testing.T) {
	root := catalogOf(t, map[string]string{
		"sets/a/set.toml": manifest("a",
			`description = "all parts"`,
			"[[hooks]]", `event = "PreToolUse"`, `matcher = "Bash"`, `command = "hooks/guard.sh"`,
			"[mcp.docs]", `command = "docs-mcp"`, `args = ["--stdio"]`,
			"[dcg]", `enabled = ["kubernetes.kubectl"]`),
		"sets/a/instructions.md":            "a\n",
		"sets/a/instructions.claude.md":     "a claude\n",
		"sets/a/skills/a-x/SKILL.md":        skill("a-x"),
		"sets/a/skills/a-x/references/r.md": "",
		"sets/a/hooks/guard.sh":             "#!/bin/sh\n",
		"sets/a/dcg/pack.yaml":              "",
		"sets/a/output-styles/dry.md":       "",
		"sets/a/.DS_Store":                  "",
		"sets/bare/set.toml":                manifest("bare"),
		"sets/not-a-set.txt":                "ignored",
	})
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Names(), ","); got != "a,bare" {
		t.Fatalf("Names = %s", got)
	}
	a, bare := c.Sets["a"], c.Sets["bare"]
	dir := filepath.Join(root, "sets/a")
	tests := []struct {
		name, got, want string
	}{
		{"version", a.Version, "1.0.0"},
		{"instructions", a.Instructions, filepath.Join(dir, "instructions.md")},
		{"claude instructions", a.HostInstructions["claude"], filepath.Join(dir, "instructions.claude.md")},
		{"codex instructions missing", a.HostInstructions["codex"], ""},
		{"skills dir", a.SkillsDir, filepath.Join(dir, "skills")},
		{"skills", strings.Join(a.Skills, ","), "a-x"},
		{"hook files", strings.Join(a.HookFiles, ","), filepath.Join(dir, "hooks/guard.sh")},
		{"hook", a.Hooks[0].Event + " " + a.Hooks[0].Matcher + " " + a.Hooks[0].Command, "PreToolUse Bash hooks/guard.sh"},
		{"mcp", a.MCP["docs"].Command + " " + strings.Join(a.MCP["docs"].Args, " "), "docs-mcp --stdio"},
		{"dcg", strings.Join(a.DCG.Enabled, ","), "kubernetes.kubectl"},
		{"packs", strings.Join(a.Packs, ","), filepath.Join(dir, "dcg/pack.yaml")},
		{"output styles", strings.Join(a.OutputStyles, ","), filepath.Join(dir, "output-styles/dry.md")},
		{"bare instructions", bare.Instructions, ""},
		{"bare skills dir", bare.SkillsDir, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Fatalf("got %q, want %q", tt.got, tt.want)
			}
		})
	}
}

func TestResolve(t *testing.T) {
	c := &Catalog{Sets: map[string]*Set{
		"base":  {Name: "base"},
		"dcg":   {Name: "dcg", Requires: []string{"base"}},
		"tools": {Name: "tools", Requires: []string{"dcg", "base"}},
		"loopa": {Name: "loopa", Requires: []string{"loopb"}},
		"loopb": {Name: "loopb", Requires: []string{"loopa"}},
	}}
	tests := []struct {
		name  string
		pick  []string
		want  string
		error string
	}{
		{"requires come first", []string{"tools"}, "base,dcg,tools", ""},
		{"no duplicates", []string{"dcg", "tools", "base"}, "base,dcg,tools", ""},
		{"unknown", []string{"nope"}, "", `unknown set "nope"`},
		{"cycle", []string{"loopa"}, "", "requires cycle: loopa -> loopb -> loopa"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sets, err := c.Resolve(tt.pick)
			if tt.error != "" {
				if err == nil || !strings.Contains(err.Error(), tt.error) {
					t.Fatalf("error = %v, want %q", err, tt.error)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, s := range sets {
				names = append(names, s.Name)
			}
			if got := strings.Join(names, ","); got != tt.want {
				t.Fatalf("order = %s, want %s", got, tt.want)
			}
		})
	}
}

// TestInstall installs two sets and checks the per-host instructions, skills,
// hook scripts, dcg packs and output styles.
func TestInstall(t *testing.T) {
	root := catalogOf(t, map[string]string{
		"sets/base/set.toml":                manifest("base"),
		"sets/base/instructions.md":         "base\n",
		"sets/base/instructions.codex.md":   "base codex\n",
		"sets/base/skills/base-x/SKILL.md":  skill("base-x"),
		"sets/base/hooks/guard.sh":          "#!/bin/sh\n",
		"sets/base/dcg/pack.yaml":           "pack\n",
		"sets/base/output-styles/dry.md":    "dry\n",
		"sets/cl/set.toml":                  manifest("cl", `requires = ["base"]`),
		"sets/cl/instructions.md":           "cl\n",
		"sets/cl/instructions.claude.md":    "cl claude\n",
		"sets/cl/skills/cl-y/SKILL.md":      skill("cl-y"),
		"sets/cl/skills/cl-y/references.md": "ref\n",
	})
	tests := []struct {
		name  string
		hosts []string
		want  map[string]string // HOME-relative path -> content; "" means absent
	}{
		{"both hosts", Hosts, map[string]string{
			".claude/CLAUDE.md":                 "base\ncl\ncl claude\n",
			".codex/AGENTS.md":                  "base\nbase codex\ncl\n",
			".agents/skills/base-x/SKILL.md":    skill("base-x"),
			".claude/skills/cl-y/references.md": "ref\n",
			".claude/hooks/guard.sh":            "#!/bin/sh\n",
			".config/dcg/packs/pack.yaml":       "pack\n",
			".claude/output-styles/dry.md":      "dry\n",
			".claude/settings.json":             "",
		}},
		{"codex only", []string{"codex"}, map[string]string{
			".codex/AGENTS.md":             "base\nbase codex\ncl\n",
			".claude/CLAUDE.md":            "",
			".claude/hooks/guard.sh":       "",
			".claude/output-styles/dry.md": "",
			".config/dcg/packs/pack.yaml":  "pack\n",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			c, err := Load(root)
			if err != nil {
				t.Fatal(err)
			}
			sets, err := c.Resolve([]string{"cl"})
			if err != nil {
				t.Fatal(err)
			}
			src, err := c.Source(sets, tt.hosts)
			if err != nil {
				t.Fatal(err)
			}
			p, err := install.MakeSourcePlan(src, home)
			if err != nil {
				t.Fatal(err)
			}
			if err := p.Apply(); err != nil {
				t.Fatal(err)
			}
			for path, want := range tt.want {
				data, err := os.ReadFile(filepath.Join(home, path))
				if want == "" {
					if err == nil {
						t.Errorf("%s exists, want absent", path)
					}
					continue
				}
				if err != nil {
					t.Errorf("%s: %v", path, err)
				} else if string(data) != want {
					t.Errorf("%s = %q, want %q", path, data, want)
				}
			}
		})
	}
}

// TestSourceDuplicateFiles refuses two sets that install a file at the same
// home path.
func TestSourceDuplicateFiles(t *testing.T) {
	root := catalogOf(t, map[string]string{
		"sets/a/set.toml":   manifest("a"),
		"sets/a/hooks/x.sh": "",
		"sets/b/set.toml":   manifest("b"),
		"sets/b/hooks/x.sh": "",
		"sets/b/dcg/p.yaml": "",
		"sets/a/dcg/q.yaml": "",
	})
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	sets, err := c.Resolve(c.Names())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Source(sets, Hosts); err == nil || !strings.Contains(err.Error(), "sets a and b both install .claude/hooks/x.sh") {
		t.Fatalf("error = %v, want a duplicate hook error", err)
	}
}

// TestRepoCatalog checks that every set in config/ installs cleanly into
// an empty home: both instruction files, base's hooks, packs and output
// style, and a skill from each set.
func TestRepoCatalog(t *testing.T) {
	root, err := filepath.Abs("../../config")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		set  string
		want bool
	}{
		{"base", true},
		{"development", true},
		{"collab", true},
		{"architecture", true},
		{"quality", true},
		{"product", true},
		{"productivity", true},
		{"engineering", false},
		{"legacy", false},
	} {
		if got := c.Sets[tt.set] != nil; got != tt.want {
			t.Errorf("set %s present = %v, want %v", tt.set, got, tt.want)
		}
	}
	sets, err := c.Resolve(c.Names())
	if err != nil {
		t.Fatal(err)
	}
	src, err := c.Source(sets, Hosts)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	p, err := install.MakeSourcePlan(src, home)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Err(); err != nil {
		t.Fatal(err)
	}
	links := map[string]bool{}
	for _, l := range p.Links {
		links[l.Path] = true
	}
	want := []string{
		".claude/CLAUDE.md", ".codex/AGENTS.md",
		".claude/hooks/project-knowledge.sh", ".claude/hooks/dcg.sh",
		".config/dcg/packs/kubectl-flag-bypass.yaml", ".claude/output-styles/dry.md",
	}
	for _, skill := range []string{"base-brief", "development-build", "collab-triage-prs", "architecture-optimize", "quality-fix-bug", "product-envision", "productivity-i-have-adhd"} {
		want = append(want, ".claude/skills/"+skill, ".agents/skills/"+skill)
	}
	for _, w := range want {
		if !links[filepath.Join(home, w)] {
			t.Errorf("no link for %s", w)
		}
	}
	if len(p.Copies) != 0 {
		t.Errorf("copies = %+v, want none: sets no longer ship settings", p.Copies)
	}
	if len(p.Skipped) != 0 {
		t.Errorf("skipped = %v, want none", p.Skipped)
	}
}
