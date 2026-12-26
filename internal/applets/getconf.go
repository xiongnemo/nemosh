package applets

import (
	"context"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/xiongnemo/nemosh/internal/proc"
)

// getconf and locale, which scripts ask what machine they are on: `getconf _NPROCESSORS_ONLN`,
// `getconf PAGESIZE`, `getconf LONG_BIT`, `locale charmap`. busybox-w32 has neither. getconf's names are
// the ones Windows has an answer to; another is glibc's `Unrecognized variable`, status 2, which is also
// how a script asking for GNU_LIBC_VERSION learns that this is no glibc.
var getconfNames = [...]string{"ARG_MAX", "CHAR_BIT", "CLK_TCK", "INT_MAX", "LINE_MAX", "LONG_BIT", "NAME_MAX", "PAGESIZE", "PAGE_SIZE",
	"PATH", "PATH_MAX", "UINT_MAX", "WORD_BIT", "_AVPHYS_PAGES", "_NPROCESSORS_CONF", "_NPROCESSORS_ONLN", "_PHYS_PAGES", "_POSIX_VERSION"}

func getconfValue(name string) (string, bool) {
	switch name {
	case "ARG_MAX":
		// The longest command line CreateProcess takes.
		return "32767", true
	case "CHAR_BIT":
		return "8", true
	case "CLK_TCK":
		return "100", true
	case "INT_MAX":
		return "2147483647", true
	case "UINT_MAX":
		return "4294967295", true
	case "LINE_MAX":
		return "2048", true
	case "LONG_BIT":
		return strconv.Itoa(strconv.IntSize), true
	case "WORD_BIT":
		return "32", true
	case "NAME_MAX":
		return "255", true
	case "PATH_MAX":
		return "32767", true
	case "PAGESIZE", "PAGE_SIZE":
		return strconv.Itoa(os.Getpagesize()), true
	case "PATH":
		return "/bin:/usr/bin", true
	case "_NPROCESSORS_CONF", "_NPROCESSORS_ONLN":
		return strconv.Itoa(runtime.NumCPU()), true
	case "_POSIX_VERSION":
		return "200809", true
	case "_PHYS_PAGES", "_AVPHYS_PAGES":
		snapshot, err := proc.NewSampler().Sample(false)
		if err != nil {
			return "", false
		}
		size := snapshot.Memory.TotalPhysical
		if name == "_AVPHYS_PAGES" {
			size = snapshot.Memory.AvailablePhysical
		}
		return strconv.FormatUint(size/uint64(os.Getpagesize()), 10), true
	}
	return "", false
}

func newGetconfApplet() Applet {
	return simpleApplet{name: "getconf", runContext: func(ctx context.Context, args []string, _ io.Reader, stdout, _ io.Writer) error {
		options, operands, err := parseAppletOptionsInOrder(args, "a", "v")
		if err != nil {
			return err
		}
		if options.has('a') {
			for _, name := range getconfNames {
				if value, ok := getconfValue(name); ok {
					fmt.Fprintf(stdout, "%-35s%s\n", name, value)
				}
			}
			return nil
		}
		if len(operands) == 0 || len(operands) > 2 {
			return ExitStatusMessage(2, fmt.Errorf("Usage: getconf [-v specification] variable_name [pathname]"))
		}
		value, ok := getconfValue(operands[0])
		if !ok {
			return ExitStatusMessage(2, fmt.Errorf("Unrecognized variable `%s'", operands[0]))
		}
		_, err = fmt.Fprintln(stdout, value)
		return err
	}}
}

// localeCategories are the variables locale prints, in glibc's order.
var localeCategories = [...]string{"LC_CTYPE", "LC_NUMERIC", "LC_TIME", "LC_COLLATE", "LC_MONETARY", "LC_MESSAGES", "LC_PAPER", "LC_NAME",
	"LC_ADDRESS", "LC_TELEPHONE", "LC_MEASUREMENT", "LC_IDENTIFICATION"}

// locale is glibc's: what the variables come to, one that is only LC_ALL's or LANG's in quotes; -a the
// locales there are; and a name's value. Whatever they say, the characters here are UTF-8 and the order
// is the bytes', which is the C.utf8 of a Debian that has had no locale made.
func newLocaleApplet() Applet {
	return simpleApplet{name: "locale", runContext: func(ctx context.Context, args []string, _ io.Reader, stdout, stderr io.Writer) error {
		options, operands, err := parseAppletLongOptions(ctx, args, longNames("locale"), "amkc", "")
		if err != nil {
			return err
		}
		switch {
		case options.has('a'):
			_, err = io.WriteString(stdout, "C\nC.utf8\nPOSIX\n")
			return err
		case options.has('m'):
			_, err = io.WriteString(stdout, "UTF-8\n")
			return err
		case len(operands) == 0:
			return writeLocale(ProcessViewFromContext(ctx), stdout)
		}
		failed := false
		for _, name := range operands {
			names := []string{name}
			if slices.Contains(localeCategories[:], name) {
				names = localeNamesIn(name)
			}
			if err := writeLocaleNames(stdout, names, options); err == nil {
				continue
			}
			failed = true
			fmt.Fprintf(stderr, "locale: unknown name \"%s\"\n", name)
		}
		if failed {
			return ExitStatus(1)
		}
		return nil
	}}
}

// localeKeywords are the names whose value a script asks for, as the C locale has them, and the category
// each is in.
var localeKeywords = [...]struct{ name, category, value string }{
	{"charmap", "LC_CTYPE", "UTF-8"}, {"decimal_point", "LC_NUMERIC", "."}, {"thousands_sep", "LC_NUMERIC", ""},
	{"d_t_fmt", "LC_TIME", "%a %b %e %H:%M:%S %Y"}, {"d_fmt", "LC_TIME", "%m/%d/%y"}, {"t_fmt", "LC_TIME", "%H:%M:%S"},
	{"yesexpr", "LC_MESSAGES", "^[yY]"}, {"noexpr", "LC_MESSAGES", "^[nN]"},
}

func localeNamesIn(category string) []string {
	var names []string
	for _, keyword := range localeKeywords {
		if keyword.category == category {
			names = append(names, keyword.name)
		}
	}
	return names
}

// writeLocaleNames writes each name's value, with -k after the name and with -c after the category.
func writeLocaleNames(stdout io.Writer, names []string, options appletOptions) error {
	for _, name := range names {
		found := false
		for _, keyword := range localeKeywords {
			if keyword.name != name {
				continue
			}
			found = true
			if options.has('c') {
				fmt.Fprintln(stdout, keyword.category)
			}
			if options.has('k') {
				fmt.Fprintf(stdout, "%s=\"%s\"\n", name, keyword.value)
			} else {
				fmt.Fprintln(stdout, keyword.value)
			}
		}
		if !found {
			return fmt.Errorf("%s is no name here", name)
		}
	}
	return nil
}
func writeLocale(view ProcessView, stdout io.Writer) error {
	lang, _ := view.LookupEnv("LANG")
	language, _ := view.LookupEnv("LANGUAGE")
	all, _ := view.LookupEnv("LC_ALL")
	var out strings.Builder
	fmt.Fprintf(&out, "LANG=%s\nLANGUAGE=%s\n", lang, language)
	for _, category := range localeCategories {
		value, set := view.LookupEnv(category)
		if set && value != "" && all == "" {
			fmt.Fprintf(&out, "%s=%s\n", category, value)
			continue
		}
		if value = all; value == "" {
			value = lang
		}
		if value == "" {
			value = "POSIX"
		}
		fmt.Fprintf(&out, "%s=\"%s\"\n", category, value)
	}
	fmt.Fprintf(&out, "LC_ALL=%s\n", all)
	_, err := io.WriteString(stdout, out.String())
	return err
}
