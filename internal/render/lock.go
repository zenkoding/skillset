// Package render turns a selection of sets into per-host files, links and
// owned entries under a home or repository, installs them, and records what it owns in
// skillset.lock.json so uninstall and later installs touch only that.
package render

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zenkoding/skillset/internal/catalog"
)

// LockPath is the lockfile, relative to home.
const LockPath = catalog.ConfigDir + "/" + catalog.LockName

// LockSchema is the lockfile format WriteLock writes.
const LockSchema = 1

// Entry kinds.
const (
	KindHook          = "hook"
	KindMCP           = "mcp"
	KindDCGPack       = "dcg-pack"
	KindDCGCustomPath = "dcg-custom-path"
	KindInstructions  = "instruction-ref"
	kindClaudeImport  = "claude-agents-import"
)

// Lock records what an install placed: the sources it came from and, per
// set, the files, links and entries in user-owned files it owns.
type Lock struct {
	Schema  int                   `json:"schema"`
	Sources map[string]SourceLock `json:"sources"`
	Sets    map[string]SetLock    `json:"sets"`
}

// SourceLock records the Git source and resolved commit. Local sources leave
// all three fields empty.
type SourceLock struct {
	URL    string `json:"url,omitempty"`
	Ref    string `json:"ref,omitempty"`
	Commit string `json:"commit,omitempty"`
}

// SetLock is what one set owns.
type SetLock struct {
	Version string            `json:"version"`
	Files   map[string]string `json:"files,omitempty"` // scope-relative path -> "sha256:<hex>"
	Links   map[string]string `json:"links,omitempty"` // scope-relative path -> target
	Entries []OwnedEntry      `json:"entries,omitempty"`
}

// OwnedEntry is one entry skillset added to a file the user also edits.
type OwnedEntry struct {
	File    string `json:"file"`
	Kind    string `json:"kind"`
	Event   string `json:"event,omitempty"`
	Matcher string `json:"matcher,omitempty"`
	Command string `json:"command,omitempty"`
	Name    string `json:"name,omitempty"`
	Value   string `json:"value,omitempty"`
}

func (e OwnedEntry) less(o OwnedEntry) bool {
	a := [...]string{e.File, e.Kind, e.Event, e.Matcher, e.Command, e.Name, e.Value}
	b := [...]string{o.File, o.Kind, o.Event, o.Matcher, o.Command, o.Name, o.Value}
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// ReadLock reads home's lockfile. ok is false when there is none.
func ReadLock(home string) (l Lock, ok bool, err error) {
	return ReadScopedLock(catalog.HomeScope(home))
}

// ReadScopedLock reads the selected scope's lockfile.
func ReadScopedLock(scope catalog.Scope) (l Lock, ok bool, err error) {
	if err := checkLockPath(scope); err != nil {
		return Lock{}, false, err
	}
	path := scope.LockPath()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Lock{}, false, nil
	}
	if err != nil {
		return Lock{}, false, err
	}
	if err := json.Unmarshal(data, &l); err != nil {
		return Lock{}, false, fmt.Errorf("%s: %w", path, err)
	}
	if l.Schema > LockSchema {
		return Lock{}, false, fmt.Errorf("%s: schema %d is newer than this skillset reads (%d): upgrade skillset", path, l.Schema, LockSchema)
	}
	if scope.Kind == catalog.ScopeRepo {
		if err := checkRepoLock(l); err != nil {
			return Lock{}, false, fmt.Errorf("%s: %w", path, err)
		}
	}
	return l, true, nil
}

// WriteLock writes l: sorted keys and entries, no timestamps, so the same
// install always gives the same bytes.
func WriteLock(home string, l Lock) error {
	return writeScopedLock(catalog.HomeScope(home), l)
}

func writeScopedLock(scope catalog.Scope, l Lock) error {
	d, err := openInstallDisk(scope)
	if err != nil {
		return err
	}
	defer d.close()
	return d.writeLock(scope, l)
}

func (d installDisk) writeLock(scope catalog.Scope, l Lock) error {
	if err := checkLockPath(scope); err != nil {
		return err
	}
	l.Schema = LockSchema
	if l.Sources == nil {
		l.Sources = map[string]SourceLock{}
	}
	sets := make(map[string]SetLock, len(l.Sets))
	for n, s := range l.Sets {
		s.Entries = append([]OwnedEntry(nil), s.Entries...)
		sort.Slice(s.Entries, func(i, j int) bool { return s.Entries[i].less(s.Entries[j]) })
		sets[n] = s
	}
	l.Sets = sets
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(l); err != nil {
		return err
	}
	return d.write(lockRel(scope), buf.Bytes(), 0o644)
}

func lockRel(scope catalog.Scope) string {
	if scope.Kind == catalog.ScopeRepo {
		return catalog.RepoLockName
	}
	return LockPath
}

func checkLockPath(scope catalog.Scope) error {
	if scope.Kind == catalog.ScopeRepo {
		return checkNoSymlinkPath(scope.Root, catalog.RepoLockName)
	}
	return nil
}

func checkRepoLock(l Lock) error {
	for _, name := range sortedKeys(l.Sets) {
		s := l.Sets[name]
		for _, f := range sortedKeys(s.Files) {
			if err := checkRepoFile(f); err != nil {
				return err
			}
		}
		for _, f := range sortedKeys(s.Links) {
			if _, err := repoLinkTarget(f, s.Links[f]); err != nil {
				return err
			}
		}
		for _, e := range s.Entries {
			if err := checkRepoEntry(e); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkRepoPath(rel string) error {
	first, _, _ := strings.Cut(strings.ToLower(rel), "/")
	if _, err := filepath.Localize(rel); err != nil || rel == "." || strings.Contains(rel, `\`) ||
		first == ".git" || first == "skillset.toml" || first == catalog.RepoLockName {
		return fmt.Errorf("invalid repo path %q", rel)
	}
	return nil
}

// A committed lock can only claim renderer destinations, not arbitrary
// repository files. Entry kinds must match the editor for their target.
func checkRepoFile(rel string) error {
	if err := checkRepoPath(rel); err != nil {
		return err
	}
	for _, prefix := range []string{skillsHome + "/", claudeSkills, repoShare + "/", ".claude/output-styles/", ".pi/prompts/"} {
		if strings.HasPrefix(rel, prefix) {
			return nil
		}
	}
	return fmt.Errorf("invalid repo file destination %q", rel)
}

func checkRepoEntry(e OwnedEntry) error {
	switch e.Kind {
	case KindHook:
		if e.File == claudeSettings || e.File == codexHooks {
			return nil
		}
	case KindMCP:
		if e.File == repoClaudeMCP || e.File == codexConfig || e.File == repoPiMCP {
			return nil
		}
	case KindDCGPack, KindDCGCustomPath:
		if e.File == repoDCGConfig {
			return nil
		}
	case KindInstructions:
		if e.File == repoAgentsMD {
			return nil
		}
	case kindClaudeImport:
		if e.File == repoClaudeMD && e.Value == agentsImport {
			return nil
		}
	}
	return fmt.Errorf("invalid repo entry destination %q for %s", e.File, e.Kind)
}

// repoLinkTarget returns the scope-relative path reached by a relative link.
func repoLinkTarget(rel, target string) (string, error) {
	if err := checkRepoPath(rel); err != nil {
		return "", err
	}
	skill, ok := strings.CutPrefix(rel, claudeSkills)
	if !ok || strings.Contains(skill, "/") || target != "../../"+skillsHome+"/"+skill {
		return "", fmt.Errorf("invalid repo link target %q for %s", target, rel)
	}
	resolved := path.Join(path.Dir(rel), target)
	if checkRepoPath(resolved) != nil {
		return "", fmt.Errorf("invalid repo link target %q for %s", target, rel)
	}
	return resolved, nil
}

// writeAtomic writes data to path through a temp file and a rename.
func writeAtomic(path string, data []byte, mode fs.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".skillset-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// checkNoSymlinkPath fails when rel, or any directory above it under home, is
// a symlink, so skillset never writes or deletes through one. A path that
// does not exist yet is fine.
func checkNoSymlinkPath(home, rel string) error {
	local, err := filepath.Localize(rel)
	if err != nil {
		return fmt.Errorf("invalid relative path %q: %w", rel, err)
	}
	cur := home
	parts := strings.Split(filepath.ToSlash(local), "/")
	for i, part := range parts {
		if part == "." || part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			target, _ := os.Readlink(cur)
			shown, _ := filepath.Rel(home, cur)
			return fmt.Errorf("%s is a symlink -> %s; replace it with a regular file or directory before running skillset install", filepath.ToSlash(shown), target)
		}
		if (i < len(parts)-1 && !fi.IsDir()) || (!fi.IsDir() && !fi.Mode().IsRegular()) {
			return fmt.Errorf("unsafe file type at %s", cur)
		}
	}
	return nil
}
