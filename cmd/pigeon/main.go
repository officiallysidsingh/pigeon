// Command pigeon is a terminal client for testing REST and gRPC APIs.
package main

import (
	"fmt"
	"os"

	"github.com/officiallysidsingh/pigeon/internal/buildinfo"
)

// Set at link time with -ldflags "-X main.version=...".
var version, commit, date = "dev", "none", "unknown"

func main() {
	info := buildinfo.Info{Version: version, Commit: commit, Date: date}
	fmt.Fprintln(os.Stdout, info.String())
}
