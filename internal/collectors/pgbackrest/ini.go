package pgbackrest

import (
	"bufio"
	"bytes"
	"strings"
)

// kv is one key=value line; values in pgBackRest info files are JSON.
type kv struct{ Key, Value string }

// parseINI parses pgBackRest's INI-like info and manifest files, keeping
// key order within each section.
func parseINI(data []byte) map[string][]kv {
	out := map[string][]kv{}
	sec := ""
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if line[0] == '[' && line[len(line)-1] == ']' {
			sec = line[1 : len(line)-1]
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		out[sec] = append(out[sec], kv{strings.TrimSpace(k), strings.TrimSpace(v)})
	}
	return out
}

func get(m map[string][]kv, sec, key string) string {
	for _, e := range m[sec] {
		if e.Key == key {
			return e.Value
		}
	}
	return ""
}

func unquote(s string) string { return strings.Trim(s, `"`) }
