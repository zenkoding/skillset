package setupblock

import (
	"errors"
	"strings"
	"testing"
)

func TestStrip(t *testing.T) {
	inline := "Markers: `" + SetupBlockStart + "` and `" + SetupBlockEnd + "`.\n"
	for _, tt := range []struct {
		name, text, want string
		found, unclosed  bool
	}{
		{name: "no block", text: "keep\n", want: "keep\n"},
		{name: "inline markers only", text: inline, want: inline},
		{name: "inline mention before a real block", text: inline + Text, want: inline, found: true},
		{name: "whitespace around markers", text: " \t" + SetupBlockStart + " \nbody\n  " + SetupBlockEnd + " \t\n", found: true},
		{name: "remove only the marked block", text: "before\n" + Text + "after\n", want: "before\nafter\n", found: true},
		{name: "windows newlines", text: strings.ReplaceAll(Text, "\n", "\r\n"), found: true},
		{name: "no final newline", text: strings.TrimSuffix(Text, "\n"), found: true},
		{name: "inline end example isn't an end marker", text: strings.TrimSuffix(Text, SetupBlockEnd+"\n") + "keep\n", found: true, unclosed: true},
		{name: "start without end before another block", text: SetupBlockStart + "\nkeep\n" + Text, found: true, unclosed: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			want := tt.want
			if tt.unclosed {
				want = tt.text
			}
			text, found, err := Strip(tt.text)
			if text != want || found != tt.found || errors.Is(err, ErrUnclosed) != tt.unclosed {
				t.Fatalf("Strip = %q, %t, %v; want %q, %t, unclosed=%t", text, found, err, want, tt.found, tt.unclosed)
			}
		})
	}
}
