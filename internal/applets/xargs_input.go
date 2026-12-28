package applets

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// xargsReader is busybox's process_stdin and its kin: the words of one command line, each
// taking its bytes and a NUL of the room the line has. The word the room runs out in begins
// the next line, and the quote it is in carries over with it.
type xargsReader struct {
	input *bufio.Reader
	// quote is the quote a word is in, and escaped whether a backslash came last.
	quote   byte
	escaped bool
	pending []byte
	// eof is -E's word, which ends the input.
	eof *string
	// delimiter is what ends an item under -0 or -d, and lines -L's N, or 0.
	delimiter byte
	lines     int
}

// words is process_stdin: no more than most words, in no more than room bytes, a blank ending
// one, and quotes and a backslash keeping blanks and each other in one. An empty quoted word
// is none, as busybox's is. Under -L it is no more than that many lines with a word in them, a
// line whose last character is a blank going on into the next, as GNU's has it.
func (r *xargsReader) words(room, most int) ([]string, error) {
	var words []string
	word, fill := r.pending, len(r.pending)
	r.pending = nil
	// lines is the lines this command line has, content whether the one being read has a word,
	// and blank whether its last character was a blank.
	lines, content, blank := 0, len(word) > 0, false
	for fill < room {
		c, err := r.input.ReadByte()
		if err == nil && c > ' ' && c != '\\' && c != '\'' && c != '"' && !r.escaped && r.quote == 0 {
			// A letter of a word, as most are.
			word, fill, content, blank = append(word, c), fill+1, true, false
			continue
		}
		ended, lineEnd, wordByte := false, false, true
		switch {
		case err != nil:
			if !errors.Is(err, io.EOF) {
				return nil, err
			}
			if len(word) == 0 {
				return words, nil
			}
			ended = true
		case r.escaped:
			r.escaped = false
			word, fill = append(word, c), fill+1
		case r.quote != 0:
			if c != r.quote {
				word, fill = append(word, c), fill+1
			} else {
				r.quote = 0
			}
		case isCSpace(c):
			ended, wordByte = len(word) > 0, false
			if c == '\n' && !blank {
				lineEnd, content = r.lines > 0 && content, false
			}
			blank = c == ' ' || c == '\t'
		case c == '\\':
			r.escaped = true
		case c == '\'' || c == '"':
			r.quote = c
		default:
			word, fill = append(word, c), fill+1
		}
		if wordByte {
			content, blank = true, false
		}
		if lineEnd {
			lines++
		}
		if !ended {
			if lineEnd && lines == r.lines {
				return words, nil
			}
			continue
		}
		if r.quote != 0 {
			return nil, errors.New("unmatched " + map[byte]string{'\'': "single", '"': "double"}[r.quote] + " quote")
		}
		if r.eof != nil && string(word) == *r.eof {
			_, err := io.Copy(io.Discard, r.input)
			return words, err
		}
		words, word, fill = append(words, string(word)), nil, fill+1
		if len(words) == most || lineEnd && lines == r.lines {
			return words, nil
		}
	}
	r.pending = word
	return words, nil
}

// delimitedWords is process0_stdin: each NUL ends a word, an empty one too, and nothing else
// does; or under -d, each DELIM.
func (r *xargsReader) delimitedWords(room, most int) ([]string, error) {
	var words []string
	word, fill := r.pending, len(r.pending)
	r.pending = nil
	for fill < room {
		c, err := r.input.ReadByte()
		if err != nil {
			if !errors.Is(err, io.EOF) || len(word) == 0 {
				return words, ignoreEOF(err)
			}
			c = r.delimiter
		}
		if fill++; c != r.delimiter {
			word = append(word, c)
			continue
		}
		words, word = append(words, string(word)), nil
		if len(words) == most {
			return words, nil
		}
	}
	r.pending = word
	return words, nil
}

// line is process_stdin_with_replace: the next line that is not empty, its leading blanks
// left off, or with -0 the next such NUL-ended string, and whether one fitted in room.
func (r *xargsReader) line(room int, end byte) (string, bool, error) {
	var line []byte
	for len(line) < room {
		c, err := r.input.ReadByte()
		if err != nil && !errors.Is(err, io.EOF) {
			return "", false, err
		}
		if len(line) == 0 && (err != nil || c == end || isCSpace(c)) {
			if err != nil {
				return "", true, nil
			}
			continue
		}
		if err != nil || c == end {
			return string(line), true, nil
		}
		line = append(line, c)
	}
	return "", false, nil
}

// xargsConsole is where -p reads its answers: the console, which is neither stdin nor stdout.
var xargsConsole = func() (io.ReadCloser, error) {
	return os.Open("CONIN$")
}

// ask is -p's question, busybox's xargs_ask_confirmation: ` ?...` after the command line, and
// a reply read at the console rather than from stdin, yes when it begins with y. With no
// console to ask at, the answer is no, as busybox-w32's getche has it.
func (x *xargsRun) ask() bool {
	fmt.Fprint(x.stderr, " ?...")
	console, err := xargsConsole()
	if err != nil {
		fmt.Fprintln(x.stderr)
		return false
	}
	defer console.Close()
	reply, _ := bufio.NewReader(console).ReadString('\n')
	return strings.HasPrefix(reply, "y") || strings.HasPrefix(reply, "Y")
}

// replaced is -I's command line: STR in each of ARGS, PROG among them, replaced with line.
func replaced(command []string, placeholder, line string) []string {
	out := make([]string, len(command))
	for index, word := range command {
		out[index] = strings.ReplaceAll(word, placeholder, line)
	}
	return out
}

func ignoreEOF(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}
