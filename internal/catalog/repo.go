package catalog

import (
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/zenkoding/skillset/internal/install"
)

// hookHome is the HOME-relative directory a set's hook scripts install into.
// At repo scope they go to .agents/skillset/<set>/hooks/ instead, where the
// repo's host settings can point at them.
const hookHome = ".claude/hooks/"

// RepoTree renders every set in the catalog, for every host, into the
// repo-scoped layout that install.WriteRepo writes: skills, instructions and
// hook scripts. Other files a set links into HOME (settings, statusline,
// dcg config) stay out; the repo commits its own host settings.
func (c *Catalog) RepoTree() (map[string]install.Entry, error) {
	sets, err := c.Resolve(c.Names())
	if err != nil {
		return nil, err
	}
	src, err := c.Source(sets, Hosts)
	if err != nil {
		return nil, err
	}
	tree, err := src.RepoTree()
	if err != nil {
		return nil, err
	}
	for _, s := range sets {
		for _, f := range s.Files {
			name, ok := strings.CutPrefix(f.Home, hookHome)
			if !ok {
				continue
			}
			info, err := os.Stat(f.Path)
			if err != nil {
				return nil, err
			}
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("set %s: hook %s is not a file", s.Name, f.Path)
			}
			data, err := os.ReadFile(f.Path)
			if err != nil {
				return nil, err
			}
			tree[path.Join(".agents/skillset", s.Name, "hooks", name)] = install.File(data, info.Mode().Perm()&0o100 != 0)
		}
	}
	return tree, nil
}
