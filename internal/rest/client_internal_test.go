package rest

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func TestSendGzipBombStopsAtMaxBody(t *testing.T) {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	zeros := make([]byte, 1<<20)
	for range 64 {
		_, err := w.Write(zeros)
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	z := buf.Bytes()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(z)
	}))
	t.Cleanup(srv.Close)

	var counter *countingReader
	orig := decodedReader
	decodedReader = func(r io.Reader) io.Reader {
		counter = &countingReader{r: r}
		return counter
	}
	t.Cleanup(func() { decodedReader = orig })

	r := core.NewREST("bomb")
	r.REST.URL = srv.URL
	res := (&Client{MaxBody: 1024}).Send(context.Background(), r)
	require.Empty(t, res.Err)
	require.Len(t, res.REST.Body, 1024)
	require.True(t, res.REST.Truncated)
	require.EqualValues(t, len(z), res.REST.Size)
	require.NotNil(t, counter)
	// The decoder was asked for at most the cap plus the one byte that proves
	// truncation.
	require.LessOrEqual(t, counter.n, int64(1025))
}
