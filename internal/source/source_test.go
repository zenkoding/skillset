package source

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// remote is a local bare repo with a work tree used to add commits and tags.
type remote struct {
	t    *testing.T
	url  string
	work string
}

func newRemote(t *testing.T) *remote {
	t.Helper()
	root := t.TempDir()
	r := &remote{t: t, url: filepath.Join(root, "catalog.git"), work: filepath.Join(root, "work")}
	r.run(root, "init", "--quiet", "--bare", r.url)
	r.run(root, "init", "--quiet", "--initial-branch", "main", r.work)
	r.run(r.work, "remote", "add", "origin", r.url)
	return r
}

func (r *remote) run(dir string, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_CONFIG_NOSYSTEM=1", "HOME="+r.t.TempDir(),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit writes content to set.txt, commits, pushes main and returns the commit.
func (r *remote) commit(content string) string {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.work, "set.txt"), []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
	r.run(r.work, "add", "set.txt")
	r.run(r.work, "commit", "--quiet", "-m", content)
	r.run(r.work, "push", "--quiet", "origin", "main")
	return r.run(r.work, "rev-parse", "HEAD")
}

// tag tags HEAD (annotated when annotated is true) and pushes the tag.
func (r *remote) tag(name string, annotated bool) {
	r.t.Helper()
	if annotated {
		r.run(r.work, "tag", "-a", "-m", name, name)
	} else {
		r.run(r.work, "tag", name)
	}
	r.run(r.work, "push", "--quiet", "origin", name)
}

func TestLatestTag(t *testing.T) {
	tests := []struct {
		name    string
		tags    []string
		want    string
		wantErr bool
	}{
		{name: "single", tags: []string{"v0.1.0"}, want: "v0.1.0"},
		{name: "numeric not lexical", tags: []string{"v1.9.0", "v1.10.0", "v1.2.3"}, want: "v1.10.0"},
		{name: "major wins", tags: []string{"v1.99.99", "v2.0.0"}, want: "v2.0.0"},
		{name: "large numbers do not overflow", tags: []string{"v99999999999999999999.0.0", "v100000000000000000000.0.0"}, want: "v100000000000000000000.0.0"},
		{name: "skips leading zeroes", tags: []string{"v1.0.0", "v02.0.0", "v2.01.0", "v2.0.01"}, want: "v1.0.0"},
		{name: "skips pre-release and build", tags: []string{"v1.0.0", "v2.0.0-rc.1", "v1.1.0+build"}, want: "v1.0.0"},
		{name: "skips non-semver", tags: []string{"v1.0.0", "latest", "1.5.0", "v1.5", "release-2"}, want: "v1.0.0"},
		{name: "no tags", tags: nil, wantErr: true},
		{name: "only non-release tags", tags: []string{"v3.0.0-beta", "nightly"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRemote(t)
			r.commit("one")
			for i, tag := range tt.tags {
				r.tag(tag, i%2 == 0)
			}

			got, err := LatestTag(context.Background(), r.url)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("LatestTag() = %q, want error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("LatestTag() error: %v", err)
			}
			if got != tt.want {
				t.Errorf("LatestTag() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLatestTagUnreachable(t *testing.T) {
	if _, err := LatestTag(context.Background(), filepath.Join(t.TempDir(), "missing.git")); err == nil {
		t.Fatal("LatestTag() on missing repo: want error")
	}
}

func readSet(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "set.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestFetchCommitRejectsOptionLikeURL(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	_, err := FetchCommit(t.Context(), "--not-a-repository", strings.Repeat("0", 40), t.TempDir())
	if err == nil || (!strings.Contains(err.Error(), "strange pathname") && !strings.Contains(err.Error(), "does not appear to be a git repository")) {
		t.Fatalf("FetchCommit did not treat the URL as a positional argument: %v", err)
	}
}
