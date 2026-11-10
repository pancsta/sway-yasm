package main

import (
	"io"
	"log"
	"os"

	"github.com/pancsta/sway-yasm/internal/cmds"
)

func main() {
	// TODO --status (PID, config, windows count)
	// TODO slog
	logger := log.New(os.Stdout, "", 0)
	if os.Getenv("YASM_LOG") == "" {
		logger.SetOutput(io.Discard)
	}

	// parse the CLI and run the selected command
	cmds.Parse(logger)
}
