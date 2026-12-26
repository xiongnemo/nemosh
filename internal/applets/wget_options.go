package applets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// wget's options: busybox's letters and long names (networking/wget.c), taken anywhere on the
// line. Those with no letter are read before the letters are, and those with one are put back as
// it.

// wgetValued is the letters whose argument may be the next word. Named because wgetLongOptions has
// to skip such an argument without reading it: a User-Agent or an output name is allowed to look
// exactly like a long option.
const wgetValued = "OoPUTYt"

// wgetLongNames is busybox's, each with its letter, or none; a value follows those of wgetValued
// and the ones wgetLongValued names.
var wgetLongNames = []string{"continue", "quiet", "server-response", "output-document", "output-file",
	"directory-prefix", "proxy", "user-agent", "timeout", "tries", "header", "post-data", "post-file", "spider",
	"no-check-certificate", "passive-ftp", "no-cache", "no-verbose", "no-clobber", "no-host-directories", "no-parent"}

func wgetLongLetter(name string) byte {
	switch name {
	case "continue", "quiet":
		return name[0]
	case "server-response":
		return 'S'
	case "output-document":
		return 'O'
	case "output-file":
		return 'o'
	case "directory-prefix":
		return 'P'
	case "proxy":
		return 'Y'
	case "user-agent":
		return 'U'
	case "timeout":
		return 'T'
	case "tries":
		return 't'
	}
	return 0
}

// errWgetNoCheck is the refusal of --no-check-certificate, which busybox-w32's takes. TLS to a
// server that has not shown who it is hides nothing from whoever answers in its place, and a
// download is run or unpacked next; Windows can be told once to trust the server instead.
var errWgetNoCheck = errors.New("--no-check-certificate is not taken: a certificate is always verified. " +
	"To trust a server of your own, give Windows its CA's: certutil -user -addstore Root ca.crt")

func readWgetOptions(ctx context.Context, args []string, stdin io.Reader) (wgetRequest, []string, error) {
	request := wgetRequest{timeout: wgetDefaultTimeout, tries: wgetTries}
	postData, postFile := (*string)(nil), (*string)(nil)
	noClobber := false
	rest, err := wgetLongOptions(args, optionsPermute(ProcessViewFromContext(ctx)), func(name, value string) error {
		switch name {
		case "header":
			// Repeatable, because one request usually needs more than one header.
			request.headers = append(request.headers, value)
		case "post-data":
			postData = &value
		case "post-file":
			postFile = &value
		case "spider":
			request.spider = true
		case "no-cache":
			request.noCache = true
		case "no-verbose":
			request.terse = true
		case "no-clobber":
			noClobber = true
		case "no-check-certificate":
			return errWgetNoCheck
		}
		// What is left is about ftp, or about fetching a site whole, which this does not.
		return nil
	})
	if err != nil {
		return request, nil, err
	}
	options, operands, err := parseAppletOptions(ctx, rest, "cqS", wgetValued)
	if err != nil {
		return request, nil, err
	}
	request.resume, request.quiet, request.showServer = options.has('c'), options.has('q'), options.has('S')
	request.output, request.directory, request.agent = options.value('O'), options.value('P'), options.value('U')
	request.log = options.value('o')
	// busybox's -Y: off is no proxy, and anything else is the environment's.
	request.noProxy = options.value('Y') == "off"
	request.exclusive = request.output == "" || noClobber
	if options.has('T') {
		seconds, err := parseGrepNumber(options.value('T'))
		if err != nil {
			return request, nil, err
		}
		request.timeout = time.Duration(seconds) * time.Second
	}
	if options.has('t') {
		if request.tries, err = parseGrepNumber(options.value('t')); err != nil {
			return request, nil, err
		}
	}
	switch {
	case postData != nil && postFile != nil:
		return request, nil, fmt.Errorf("--post-data and --post-file cannot be given together")
	case postData != nil:
		request.posting, request.body = true, []byte(*postData)
	case postFile != nil:
		if request.body, err = readWgetBody(ctx, *postFile, stdin); err != nil {
			return request, nil, err
		}
		request.posting = true
	}
	return request, operands, nil
}

// readWgetBody reads --post-file's FILE, which is standard input for -.
func readWgetBody(ctx context.Context, name string, stdin io.Reader) ([]byte, error) {
	file, err := OpenProcessOperand(ctx, ProcessViewFromContext(ctx), name, stdin)
	if err != nil {
		return nil, cannotOpen(name, err)
	}
	defer file.Close()
	return io.ReadAll(file)
}

// wgetLongOptions takes the long options out of args, and -n's: -nv, -nc, -nH and -np, a letter
// each after the n, which busybox's getopt reads as -n with an argument. One with a letter of its
// own is put back as it, and take is given the others.
func wgetLongOptions(args []string, permute bool, take func(name, value string) error) ([]string, error) {
	rest := make([]string, 0, len(args))
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" || !permute && (len(arg) < 2 || arg[0] != '-') {
			return append(rest, args[index:]...), nil
		}
		if len(arg) < 2 || arg[0] != '-' {
			rest = append(rest, arg)
			continue
		}
		if arg[1] != '-' {
			letters, err := wgetShortWord(arg, take)
			if err != nil {
				return nil, err
			}
			if letters == "-" {
				continue
			}
			rest = append(rest, letters)
			if at := strings.IndexAny(letters, wgetValued); at == len(letters)-1 && index+1 < len(args) {
				// The next word is this option's argument, whatever it looks
				// like. `wget -U --spider URL` sends that User-Agent.
				index++
				rest = append(rest, args[index])
			}
			continue
		}
		given, value, attached := strings.Cut(arg[2:], "=")
		name, err := uniqueLongName(wgetLongNames, given)
		if err != nil {
			return nil, err
		}
		if name == "" {
			return nil, unknownLongOption(arg)
		}
		letter := wgetLongLetter(name)
		valued := letter != 0 && strings.IndexByte(wgetValued, letter) >= 0 || name == "header" || name == "post-data" || name == "post-file"
		switch {
		case !valued && attached:
			return nil, optionTakesNoArgument(name)
		case valued && !attached:
			if index+1 == len(args) {
				return nil, missingOptionArgument(name)
			}
			index++
			value = args[index]
		}
		switch {
		case letter == 0:
			if err := take(name, value); err != nil {
				return nil, err
			}
		case valued:
			rest = append(rest, "-"+string(letter), value)
		default:
			rest = append(rest, "-"+string(letter))
		}
	}
	return rest, nil
}

// wgetShortWord is a word of letters up to its n, whose letter is one of -n's.
func wgetShortWord(word string, take func(name, value string) error) (string, error) {
	for at := 1; at < len(word); at++ {
		if strings.IndexByte(wgetValued, word[at]) >= 0 {
			break
		}
		if word[at] != 'n' {
			continue
		}
		switch word[at+1:] {
		case "v":
			return word[:at], take("no-verbose", "")
		case "c":
			return word[:at], take("no-clobber", "")
		case "H", "p", "":
			return word[:at], nil
		}
		return "", fmt.Errorf("unknown option -- %s", word[at:])
	}
	return word, nil
}
