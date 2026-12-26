package applets

import (
	"context"
	"fmt"
	"io"
	"strings"
)

// `ar rcs lib.a x.o` is how a Makefile makes a library, and the s asks for an index of the symbols its
// objects define, for the linker. That is read out of the compiler's own object files, and the ar that
// came with the compiler is what knows them, so it is what runs. With none on PATH the s is refused: a
// library without the index does not link, and would not say why.

// arMakesIndex is whether the first word's letters have GNU's s among them.
func arMakesIndex(args []string) bool {
	return len(args) > 0 && strings.Contains(args[0], "s") && strings.Trim(args[0], "-xptrqdmsovcuabiDUSTP") == ""
}

// arHandedOver marks the environment of the ar run here, which on a PATH whose ar is this program would
// hand it on for ever.
const arHandedOver = "NEMOSH_AR_HANDED_OVER"

func runCompilersAr(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	view := ProcessViewFromContext(ctx)
	_, before := view.LookupEnv(arHandedOver)
	program, found := programFor(ctx, "ar")
	if before || !found {
		return fmt.Errorf("s makes an index of an object library's symbols, which the compiler's own ar does, and there is none on PATH")
	}
	marked := deriveProcessView(view, envInvocation{assignments: []envAssignment{{name: arHandedOver, value: "1"}}})
	return program.Run(WithProcessView(ctx, marked), args, stdin, stdout, stderr)
}
