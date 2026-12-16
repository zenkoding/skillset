// Package render turns a selection of sets into per-host files, links and
// owned entries under HOME, installs them, and records what it owns in
// skillset.lock.json so uninstall and later installs touch only that.
package render

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// LockPath is the lockfile, relative to home.
const LockPath = ".config/skillset/skillset.lock.json"

// LockSchema is the lockfile format WriteLock writes.
const LockSchema = 1

// Entry kinds.
const (
	KindHook          = "hook"
	KindMCP           = "mcp"
	KindDCGPack       = "dcg-pack"
	KindDCGCustomPath = "dcg-custom-path"
	KindInstructions  = "instruction-ref"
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
	Files   map[string]string `json:"files,omitempty"` // home-relative path -> "sha256:<hex>"
	Links   map[string]string `json:"links,omitempty"` // home-relative path -> target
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
	path := filepath.Join(home, LockPath)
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
	return l, true, nil
}

// WriteLock writes l: sorted keys and entries, no timestamps, so the same
// install always gives the same bytes.
func WriteLock(home string, l Lock) error {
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
	return writeAtomic(filepath.Join(home, LockPath), buf.Bytes(), 0o644)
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
	cur := home
	for _, part := range strings.Split(filepath.ToSlash(filepath.Clean(rel)), "/") {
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
	}
	return nil
}
