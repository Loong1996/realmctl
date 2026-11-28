package main

import (
	"os"

	"realmctl/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
