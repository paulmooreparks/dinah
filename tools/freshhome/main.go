// Command freshhome prepares an empty directory as a marked fresh foundation
// profile, the starting point the program now requires. The hidden real-program
// checks run it on their isolated home before the program starts, as
// foundation.InitFresh documents for fixture setup.
//
//	freshhome <absolute empty directory>
package main

import (
	"context"
	"fmt"
	"os"

	"studio/internal/foundation"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: freshhome ABSOLUTE-EMPTY-DIRECTORY")
		os.Exit(2)
	}
	if err := foundation.InitFresh(context.Background(), os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "freshhome:", err)
		os.Exit(1)
	}
}
