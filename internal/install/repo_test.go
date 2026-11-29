package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repoFixture writes a source with one skill that links a shared reference,
// carries an executable script and a stale rendered copy of the reference,
// plus instruction parts for both hosts.
func repoFixture(t *testing.T) Source {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, "skills/eng/alpha/SKILL.md"), skill("alpha")+"[sizing](references/sizing.md)\n")
	write(t, filepath.Join(root, "skills/eng/alpha/references/sizing.md"), "stale local copy\n")
	write(t, filepath.Join(root, "skills/eng/alpha/run.sh"), "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(root, "skills/eng/alpha/run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "skills/eng/in-progress/draft/SKILL.md"), skill("draft"))
	write(t, filepath.Join(root, "shared/sizing.md"), "# Sizing\n")
	write(t, filepath.Join(root, "instructions/shared.md"), "shared\n")
	write(t, filepath.Join(root, "instructions/claude.md"), "claude\n")
	write(t, filepath.Join(root, "instructions/codex.md"), "codex\n")
	return Source{
		Root:       root,
		SkillRoots: []string{"skills/eng"},
		Shared:     []string{filepath.Join(root, "shared/sizing.md")},
		Instructions: map[string][]string{
			"claude": {"instructions/shared.md", "instructions/claude.md"},
			"codex":  {"instructions/shared.md", "instructions/codex.md"},
		},
	}
}

func TestRepoTree(t *testing.T) {
	tree, err := repoFixture(t).RepoTree()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Entry{
		".agents/skills/alpha/SKILL.md":             {Content: []byte(skill("alpha") + "[sizing](references/sizing.md)\n"), Mode: 0o644},
		".agents/skills/alpha/references/sizing.md": {Content: []byte("# Sizing\n"), Mode: 0o644},
		".agents/skills/alpha/run.sh":               {Content: []byte("#!/bin/sh\n"), Mode: 0o755},
		".claude/skills/alpha":                      {Link: "../../.agents/skills/alpha"},
		".agents/skillset/instructions.claude.md":   {Content: []byte("shared\nclaude\n"), Mode: 0o644},
		".agents/skillset/instructions.codex.md":    {Content: []byte("shared\ncodex\n"), Mode: 0o644},
	}
	for p, w := range want {
		g, ok := tree[p]
		switch {
		case !ok:
			t.Errorf("%s missing", p)
		case string(g.Content) != string(w.Content) || g.Mode != w.Mode || g.Link != w.Link:
			t.Errorf("%s = %+v, want %+v", p, g, w)
		}
	}
	for p := range tree {
		if _, ok := want[p]; !ok {
			t.Errorf("unexpected %s", p)
		}
	}
}

func TestCheckRepo(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, repo string)
		want   string // substring of the one difference; "" for none
	}{
		{name: "in sync", change: func(*testing.T, string) {}},
		{name: "missing file", change: func(t *testing.T, repo string) {
			rm(t, filepath.Join(repo, ".agents/skills/alpha/run.sh"))
		}, want: ".agents/skills/alpha/run.sh: missing"},
		{name: "extra file", change: func(t *testing.T, repo string) {
			write(t, filepath.Join(repo, ".agents/skills/old/SKILL.md"), "x")
		}, want: ".agents/skills/old/SKILL.md: not generated"},
		{name: "changed content", change: func(t *testing.T, repo string) {
			write(t, filepath.Join(repo, ".agents/skills/alpha/SKILL.md"), "edited")
		}, want: ".agents/skills/alpha/SKILL.md: content differs"},
		{name: "lost exec bit", change: func(t *testing.T, repo string) {
			if err := os.Chmod(filepath.Join(repo, ".agents/skills/alpha/run.sh"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, want: ".agents/skills/alpha/run.sh: mode"},
		{name: "link replaced by copy", change: func(t *testing.T, repo string) {
			rm(t, filepath.Join(repo, ".claude/skills/alpha"))
			write(t, filepath.Join(repo, ".claude/skills/alpha/SKILL.md"), "x")
		}, want: ".claude/skills/alpha: want link"},
		{name: "wrong link target", change: func(t *testing.T, repo string) {
			rm(t, filepath.Join(repo, ".claude/skills/alpha"))
			if err := os.Symlink("../../elsewhere", filepath.Join(repo, ".claude/skills/alpha")); err != nil {
				t.Fatal(err)
			}
		}, want: ".claude/skills/alpha: links to ../../elsewhere"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree, err := repoFixture(t).RepoTree()
			if err != nil {
				t.Fatal(err)
			}
			repo := t.TempDir()
			write(t, filepath.Join(repo, ".claude/settings.json"), "{}") // not owned: never touched
			if err := WriteRepo(repo, tree); err != nil {
				t.Fatal(err)
			}
			tt.change(t, repo)
			diffs, err := CheckRepo(repo, tree)
			if err != nil {
				t.Fatal(err)
			}
			if tt.want == "" {
				if len(diffs) != 0 {
					t.Fatalf("diffs = %q, want none", diffs)
				}
			} else if len(diffs) != 1 || !strings.Contains(diffs[0], tt.want) {
				t.Fatalf("diffs = %q, want one containing %q", diffs, tt.want)
			}
			// Writing again repairs any difference and leaves other files alone.
			if err := WriteRepo(repo, tree); err != nil {
				t.Fatal(err)
			}
			if diffs, err := CheckRepo(repo, tree); err != nil || len(diffs) != 0 {
				t.Fatalf("after rewrite: diffs = %q, err = %v", diffs, err)
			}
			if b, err := os.ReadFile(filepath.Join(repo, ".claude/settings.json")); err != nil || string(b) != "{}" {
				t.Fatalf("settings.json = %q, %v", b, err)
			}
		})
	}
}

func rm(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}
