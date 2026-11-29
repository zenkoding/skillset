package catalog

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenkoding/skillset/internal/install"
)

var update = flag.Bool("update", false, "rewrite the repo's committed skills (make repo-skills)")

func TestRepoTreeHooks(t *testing.T) {
	root := catalogOf(t, map[string]string{
		"sets/base/set.toml": `name = "base"
hosts = ["claude", "codex"]
[[files]]
home = ".claude/hooks/knowledge.sh"
path = "hooks/knowledge.sh"
[[files]]
home = ".claude/statusline.sh"
path = "statusline.sh"
`,
		"sets/base/skills/alpha/SKILL.md": "---\nname: alpha\n---\n",
		"sets/base/hooks/knowledge.sh":    "#!/bin/sh\n",
		"sets/base/statusline.sh":         "#!/bin/sh\n",
	})
	if err := os.Chmod(filepath.Join(root, "sets/base/hooks/knowledge.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := c.RepoTree()
	if err != nil {
		t.Fatal(err)
	}
	hook, ok := tree[".agents/skillset/base/hooks/knowledge.sh"]
	if !ok || string(hook.Content) != "#!/bin/sh\n" || hook.Mode.Perm()&0o100 == 0 {
		t.Errorf("hook entry = %+v, %v; want an executable copy", hook, ok)
	}
	if _, ok := tree[".claude/skills/alpha"]; !ok {
		t.Error("skill alpha missing")
	}
	for p := range tree {
		if strings.Contains(p, "statusline") {
			t.Errorf("%s: only hooks belong in the repo tree", p)
		}
	}
}

// TestRepoSkillsCurrent fails when the committed repo-scoped skills differ
// from what the catalog renders. Run `make repo-skills` to regenerate.
func TestRepoSkillsCurrent(t *testing.T) {
	root, err := filepath.Abs("../../config")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := c.RepoTree()
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Dir(root)
	if *update {
		if err := install.WriteRepo(repo, tree); err != nil {
			t.Fatal(err)
		}
	}
	diffs, err := install.CheckRepo(repo, tree)
	if err != nil {
		t.Fatal(err)
	}
	if len(diffs) > 0 {
		t.Errorf("repo-scoped skills are out of date; run `make repo-skills`:\n  %s", strings.Join(diffs, "\n  "))
	}
	// The repo's Claude settings run the generated hook.
	settings, err := os.ReadFile(filepath.Join(repo, ".claude/settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	const hook = ".agents/skillset/base/hooks/project-knowledge.sh"
	if _, ok := tree[hook]; !ok || !strings.Contains(string(settings), hook) {
		t.Errorf(".claude/settings.json must run %s, and the tree must hold it", hook)
	}
}
