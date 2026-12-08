// Command rocketreach is the RocketReach command-line interface.
package main

import (
	"os"

	"github.com/rocketreach/rocketreach-cli/internal/cli"
)

func main() {
	// Execute has already printed any error; the exit code tells scripts what
	// kind of failure it was (see internal/cli/errors.go).
	os.Exit(cli.Execute())
}
