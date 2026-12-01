// Package cli provides the command-line interface for managing the
// DragonCloudSync daemon.
package cli

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/dragon-enterprises/dragoncloudsync/internal/config"
	"github.com/dragon-enterprises/dragoncloudsync/pkg/client"
)

// Runner handles CLI subcommands.
type Runner struct {
	client *client.Client
}

// New creates a new CLI Runner.
func New() (*Runner, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	return &Runner{client: client.New(cfg.DataDirOrDefault())}, nil
}

// Run executes the given subcommand.
func (r *Runner) Run(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: drcl <command> [args]")
	}

	switch args[0] {
	case "status":
		return r.cmdStatus()
	case "version":
		return r.cmdVersion()
	default:
		return fmt.Errorf("unknown command: %q", args[0])
	}
}

func (r *Runner) cmdStatus() error {
	var result map[string]interface{}
	if err := r.client.Call("status", nil, &result); err != nil {
		return err
	}
	return printJSON(result)
}

func (r *Runner) cmdVersion() error {
	var result map[string]string
	if err := r.client.Call("version", nil, &result); err != nil {
		return err
	}
	return printJSON(result)
}

// printJSON marshals v to JSON and writes it to stdout.
func printJSON(v interface{}) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
