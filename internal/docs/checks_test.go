package docs

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// TestWorkspaceChecksExampleWorks runs the checks and captures of the guide's
// example against a response they describe.
func TestWorkspaceChecksExampleWorks(t *testing.T) {
	const file = "collections/orders-api/get-order.yaml"
	for _, ex := range examples(section(read(t, "docs/workspace.md"), "### Checks and captures")) {
		require.Equal(t, file, ex.path)
		root := t.TempDir()
		st, err := store.Open(root)
		require.NoError(t, err)
		_, err = st.CreateCollection("orders-api")
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(root, filepath.FromSlash(file)), []byte(ex.text), 0o600))
		r, err := st.LoadRequest("orders-api/get-order")
		require.NoError(t, err)
		res := core.Evaluate(r, core.Result{Kind: core.KindREST, Duration: 48 * time.Millisecond, REST: &core.RESTResult{Status: 200,
			Headers: []core.Pair{{Name: "Content-Type", Value: "application/json"}, {Name: "X-Session", Value: "s"}},
			Body:    []byte(`{"id":"ord_81f2","status":"pending","items":[{"id":7},{"id":8}]}`)}})
		require.Len(t, res.Checks, 7)
		for _, c := range res.Checks {
			require.Empty(t, c.Explain(), c.Check.String())
		}
		require.Equal(t, "ord_81f2", res.Captures[0].Value)
		require.True(t, res.Succeeded())
		return
	}
	t.Fatal("no example")
}
