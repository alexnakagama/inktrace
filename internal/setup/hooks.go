// Package setup connects inktrace to a coding agent.
package setup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const digestGroup = `{"matcher":"startup|clear|compact","hooks":[{"type":"command","command":"inktrace digest","timeout":10}]}`

// member is one key of a JSON object. A slice of them keeps the key order,
// which a map would not.
type member struct {
	key   string
	value json.RawMessage
}

// addHook adds the session-start digest hook to a hooks JSON document. It
// returns doc itself, unchanged, when a digest hook is already there.
func addHook(doc []byte) (out []byte, changed bool, err error) {
	root := []member{}
	if len(bytes.TrimSpace(doc)) > 0 {
		if !json.Valid(doc) {
			return nil, false, errors.New("not valid JSON")
		}
		if root, err = parseObject(doc); err != nil {
			return nil, false, err
		}
	}

	hooks := []member{}
	if raw, ok := lookup(root, "hooks"); ok {
		if hooks, err = parseObject(raw); err != nil {
			return nil, false, fmt.Errorf(`"hooks": %w`, err)
		}
	}

	groups := []json.RawMessage{}
	if raw, ok := lookup(hooks, "SessionStart"); ok {
		if err := json.Unmarshal(raw, &groups); err != nil || groups == nil {
			return nil, false, errors.New(`"hooks.SessionStart" is not an array`)
		}
	}
	for _, raw := range groups {
		var group struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		}
		if err := json.Unmarshal(raw, &group); err != nil {
			return nil, false, fmt.Errorf(`"hooks.SessionStart": %w`, err)
		}
		for _, hook := range group.Hooks {
			if strings.Contains(hook.Command, "inktrace digest") {
				return doc, false, nil
			}
		}
	}
	groups = append(groups, json.RawMessage(digestGroup))

	hooks = set(hooks, "SessionStart", encodeArray(groups))
	root = set(root, "hooks", encodeObject(hooks))

	var indented bytes.Buffer
	if err := json.Indent(&indented, encodeObject(root), "", "  "); err != nil {
		return nil, false, err
	}
	indented.WriteByte('\n')
	return indented.Bytes(), true, nil
}

// parseObject splits a valid JSON value into its members, in order.
func parseObject(raw []byte) ([]member, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return nil, errors.New("not a JSON object")
	}
	members := []member{}
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return nil, err
		}
		m := member{key: token.(string)}
		if err := dec.Decode(&m.value); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	return members, nil
}

// lookup returns the value of a key. The last one wins if it is repeated, as
// in most JSON readers.
func lookup(members []member, key string) (json.RawMessage, bool) {
	for i := len(members) - 1; i >= 0; i-- {
		if members[i].key == key {
			return members[i].value, true
		}
	}
	return nil, false
}

// set replaces the value lookup would return, or appends the key.
func set(members []member, key string, value json.RawMessage) []member {
	for i := len(members) - 1; i >= 0; i-- {
		if members[i].key == key {
			members[i].value = value
			return members
		}
	}
	return append(members, member{key, value})
}

// encodeObject and encodeArray copy the values as they are: json.Marshal would
// escape <, > and & in them.
func encodeObject(members []member) json.RawMessage {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	b.WriteByte('{')
	for i, m := range members {
		if i > 0 {
			b.WriteByte(',')
		}
		_ = enc.Encode(m.key) // a string always encodes
		b.Truncate(b.Len() - 1)
		b.WriteByte(':')
		b.Write(m.value)
	}
	b.WriteByte('}')
	return b.Bytes()
}

func encodeArray(values []json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('[')
	for i, v := range values {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(v)
	}
	b.WriteByte(']')
	return b.Bytes()
}

// writeFile replaces the content of path in one step, so a crash leaves either
// the old file or the new one. A symlink stays and its target is written.
func writeFile(path string, data []byte) error {
	path, err := followLinks(path)
	if err != nil {
		return err
	}
	mode := fs.FileMode(0o600)
	switch info, err := os.Stat(path); {
	case err == nil:
		mode = info.Mode().Perm()
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // fails once renamed
	defer tmp.Close()
	// Chmod, not the mode at creation, which the umask would reduce.
	if err := tmp.Chmod(mode); err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// followLinks returns the file path leads to, which need not exist yet, unlike
// with filepath.EvalSymlinks.
func followLinks(path string) (string, error) {
	for range 40 {
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) || err == nil && info.Mode()&fs.ModeSymlink == 0 {
			return path, nil
		}
		if err != nil {
			return "", err
		}
		target, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(target) {
			// A relative target starts from the real folder of the link.
			dir, err := filepath.EvalSymlinks(filepath.Dir(path))
			if err != nil {
				return "", err
			}
			target = filepath.Join(dir, target)
		}
		path = target
	}
	return "", fmt.Errorf("%s: too many levels of symbolic links", path)
}
