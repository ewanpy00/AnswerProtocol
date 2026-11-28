// Command cli is the command-line TAP client.
//
// Owner: Ivan.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	addr := flag.String("addr", "localhost:4242", "TAP server address")
	flag.Parse()

	fmt.Fprintf(os.Stderr, "cli client: not implemented yet (addr=%s)\n", *addr)
	os.Exit(1)
}
