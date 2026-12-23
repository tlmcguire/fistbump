// Command fistbump-cli is the headless command line for Fistbump: search, save and export from a
// script. It is a thin client of the desktop app's running backend, over the same loopback agent
// connection the MCP server uses. It never opens the database, so the app's data lock stays the
// only writer, and it fails clearly (exit 3) when the app is not running or is locked.
package main

import "os"

// version is reported by `fistbump status`. Release builds can set it with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv))
}
