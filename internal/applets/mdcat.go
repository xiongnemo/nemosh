package applets

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"golang.org/x/term"
)

// mdcat, Markdown in the terminal: CommonMark with GitHub's tables, task lists, strikethrough
// and autolinks (internal/markdown), drawn as Codex's TUI draws an answer -- its headings, its
// bullets, its tables, Catppuccin's colours -- and paged by less when there is more than a
// screen of it.
//
// Its colour is for a terminal, as ls's and jq's is: into a pipe or a file it writes text, so
// `mdcat README.md | grep x` finds x, and -C, or --color=always, is colour anyway, for
// `mdcat -C README.md | less -R`. NO_COLOR stands in for auto, as no-color.org asks, and not for
// -C. At a terminal with more than a screenful it pages, by less -R so the colour survives
// (which reads LESS too); -P writes it out instead. -c and -P are the Rust mdcat's spellings,
// --columns too.
//
// The layout in mdcat_*.go is ported from Codex's, Apache-2.0 and changed in the porting: see
// THIRD-PARTY-NOTICES.md for what was taken, from which commit.
//
// It is a named type, as man's is: Run asks commandFor for less, and a closure in the registry
// would make the registry refer to itself.

type mdcatApplet struct{}

func newMdcatApplet() Applet { return mdcatApplet{} }

func (mdcatApplet) Name() string { return "mdcat" }

// \x01 is --theme, which has no letter.
const mdcatLongOptions = "no-colour=c no-color=c no-pager=P paginate=p columns=w theme=\x01"

func (mdcatApplet) Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	when, args, err := takeColorOption(args, colorAuto)
	if err != nil {
		return err
	}
	options, operands, err := parseAppletLongOptions(ctx, args, mdcatLongOptions, "cCPp", "w\x01")
	if err != nil {
		return err
	}
	switch options.last("cC") {
	case 'c':
		when = colorNever
	case 'C':
		when = colorAlways
	}
	light := false
	switch theme := options.value('\x01'); theme {
	case "", "dark":
	case "light":
		light = true
	default:
		return fmt.Errorf("unknown theme '%s': dark or light", theme)
	}
	view := ProcessViewFromContext(ctx)
	width, height, terminal := mdcatSize(stdout, view)
	if options.has('w') {
		if width, err = strconv.Atoi(options.value('w')); err != nil || width < 0 {
			return fmt.Errorf("invalid number of columns '%s'", options.value('w'))
		}
	}
	colour := when == colorAlways || when == colorAuto && terminal && !mdcatNoColor(view)
	sources, err := readMdcatSources(ctx, operands, stdin)
	if err != nil {
		return err
	}
	theme := mdcatTheme(light)
	var lines []mdLine
	for index, source := range sources {
		if index > 0 {
			lines = append(lines, nil)
		}
		lines = append(lines, renderMarkdown(source, theme, width)...)
	}
	if terminal && !options.has('P') && len(lines) >= height {
		if less, ok := commandFor(ctx, "less"); ok {
			var page strings.Builder
			writeMdLines(&page, lines, colour)
			return less.Run(ctx, []string{"-R"}, strings.NewReader(page.String()), stdout, stderr)
		}
	}
	return writeMdLines(stdout, lines, colour)
}

// mdcatSize is the width to lay out in, the height of the screen, and whether there is one: a
// column short of a terminal's width, as ls lays out, so a full line cannot wrap the cursor on a
// console that wraps as it writes; COLUMNS, or 80, into anything else.
func mdcatSize(stdout io.Writer, view ProcessView) (int, int, bool) {
	if file := stdoutFile(stdout); file != nil && term.IsTerminal(int(file.Fd())) {
		if width, height, err := term.GetSize(int(file.Fd())); err == nil && width > 1 {
			return width - 1, height, true
		}
	}
	if view != nil {
		if value, ok := view.LookupEnv("COLUMNS"); ok {
			if columns, err := strconv.Atoi(value); err == nil && columns > 0 {
				return columns, 0, false
			}
		}
	}
	return 80, 0, false
}

func mdcatNoColor(view ProcessView) bool {
	if view == nil {
		return false
	}
	value, ok := view.LookupEnv("NO_COLOR")
	return ok && value != ""
}

// readMdcatSources is each FILE's text, or standard input's, all opened before any is read.
func readMdcatSources(ctx context.Context, operands []string, stdin io.Reader) ([]string, error) {
	files, err := openLessFiles(ctx, operands, stdin)
	if err != nil {
		return nil, err
	}
	sources := make([]string, 0, len(files))
	var failure error
	for _, file := range files {
		if failure == nil {
			var text string
			text, failure = readAllText(contextReader{ctx: ctx, reader: file.source.reader})
			sources = append(sources, text)
		}
		if file.source.close != nil {
			file.source.close()
		}
	}
	return sources, failure
}
