package catalog

import (
	"os"
	"path"
	"path/filepath"

	"github.com/zenkoding/skillset/internal/install"
)

// RepoTree renders every set in the catalog, for every host, into the
// repo-scoped layout that install.WriteRepo writes: skills, instructions and
// hook scripts in .agents/skillset/<set>/hooks/, where the repo's own host
// settings point. dcg packs and output styles stay out.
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
		for _, f := range s.HookFiles {
			info, err := os.Stat(f)
			if err != nil {
				return nil, err
			}
			data, err := os.ReadFile(f)
			if err != nil {
				return nil, err
			}
			tree[path.Join(".agents/skillset", s.Name, "hooks", filepath.Base(f))] = install.File(data, info.Mode().Perm()&0o100 != 0)
		}
	}
	return tree, nil
}
