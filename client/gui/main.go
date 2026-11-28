// Command gui is the graphical TAP client.
//
// Owner: User2.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	addr := flag.String("addr", "localhost:4242", "TAP server address")
	flag.Parse()

	fmt.Fprintf(os.Stderr, "gui client: not implemented yet (addr=%s)\n", *addr)
	os.Exit(1)
}
