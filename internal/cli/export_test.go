package cli

// WithFeedDone returns d with f called once the goroutine that sends
// standard input to a stream has returned.
func WithFeedDone(d Deps, f func()) Deps {
	d.feedDone = f
	return d
}
