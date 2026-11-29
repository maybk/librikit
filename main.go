package main

import (
	"context"
	"embed"
	"fmt"
	"os"

	"librikit/internal/app"
	"librikit/internal/update"
)

//go:embed all:frontend/dist all:assets/icons build/config.yml
var assets embed.FS

func main() {
	if err := update.WaitForRestartParent(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "librikit restart handoff failed: %v\n", err)
		os.Exit(1)
	}
	if err := app.Run(assets); err != nil {
		fmt.Fprintf(os.Stderr, "librikit fatal error: %v\n", err)
		os.Exit(1)
	}
}
