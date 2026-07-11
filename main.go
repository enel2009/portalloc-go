package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "portalloc:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: portalloc [flags] allocate|release|list")
	}
	command := args[0]
	fs := flag.NewFlagSet("portalloc "+command, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	rangeSpec := fs.String("range", "9000-9100", "inclusive port window")
	leaseTTL := fs.Duration("lease", 60*time.Second, "lease lifetime")
	statePath := fs.String("state", "portalloc.json", "reservation file")
	owner := fs.String("owner", "", "lease owner label")
	port := fs.Int("port", 0, "port to release")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	window, err := ParsePortRange(*rangeSpec)
	if err != nil {
		return err
	}
	leases, err := LoadState(*statePath)
	if err != nil {
		return err
	}
	alloc := NewAllocator(window, nil)
	alloc.Restore(leases)

	switch command {
	case "allocate":
		lease, err := alloc.Allocate(*owner, *leaseTTL)
		if err != nil {
			return err
		}
		if err := SaveState(*statePath, alloc.Leases()); err != nil {
			return err
		}
		fmt.Printf("%d\n", lease.Port)
		return nil
	case "release":
		if err := alloc.Release(*port); err != nil {
			return err
		}
		return SaveState(*statePath, alloc.Leases())
	case "list":
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(alloc.Leases())
	default:
		return fmt.Errorf("unknown command %q", command)
	}
}
