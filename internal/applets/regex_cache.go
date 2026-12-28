package applets

import (
	"strings"
	"sync"
)

// regexCache keeps the patterns compiled last, for what asks for one again on every line or turn of a
// loop: awk's `$0 ~ x`, the shell's `[[ $x =~ y ]]`. It holds most of them and then begins again, since
// a program may make a pattern of each line it reads. A refusal is kept as well.
type regexCache struct {
	most int
	lock sync.Mutex
	held map[string]cachedRegex
}

type cachedRegex struct {
	regex *posixRegex
	err   error
}

func (c *regexCache) compile(pattern string, compile func() (*posixRegex, error)) (*posixRegex, error) {
	c.lock.Lock()
	cached, ok := c.held[pattern]
	c.lock.Unlock()
	if ok {
		return cached.regex, cached.err
	}
	cached.regex, cached.err = compile()
	c.lock.Lock()
	defer c.lock.Unlock()
	if c.held == nil || len(c.held) >= c.most {
		c.held = make(map[string]cachedRegex)
	}
	// A copy, as the pattern may be a piece of a line, all of which it would keep.
	c.held[strings.Clone(pattern)] = cached
	return cached.regex, cached.err
}
