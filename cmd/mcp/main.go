package main

import (
	"fmt"
	"os"

	"fourpchess/internal/mcp"
)

func main() {
	srv := mcp.NewServer()
	if err := srv.Serve(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "mcp server error: %v\n", err)
		os.Exit(1)
	}
}
