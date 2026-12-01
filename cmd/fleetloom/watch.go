package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// runWatch repeatedly invokes fn. A non-positive interval runs once.
// On watch, callers should disable the snapshot cache.
func runWatch(interval time.Duration, fn func() error) error {
	if interval <= 0 {
		return fn()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		// Clear screen for a simple live refresh.
		fmt.Fprint(os.Stdout, "\033[H\033[2J")
		if err := fn(); err != nil {
			return err
		}
		fmt.Fprintf(os.Stdout, "\n(watching every %s; Ctrl+C to stop)\n", interval)
		select {
		case <-sigCh:
			return nil
		case <-ticker.C:
		}
	}
}

func cacheDurationForWatch(watching bool) time.Duration {
	if watching {
		return 0
	}
	return cacheDuration()
}
