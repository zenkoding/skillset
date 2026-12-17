package render

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHomeInstallKeepsDocsOutOfGit(t *testing.T) {
	for _, tt := range []struct {
		name, config, file, before, want string
		link                             bool
	}{
		{name: "new file", file: ".config/git/ignore", want: ".docs/\n"},
		{name: "no trailing newline", file: ".config/git/ignore", before: "*.swp", want: "*.swp\n.docs/\n"},
		{name: "already present", file: ".config/git/ignore", before: "  .docs\n", want: "  .docs\n"},
		{name: "custom excludes", config: "[core]\nexcludesFile = ~/.gitignore_global\n", file: ".gitignore_global", before: "*.log\n", want: "*.log\n.docs/\n", link: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", "")
			t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
			if tt.config != "" {
				mustWrite(t, filepath.Join(home, ".gitconfig"), tt.config)
			}
			ignore := filepath.Join(home, tt.file)
			file := ignore
			if tt.link {
				file = filepath.Join(home, "dotfiles", "ignore")
				symlink(t, file, ignore)
			}
			if tt.before != "" {
				mustWrite(t, file, tt.before)
			}
			c := fixture(t)
			for range 2 {
				if _, err := doInstall(t, home, c, []string{"base"}, []string{"claude"}, false); err != nil {
					t.Fatal(err)
				}
			}
			if got := mustRead(t, file); got != tt.want {
				t.Fatalf("ignore = %q, want %q", got, tt.want)
			}
			if tt.link {
				if got, err := os.Readlink(ignore); err != nil || got != file {
					t.Fatalf("excludes link = %q, %v; want %s", got, err, file)
				}
			}
		})
	}
}
