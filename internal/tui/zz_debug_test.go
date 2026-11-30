package tui

import (
	"fmt"
	"testing"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestZZDebug(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/create-order"]
	r.REST.Body = core.Body{Type: core.BodyText, Content: "one\ntwo\nthree"}
	f.reqs["orders-api/create-order"] = r
	m := openREST(t, f, "orders-api/create-order")
	m = press(t, m, "down", "down", "down", "i")
	fmt.Println(view(m))
	fmt.Printf("%+v\n", m.View().Cursor)
}
