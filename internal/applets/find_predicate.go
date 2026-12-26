package applets

import (
	"fmt"
	"path"
	"strconv"
	"strings"
)

// parsePredicate reads one test, a global option, or an action.
//
// A word this build does not implement is refused here, before the walk, which
// is the property TestFind_refusesAnUnsupportedExpression exists to hold: a
// caller piping into `xargs rm` must never receive paths from an expression that
// was never valid.
func (p *findParser) parsePredicate() (findNode, error) {
	operand := p.next()
	switch operand {
	case "-print":
		p.hasAction = true
		return findPrint{terminator: '\n'}, nil
	case "-printf":
		return p.printfPredicate(operand)
	case "-print0":
		// The pairing with `xargs -0`, and the reason it exists: a NUL is the
		// one byte a path cannot contain.
		p.hasAction = true
		return findPrint{terminator: 0}, nil
	case "-name", "-iname":
		return p.namePredicate(operand)
	case "-path", "-wholename", "-ipath":
		// -wholename is busybox's other name for -path.
		return p.pathPredicate(operand)
	case "-type":
		return p.typePredicate(operand)
	case "-size":
		return p.sizePredicate(operand)
	case "-mtime", "-atime", "-ctime", "-mmin", "-amin", "-cmin":
		return p.timePredicate(operand)
	case "-newer", "-anewer", "-cnewer":
		return p.newerPredicate(operand)
	case "-ls":
		p.hasAction = true
		return findList{umask: processFileModeMask(p.view)}, nil
	case "-perm":
		return p.permPredicate(operand)
	case "-inum":
		return p.inumPredicate(operand)
	case "-samefile":
		return p.samefilePredicate(operand)
	case "-links":
		return p.linksPredicate(operand)
	case "-fstype":
		return p.filesystemPredicate(operand)
	case "-user", "-group", "-uid", "-gid":
		return p.ownerPredicate(operand)
	case "-executable":
		return findExecutable{}, nil
	case "-empty":
		return findEmpty{}, nil
	case "-prune":
		return findPrune{}, nil
	case "-quit":
		// An action, so no -print is added for it, as busybox adds none; see findQuit.
		p.hasAction = true
		return findQuit{}, nil
	case "-regex":
		return p.regexPredicate(operand)
	case "-maxdepth", "-mindepth":
		return p.depthOption(operand)
	case "-follow":
		// -L, as busybox's -follow is, wherever it stands.
		p.expression.follow = 'L'
		return findTrue{}, nil
	case "-xdev":
		// A global option too.
		p.expression.oneVolume = true
		return findTrue{}, nil
	case "-depth":
		// A global option, as -maxdepth is, true wherever it stands.
		p.expression.depthFirst = true
		return findTrue{}, nil
	case "-exec", "-ok":
		return p.execPredicate(operand)
	case "-delete":
		// An action, and -depth with it, as busybox's: a directory is reached after what is
		// in it, so `find d -delete` empties it before removing it. See find_exec.go.
		p.hasAction, p.expression.depthFirst = true, true
		return findDelete{}, nil
	}
	if strings.HasPrefix(operand, "-newer") {
		// GNU's -newerXY, which newerPredicate refuses when XY is not one.
		return p.newerPredicate(operand)
	}
	return nil, fmt.Errorf("unrecognized: %s", operand)
}

// regexPredicate is busybox's -regex: a basic regular expression, as regcomp without
// REG_EXTENDED reads one, that must match the whole path as find prints it.
func (p *findParser) regexPredicate(operand string) (findNode, error) {
	pattern, err := p.argument(operand)
	if err != nil {
		return nil, err
	}
	matcher, err := compilePosix(pattern, rxSyntax{}, rxOptions{line: true})
	if err != nil {
		return nil, err
	}
	return findRegex{matcher: matcher}, nil
}

func (p *findParser) namePredicate(operand string) (findNode, error) {
	pattern, err := p.argument(operand)
	if err != nil {
		return nil, err
	}
	if _, err := path.Match(pattern, ""); err != nil {
		return nil, fmt.Errorf("%s: bad pattern %q: %w", operand, pattern, err)
	}
	return findName{pattern: pattern, fold: strings.HasPrefix(operand, "-i")}, nil
}

func (p *findParser) pathPredicate(operand string) (findNode, error) {
	pattern, err := p.argument(operand)
	if err != nil {
		return nil, err
	}
	fold := strings.HasPrefix(operand, "-i")
	if fold {
		pattern = strings.ToLower(pattern)
	}
	matcher, err := compileFindPathPattern(pattern)
	if err != nil {
		return nil, fmt.Errorf("%s: bad pattern %q: %w", operand, pattern, err)
	}
	return findPath{matcher: matcher, fold: fold}, nil
}

func (p *findParser) typePredicate(operand string) (findNode, error) {
	letter, err := p.argument(operand)
	if err != nil {
		return nil, err
	}
	// busybox's letters, or several between commas, GNU's. b, p and s were refused, though a file on
	// Windows may be a socket, and a script that asks for the others is answered: there are none.
	letters := ""
	for each := range strings.SplitSeq(letter, ",") {
		if len(each) != 1 || !strings.Contains("bcdpfls", each) {
			return nil, fmt.Errorf("invalid argument '%s' to '-type'", letter)
		}
		letters += each
	}
	return findType{letters: letters}, nil
}

func (p *findParser) sizePredicate(operand string) (findNode, error) {
	value, err := p.argument(operand)
	if err != nil {
		return nil, err
	}
	comparison, digits := splitFindComparison(value)
	unit, digits, err := splitFindSizeUnit(digits)
	if err != nil {
		return nil, fmt.Errorf("invalid number '%s'", value)
	}
	count, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || count < 0 {
		return nil, fmt.Errorf("invalid number '%s'", value)
	}
	return findSize{comparison: comparison, count: count, unit: unit}, nil
}

// -maxdepth and -mindepth are global options rather than tests: they bound the
// traversal wherever they appear and contribute a true term to the expression.
func (p *findParser) depthOption(operand string) (findNode, error) {
	value, err := p.argument(operand)
	if err != nil {
		return nil, err
	}
	depth, err := strconv.Atoi(value)
	if err != nil {
		return nil, fmt.Errorf("invalid number '%s'", value)
	}
	if depth < 0 {
		return nil, fmt.Errorf("%s: %d is not a non-negative depth", operand, depth)
	}
	if operand == "-maxdepth" {
		p.expression.maxDepth = depth
	} else {
		p.expression.minDepth = depth
	}
	return findTrue{}, nil
}

// splitFindComparison takes the leading + or - that turns an exact test into a
// greater-than or less-than one.
func splitFindComparison(value string) (byte, string) {
	if value == "" {
		return '=', value
	}
	if value[0] == '+' || value[0] == '-' {
		return value[0], value[1:]
	}
	return '=', value
}

// splitFindSizeUnit takes the trailing unit suffix. An absent suffix is 512-byte
// blocks, which is what POSIX makes the default.
func splitFindSizeUnit(value string) (int64, string, error) {
	if value == "" {
		return 0, "", fmt.Errorf("empty size")
	}
	units := map[byte]int64{'c': 1, 'w': 2, 'b': 512, 'k': 1024, 'M': 1024 * 1024, 'G': 1024 * 1024 * 1024}
	last := value[len(value)-1]
	if last >= '0' && last <= '9' {
		return 512, value, nil
	}
	unit, ok := units[last]
	if !ok {
		return 0, "", fmt.Errorf("unknown unit %q", string(last))
	}
	return unit, value[:len(value)-1], nil
}
