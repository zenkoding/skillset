package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSharedCopies(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string // under sets/a/skills/a-x/, besides SKILL.md
		link    string            // link text in a-x's SKILL.md
		want    []string          // copies, relative to a-x
		wantErr string
	}{
		{name: "references dir", link: "[sizing](references/sizing.md)", want: []string{"references/sizing.md"}},
		{name: "same dir", link: "[sizing](sizing.md)", want: []string{"sizing.md"}},
		{name: "not shared", link: "[other](references/other.md)"},
		{name: "outside the skill", link: "[sizing](../sizing.md)", wantErr: "links sizing.md outside its skill"},
		{name: "follows links between shared files", link: "[loop](references/loop.md)", want: []string{"references/loop.md", "references/sizing.md"}},
		{name: "link from a nested file", files: map[string]string{"guide/more.md": "[s](../references/sizing.md)\n"}, want: []string{"references/sizing.md"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{
				"sets/a/set.toml":            manifest("a"),
				"sets/a/skills/a-x/SKILL.md": skill("a-x") + tt.link + "\n",
				"shared/sizing.md":           "# Sizing\n",
				"shared/loop.md":             "# Loop\n[sizing](sizing.md)\n",
			}
			for p, body := range tt.files {
				files["sets/a/skills/a-x/"+p] = body
			}
			c, err := Load(catalogOf(t, files))
			if err != nil {
				t.Fatal(err)
			}
			got, err := c.SharedCopies()
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(c.Root, "sets/a/skills/a-x")
			var rel []string
			for _, p := range sortedKeys(got) {
				r, _ := filepath.Rel(dir, p)
				rel = append(rel, r)
			}
			if strings.Join(rel, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("copies = %v, want %v", rel, tt.want)
			}
		})
	}
}

// TestCheckShared covers each way a committed copy can drift, and checks
// that WriteShared repairs all of them.
func TestCheckShared(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"current", map[string]string{"sets/a/skills/a-x/references/sizing.md": "# Sizing\n"}, ""},
		{"missing", nil, "references/sizing.md: missing copy of shared/sizing.md"},
		{"differs", map[string]string{"sets/a/skills/a-x/references/sizing.md": "# Old\n"}, "references/sizing.md: differs from shared/sizing.md"},
		{"orphan", map[string]string{"sets/a/skills/a-x/references/sizing.md": "# Sizing\n", "sets/a/skills/a-x/old/sizing.md": "# Sizing\n"}, "old/sizing.md: copy of shared/sizing.md that nothing in its skill links"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{
				"sets/a/set.toml":            manifest("a"),
				"sets/a/skills/a-x/SKILL.md": skill("a-x") + "[sizing](references/sizing.md)\n",
				"shared/sizing.md":           "# Sizing\n",
			}
			for p, body := range tt.files {
				files[p] = body
			}
			c, err := Load(catalogOf(t, files))
			if err != nil {
				t.Fatal(err)
			}
			problems, err := c.CheckShared()
			if err != nil {
				t.Fatal(err)
			}
			got := strings.Join(problems, "\n")
			if tt.want == "" && got != "" || !strings.Contains(got, tt.want) {
				t.Fatalf("problems = %q, want %q", got, tt.want)
			}
			if err := c.WriteShared(); err != nil {
				t.Fatal(err)
			}
			if problems, err := c.CheckShared(); err != nil || len(problems) > 0 {
				t.Fatalf("after WriteShared: %v, %v", problems, err)
			}
		})
	}
}

// TestSharedCopiesCurrent fails when a committed shared reference copy in
// config/ is missing, stale or orphaned, and when a shared file reaches no
// skill. Run `make shared` to rewrite the copies.
func TestSharedCopiesCurrent(t *testing.T) {
	root, err := filepath.Abs("../../config")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := c.WriteShared(); err != nil {
			t.Fatal(err)
		}
	}
	problems, err := c.CheckShared()
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("shared reference copies are out of date; run `make shared`:\n  %s", strings.Join(problems, "\n  "))
	}
	copies, err := c.SharedCopies()
	if err != nil {
		t.Fatal(err)
	}
	reached := map[string]bool{}
	for p := range copies {
		reached[filepath.Base(p)] = true
	}
	shared, err := os.ReadDir(filepath.Join(root, SharedDir))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range shared {
		if !reached[f.Name()] {
			t.Errorf("no skill links shared/%s", f.Name())
		}
	}
}
