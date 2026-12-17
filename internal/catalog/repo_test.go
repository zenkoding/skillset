package catalog

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite generated checkout skills or shared reference copies")

func TestCheckoutTree(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := catalogOf(t, map[string]string{
		"sets/a/set.toml":                             manifest("a", `requires = ["base"]`),
		"sets/a/instructions.md":                      "a\n",
		"sets/base/set.toml":                          manifest("base"),
		"sets/base/instructions.md":                   "base\n",
		"sets/base/instructions.claude.md":            "claude\n",
		"sets/base/instructions.pi.md":                "pi\n",
		"sets/base/skills/base-alpha/SKILL.md":        skill("base-alpha"),
		"sets/base/skills/base-alpha/references/r.md": "ref\n",
		"sets/base/hooks/knowledge.sh":                "#!/bin/sh\n",
		"sets/base/dcg/pack.yaml":                     "",
		"sets/base/output-styles/dry.md":              "",
	})
	if err := os.Chmod(filepath.Join(root, "sets/base/hooks/knowledge.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := c.checkoutTree()
	if err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	settings := filepath.Join(repo, ".claude/settings.json")
	write(t, settings, "{}\n")
	if err := tree.write(repo); err != nil {
		t.Fatal(err)
	}
	const (
		hook    = ".agents/skillset/base/hooks/knowledge.sh"
		ref     = ".agents/skills/base-alpha/references/r.md"
		link    = ".claude/skills/base-alpha"
		stale   = ".agents/skills/stale"
		skillMD = ".agents/skills/base-alpha/SKILL.md"
	)
	for p, want := range map[string]string{
		hook: "#!/bin/sh\n", ref: "ref\n", skillMD: skill("base-alpha"),
		".agents/skillset/instructions.claude.md": "base\nclaude\na\n",
		".agents/skillset/instructions.codex.md":  "base\na\n",
	} {
		if got, err := os.ReadFile(filepath.Join(repo, p)); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", p, got, err, want)
		}
	}
	if got, err := os.Readlink(filepath.Join(repo, link)); err != nil || got != "../../.agents/skills/base-alpha" {
		t.Errorf("skill link = %q, %v", got, err)
	}
	if fi, err := os.Stat(filepath.Join(repo, hook)); err != nil || fi.Mode()&0o100 == 0 {
		t.Errorf("hook is not executable: %v, %v", fi, err)
	}
	if len(tree) != 6 {
		t.Fatalf("expected only instructions, skills and hooks, got %v", sortedKeys(tree))
	}

	if err := os.Remove(filepath.Join(repo, link)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("elsewhere", filepath.Join(repo, link)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, ref)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(repo, hook), 0o644); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(repo, skillMD), "changed\n")
	write(t, filepath.Join(repo, stale), "stale\n")
	diffs, err := tree.diff(repo)
	wantDiffs := []string{hook + ": mode", ref + ": missing", link + ": links to elsewhere", stale + ": not generated", skillMD + ": content differs"}
	if err != nil || len(diffs) != len(wantDiffs) {
		t.Fatalf("diffs = %v, %v; want %v", diffs, err, wantDiffs)
	}
	for _, want := range wantDiffs {
		if !strings.Contains(strings.Join(diffs, "\n"), want) {
			t.Errorf("diffs %v missing %q", diffs, want)
		}
	}
	if err := tree.write(repo); err != nil {
		t.Fatal(err)
	}
	if diffs, err := tree.diff(repo); err != nil || len(diffs) != 0 {
		t.Fatalf("diffs after regeneration = %v, %v", diffs, err)
	}
	if data, err := os.ReadFile(settings); err != nil || string(data) != "{}\n" {
		t.Fatalf("regeneration changed settings: %q, %v", data, err)
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("regeneration changed HOME: %v, %v", entries, err)
	}
}

func TestCheckoutTreeRejectsSymlinkedParent(t *testing.T) {
	repo, outside := t.TempDir(), t.TempDir()
	marker := filepath.Join(outside, "skills", "marker")
	write(t, marker, "keep")
	if err := os.Symlink(outside, filepath.Join(repo, ".claude")); err != nil {
		t.Fatal(err)
	}
	tree := repoTree{}
	if err := tree.write(repo); err == nil {
		t.Fatal("regeneration followed a symlinked parent")
	}
	if _, err := tree.diff(repo); err == nil {
		t.Fatal("check followed a symlinked parent")
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "keep" {
		t.Fatalf("outside file changed: %q, %v", data, err)
	}
}

// TestRepoSkillsCurrent fails when checked-in assets differ from what the
// working-tree catalog renders. Run `make repo-skills` to regenerate.
func TestRepoSkillsCurrent(t *testing.T) {
	root, err := filepath.Abs("../../config")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := c.checkoutTree()
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Dir(root)
	if *update {
		if err := tree.write(repo); err != nil {
			t.Fatal(err)
		}
	}
	diffs, err := tree.diff(repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(diffs) > 0 {
		t.Errorf("repo-scoped skills are out of date; run `make repo-skills`:\n  %s", strings.Join(diffs, "\n  "))
	}
	settings, err := os.ReadFile(filepath.Join(repo, ".claude/settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	const hook = ".agents/skillset/base/hooks/project-knowledge.sh"
	if _, ok := tree[hook]; !ok || !strings.Contains(string(settings), hook) {
		t.Errorf(".claude/settings.json must run %s, and the tree must hold it", hook)
	}
}
