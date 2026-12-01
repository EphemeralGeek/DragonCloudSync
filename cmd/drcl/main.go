// Package main is the DragonCloudSync command-line interface entry point.
package main

import (
	"fmt"
	"os"

	"github.com/dragon-enterprises/dragoncloudsync/internal/cli"
)

func main() {
	runner, err := cli.New()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if err := runner.Run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
