package catalog

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t", "GIT_CONFIG_GLOBAL=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestCheckVersions(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	tests := []struct {
		name   string
		change func(t *testing.T, repo string) // after the base commit
		want   string                          // substring of the problems; "" means none
	}{
		{"unchanged", func(*testing.T, string) {}, ""},
		{"edit without a bump", func(t *testing.T, repo string) {
			write(t, filepath.Join(repo, "config/sets/a/instructions.md"), "changed\n")
		}, "set a changed since the base but its version is still 1.0.0"},
		{"edit with a bump", func(t *testing.T, repo string) {
			write(t, filepath.Join(repo, "config/sets/a/instructions.md"), "changed\n")
			write(t, filepath.Join(repo, "config/sets/a/set.toml"), "name = \"a\"\nversion = \"1.0.1\"\n")
		}, ""},
		{"version lowered", func(t *testing.T, repo string) {
			write(t, filepath.Join(repo, "config/sets/a/set.toml"), "name = \"a\"\nversion = \"0.9.0\"\n")
		}, "its version went from 1.0.0 to 0.9.0"},
		{"untracked file without a bump", func(t *testing.T, repo string) {
			write(t, filepath.Join(repo, "config/sets/a/skills/a-new/SKILL.md"), skill("a-new"))
		}, "set a changed"},
		{"committed edit without a bump", func(t *testing.T, repo string) {
			write(t, filepath.Join(repo, "config/sets/a/instructions.md"), "changed\n")
			git(t, repo, "add", "-A")
			git(t, repo, "commit", "-qm", "edit")
		}, "set a changed"},
		{"ignored file", func(t *testing.T, repo string) {
			write(t, filepath.Join(repo, "config/sets/a/.DS_Store"), "")
		}, ""},
		{"new set", func(t *testing.T, repo string) {
			write(t, filepath.Join(repo, "config/sets/b/set.toml"), manifest("b"))
		}, ""},
		{"set without a version at the base", func(t *testing.T, repo string) {
			write(t, filepath.Join(repo, "config/sets/old/instructions.md"), "changed\n")
			write(t, filepath.Join(repo, "config/sets/old/set.toml"), manifest("old"))
		}, ""},
		{"deleted set", func(t *testing.T, repo string) {
			git(t, repo, "rm", "-q", "-r", "config/sets/a")
		}, ""},
		{"file moved to another set", func(t *testing.T, repo string) {
			write(t, filepath.Join(repo, "config/sets/b/set.toml"), manifest("b"))
			write(t, filepath.Join(repo, "config/sets/b/instructions.md"), "b\n")
			git(t, repo, "add", "-A")
			git(t, repo, "commit", "-qm", "add b")
			git(t, repo, "mv", "config/sets/a/instructions.md", "config/sets/b/moved.md")
			write(t, filepath.Join(repo, "config/sets/b/set.toml"), "name = \"b\"\nversion = \"1.0.1\"\n")
		}, "set a changed"},
		{"untracked non-ASCII name", func(t *testing.T, repo string) {
			write(t, filepath.Join(repo, "config/sets/a/références.md"), "x\n")
		}, "set a changed"},
		{"committed name with a space", func(t *testing.T, repo string) {
			write(t, filepath.Join(repo, "config/sets/a/my notes.md"), "x\n")
			git(t, repo, "add", "-A")
			git(t, repo, "commit", "-qm", "space")
		}, "set a changed"},
		{"change outside the sets", func(t *testing.T, repo string) {
			write(t, filepath.Join(repo, "config/shared/x.md"), "changed\n")
		}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := t.TempDir()
			git(t, repo, "init", "-q", "-b", "main")
			write(t, filepath.Join(repo, ".gitignore"), ".DS_Store\n")
			write(t, filepath.Join(repo, "config/sets/a/set.toml"), manifest("a"))
			write(t, filepath.Join(repo, "config/sets/a/instructions.md"), "a\n")
			write(t, filepath.Join(repo, "config/sets/old/set.toml"), "name = \"old\"\nhosts = [\"claude\"]\n")
			write(t, filepath.Join(repo, "config/sets/old/instructions.md"), "old\n")
			write(t, filepath.Join(repo, "config/shared/x.md"), "x\n")
			git(t, repo, "add", "-A")
			git(t, repo, "commit", "-qm", "base")
			base := git(t, repo, "rev-parse", "HEAD")
			tt.change(t, repo)

			problems, err := CheckVersions(repo, "config", base)
			if err != nil {
				t.Fatal(err)
			}
			got := strings.Join(problems, "\n")
			if tt.want == "" && got != "" || !strings.Contains(got, tt.want) {
				t.Fatalf("problems = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCheckVersionsBadBase(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	git(t, repo, "init", "-q", "-b", "main")
	if _, err := CheckVersions(repo, "config", "no-such-ref"); err == nil {
		t.Fatal("CheckVersions accepted a base that does not exist")
	}
}
