// Command grove is the CLI over core, per SPEC.md's CLI contract.
package main

import (
	"os"

	"grove/cli"
)

func main() { os.Exit(cli.Main(os.Args[1:])) }
