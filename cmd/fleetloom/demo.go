package main

import (
	"fmt"

	"github.com/Rouche01/fleetloom/internal/app"
	"github.com/Rouche01/fleetloom/internal/demo"
	"github.com/spf13/cobra"
)

func resolveApp(cmd *cobra.Command, useDemo bool) (*app.App, error) {
	if !useDemo {
		return app.NewWithCacheTTL(inventoryPath, cacheDuration()), nil
	}
	a, err := demo.NewApp()
	if err != nil {
		return nil, err
	}
	fmt.Fprintln(cmd.ErrOrStderr(), demo.Banner())
	return a, nil
}
