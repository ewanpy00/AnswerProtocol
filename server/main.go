// Command server runs the TAP game server.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	addr := flag.String("addr", ":4242", "TCP address to listen on")
	worldPath := flag.String("world", "world/world.yaml", "path to the world data file")
	flag.Parse()

	fmt.Fprintf(os.Stderr, "server: not implemented yet (addr=%s, world=%s)\n", *addr, *worldPath)
	os.Exit(1)
}
