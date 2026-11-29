// Package engine is the single send path shared by the command line and the
// terminal UI: it loads a saved request, resolves variables and auth, sends
// it, and keeps secret values out of the error text it reports.
package engine
