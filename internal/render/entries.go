package render

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The editors below change only entries skillset owns in files the user
// also edits: they keep every other key, line and comment.

// editFile reads path (empty when missing), runs fn, and writes the result
// when it differs. fn returns the new content; an empty result removes the
// file.
func (d installDisk) editFile(rel string, fn func([]byte) ([]byte, error)) error {
	old, err := d.read(rel)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	out, err := fn(old)
	if err != nil {
		return fmt.Errorf("%s: %w", abs(d.base, rel), err)
	}
	if exists && bytes.Equal(old, out) {
		return nil
	}
	if len(bytes.TrimSpace(out)) == 0 {
		if exists {
			return d.remove(rel)
		}
		return nil
	}
	mode := fs.FileMode(0o644)
	if fi, err := d.lstat(rel); err == nil {
		mode = fi.Mode().Perm()
	}
	return d.write(rel, out, mode)
}

// entryPresent reports whether e is in its file already.
func entryPresent(home string, e OwnedEntry) (bool, error) {
	return (installDisk{base: home}).entryPresent(e)
}

func (d installDisk) entryPresent(e OwnedEntry) (bool, error) {
	data, err := d.read(e.File)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch e.Kind {
	case KindInstructions, kindClaudeImport:
		return hasLine(data, e.Value), nil
	case KindHook:
		m, err := loadJSON(data)
		if err != nil {
			return false, err
		}
		return hookFind(m, e) != nil, nil
	case KindMCP:
		if strings.HasSuffix(e.File, ".toml") {
			s, _ := tomlSection(splitLines(data), "mcp_servers."+e.Name)
			return s >= 0, nil
		}
		m, err := loadJSON(data)
		if err != nil {
			return false, err
		}
		servers, _ := m["mcpServers"].(map[string]any)
		_, ok := servers[e.Name]
		return ok, nil
	case KindDCGPack:
		return dcgHas(splitLines(data), "enabled", e.Name), nil
	case KindDCGCustomPath:
		return dcgHas(splitLines(data), "custom_paths", e.Value), nil
	}
	return false, fmt.Errorf("unknown entry kind %q", e.Kind)
}

// putEntry adds e to its file, or updates it when already there.
func putEntry(home string, e EntrySpec) error {
	return (installDisk{base: home}).putEntry(e)
}

func (d installDisk) putEntry(e EntrySpec) error {
	if err := checkNoSymlinkPath(d.base, e.File); err != nil {
		return err
	}
	return d.editFile(e.File, func(data []byte) ([]byte, error) {
		return putBytes(e, data)
	})
}

// entryNeedsChange reports whether Apply would change e's file: an entry we
// own is refreshed when it differs; one the user already has stays theirs.
func entryNeedsChange(home string, e EntrySpec, owned bool) (bool, error) {
	if !owned {
		present, err := entryPresent(home, e.OwnedEntry)
		return !present, err
	}
	data, err := os.ReadFile(filepath.Join(home, filepath.FromSlash(e.File)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	out, err := putBytes(e, data)
	if err != nil {
		return false, fmt.Errorf("%s: %w", e.File, err)
	}
	return !bytes.Equal(data, out), nil
}

// putBytes returns data with e added or updated.
func putBytes(e EntrySpec, data []byte) ([]byte, error) {
	switch e.Kind {
	case KindInstructions:
		if hasLine(data, e.Value) {
			return data, nil
		}
		return appendLine(data, e.Value), nil
	case kindClaudeImport:
		if hasLine(data, e.Value) {
			return data, nil
		}
		return append([]byte(e.Value+"\n"), data...), nil
	case KindHook:
		m, err := loadJSON(data)
		if err != nil {
			return nil, err
		}
		if hookFind(m, e.OwnedEntry) != nil {
			return data, nil
		}
		hookAdd(m, e.OwnedEntry)
		return dumpJSON(m)
	case KindMCP:
		if strings.HasSuffix(e.File, ".toml") {
			return tomlPutMCP(data, e), nil
		}
		m, err := loadJSON(data)
		if err != nil {
			return nil, err
		}
		servers, ok := m["mcpServers"].(map[string]any)
		if !ok {
			servers = map[string]any{}
			m["mcpServers"] = servers
		}
		args := []any{}
		for _, a := range e.MCPArgs {
			args = append(args, a)
		}
		servers[e.Name] = map[string]any{"command": e.MCPCommand, "args": args}
		return dumpJSON(m)
	case KindDCGPack:
		return dcgAdd(splitLines(data), "enabled", e.Name), nil
	case KindDCGCustomPath:
		return dcgAdd(splitLines(data), "custom_paths", e.Value), nil
	}
	return nil, fmt.Errorf("unknown entry kind %q", e.Kind)
}

// removeEntry removes e from its file; a missing file or entry is fine.
func removeEntry(home string, e OwnedEntry) error {
	return (installDisk{base: home}).removeEntry(e)
}

func (d installDisk) removeEntry(e OwnedEntry) error {
	if err := checkNoSymlinkPath(d.base, e.File); err != nil {
		return err
	}
	if _, err := d.lstat(e.File); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return d.editFile(e.File, func(data []byte) ([]byte, error) {
		switch e.Kind {
		case KindInstructions:
			return removeLine(data, e.Value), nil
		case kindClaudeImport:
			if rest, ok := bytes.CutPrefix(data, []byte(e.Value+"\n")); ok {
				return rest, nil
			}
			return removeLine(data, e.Value), nil
		case KindHook:
			m, err := loadJSON(data)
			if err != nil {
				return nil, err
			}
			if !hookRemove(m, e) {
				return data, nil
			}
			return dumpNonEmpty(m)
		case KindMCP:
			if strings.HasSuffix(e.File, ".toml") {
				return tomlRemoveMCP(data, e.Name), nil
			}
			m, err := loadJSON(data)
			if err != nil {
				return nil, err
			}
			servers, _ := m["mcpServers"].(map[string]any)
			if _, ok := servers[e.Name]; !ok {
				return data, nil
			}
			delete(servers, e.Name)
			if len(servers) == 0 {
				delete(m, "mcpServers")
			}
			return dumpNonEmpty(m)
		case KindDCGPack:
			return removeDCGEntry(data, e.File, "enabled", e.Name), nil
		case KindDCGCustomPath:
			return removeDCGEntry(data, e.File, "custom_paths", e.Value), nil
		}
		return nil, fmt.Errorf("unknown entry kind %q", e.Kind)
	})
}

// ---- instruction lines ----

func splitLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func joinLines(lines []string) []byte {
	if len(lines) == 0 {
		return nil
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

func hasLine(data []byte, line string) bool {
	for _, l := range splitLines(data) {
		if strings.TrimRight(l, " \t\r") == line {
			return true
		}
	}
	return false
}

func appendLine(data []byte, line string) []byte {
	if len(data) > 0 && !bytes.HasSuffix(data, []byte("\n")) {
		data = append(append([]byte(nil), data...), '\n')
	}
	return append(append([]byte(nil), data...), line+"\n"...)
}

// removeLine drops the managed line. A file left with nothing but blank
// lines comes back empty, which editFile deletes.
func removeLine(data []byte, line string) []byte {
	var kept []string
	found := false
	for _, l := range splitLines(data) {
		if strings.TrimRight(l, " \t\r") == line {
			found = true
			continue
		}
		kept = append(kept, l)
	}
	if !found {
		return data
	}
	if len(bytes.TrimSpace(joinLines(kept))) == 0 {
		return nil
	}
	return joinLines(kept)
}

// ---- JSON ----

func loadJSON(data []byte) (map[string]any, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return map[string]any{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

func dumpJSON(m map[string]any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// dumpNonEmpty is dumpJSON, except an empty object is nothing, so a file
// skillset created and emptied goes away.
func dumpNonEmpty(m map[string]any) ([]byte, error) {
	if len(m) == 0 {
		return nil, nil
	}
	return dumpJSON(m)
}

// hookGroups returns the event's list of matcher groups.
func hookGroups(m map[string]any, event string) []any {
	hooks, _ := m["hooks"].(map[string]any)
	groups, _ := hooks[event].([]any)
	return groups
}

func groupMatcher(g map[string]any) string {
	s, _ := g["matcher"].(string)
	return s
}

// hookFind returns the handler list holding e's command, or nil.
func hookFind(m map[string]any, e OwnedEntry) []any {
	for _, g := range hookGroups(m, e.Event) {
		gm, _ := g.(map[string]any)
		if gm == nil || groupMatcher(gm) != e.Matcher {
			continue
		}
		list, _ := gm["hooks"].([]any)
		for _, h := range list {
			if hm, _ := h.(map[string]any); hm != nil && hm["command"] == e.Command {
				return list
			}
		}
	}
	return nil
}

func hookAdd(m map[string]any, e OwnedEntry) {
	hooks, ok := m["hooks"].(map[string]any)
	if !ok {
		hooks = map[string]any{}
		m["hooks"] = hooks
	}
	group := map[string]any{"hooks": []any{map[string]any{"type": "command", "command": e.Command}}}
	if e.Matcher != "" {
		group["matcher"] = e.Matcher
	}
	list, _ := hooks[e.Event].([]any)
	hooks[e.Event] = append(list, group)
}

// hookRemove drops e's handler, and the groups, event and hooks object it
// leaves empty. It reports whether anything changed.
func hookRemove(m map[string]any, e OwnedEntry) bool {
	hooks, _ := m["hooks"].(map[string]any)
	groups, _ := hooks[e.Event].([]any)
	changed := false
	var keptGroups []any
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		if gm == nil || groupMatcher(gm) != e.Matcher {
			keptGroups = append(keptGroups, g)
			continue
		}
		list, _ := gm["hooks"].([]any)
		var keptHooks []any
		for _, h := range list {
			if hm, _ := h.(map[string]any); hm != nil && hm["command"] == e.Command {
				changed = true
				continue
			}
			keptHooks = append(keptHooks, h)
		}
		if len(keptHooks) == len(list) {
			keptGroups = append(keptGroups, g)
			continue
		}
		if len(keptHooks) > 0 {
			gm["hooks"] = keptHooks
			keptGroups = append(keptGroups, gm)
		}
	}
	if !changed {
		return false
	}
	if len(keptGroups) == 0 {
		delete(hooks, e.Event)
		if len(hooks) == 0 {
			delete(m, "hooks")
		}
	} else {
		hooks[e.Event] = keptGroups
	}
	return true
}

// ---- TOML: Codex MCP servers ----

var tableHeader = regexp.MustCompile(`^\s*\[`)

// parseTOMLTableHeader parses a [table] header line into its dotted name:
// inline comments and spaces inside the brackets are dropped and quoted
// segments are unquoted, so [ a ."b" ] # c gives a.b. Array tables ([[x]])
// and other lines are not headers.
func parseTOMLTableHeader(line string) (string, bool) {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "[") || strings.HasPrefix(t, "[[") {
		return "", false
	}
	var segs []string
	var cur strings.Builder
	var quote byte
	for i := 1; i < len(t); i++ {
		c := t[i]
		switch {
		case quote != 0:
			switch {
			case c == '\\' && quote == '"' && i+1 < len(t):
				i++
				cur.WriteByte(t[i])
			case c == quote:
				quote = 0
			default:
				cur.WriteByte(c)
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '.':
			segs = append(segs, cur.String())
			cur.Reset()
		case c == ']':
			rest := strings.TrimSpace(t[i+1:])
			if rest != "" && !strings.HasPrefix(rest, "#") {
				return "", false
			}
			return strings.Join(append(segs, cur.String()), "."), true
		case c == ' ' || c == '\t':
		default:
			cur.WriteByte(c)
		}
	}
	return "", false
}

// tomlSection finds the lines [start,end) of table [name]; start is -1 when
// absent. The table ends at the next header, or before the comment and blank
// lines just above it, which belong to that next table.
func tomlSection(lines []string, name string) (start, end int) {
	start, end = tomlTable(lines, name)
	if start >= 0 && end < len(lines) {
		end = notesStart(lines, start, end)
	}
	return start, end
}

// tomlTable is tomlSection without the comment walk-back: end is the next
// header line, or len(lines).
func tomlTable(lines []string, name string) (start, end int) {
	start = -1
	for i, l := range lines {
		if start < 0 {
			if n, ok := parseTOMLTableHeader(l); ok && n == name {
				start = i
			}
			continue
		}
		if tableHeader.MatchString(l) {
			return start, i
		}
	}
	if start < 0 {
		return -1, -1
	}
	return start, len(lines)
}

// notesStart walks back from the header at end over the comment and blank
// lines directly above it, stopping after start.
func notesStart(lines []string, start, end int) int {
	for end-1 > start {
		t := strings.TrimSpace(lines[end-1])
		if t != "" && !strings.HasPrefix(t, "#") {
			break
		}
		end--
	}
	return end
}

func tomlString(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(buf.String(), "\n")
}

func tomlPutMCP(data []byte, e EntrySpec) []byte {
	block := []string{"[mcp_servers." + e.Name + "]", "command = " + tomlString(e.MCPCommand)}
	args := make([]string, len(e.MCPArgs))
	for i, a := range e.MCPArgs {
		args[i] = tomlString(a)
	}
	block = append(block, "args = ["+strings.Join(args, ", ")+"]")
	lines := splitLines(data)
	if s, end := tomlSection(lines, "mcp_servers."+e.Name); s >= 0 {
		// Replace the table's own lines, keeping blank lines after it.
		trail := end
		for trail > s+1 && strings.TrimSpace(lines[trail-1]) == "" {
			trail--
		}
		out := append(append(append([]string(nil), lines[:s]...), block...), lines[trail:]...)
		return joinLines(out)
	}
	if n := len(lines); n > 0 && strings.TrimSpace(lines[n-1]) != "" {
		lines = append(lines, "")
	}
	return joinLines(append(lines, block...))
}

func tomlRemoveMCP(data []byte, name string) []byte {
	lines := splitLines(data)
	s, end := tomlTable(lines, "mcp_servers."+name)
	if s < 0 {
		return data
	}
	// Subtables of the server go with it.
	prefix := "mcp_servers." + name + "."
	for end < len(lines) {
		n, ok := parseTOMLTableHeader(lines[end])
		if !ok || !strings.HasPrefix(n, prefix) {
			break
		}
		end++
		for end < len(lines) && !tableHeader.MatchString(lines[end]) {
			end++
		}
	}
	if end < len(lines) {
		end = notesStart(lines, s, end)
	}
	out := append(append([]string(nil), lines[:s]...), lines[end:]...)
	if s == 0 {
		for len(out) > 0 && strings.TrimSpace(out[0]) == "" {
			out = out[1:]
		}
	}
	// Drop one blank line of the gap the table leaves behind.
	if s > 0 && strings.TrimSpace(out[s-1]) == "" && (s == len(out) || strings.TrimSpace(out[s]) == "") {
		out = append(out[:s-1], out[s:]...)
	}
	return joinLines(out)
}

// ---- TOML: dcg [packs] arrays ----

// packsRange finds [packs]: its header line and the end of the table.
func packsRange(lines []string) (start, end int) {
	return tomlTable(lines, "packs")
}

// stripComment returns the line without its # comment, outside strings.
func stripComment(l string) string {
	in := false
	for i := 0; i < len(l); i++ {
		switch l[i] {
		case '\\':
			if in {
				i++
			}
		case '"':
			in = !in
		case '#':
			if !in {
				return l[:i]
			}
		}
	}
	return l
}

// arrayRange finds the array `key = [` in [packs]: the key's line and the
// line holding its closing ]. first is -1 when absent.
func arrayRange(lines []string, key string) (first, last int) {
	s, e := packsRange(lines)
	if s < 0 {
		return -1, -1
	}
	re := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(key) + `\s*=\s*\[`)
	for i := s + 1; i < e; i++ {
		if !re.MatchString(lines[i]) {
			continue
		}
		depth := 0
		for j := i; j < e; j++ {
			code := stripComment(lines[j])
			if j == i {
				code = code[re.FindStringIndex(code)[1]-1:]
			}
			depth += strings.Count(code, "[") - strings.Count(code, "]")
			if depth <= 0 {
				return i, j
			}
		}
		return i, e - 1
	}
	return -1, -1
}

var quoted = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)

func dcgHas(lines []string, key, item string) bool {
	first, last := arrayRange(lines, key)
	if first < 0 {
		return false
	}
	for i := first; i <= last; i++ {
		for _, m := range quoted.FindAllStringSubmatch(stripComment(lines[i]), -1) {
			if m[1] == item {
				return true
			}
		}
	}
	return false
}

func dcgAdd(lines []string, key, item string) []byte {
	if dcgHas(lines, key, item) {
		return joinLines(lines)
	}
	q := tomlString(item)
	first, last := arrayRange(lines, key)
	if first >= 0 {
		out := append([]string(nil), lines...)
		closing := out[last]
		code := stripComment(closing)
		idx := strings.LastIndex(code, "]")
		if first == last || strings.TrimSpace(code[:idx]) != "" {
			// One-line array, or items before the closing bracket.
			before := strings.TrimRight(code[:idx], " \t")
			sep := ", "
			if strings.HasSuffix(before, "[") || strings.HasSuffix(before, ",") {
				sep = " "
			}
			if strings.HasSuffix(before, "[") {
				sep = ""
			}
			out[last] = before + sep + q + code[idx:] + closing[len(code):]
			return joinLines(out)
		}
		// Multi-line: put the item on its own line before the bracket, and
		// give the item above it the comma it may lack.
		for j := last - 1; j >= first; j-- {
			c := stripComment(lines[j])
			if strings.TrimSpace(c) == "" {
				continue
			}
			t := strings.TrimRight(c, " \t")
			if !strings.HasSuffix(t, ",") && !strings.HasSuffix(t, "[") {
				out[j] = t + "," + lines[j][len(c):]
			}
			break
		}
		indent := "    "
		out = append(out[:last], append([]string{indent + q + ","}, out[last:]...)...)
		return joinLines(out)
	}
	block := []string{key + " = [", "    " + q + ",", "]"}
	s, e := packsRange(lines)
	if s < 0 {
		out := append([]string(nil), lines...)
		if n := len(out); n > 0 && strings.TrimSpace(out[n-1]) != "" {
			out = append(out, "")
		}
		out = append(out, "[packs]")
		return joinLines(append(out, block...))
	}
	for e > s+1 && strings.TrimSpace(lines[e-1]) == "" {
		e--
	}
	out := append(append(append([]string(nil), lines[:e]...), block...), lines[e:]...)
	return joinLines(out)
}

// Remove the repo file if deleting an entry leaves only empty [packs]
// scaffolding. Comments, other settings and user-owned packs keep it alive.
var emptyRepoDCG = regexp.MustCompile(`^\s*\[packs\](\s+(enabled|custom_paths)\s*=\s*\[\s*\])*\s*$`)

func removeDCGEntry(data []byte, file, key, item string) []byte {
	lines := splitLines(data)
	if !dcgHas(lines, key, item) {
		return data
	}
	out := dcgRemove(lines, key, item)
	if file == repoDCGConfig && emptyRepoDCG.Match(out) {
		return nil
	}
	return out
}

func dcgRemove(lines []string, key, item string) []byte {
	if !dcgHas(lines, key, item) {
		return joinLines(lines)
	}
	first, last := arrayRange(lines, key)
	q := regexp.MustCompile(`\s*` + regexp.QuoteMeta(tomlString(item)) + `\s*,?`)
	var out []string
	out = append(out, lines[:first]...)
	for i := first; i <= last; i++ {
		l := lines[i]
		code := stripComment(l)
		if !quoted.MatchString(code) || !strings.Contains(code, tomlString(item)) {
			out = append(out, l)
			continue
		}
		rest := q.ReplaceAllString(code, "")
		if strings.TrimSpace(rest) == "" && i != first && i != last {
			continue // an item line of its own
		}
		out = append(out, rest+l[len(code):])
	}
	out = append(out, lines[last+1:]...)
	return joinLines(out)
}
