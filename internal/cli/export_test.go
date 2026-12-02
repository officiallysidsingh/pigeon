package cli

// WithFeedDone returns d with f called once the goroutine that sends
// standard input to a stream has returned.
func WithFeedDone(d Deps, f func()) Deps {
	d.feedDone = f
	return d
}

// Prepare is prepare, which finds a request by its reference as typed or,
// failing that, in Unicode's composed form.
var Prepare = prepare
