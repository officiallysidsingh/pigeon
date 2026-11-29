package buildinfo

import "fmt"

// Info holds the build metadata stamped into the binary at link time.
type Info struct {
	Version string
	Commit  string
	Date    string
}

// String renders the build metadata as a single line.
func (i Info) String() string {
	return fmt.Sprintf("pigeon %s (commit %s, built %s)", i.Version, i.Commit, i.Date)
}
