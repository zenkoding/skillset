package catalog

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
)

const (
	repoSkills = ".agents/skills"
	repoShare  = ".agents/skillset"
	repoClaude = ".claude/skills"
)

var repoTreeDirs = []string{repoSkills, repoShare, repoClaude}

type repoEntry struct {
	data []byte
	mode fs.FileMode
	link string
}

type repoTree map[string]repoEntry

// checkoutTree builds only the assets checked into this repository. It
// uses the working tree, not an installed config, lockfile or source cache.
func (c *Catalog) checkoutTree() (repoTree, error) {
	sets, err := c.Resolve(c.Names())
	if err != nil {
		return nil, err
	}
	tree := repoTree{}
	for _, s := range sets {
		for _, skill := range s.Skills {
			if err := tree.copySkill(s.SkillsDir, skill); err != nil {
				return nil, err
			}
		}
		for _, f := range s.HookFiles {
			if err := tree.copyFile(f, path.Join(repoShare, s.Name, "hooks", filepath.Base(f))); err != nil {
				return nil, err
			}
		}
	}
	for _, host := range []string{"claude", "codex"} {
		var merged bytes.Buffer
		hasInstructions := false
		for _, s := range sets {
			for _, f := range []string{s.Instructions, s.HostInstructions[host]} {
				if f == "" {
					continue
				}
				data, err := os.ReadFile(f)
				if err != nil {
					return nil, err
				}
				hasInstructions = true
				merged.Write(data)
			}
		}
		if hasInstructions {
			tree[path.Join(repoShare, "instructions."+host+".md")] = repoEntry{data: merged.Bytes(), mode: 0o644}
		}
	}
	return tree, nil
}

func (tree repoTree) copySkill(dir, skill string) error {
	dst := path.Join(repoSkills, skill)
	link := path.Join(repoClaude, skill)
	if _, ok := tree[link]; ok {
		return fmt.Errorf("duplicate skill %q", skill)
	}
	tree[link] = repoEntry{link: "../../" + dst}
	src := filepath.Join(dir, skill)
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || ignored[d.Name()] {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		return tree.copyFile(p, path.Join(dst, filepath.ToSlash(rel)))
	})
}

func (tree repoTree) copyFile(src, dst string) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", src)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if fi.Mode()&0o100 != 0 {
		mode = 0o755
	}
	tree[dst] = repoEntry{data: data, mode: mode}
	return nil
}

// Check the common parents before touching any generated directory. A
// symlink at an owned directory itself is replaced, not followed.
func checkTreeParents(root *os.Root) error {
	for _, p := range []string{".agents", ".claude"} {
		fi, err := root.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !fi.IsDir() {
			return fmt.Errorf("%s is not a directory (symlinks are not allowed)", p)
		}
	}
	return nil
}

func (tree repoTree) write(repo string) error {
	root, err := os.OpenRoot(repo)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if err := checkTreeParents(root); err != nil {
		return err
	}
	for _, d := range repoTreeDirs {
		if err := root.RemoveAll(d); err != nil {
			return err
		}
	}
	for _, p := range sortedKeys(tree) {
		e := tree[p]
		if e.link == "" {
			if err := WriteRepoFile(root, p, e.data, e.mode); err != nil {
				return err
			}
			continue
		}
		if err := root.MkdirAll(path.Dir(p), 0o755); err != nil {
			return err
		}
		if err := root.Symlink(e.link, p); err != nil {
			return err
		}
	}
	return nil
}

func (tree repoTree) diff(repo string) ([]string, error) {
	root, err := os.OpenRoot(repo)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	if err := checkTreeParents(root); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var diffs []string
	for _, dir := range repoTreeDirs {
		fi, err := root.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !fi.IsDir() {
			diffs = append(diffs, dir+": want a directory")
			continue
		}
		if err := fs.WalkDir(root.FS(), dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			e, want := tree[p]
			if !want {
				if !d.IsDir() {
					diffs = append(diffs, p+": not generated")
				}
				return nil
			}
			seen[p] = true
			if reason := e.diff(root, p, d); reason != "" {
				diffs = append(diffs, p+": "+reason)
			}
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}); err != nil {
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

func (e repoEntry) diff(root *os.Root, p string, d fs.DirEntry) string {
	if e.link != "" {
		if d.Type()&fs.ModeSymlink == 0 {
			return "want link to " + e.link
		}
		target, err := root.Readlink(p)
		if err != nil {
			return err.Error()
		}
		if target != e.link {
			return "links to " + target + ", want " + e.link
		}
		return ""
	}
	if !d.Type().IsRegular() {
		return "want a regular file"
	}
	info, err := d.Info()
	if err != nil {
		return err.Error()
	}
	data, err := root.ReadFile(p)
	if err != nil {
		return err.Error()
	}
	if !bytes.Equal(data, e.data) {
		return "content differs"
	}
	// Git only tracks the owner executable bit.
	if (info.Mode()&0o100 != 0) != (e.mode&0o100 != 0) {
		return fmt.Sprintf("mode %v, want %v", info.Mode().Perm(), e.mode)
	}
	return ""
}
