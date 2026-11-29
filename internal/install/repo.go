package install

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// A repo-scoped tree is what a repository commits so that an agent on a
// fresh clone has the skills and instructions without a user-level install:
//
//	.agents/skills/<name>/          one copy per skill, shared references rendered in
//	.claude/skills/<name>           relative link to ../../.agents/skills/<name>
//	.agents/skillset/instructions.<host>.md
//
// RepoDirs lists the directories the tree owns. WriteRepo replaces them
// whole; nothing outside them is touched.
var RepoDirs = []string{".agents/skills", ".agents/skillset", ".claude/skills"}

const (
	repoSkills    = ".agents/skills"
	repoClaude    = ".claude/skills"
	repoInstrDir  = ".agents/skillset"
	modeFile      = fs.FileMode(0o644)
	modeExec      = fs.FileMode(0o755)
	linkToSkills  = "../../" + repoSkills
	instrFileName = "instructions.%s.md"
)

// Entry is one file or symlink in a repo-scoped tree.
type Entry struct {
	Content []byte
	Mode    fs.FileMode // modeFile or modeExec; unused for links
	Link    string      // relative symlink target; set for links only
}

// File returns a regular file entry, executable when exec is set.
func File(content []byte, exec bool) Entry {
	if exec {
		return Entry{Content: content, Mode: modeExec}
	}
	return Entry{Content: content, Mode: modeFile}
}

// RepoTree renders s into the repo-scoped layout, keyed by repo-relative
// slash paths. Skills are copied with their shared references rendered from
// the canonical copies, so a stale local render never reaches the tree.
func (s Source) RepoTree() (map[string]Entry, error) {
	repo, err := filepath.Abs(s.Root)
	if err != nil {
		return nil, err
	}
	s.Root = repo
	skills, _, err := s.discover()
	if err != nil {
		return nil, err
	}
	shared := map[string]bool{}
	for _, f := range s.Shared {
		shared[filepath.Base(f)] = true
	}
	tree := map[string]Entry{}
	for _, sk := range skills {
		err := filepath.WalkDir(sk.Dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || shared[d.Name()] {
				return err // shared names are rendered copies, added below
			}
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(sk.Dir, path)
			tree[skillPath(sk.Name, rel)] = File(data, info.Mode().Perm()&0o100 != 0)
			return nil
		})
		if err != nil {
			return nil, err
		}
		tree[repoClaude+"/"+sk.Name] = Entry{Link: linkToSkills + "/" + sk.Name}
	}
	renders, err := s.renderShared(skills)
	if err != nil {
		return nil, err
	}
	for _, r := range renders {
		dir := skillOf(skills, r.Path)
		rel, _ := filepath.Rel(dir, r.Path)
		tree[skillPath(filepath.Base(dir), rel)] = File(r.Content, false)
	}
	for _, in := range Instructions {
		if len(s.Instructions[in.Host]) == 0 {
			continue
		}
		data, err := s.render(in.Host)
		if err != nil {
			return nil, err
		}
		tree[repoInstrDir+"/"+fmt.Sprintf(instrFileName, in.Host)] = File(data, false)
	}
	return tree, nil
}

func skillPath(name, rel string) string {
	return repoSkills + "/" + name + "/" + filepath.ToSlash(rel)
}

// WriteRepo replaces every directory in RepoDirs under repo with tree.
func WriteRepo(repo string, tree map[string]Entry) error {
	for _, d := range RepoDirs {
		if err := os.RemoveAll(filepath.Join(repo, d)); err != nil {
			return err
		}
	}
	for _, p := range sortedEntries(tree) {
		e := tree[p]
		path := filepath.Join(repo, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if e.Link != "" {
			if err := os.Symlink(e.Link, path); err != nil {
				return err
			}
			continue
		}
		if err := os.WriteFile(path, e.Content, e.Mode); err != nil {
			return err
		}
		if err := os.Chmod(path, e.Mode); err != nil { // WriteFile's mode is masked by umask
			return err
		}
	}
	return nil
}

// CheckRepo compares the RepoDirs under repo with tree and returns one line
// per difference, sorted. Only the executable bit of a file's mode counts,
// as that is all git records.
func CheckRepo(repo string, tree map[string]Entry) ([]string, error) {
	var diffs []string
	seen := map[string]bool{}
	for _, d := range RepoDirs {
		root := filepath.Join(repo, d)
		err := filepath.WalkDir(root, func(path string, de fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) && path == root {
				return nil
			}
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(repo, path)
			p := filepath.ToSlash(rel)
			e, want := tree[p]
			if de.IsDir() {
				if want {
					seen[p] = true
					diffs = append(diffs, p+": want link to "+e.Link+", found a directory")
					return filepath.SkipDir
				}
				return nil
			}
			if !want {
				diffs = append(diffs, p+": not generated")
				return nil
			}
			seen[p] = true
			if d := compare(path, e); d != "" {
				diffs = append(diffs, p+": "+d)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	for p := range tree {
		if !seen[p] {
			diffs = append(diffs, p+": missing")
		}
	}
	sort.Strings(diffs)
	return diffs, nil
}

// compare describes how the file or link at path differs from e, or "".
func compare(path string, e Entry) string {
	info, err := os.Lstat(path)
	if err != nil {
		return err.Error()
	}
	isLink := info.Mode()&fs.ModeSymlink != 0
	switch {
	case e.Link != "" && !isLink:
		return "want link to " + e.Link
	case e.Link != "":
		if t, _ := os.Readlink(path); t != e.Link {
			return "links to " + t + ", want " + e.Link
		}
		return ""
	case isLink:
		return "want a file, found a link"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err.Error()
	}
	if !bytes.Equal(data, e.Content) {
		return "content differs"
	}
	if (info.Mode().Perm()&0o100 != 0) != (e.Mode&0o100 != 0) {
		return fmt.Sprintf("mode %v, want %v", info.Mode().Perm(), e.Mode)
	}
	return ""
}

func sortedEntries(tree map[string]Entry) []string {
	paths := make([]string, 0, len(tree))
	for p := range tree {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}
