package render

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ensureGlobalIgnore keeps the optional .docs link to private project
// knowledge out of Git. It appends so a dotfiles manager's symlink stays one.
func ensureGlobalIgnore(home string) error {
	path, err := excludesFile(home)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if l := strings.TrimSpace(line); l == ".docs/" || l == ".docs" {
			return nil
		}
	}
	line := ".docs/\n"
	if len(data) > 0 && data[len(data)-1] != '\n' {
		line = "\n" + line
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(line)
	return errors.Join(err, f.Close())
}

// excludesFile returns core.excludesFile from home's global git config, or
// git's default ($XDG_CONFIG_HOME/git/ignore, else ~/.config/git/ignore).
// For a home other than $HOME, the caller's XDG and global config overrides
// are dropped so only files under home count.
func excludesFile(home string) (string, error) {
	env := []string{"HOME=" + home}
	xdg := ""
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		switch k {
		case "HOME":
			continue
		case "XDG_CONFIG_HOME", "GIT_CONFIG_GLOBAL":
			if home != os.Getenv("HOME") {
				continue
			}
			if k == "XDG_CONFIG_HOME" {
				xdg = v
			}
		}
		env = append(env, kv)
	}
	cmd := exec.Command("git", "config", "--global", "--type=path", "--get", "core.excludesFile")
	cmd.Env = env
	out, err := cmd.Output()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return strings.TrimSpace(string(out)), nil // --type=path expands ~ against HOME
	case errors.As(err, &exit) && exit.ExitCode() == 1, errors.Is(err, exec.ErrNotFound):
		// Not set, or no git: git's default location.
	default:
		return "", err
	}
	if xdg == "" {
		xdg = filepath.Join(home, ".config")
	}
	return filepath.Join(xdg, "git", "ignore"), nil
}
