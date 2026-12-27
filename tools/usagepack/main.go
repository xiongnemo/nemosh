// Usagepack writes internal/capability/usage.bin, the words of every command's help, from the
// tables in internal/capability/usagetext. Run it after changing one, from the top of the tree:
//
//	go run ./tools/usagepack
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/xiongnemo/nemosh/internal/capability/usagetext"
)

func main() {
	packed, err := usagetext.Pack()
	if err == nil {
		err = os.WriteFile(filepath.Join("internal", "capability", "usage.bin"), packed, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "usagepack:", err)
		os.Exit(1)
	}
	fmt.Printf("%d bytes\n", len(packed))
}
