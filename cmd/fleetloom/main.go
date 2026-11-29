package main

import (
	"fmt"
	"os"
)

const version = "0.1.0-dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "fleetloom: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printUsage()
		return nil
	}

	switch args[0] {
	case "version", "--version", "-V":
		fmt.Printf("fleetloom %s\n", version)
		return nil
	case "help", "--help", "-h":
		printUsage()
		return nil
	default:
		return fmt.Errorf("unknown command %q (stub — status/place/list-servers come next)", args[0])
	}
}

func printUsage() {
	fmt.Print(`fleetloom — plain-English fleet awareness for Tailscale hosts

Usage:
  fleetloom <command>

Commands:
  version    Print the fleetloom version
  help       Show this help

Coming soon:
  status         Summarize fleet health
  place          Recommend a host for a workload
  list-servers   List configured servers
`)
}
