package catalog

import (
	"crypto/rand"
	"io/fs"
	"os"
	"path/filepath"
)

// WriteRepoFile replaces a file beneath an open repo root. Staging and
// renaming via the same handle prevents a swapped parent symlink from
// redirecting writes outside the repository. The caller checks symlinks in
// the planned path separately (including symlinks that stay within the repo).
func WriteRepoFile(root *os.Root, local string, data []byte, mode fs.FileMode) error {
	dir := filepath.Dir(local)
	if err := root.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	parent, err := root.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = parent.Close() }()
	tmp := ".skillset-" + rand.Text()
	f, err := parent.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = parent.Remove(tmp) }()
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(mode)
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return parent.Rename(tmp, filepath.Base(local))
}
