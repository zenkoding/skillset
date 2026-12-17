package render

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/zenkoding/skillset/internal/catalog"
)

// installDisk anchors repo mutations to an open directory, in addition to
// the planner's symlink checks. Home scope retains its existing path layout.
type installDisk struct {
	base string
	root *os.Root
}

func openInstallDisk(scope catalog.Scope) (d installDisk, err error) {
	d.base = scope.Root
	if scope.Kind == catalog.ScopeRepo {
		d.root, err = os.OpenRoot(scope.Root)
	}
	return d, err
}

func (d installDisk) close() {
	if d.root != nil {
		_ = d.root.Close()
	}
}

func (d installDisk) write(rel string, data []byte, mode fs.FileMode) error {
	if d.root != nil {
		local, err := filepath.Localize(rel)
		if err != nil {
			return err
		}
		return catalog.WriteRepoFile(d.root, local, data, mode)
	}
	return writeAtomic(abs(d.base, rel), data, mode)
}

func (d installDisk) remove(rel string) error {
	if d.root != nil {
		return d.root.Remove(filepath.FromSlash(rel))
	}
	return os.Remove(abs(d.base, rel))
}

func (d installDisk) mkdir(rel string) error {
	if d.root != nil {
		return d.root.Mkdir(filepath.FromSlash(rel), 0o755)
	}
	return os.Mkdir(abs(d.base, rel), 0o755)
}

func (d installDisk) mkdirAll(rel string) error {
	if d.root != nil {
		return d.root.MkdirAll(filepath.FromSlash(rel), 0o755)
	}
	return os.MkdirAll(abs(d.base, rel), 0o755)
}

func (d installDisk) symlink(target, rel string) error {
	if d.root != nil {
		return d.root.Symlink(target, filepath.FromSlash(rel))
	}
	return os.Symlink(target, abs(d.base, rel))
}

func (d installDisk) read(rel string) ([]byte, error) {
	if d.root != nil {
		return d.root.ReadFile(filepath.FromSlash(rel))
	}
	return os.ReadFile(abs(d.base, rel))
}

func (d installDisk) lstat(rel string) (fs.FileInfo, error) {
	if d.root != nil {
		return d.root.Lstat(filepath.FromSlash(rel))
	}
	return os.Lstat(abs(d.base, rel))
}
