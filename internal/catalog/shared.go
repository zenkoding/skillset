package catalog

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// sharedLink matches a Markdown link target: an optional directory, then a
// file name ending in .md.
var sharedLink = regexp.MustCompile(`\]\(([^)#\s]*?)([^/)#\s]+\.md)\)`)

// SharedCopies maps the absolute path of every shared reference copy the
// catalog's skills need to the canonical content in shared/. A skill needs a
// copy where one of its own Markdown files links a shared file by name; a
// copied shared file that links another shared file brings that one along
// at the path its link resolves to. A link that lands outside its skill is
// an error.
func (c *Catalog) SharedCopies() (map[string][]byte, error) {
	sources, err := c.sharedSources()
	if err != nil {
		return nil, err
	}
	targets := map[string][]byte{}
	if len(sources) == 0 {
		return targets, nil
	}
	for _, dir := range c.skillDirs() {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") {
				return err
			}
			if _, shared := sources[d.Name()]; shared {
				return nil // a copy, not a source of links
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			_, err = addLinks(targets, sources, dir, path, b)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	// A copied shared file can link other shared files; bring each along.
	queue := sortedKeys(targets)
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		added, err := addLinks(targets, sources, skillDirOf(c.skillDirs(), p), p, targets[p])
		if err != nil {
			return nil, err
		}
		queue = append(queue, added...)
	}
	return targets, nil
}

// addLinks records a copy for every shared file that path (inside skill
// directory dir) links, and returns the copies it had not seen before.
func addLinks(targets map[string][]byte, sources map[string][]byte, dir, path string, body []byte) ([]string, error) {
	var added []string
	for _, m := range sharedLink.FindAllSubmatch(body, -1) {
		name := string(m[2])
		content, ok := sources[name]
		if !ok {
			continue
		}
		target := filepath.Join(filepath.Dir(path), string(m[1]), name)
		if !strings.HasPrefix(target, dir+string(filepath.Separator)) {
			rel, _ := filepath.Rel(filepath.Dir(dir), path)
			return nil, fmt.Errorf("%s links %s outside its skill", rel, name)
		}
		if _, ok := targets[target]; !ok {
			added = append(added, target)
		}
		targets[target] = content
	}
	return added, nil
}

// CheckShared lists the shared reference copies that are missing, differ
// from shared/, or sit in a skill that no longer links them.
func (c *Catalog) CheckShared() ([]string, error) {
	want, err := c.SharedCopies()
	if err != nil {
		return nil, err
	}
	sources, err := c.sharedSources()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range sortedKeys(want) {
		rel, _ := filepath.Rel(c.Root, p)
		cur, err := os.ReadFile(p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			out = append(out, rel+": missing copy of "+SharedDir+"/"+filepath.Base(p))
		case err != nil:
			return nil, err
		case !bytes.Equal(cur, want[p]):
			out = append(out, rel+": differs from "+SharedDir+"/"+filepath.Base(p))
		}
	}
	for _, dir := range c.skillDirs() {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if _, shared := sources[d.Name()]; shared && want[path] == nil {
				rel, _ := filepath.Rel(c.Root, path)
				out = append(out, rel+": copy of "+SharedDir+"/"+d.Name()+" that nothing in its skill links")
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// WriteShared writes every shared reference copy the skills need and
// removes copies nothing links any more.
func (c *Catalog) WriteShared() error {
	want, err := c.SharedCopies()
	if err != nil {
		return err
	}
	sources, err := c.sharedSources()
	if err != nil {
		return err
	}
	for _, dir := range c.skillDirs() {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if _, shared := sources[d.Name()]; shared && want[path] == nil {
				return os.Remove(path)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	for _, p := range sortedKeys(want) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, want[p], 0o644); err != nil {
			return err
		}
	}
	return nil
}

// sharedSources maps each shared/*.md file name to its content.
func (c *Catalog) sharedSources() (map[string][]byte, error) {
	paths, err := filepath.Glob(filepath.Join(c.Root, SharedDir, "*.md"))
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		out[filepath.Base(p)] = data
	}
	return out, nil
}

// skillDirs lists every skill directory in the catalog, sorted.
func (c *Catalog) skillDirs() []string {
	var out []string
	for _, name := range c.Names() {
		s := c.Sets[name]
		for _, sk := range s.Skills {
			out = append(out, filepath.Join(s.SkillsDir, sk))
		}
	}
	return out
}

// skillDirOf returns the skill directory that holds path.
func skillDirOf(dirs []string, path string) string {
	for _, d := range dirs {
		if strings.HasPrefix(path, d+string(filepath.Separator)) {
			return d
		}
	}
	return ""
}
