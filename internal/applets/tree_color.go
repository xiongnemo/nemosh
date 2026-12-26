package applets

import (
	"io"
	"os"
	"strings"
)

// treeColors is what tree colours by with -C and no LS_COLORS, tree's own list but for the suffixes.
const treeColors = "rs=0:di=01;34:ln=01;36:pi=40;33:so=01;35:bd=40;33;01:cd=40;33;01:or=40;31;01:ex=01;32"

// treePalette is what names are coloured by: with -C always, with -n never, and with neither on a
// terminal when LS_COLORS is set, as a session here sets it, tree's parse_dir_colors' rule. The last of
// -C and -n is the one that counts here.
func treePalette(view ProcessView, options appletOptions, stdout io.Writer) *lsPalette {
	forced := options.last("Cn")
	value, _ := view.LookupEnv("LS_COLORS")
	switch {
	case forced == 'n', forced == 0 && (value == "" || !stdoutIsTerminal(stdout)):
		return nil
	case value == "":
		value = treeColors
	}
	palette, err := parseLsColors(value)
	if err != nil {
		palette, _ = parseLsColors(treeColors)
	}
	return palette
}

// painted is a name in the colour of what is at host, or as it is.
func (r *treeRun) painted(text, host string, info os.FileInfo) string {
	if r.options.palette == nil {
		return text
	}
	name := text[strings.LastIndexByte(text, '/')+1:]
	return r.options.palette.paint(text, name, host, info)
}
