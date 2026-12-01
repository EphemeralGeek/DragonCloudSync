// Package main is the DragonCloudSync system tray applet entry point.
package main

import (
	"fmt"
	"os"

	"github.com/dragon-enterprises/dragoncloudsync/internal/tray"
)

func main() {
	t, err := tray.New()
	if err != nil {
		fmt.Fprintf(os.Stderr, "tray init error: %v\n", err)
		os.Exit(1)
	}

	if err := t.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "tray error: %v\n", err)
		os.Exit(1)
	}
}
