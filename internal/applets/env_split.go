package applets

import (
	"fmt"
	"strings"
)

// GNU env's -S, --split-string: one word that is several, which is how a script's first line gives
// its interpreter options, `#!/usr/bin/env -S python3 -u`. The words it holds take its place, and
// may begin with env's own options and settings.
//
// They are split at blanks; 'single' and "double" quotes keep one in a word, a backslash takes C's
// letters, \_ is a blank, in a word in double quotes and between words outside them, \c ends the
// string, a # beginning a word begins a comment, and ${NAME} is a variable, the only form read.

// envSplitWords is args with the first -S among env's own options split, again and again until
// there is none; lookup reads a variable.
func envSplitWords(args []string, lookup func(string) (string, bool)) ([]string, error) {
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if len(arg) < 2 || arg[0] != '-' || arg == "--" {
			return args, nil
		}
		value, before, attached := "", "", false
		if long, found := strings.CutPrefix(arg, "--"); found {
			name, given, equals := strings.Cut(long, "=")
			letter, err := longOptionLetter(longNames("env"), name)
			if err != nil {
				return nil, err
			}
			if letter == 'u' || letter == 'C' {
				if !equals {
					index++
				}
				continue
			}
			if letter != 'S' {
				continue
			}
			value, attached = given, equals
		} else {
			at := strings.IndexAny(arg, "SuC")
			if at < 0 {
				continue
			}
			if arg[at] != 'S' {
				if at+1 == len(arg) {
					index++
				}
				continue
			}
			value, attached = arg[at+1:], at+1 < len(arg)
			if at > 1 {
				before = arg[:at]
			}
		}
		rest := args[index+1:]
		if !attached {
			if len(rest) == 0 {
				return nil, missingOptionArgument("S")
			}
			value, rest = rest[0], rest[1:]
		}
		words, err := splitEnvString(value, lookup)
		if err != nil {
			return nil, err
		}
		joined := append([]string(nil), args[:index]...)
		if before != "" {
			joined = append(joined, before)
		}
		args = append(append(joined, words...), rest...)
		index--
	}
	return args, nil
}

// splitEnvString is the words of -S's string.
func splitEnvString(text string, lookup func(string) (string, bool)) ([]string, error) {
	var words []string
	var word strings.Builder
	quote, begun := byte(0), false
	finish := func() {
		if begun {
			words = append(words, word.String())
			word.Reset()
			begun = false
		}
	}
	for at := 0; at < len(text); at++ {
		c := text[at]
		switch {
		case quote == 0 && (c == ' ' || c >= '\t' && c <= '\r'):
			finish()
			continue
		case quote == 0 && !begun && c == '#':
			return words, nil
		case (c == '\'' || c == '"') && (quote == 0 || quote == c):
			if quote = c - quote; quote != 0 {
				begun = true
			}
			continue
		case c == '\\' && at+1 < len(text) && (quote != '\'' || text[at+1] == '\'' || text[at+1] == '\\'):
			at++
			if text[at] == 'c' && quote == 0 {
				finish()
				return words, nil
			}
			if text[at] == '_' && quote == 0 {
				finish()
				continue
			}
			escaped, ok := envEscape(text[at])
			if !ok {
				return nil, fmt.Errorf("invalid sequence '\\%c' in -S", text[at])
			}
			c = escaped
		case c == '$' && quote != '\'':
			name, end := "", -1
			if strings.HasPrefix(text[at:], "${") {
				end = strings.IndexByte(text[at:], '}')
			}
			if end > 2 {
				name = text[at+2 : at+end]
			}
			if name == "" || strings.ContainsAny(name, ":-+?#%/[") {
				return nil, fmt.Errorf("only ${VARNAME} expansion is supported, error at: %s", text[at:])
			}
			value, _ := lookup(name)
			word.WriteString(value)
			begun = begun || value != ""
			at += end
			continue
		}
		word.WriteByte(c)
		begun = true
	}
	if quote != 0 {
		return nil, fmt.Errorf("no terminating quote in -S string")
	}
	finish()
	return words, nil
}

// envEscape is the character a backslash and c stand for in -S's string.
func envEscape(c byte) (byte, bool) {
	switch c {
	case '#', '$', '"', '\'', '\\':
		return c, true
	case '_':
		return ' ', true
	case 'f':
		return '\f', true
	case 'n':
		return '\n', true
	case 'r':
		return '\r', true
	case 't':
		return '\t', true
	case 'v':
		return '\v', true
	}
	return 0, false
}
