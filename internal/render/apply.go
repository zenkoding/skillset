package render

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/zenkoding/skillset/internal/install"
)

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func abs(home, rel string) string { return filepath.Join(home, filepath.FromSlash(rel)) }

// Plan is what an install would change.
type Plan struct {
	home  string
	spec  *Spec
	old   Lock
	force bool

	Writes    []string // files to create or update
	Unchanged int      // files already as wanted
	Links     []LinkSpec
	Drift     []string // files and links changed outside skillset
	Kept      []string // stale files left alone because they changed
	Stale     []string // stale files and links to remove
	Entries   int      // entries wanted in user-owned files
	StaleEnts []OwnedEntry
	Skipped   []string
	Notes     []string
	Sets      []string // "name version", in install order
	Blocked   []string // paths skillset refuses to touch (symlinked); never overridden by force

	entryChanges int // unique wanted entries Apply would add or refresh

	files  map[string]FileSpec
	owners map[string]string // desired path -> set
	links  map[string]string
	stale  []string // files to remove
	staleL []string // links to remove
}

// HasChanges reports whether applying would change anything on disk.
func (p *Plan) HasChanges() bool {
	return len(p.Writes)+len(p.Links)+len(p.Stale)+len(p.StaleEnts)+p.entryChanges > 0
}

// block records rel as blocked when it or a parent directory is a symlink.
func (p *Plan) block(rel string) bool {
	if err := checkNoSymlinkPath(p.home, rel); err != nil {
		p.Blocked = append(p.Blocked, err.Error())
		return true
	}
	return false
}

// PlanInstall compares spec with what is on disk and in the lockfile.
func PlanInstall(home string, spec *Spec, force bool) (*Plan, error) {
	old, _, err := ReadLock(home)
	if err != nil {
		return nil, err
	}
	p := &Plan{home: home, spec: spec, old: old, force: force,
		files: map[string]FileSpec{}, owners: map[string]string{}, links: map[string]string{},
		Skipped: spec.Skipped, Notes: spec.Notes}
	oldFiles, oldLinks := map[string]string{}, map[string]string{}
	for _, s := range old.Sets {
		for f, h := range s.Files {
			oldFiles[f] = h
		}
		for l, t := range s.Links {
			oldLinks[l] = t
		}
	}
	oldOwned := map[OwnedEntry]bool{}
	for _, s := range old.Sets {
		for _, e := range s.Entries {
			oldOwned[e] = true
		}
	}
	seen := map[OwnedEntry]bool{}
	for _, name := range spec.Order {
		ss := spec.Sets[name]
		p.Sets = append(p.Sets, strings.TrimSpace(name+" "+ss.Version))
		for _, e := range ss.Entries {
			if seen[e.OwnedEntry] {
				continue
			}
			seen[e.OwnedEntry] = true
			p.Entries++
			if p.block(e.File) {
				continue
			}
			change, err := entryNeedsChange(home, e, oldOwned[e.OwnedEntry])
			if err != nil {
				return nil, err
			}
			if change {
				p.entryChanges++
			}
		}
		for _, f := range ss.Files {
			p.files[f.Path] = f
			p.owners[f.Path] = name
			if p.block(f.Path) {
				continue
			}
			want := hash(f.Data)
			disk, err := os.ReadFile(abs(home, f.Path))
			switch {
			case errors.Is(err, fs.ErrNotExist):
				p.Writes = append(p.Writes, f.Path)
			case err != nil:
				return nil, fmt.Errorf("%s: not a file skillset can replace: %w", f.Path, err)
			case hash(disk) == want:
				p.Unchanged++
			case oldFiles[f.Path] == hash(disk):
				p.Writes = append(p.Writes, f.Path) // only the source changed
			default:
				p.Drift = append(p.Drift, f.Path)
				p.Writes = append(p.Writes, f.Path)
			}
		}
		for _, l := range ss.Links {
			p.links[l.Path] = l.Target
			if p.block(path.Dir(l.Path)) {
				continue
			}
			fi, err := os.Lstat(abs(home, l.Path))
			switch {
			case errors.Is(err, fs.ErrNotExist):
				p.Links = append(p.Links, l)
			case err != nil:
				return nil, err
			case fi.Mode()&fs.ModeSymlink == 0:
				return nil, fmt.Errorf("%s exists and is not a symlink: move it away first", l.Path)
			default:
				cur, err := os.Readlink(abs(home, l.Path))
				switch {
				case err != nil:
					return nil, err
				case cur == l.Target:
				case oldLinks[l.Path] == cur:
					p.Links = append(p.Links, l)
				default:
					p.Drift = append(p.Drift, l.Path)
					p.Links = append(p.Links, l)
				}
			}
		}
	}
	for _, f := range sortedKeys(oldFiles) {
		if _, ok := p.files[f]; ok {
			continue
		}
		if checkNoSymlinkPath(home, f) != nil {
			p.Kept = append(p.Kept, f)
			continue
		}
		disk, err := os.ReadFile(abs(home, f))
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil || hash(disk) != oldFiles[f]:
			p.Kept = append(p.Kept, f)
		default:
			p.stale = append(p.stale, f)
			p.Stale = append(p.Stale, f)
		}
	}
	for _, l := range sortedKeys(oldLinks) {
		if _, ok := p.links[l]; ok {
			continue
		}
		if checkNoSymlinkPath(home, path.Dir(l)) != nil {
			p.Kept = append(p.Kept, l)
			continue
		}
		if cur, err := os.Readlink(abs(home, l)); err == nil && cur == oldLinks[l] {
			p.staleL = append(p.staleL, l)
			p.Stale = append(p.Stale, l)
		}
	}
	desired := map[OwnedEntry]bool{}
	for _, ss := range spec.Sets {
		for _, e := range ss.Entries {
			desired[e.OwnedEntry] = true
		}
	}
	for _, name := range sortedKeys(old.Sets) {
		for _, e := range old.Sets[name].Entries {
			if !desired[e] {
				p.StaleEnts = append(p.StaleEnts, e)
			}
		}
	}
	sort.Strings(p.Writes)
	sort.Strings(p.Drift)
	sort.Strings(p.Blocked)
	return p, nil
}

// Err reports the drift that blocks Apply.
func (p *Plan) Err() error {
	if len(p.Blocked) > 0 {
		return fmt.Errorf("refusing to write through symlinks:\n  %s", strings.Join(p.Blocked, "\n  "))
	}
	if len(p.Drift) > 0 && !p.force {
		return fmt.Errorf("changed since skillset installed them (use --force to overwrite):\n  %s", strings.Join(p.Drift, "\n  "))
	}
	return nil
}

// String summarizes the plan.
func (p *Plan) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "sets: %s\n", strings.Join(p.Sets, ", "))
	fmt.Fprintf(&b, "files: %d to write, %d unchanged; links: %d to make; entries: %d wanted; stale: %d files and links, %d entries to remove\n",
		len(p.Writes), p.Unchanged, len(p.Links), p.Entries, len(p.Stale), len(p.StaleEnts))
	for _, d := range p.Drift {
		fmt.Fprintf(&b, "changed outside skillset: %s\n", d)
	}
	for _, k := range p.Kept {
		fmt.Fprintf(&b, "keeping %s (no longer installed, but you changed it)\n", k)
	}
	for _, s := range p.Skipped {
		fmt.Fprintf(&b, "%s\n", s)
	}
	return b.String()
}

// Apply makes the plan so, then writes the lockfile last. When it fails after
// changing something, the lockfile records what was done so far, so a retry or
// uninstall still tracks it.
func (p *Plan) Apply() error {
	if err := p.Err(); err != nil {
		return err
	}
	written := cloneLock(p.old)
	written.Sources = p.spec.Sources
	mutated := false
	err := p.apply(&written, &mutated)
	if err != nil && mutated {
		if werr := WriteLock(p.home, written); werr != nil {
			return errors.Join(err, fmt.Errorf("saving partial lockfile: %w", werr))
		}
	}
	return err
}

func cloneLock(l Lock) Lock {
	out := Lock{Schema: l.Schema, Sources: map[string]SourceLock{}, Sets: map[string]SetLock{}}
	for k, v := range l.Sources {
		out.Sources[k] = v
	}
	for n, s := range l.Sets {
		c := SetLock{Version: s.Version, Files: map[string]string{}, Links: map[string]string{}, Entries: append([]OwnedEntry(nil), s.Entries...)}
		for k, v := range s.Files {
			c.Files[k] = v
		}
		for k, v := range s.Links {
			c.Links[k] = v
		}
		out.Sets[n] = c
	}
	return out
}

// setLock returns l's lock for set name, making it when missing.
func setLock(l *Lock, name, version string) SetLock {
	s, ok := l.Sets[name]
	if !ok {
		s = SetLock{Version: version}
	}
	if s.Files == nil {
		s.Files = map[string]string{}
	}
	if s.Links == nil {
		s.Links = map[string]string{}
	}
	return s
}

func (p *Plan) apply(written *Lock, mutated *bool) error {
	for _, path := range p.Writes {
		f := p.files[path]
		if err := checkNoSymlinkPath(p.home, path); err != nil {
			return err
		}
		if err := writeAtomic(abs(p.home, path), f.Data, f.Mode); err != nil {
			return err
		}
		*mutated = true
		name := p.owners[path]
		s := setLock(written, name, p.spec.Sets[name].Version)
		s.Files[path] = hash(f.Data)
		written.Sets[name] = s
	}
	for _, name := range p.spec.Order {
		for _, l := range p.spec.Sets[name].Links {
			if !p.linkPlanned(l) {
				continue
			}
			dst := abs(p.home, l.Path)
			if err := checkNoSymlinkPath(p.home, path.Dir(l.Path)); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			if err := os.Remove(dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			if err := os.Symlink(l.Target, dst); err != nil {
				return err
			}
			*mutated = true
			s := setLock(written, name, p.spec.Sets[name].Version)
			s.Links[l.Path] = l.Target
			written.Sets[name] = s
		}
	}
	// Entries: one we already owned stays ours and is refreshed; one already
	// in the file that we did not add stays the user's.
	oldOwned := map[OwnedEntry]bool{}
	for _, s := range p.old.Sets {
		for _, e := range s.Entries {
			oldOwned[e] = true
		}
	}
	claimed := map[OwnedEntry]bool{}
	next := Lock{Schema: LockSchema, Sources: p.spec.Sources, Sets: map[string]SetLock{}}
	for _, name := range p.spec.Order {
		ss := p.spec.Sets[name]
		sl := SetLock{Version: ss.Version, Files: map[string]string{}, Links: map[string]string{}}
		for _, f := range ss.Files {
			sl.Files[f.Path] = hash(f.Data)
		}
		for _, l := range ss.Links {
			sl.Links[l.Path] = l.Target
		}
		for _, e := range ss.Entries {
			if claimed[e.OwnedEntry] {
				continue
			}
			claimed[e.OwnedEntry] = true
			if !oldOwned[e.OwnedEntry] {
				present, err := entryPresent(p.home, e.OwnedEntry)
				if err != nil {
					return err
				}
				if present {
					continue
				}
			}
			if err := putEntry(p.home, e); err != nil {
				return err
			}
			*mutated = true
			sl.Entries = append(sl.Entries, e.OwnedEntry)
			s := setLock(written, name, ss.Version)
			if !slices.Contains(s.Entries, e.OwnedEntry) {
				s.Entries = append(s.Entries, e.OwnedEntry)
			}
			written.Sets[name] = s
		}
		next.Sets[name] = sl
	}
	for _, e := range p.StaleEnts {
		if err := removeEntry(p.home, e); err != nil {
			return err
		}
		*mutated = true
		for n, s := range written.Sets {
			s.Entries = slices.DeleteFunc(s.Entries, func(x OwnedEntry) bool { return x == e })
			written.Sets[n] = s
		}
		prune(p.home, e.File)
	}
	for _, f := range append(append([]string(nil), p.stale...), p.staleL...) {
		if checkNoSymlinkPath(p.home, path.Dir(f)) != nil {
			continue
		}
		if err := os.Remove(abs(p.home, f)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		*mutated = true
		for _, s := range written.Sets {
			delete(s.Files, f)
			delete(s.Links, f)
		}
		prune(p.home, f)
	}
	if err := install.EnsureGlobalIgnore(p.home); err != nil {
		return err
	}
	return WriteLock(p.home, next)
}

// linkPlanned reports whether l is one of the links the plan makes.
func (p *Plan) linkPlanned(l LinkSpec) bool {
	for _, x := range p.Links {
		if x == l {
			return true
		}
	}
	return false
}

// prune removes the empty directories above rel, down to two path elements
// under home, so the agents' own top-level directories stay.
func prune(home, rel string) {
	dir := filepath.Dir(filepath.FromSlash(rel))
	for strings.Contains(dir, string(filepath.Separator)) {
		if err := os.Remove(filepath.Join(home, dir)); err != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}

// Uninstall removes what the lockfile says skillset owns: its entries, its
// links, and its files that are unchanged. Changed files are kept. With
// dryRun nothing changes. A missing lockfile is fs.ErrNotExist.
func Uninstall(home string, dryRun bool) (removed, kept []string, err error) {
	l, ok, err := ReadLock(home)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, fs.ErrNotExist
	}
	for _, name := range sortedKeys(l.Sets) {
		s := l.Sets[name]
		for _, e := range s.Entries {
			if checkNoSymlinkPath(home, e.File) != nil {
				kept = append(kept, e.File)
				continue
			}
			if !dryRun {
				if err := removeEntry(home, e); err != nil {
					return removed, kept, err
				}
				prune(home, e.File)
			}
			removed = append(removed, describe(e))
		}
		for _, p := range sortedKeys(s.Links) {
			if checkNoSymlinkPath(home, path.Dir(p)) != nil {
				kept = append(kept, p)
				continue
			}
			if cur, err := os.Readlink(abs(home, p)); err != nil || cur != s.Links[p] {
				kept = append(kept, p)
				continue
			}
			if !dryRun {
				if err := os.Remove(abs(home, p)); err != nil {
					return removed, kept, err
				}
				prune(home, p)
			}
			removed = append(removed, p)
		}
		for _, p := range sortedKeys(s.Files) {
			if checkNoSymlinkPath(home, p) != nil {
				kept = append(kept, p)
				continue
			}
			disk, err := os.ReadFile(abs(home, p))
			switch {
			case errors.Is(err, fs.ErrNotExist):
			case err != nil || hash(disk) != s.Files[p]:
				kept = append(kept, p)
			default:
				if !dryRun {
					if err := os.Remove(abs(home, p)); err != nil {
						return removed, kept, err
					}
					prune(home, p)
				}
				removed = append(removed, p)
			}
		}
	}
	if !dryRun {
		if err := os.Remove(abs(home, LockPath)); err != nil {
			return removed, kept, err
		}
	}
	return removed, kept, nil
}

func describe(e OwnedEntry) string {
	what := e.Name
	switch e.Kind {
	case KindHook:
		what = e.Event + " " + e.Command
	case KindDCGCustomPath, KindInstructions:
		what = e.Value
	}
	return fmt.Sprintf("%s (%s %s)", e.File, e.Kind, what)
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
