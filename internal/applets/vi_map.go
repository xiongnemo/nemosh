package applets

import (
	"fmt"
	"strings"
)

// :map and its kin, vim's: keys that stand for others. :map is for commands and visual mode, :nmap for commands
// alone, :vmap for visual mode, :omap for the motion after an operator, :imap and :map! for inserting; each
// with nore in it, :nnoremap, has no mapping looked for in what it stands for, and :unmap and its kin take one
// away. Keys with no character are written as vim writes them, <CR> <Esc> <Space> <Tab> <BS> <Up> <F5> <C-x>.

// viMapMode is the modes a mapping is for, a bit each.
type viMapMode uint8

const (
	viMapNormal viMapMode = 1 << iota
	viMapVisual
	viMapOperator
	viMapInsert
	viMapCommandLine
)

type viMapping struct {
	from, to []rune
	modes    viMapMode
	plain    bool
	// shown is how it was written, which :map alone lists.
	shown string
}

// viMapCommand is what an ex command of the family is for, and whether it adds, adds plainly or removes.
func viMapCommand(name string, force bool) (viMapMode, byte, bool) {
	action, prefix := byte('m'), ""
	switch {
	case strings.HasSuffix(name, "noremap"):
		action, prefix = 'n', strings.TrimSuffix(name, "noremap")
	case strings.HasSuffix(name, "unmap"):
		action, prefix = 'u', strings.TrimSuffix(name, "unmap")
	case strings.HasSuffix(name, "mapclear"):
		action, prefix = 'c', strings.TrimSuffix(name, "mapclear")
	case strings.HasSuffix(name, "map"):
		prefix = strings.TrimSuffix(name, "map")
	default:
		return 0, 0, false
	}
	switch prefix {
	case "":
		if force {
			return viMapInsert | viMapCommandLine, action, true
		}
		return viMapNormal | viMapVisual | viMapOperator, action, true
	case "n":
		return viMapNormal, action, true
	case "v", "x":
		return viMapVisual, action, true
	case "o":
		return viMapOperator, action, true
	case "i":
		return viMapInsert, action, true
	case "c":
		return viMapCommandLine, action, true
	}
	return 0, 0, false
}

// exMap is one of the family.
func (e *viEditor) exMap(modes viMapMode, action byte, argument string) {
	argument = strings.TrimPrefix(argument, "<silent>")
	from, to, _ := strings.Cut(strings.TrimLeft(argument, " \t"), " ")
	if tab := strings.IndexByte(from, '\t'); tab >= 0 {
		from, to = from[:tab], from[tab+1:]+" "+to
	}
	to = strings.TrimLeft(to, " \t")
	if action == 'm' && (from == "" || to == "") {
		e.listMappings(modes, from)
		return
	}
	keys, ok := e.viKeysNamed(from)
	if !ok || len(keys) == 0 && action != 'c' {
		e.say(true, "'%s' names no key", from)
		return
	}
	kept, found := e.queue.maps[:0:0], false
	for _, mapping := range e.queue.maps {
		if mapping.modes&modes != 0 && (action == 'c' || string(mapping.from) == string(keys)) {
			found = true
			if mapping.modes &^= modes; mapping.modes == 0 {
				continue
			}
		}
		kept = append(kept, mapping)
	}
	switch {
	case action == 'u' && !found:
		e.say(true, "No such mapping")
		return
	case action == 'm' || action == 'n':
		stands, ok := e.viKeysNamed(to)
		if !ok {
			e.say(true, "'%s' names no key", to)
			return
		}
		kept = append(kept, viMapping{from: keys, to: stands, modes: modes, plain: action == 'n', shown: from + "  " + to})
	}
	e.queue.maps = kept
}

// listMappings is :map alone, or with the beginning of one.
func (e *viEditor) listMappings(modes viMapMode, beginning string) {
	var shown []string
	for _, mapping := range e.queue.maps {
		if mapping.modes&modes == 0 || !strings.HasPrefix(mapping.shown, beginning) {
			continue
		}
		letters := ""
		for index, letter := range "nvoic" {
			if mapping.modes>>index&1 != 0 {
				letters += string(letter)
			}
		}
		star := " "
		if mapping.plain {
			star = "*"
		}
		shown = append(shown, fmt.Sprintf("%-3s %s %s", letters, star, mapping.shown))
	}
	if len(shown) == 0 {
		e.say(false, "No mapping found")
		return
	}
	e.showLines(shown)
}

// mapMode is which mappings are looked for now: none for a key a command waits for, as f and r wait.
func (e *viEditor) mapMode() viMapMode {
	switch {
	case e.confirming != nil || len(e.shown) > 0 || e.pending != 0 || e.literalNext:
		return 0
	case e.mode == viInsert || e.mode == viReplace:
		return viMapInsert
	case e.mode == viCommandLine:
		return viMapCommandLine
	case e.op != 0:
		return viMapOperator
	case e.visual != 0:
		return viMapVisual
	}
	return viMapNormal
}

// takeMapping puts what a mapping stands for in the place of the keys the queue begins with, the longest there
// is, and answers whether it did; or that they may yet be a longer one's beginning, and more must come.
func (e *viEditor) takeMapping(sure bool) (took, wait bool) {
	mode := e.mapMode()
	if mode == 0 || len(e.queue.maps) == 0 {
		return false, false
	}
	var best *viMapping
	for index := range e.queue.maps {
		mapping := &e.queue.maps[index]
		if mapping.modes&mode == 0 {
			continue
		}
		matched := 0
		for matched < len(mapping.from) && matched < len(e.queue.keys) && !e.queue.keys[matched].plain && e.queue.keys[matched].key == mapping.from[matched] {
			matched++
		}
		switch {
		case matched == len(mapping.from):
			if best == nil || len(mapping.from) > len(best.from) {
				best = mapping
			}
		case matched == len(e.queue.keys) && !sure:
			return false, true
		}
	}
	if best == nil {
		return false, false
	}
	if e.queue.remapped++; e.queue.remapped > 1000 {
		e.queue.keys, e.queue.remapped = nil, 0
		e.say(true, "recursive mapping")
		return true, false
	}
	// As a macro's are, what is left of it is forgotten when a command in it fails.
	e.queue.keys = e.queue.keys[len(best.from):]
	e.pushKeys(best.to, best.plain, true)
	// `:map j gj`-like, what it stands for beginning with itself: the first key is itself, vim's.
	if strings.HasPrefix(string(best.to), string(best.from)) {
		e.queue.keys[0].plain = true
	}
	return true, false
}

// viKeysNamed reads keys as a mapping writes them: <NAME> for one with no character, ^V before one to have it
// as it is, <Bar> for | and <lt> for <. A name that is none is an error, but for a < that begins no name.
func (e *viEditor) viKeysNamed(text string) ([]rune, bool) {
	var keys []rune
	runes := []rune(text)
	for index := 0; index < len(runes); index++ {
		switch {
		case runes[index] == 22 && index+1 < len(runes):
			index++
			keys = append(keys, runes[index])
			continue
		case runes[index] != '<':
			keys = append(keys, runes[index])
			continue
		}
		end := index + 1
		for end < len(runes) && runes[end] != '>' && (runes[end] == '-' || isViWord(runes[end]) || end > index+2 && runes[end-1] == '-') {
			end++
		}
		if end >= len(runes) || runes[end] != '>' || end == index+1 {
			keys = append(keys, '<')
			continue
		}
		named, ok := viKeyNamed(strings.ToLower(string(runes[index+1 : end])))
		if !ok {
			return nil, false
		}
		keys, index = append(keys, named...), end
	}
	return keys, true
}

// viKeyNamed is a key by the name between < and >, in small letters.
func viKeyNamed(name string) ([]rune, bool) {
	switch name {
	case "cr", "return", "enter":
		return []rune{viEnter}, true
	case "nl":
		return []rune{'\n'}, true
	case "esc":
		return []rune{viEscape}, true
	case "space":
		return []rune{' '}, true
	case "tab":
		return []rune{'\t'}, true
	case "bs":
		return []rune{viBackspace}, true
	case "lt":
		return []rune{'<'}, true
	case "bar":
		return []rune{'|'}, true
	case "bslash", "leader":
		return []rune{'\\'}, true
	case "nop":
		return []rune{0}, true
	}
	for index, special := range viKeyNames {
		if strings.EqualFold(name, special) {
			return []rune{rune(-(index + 1))}, true
		}
	}
	if rest, ok := strings.CutPrefix(name, "c-"); ok && len(rest) == 1 {
		if rest[0] >= 'a' && rest[0] <= 'z' || strings.IndexByte("@[\\]^_", rest[0]) >= 0 {
			return []rune{rune(rest[0] & 0x1f)}, true
		}
	}
	return nil, false
}
