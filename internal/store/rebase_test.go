package store_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

func TestRefRebase(t *testing.T) {
	for _, tt := range []struct {
		name        string
		r, old, new store.Ref
		want        store.Ref
		wantRebased bool
	}{
		{"equal", "a/b", "a/b", "x/y", "x/y", true},
		{"beneath", "a/b/c/d", "a/b", "x", "x/c/d", true},
		{"collection", "a/b", "a", "z", "z/b", true},
		{"shared name prefix", "a/bc", "a/b", "x", "a/bc", false},
		{"above", "a", "a/b", "x", "a", false},
		{"unrelated", "q/r", "a/b", "x", "q/r", false},
		{"empty old prefix", "a/b", "", "x", "a/b", false},
		{"empty ref", "", "a", "x", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := tt.r.Rebase(tt.old, tt.new)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantRebased, ok)
		})
	}
}
