package catalog

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// CheckVersions lists every set under catalog/sets in the git repository at
// repo whose files differ from commit base, in the working tree and
// untracked files included, while its version did not go up. A set that is
// new, deleted, or had no valid version at base passes.
func CheckVersions(repo, catalog, base string) ([]string, error) {
	if _, err := gitOut(repo, "rev-parse", "--verify", "--quiet", base+"^{commit}"); err != nil {
		return nil, fmt.Errorf("base %q is not a commit in %s", base, repo)
	}
	sets := path.Join(filepath.ToSlash(catalog), SetsDir)
	// -z keeps paths unquoted and whole; --no-renames lists both sides of a
	// file moved between sets.
	changed, err := gitOut(repo, "diff", "--name-only", "-z", "--no-renames", base, "--", sets)
	if err != nil {
		return nil, err
	}
	untracked, err := gitOut(repo, "ls-files", "-z", "--others", "--exclude-standard", "--", sets)
	if err != nil {
		return nil, err
	}
	var names []string
	seen := map[string]bool{}
	for _, p := range strings.Split(changed+"\x00"+untracked, "\x00") {
		rest, ok := strings.CutPrefix(p, sets+"/")
		name, _, nested := strings.Cut(rest, "/")
		if !ok || !nested || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	var problems []string
	for _, name := range names {
		manifest := path.Join(sets, name, Manifest)
		old, err := gitOut(repo, "show", base+":"+manifest)
		if err != nil {
			continue // new at this change
		}
		was, ok := manifestVersion([]byte(old))
		if !ok {
			continue // no version yet at the base
		}
		cur, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(manifest)))
		if os.IsNotExist(err) {
			continue // deleted
		} else if err != nil {
			return nil, err
		}
		now, ok := manifestVersion(cur)
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("set %s: %s has no valid version", name, manifest))
		case now == was:
			problems = append(problems, fmt.Sprintf("set %s changed since the base but its version is still %s; bump it in %s", name, fmtVersion(was), manifest))
		case now.Less(was):
			problems = append(problems, fmt.Sprintf("set %s: its version went from %s to %s; it must go up", name, fmtVersion(was), fmtVersion(now)))
		}
	}
	return problems, nil
}

// manifestVersion reads the version from set.toml content.
func manifestVersion(data []byte) (Version, bool) {
	var m struct {
		Version string `toml:"version"`
	}
	if _, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&m); err != nil {
		return Version{}, false
	}
	return ParseVersion(m.Version)
}

func fmtVersion(v Version) string {
	return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
}

func gitOut(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}
