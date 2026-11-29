package engine

// SessionExited is closed once the goroutine that forwards the session's
// events has returned.
func SessionExited(s Session) <-chan struct{} { return s.(*session).exited }

// RandomID is randomID.
var RandomID = randomID
