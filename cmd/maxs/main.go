package main

import (
	"fmt"
	"os"

	"maxs/internal/app"
)

func main() {
	if err := app.Run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "maxs error: %v\n", err)
		os.Exit(1)
	}
}
