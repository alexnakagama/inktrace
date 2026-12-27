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
	"slices"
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
	root, hooks, groups, err := parseHooks(doc)
	if err != nil {
		return nil, false, err
	}
	for _, raw := range groups {
		digest, err := digestHooks(raw)
		if err != nil {
			return nil, false, err
		}
		if slices.Contains(digest, true) {
			return doc, false, nil
		}
	}
	groups = append(groups, json.RawMessage(digestGroup))

	hooks = set(hooks, "SessionStart", encodeArray(groups))
	root = set(root, "hooks", encodeObject(hooks))
	if out, err = format(root); err != nil {
		return nil, false, err
	}
	return out, true, nil
}

// removeHook takes every digest hook out of a hooks JSON document, with the
// containers that leaves empty. It returns doc itself, unchanged, when there is
// no digest hook.
func removeHook(doc []byte) (out []byte, changed bool, err error) {
	root, hooks, groups, err := parseHooks(doc)
	if err != nil {
		return nil, false, err
	}
	kept := []json.RawMessage{}
	for _, raw := range groups {
		rest, removed, err := withoutDigest(raw)
		if err != nil {
			return nil, false, err
		}
		changed = changed || removed
		if rest != nil {
			kept = append(kept, rest)
		}
	}
	if !changed {
		return doc, false, nil
	}

	if len(kept) > 0 {
		hooks = set(hooks, "SessionStart", encodeArray(kept))
	} else {
		hooks = unset(hooks, "SessionStart")
	}
	if len(hooks) > 0 {
		root = set(root, "hooks", encodeObject(hooks))
	} else {
		root = unset(root, "hooks")
	}
	if out, err = format(root); err != nil {
		return nil, false, err
	}
	return out, true, nil
}

// parseHooks returns the document's members, those of "hooks" and the groups of
// "hooks.SessionStart". Each is empty when missing.
func parseHooks(doc []byte) (root, hooks []member, groups []json.RawMessage, err error) {
	root = []member{}
	if len(bytes.TrimSpace(doc)) > 0 {
		if !json.Valid(doc) {
			return nil, nil, nil, errors.New("not valid JSON")
		}
		if root, err = parseObject(doc); err != nil {
			return nil, nil, nil, err
		}
	}

	hooks = []member{}
	if raw, ok := lookup(root, "hooks"); ok {
		if hooks, err = parseObject(raw); err != nil {
			return nil, nil, nil, fmt.Errorf(`"hooks": %w`, err)
		}
	}

	groups = []json.RawMessage{}
	if raw, ok := lookup(hooks, "SessionStart"); ok {
		if err := json.Unmarshal(raw, &groups); err != nil || groups == nil {
			return nil, nil, nil, errors.New(`"hooks.SessionStart" is not an array`)
		}
	}
	return root, hooks, groups, nil
}

// digestHooks reports, for each hook of a group, whether it runs the digest.
func digestHooks(raw json.RawMessage) ([]bool, error) {
	var group struct {
		Hooks []struct {
			Command string `json:"command"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(raw, &group); err != nil {
		return nil, fmt.Errorf(`"hooks.SessionStart": %w`, err)
	}
	digest := make([]bool, len(group.Hooks))
	for i, hook := range group.Hooks {
		digest[i] = strings.Contains(hook.Command, "inktrace digest")
	}
	return digest, nil
}

// withoutDigest returns a group without its digest hooks, or nil when it had no
// other ones.
func withoutDigest(raw json.RawMessage) (rest json.RawMessage, removed bool, err error) {
	digest, err := digestHooks(raw)
	if err != nil || !slices.Contains(digest, true) {
		return raw, false, err
	}
	group, err := parseObject(raw)
	if err != nil {
		return nil, false, fmt.Errorf(`"hooks.SessionStart": %w`, err)
	}
	value, _ := lookup(group, "hooks")
	var hooks []json.RawMessage
	if err := json.Unmarshal(value, &hooks); err != nil {
		return nil, false, fmt.Errorf(`"hooks.SessionStart": %w`, err)
	}
	kept := []json.RawMessage{}
	for i, hook := range hooks {
		if !digest[i] {
			kept = append(kept, hook)
		}
	}
	if len(kept) == 0 {
		return nil, true, nil
	}
	return encodeObject(set(group, "hooks", encodeArray(kept))), true, nil
}

// format writes a document with an indent of 2 spaces.
func format(root []member) ([]byte, error) {
	var indented bytes.Buffer
	if err := json.Indent(&indented, encodeObject(root), "", "  "); err != nil {
		return nil, err
	}
	indented.WriteByte('\n')
	return indented.Bytes(), nil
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

// unset removes a key, every time it is repeated: an earlier value would
// otherwise take its place.
func unset(members []member, key string) []member {
	return slices.DeleteFunc(members, func(m member) bool { return m.key == key })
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
