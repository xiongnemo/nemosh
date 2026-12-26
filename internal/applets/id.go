package applets

import (
	"context"
	"fmt"
	"io"
	"strings"
)

// newIDApplet implements the subset of POSIX `id` that answers "who am I", in
// the shape busybox-w32 uses. Measured there on 2026-08-08:
//
//	uid=4095(nemo) gid=4095(nemo) groups=4095(nemo)
//
// The identity model is busybox-w32's, not POSIX's, because Windows has no uid.
// busybox maps the question a shell actually asks -- am I privileged -- onto
// elevation: getuid returns 0 only when the process is elevated *and* the
// Administrators group is enabled in its token, and DEFAULT_UID (4095)
// otherwise (win32/mingw.c:1292, include/mingw.h:22). That is what makes
// `[ "$(id -u)" = 0 ]` in a prompt mean something here.
func newIDApplet() Applet {
	return simpleApplet{name: "id", runContext: func(ctx context.Context, args []string, _ io.Reader, stdout, _ io.Writer) error {
		options, operands, err := parseAppletLongOptions(ctx, args, longNames("id"), "ugGnr", "")
		if err != nil {
			return err
		}
		// -r asks for the real id where it differs from the effective one, which a Windows token
		// has no notion of: the answer is the same id, as busybox-w32 gives it. Alone it says
		// nothing, and busybox refuses it the same way.
		if options.has('r') && !options.has('u') && !options.has('g') && !options.has('G') {
			return fmt.Errorf("-r: needs one of -u, -g or -G to say which id")
		}
		if len(operands) > 1 {
			return fmt.Errorf("extra operand '%s'", operands[1])
		}
		identity := currentIdentity()
		if len(operands) == 1 {
			var known bool
			if identity, known = namedIdentity(operands[0]); !known {
				return fmt.Errorf("unknown user %s", operands[0])
			}
		}
		wantName := options.has('n')
		switch {
		case options.has('u'):
			return writeIDField(stdout, wantName, identity.uid, identity.user)
		case options.has('g'):
			return writeIDField(stdout, wantName, identity.gid, identity.group)
		case options.has('G'):
			return writeIDField(stdout, wantName, identity.gid, identity.group)
		}
		if wantName {
			return fmt.Errorf("-n: needs one of -u, -g or -G to say which name")
		}
		_, err = fmt.Fprintf(stdout, "uid=%d(%s) gid=%d(%s) groups=%d(%s)\n",
			identity.uid, identity.user, identity.gid, identity.group, identity.gid, identity.group)
		return err
	}}
}

func writeIDField(stdout io.Writer, wantName bool, number int, name string) error {
	if wantName {
		_, err := fmt.Fprintln(stdout, name)
		return err
	}
	_, err := fmt.Fprintln(stdout, number)
	return err
}

type processIdentity struct {
	uid   int
	gid   int
	user  string
	group string
}

// rootUserName is what uid 0 is called.
//
// The name follows the number, which is busybox's model rather than an
// invention of ours: getpwuid(0) answers "root" and getpwuid(DEFAULT_UID)
// answers the Windows account name (win32/mingw.c:1313-1320). Windows has no
// root account, so the name is exactly as synthetic as the number -- and it has
// to be, because a prompt reading `nemo` while `id -u` reads 0 tells the reader
// two different things about one process. Under gsudo that is what happened.
const rootUserName = "root"

// currentIdentity answers with what the platform can say, mapped through the
// same rule `id -u` uses.
func currentIdentity() processIdentity {
	name := CurrentUserName()
	if name == "" {
		name = "unknown"
	}
	uid := currentUserID()
	return processIdentity{uid: uid, gid: uid, user: name, group: name}
}

// namedIdentity is a user's, for the two busybox-w32's passwd has: root, and the account this
// session runs as, elevated or not. An account's name is the same in any case, as Windows has it.
func namedIdentity(name string) (processIdentity, bool) {
	account := accountName()
	switch {
	case name == rootUserName:
		return processIdentity{user: rootUserName, group: rootUserName}, true
	case account != "" && strings.EqualFold(name, account):
		return processIdentity{uid: defaultWindowsUID, gid: defaultWindowsUID, user: account, group: account}, true
	}
	return processIdentity{}, false
}

// KnownUser is whether name is a user id knows, for the shell's ~user.
func KnownUser(name string) bool {
	_, known := namedIdentity(name)
	return known
}

// CurrentUserName is the name belonging to this process's identity, or empty
// when the platform cannot say.
//
// Exported because the prompt has to agree with `id`. bash and busybox both take
// `\u` from the passwd entry for the effective uid rather than from $USER, which
// is why an elevated busybox says root while USERNAME still says nemo.
func CurrentUserName() string {
	return identityName(currentUserID(), accountName())
}

// CurrentUserID is the uid `id -u` answers: on Windows 0 only when elevated, as busybox-w32
// has it. Exported because the prompt's \$ is # for it.
func CurrentUserID() int { return currentUserID() }

// CurrentGroupID is the group id -g answers with.
func CurrentGroupID() int { return currentIdentity().gid }

// identityName is the mapping on its own, so it can be checked without being
// elevated -- which is the only part of this a test could not otherwise reach.
func identityName(uid int, account string) string {
	if uid == 0 {
		return rootUserName
	}
	return account
}

// accountName is what the operating system calls the logged-in user, empty when
// it will not say; see processAccountName.
func accountName() string {
	name := processAccountName()
	// A DOMAIN\user spelling is cut to the account, which is what a prompt and a
	// comparison both want.
	if _, bare, found := strings.Cut(name, `\`); found {
		return bare
	}
	return name
}
