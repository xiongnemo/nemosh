package applets

import (
	"os"
	"path"
	"strings"
)

// The names on either side of a rule's colon; see make_parse.go.

// prerequisites are the names in text, wildcards expanded and `lib(a.o b.o)` made one for each
// member. .WAIT among them orders what is made in parallel, which nothing here is.
func (m *maker) prerequisites(text string) ([]*makeName, error) {
	var needs []*makeName
	library := ""
	words := makeWords(text)
	for index, word := range words {
		if !m.posix {
			open := strings.IndexByte(word, '(')
			switch {
			case library != "":
				last := strings.HasSuffix(word, ")")
				member := strings.TrimSuffix(word, ")")
				word = library + "(" + member + ")"
				if last {
					library = ""
				}
				if member == "" {
					continue
				}
			case open >= 0 && !strings.HasSuffix(word, ")") && strings.Contains(strings.Join(words[index+1:], ""), ")"):
				library = word[:open]
				if open+1 == len(word) {
					continue
				}
				word += ")"
			}
		}
		for _, name := range m.wildcard(word) {
			if name == ".WAIT" && !m.posix2017() {
				continue
			}
			need, err := m.intern(name)
			if err != nil {
				return nil, err
			}
			needs = append(needs, need)
		}
	}
	return needs, nil
}

// addTargets gives each target the rule. The first that is neither special nor an inference rule
// is what make makes when it is given no target.
func (m *maker) addTargets(targets []string, needs []*makeName, commands []makeCommand, double, inline bool) error {
	count, inference := 0, false
	for _, word := range targets {
		if !m.posix && strings.Contains(word, "%") {
			return m.failf("the pattern rule for '%s' is GNU make's, which this make has not: a suffix rule, .c.o, is POSIX's", word)
		}
		for _, target := range m.wildcard(word) {
			kind := m.targetKind(target)
			if m.posix {
				if err := m.allowsRule(kind, target, needs, commands, inline); err != nil {
					return err
				}
				inference = inference || kind.inference
			}
			name, err := m.intern(target)
			if err != nil {
				return err
			}
			switch {
			case kind.inference:
				name.inference = true
			case kind.special:
				name.special = true
				// A makefile may define .DEFAULT's commands again, as it may an inference rule's.
				name.inference = name.inference || target == ".DEFAULT"
			case m.first == nil:
				m.first = name
			}
			if err := m.addRule(name, needs, commands, double); err != nil {
				return err
			}
			count++
		}
	}
	if inference && count != 1 {
		return m.failf("multiple targets in inference rule")
	}
	return nil
}

// allowsRule is what POSIX has to say of a special target's rule or an inference rule.
func (m *maker) allowsRule(kind makeTargetKind, target string, needs []*makeName, commands []makeCommand, inline bool) error {
	switch {
	case kind == makeTargetKind{}:
		return nil
	case kind.noNeeds && len(needs) > 0:
		return m.failf("prerequisites not allowed for %s", target)
	case kind.inference && inline:
		return m.failf("'; command' in inference rule")
	case kind.commands && len(commands) == 0 && !kind.inference:
		return m.failf("commands required for %s", target)
	case !kind.commands && len(commands) > 0:
		return m.failf("commands not allowed for %s", target)
	}
	return nil
}

// wildcard is the files word matches, or word itself, its backslashes gone, when it matches none
// or has nothing to match with. POSIX has no wildcards here.
func (m *maker) wildcard(word string) []string {
	if m.posix {
		return []string{word}
	}
	if hasMakeWildcard(word) {
		if matches := m.glob(word); len(matches) > 0 {
			return matches
		}
	}
	return []string{unescapeMakeName(word)}
}

func hasMakeWildcard(word string) bool {
	for at := 0; at < len(word); at++ {
		switch word[at] {
		case '?', '*', '[':
			return true
		case '\\':
			at++
		}
	}
	return false
}

func unescapeMakeName(word string) string {
	if !strings.Contains(word, `\`) {
		return word
	}
	var out strings.Builder
	for at := 0; at < len(word); at++ {
		if word[at] == '\\' && at+1 < len(word) {
			at++
		}
		out.WriteByte(word[at])
	}
	return out.String()
}

// glob is the names pattern matches, spelled as the pattern spells them, a directory at a time.
func (m *maker) glob(pattern string) []string {
	found := []string{""}
	for len(found) > 0 && pattern != "" {
		element, rest, more := strings.Cut(pattern, "/")
		pattern = rest
		separator := ""
		if more {
			separator = "/"
		}
		if !hasMakeWildcard(element) {
			for index := range found {
				found[index] += unescapeMakeName(element) + separator
			}
			continue
		}
		var matched []string
		for _, directory := range found {
			for _, entry := range m.readDirectory(directory) {
				name := entry.Name()
				if name[0] == '.' && element[0] != '.' || more && !m.isDirectory(directory+name) {
					continue
				}
				if ok, err := path.Match(strings.ReplaceAll(element, "[!", "[^"), name); ok && err == nil {
					matched = append(matched, directory+name+separator)
				}
			}
		}
		found = matched
	}
	existing := found[:0]
	for _, name := range found {
		if _, err := m.stat(name); err == nil {
			existing = append(existing, name)
		}
	}
	return existing
}

func (m *maker) readDirectory(name string) []os.DirEntry {
	if name == "" {
		name = "."
	}
	native, err := m.resolve(name)
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(native)
	if err != nil {
		return nil
	}
	return entries
}

func (m *maker) isDirectory(name string) bool {
	info, err := m.stat(name)
	return err == nil && info.IsDir()
}
