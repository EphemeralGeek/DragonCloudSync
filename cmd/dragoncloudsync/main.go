// Package main is the DragonCloudSync daemon entry point.
package main

import (
	"fmt"
	"os"

	"github.com/dragon-enterprises/dragoncloudsync/internal/config"
	"github.com/dragon-enterprises/dragoncloudsync/internal/daemon"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	d := daemon.New(cfg)
	if err := d.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "daemon error: %v\n", err)
		os.Exit(1)
	}
}
