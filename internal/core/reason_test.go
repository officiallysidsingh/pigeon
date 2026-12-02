package core

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReasonOf(t *testing.T) {
	base := errors.New("connect to x: refused")
	err := WithReason(ReasonRefused, base)
	assert.Equal(t, "connect to x: refused", err.Error(), "the text is unchanged")
	assert.Equal(t, ReasonRefused, ReasonOf(err))
	assert.Equal(t, ReasonRefused, ReasonOf(fmt.Errorf("reflection: %w", err)), "through wrapping")
	assert.ErrorIs(t, err, base)
	assert.Empty(t, ReasonOf(base))
	assert.Empty(t, ReasonOf(nil))
}

func TestReasonUnreachable(t *testing.T) {
	for r, want := range map[Reason]bool{ReasonRefused: true, ReasonNoHost: true, ReasonConnect: true,
		ReasonTimeout: false, ReasonCanceled: false, ReasonInvalid: false, ReasonInvalidBody: false, "": false} {
		assert.Equal(t, want, r.Unreachable(), r)
	}
}

func TestValidationErrorPlain(t *testing.T) {
	e := &ValidationError{Problems: []string{"name is required", "rest: url is required", "grpc: target is required",
		`auth: unknown type "x"`}}
	assert.Equal(t, []string{"name is required", "url is required", "target is required", `auth: unknown type "x"`}, e.Plain())
	assert.Equal(t, "invalid request: name is required; rest: url is required; grpc: target is required; "+
		`auth: unknown type "x"`, e.Error(), "the error text keeps them")
}

func TestAssumeHTTP(t *testing.T) {
	for in, want := range map[string]string{
		"127.0.0.1:8651/ok": "http://127.0.0.1:8651/ok",
		"localhost/x":       "http://localhost/x",
		"example.com":       "http://example.com",
		"https://x":         "https://x",
		"HTTP://x":          "HTTP://x",
		"ftp://x":           "ftp://x",
		"":                  "",
	} {
		assert.Equal(t, want, AssumeHTTP(in), in)
	}
}
