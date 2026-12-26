package store

import (
	"reflect"
	"testing"

	"go.yaml.in/yaml/v4"
)

// FuzzChecks checks that no entry makes reading a request panic, and that
// what was read is read again after being written.
func FuzzChecks(f *testing.F) {
	for _, s := range []string{"{status: 201}", `{body: {path: $.a, equals: {b: [1, "2", null]}}, enabled: false}`, "{message: {which: any, exists: false, path: x}}",
		"{status: {equals: }}", "{header: {name: a, one_of: ['é', 1e5]}}", "&a [*a]", "{size: {matches: '\\'}}", "{status: \"\\u0085\"}", "{status: !!binary aGk=}", "{status: !x 1}"} {
		f.Add(s, "{name: a, from: body}")
	}
	f.Add("{status: 1}", "{name: a, from: message, which: last, secret: true, path: '$', enabled: false}")
	f.Fuzz(func(t *testing.T, expect, capture string) {
		read := func(text []byte) (*requestFile, bool) {
			var file requestFile
			return &file, yaml.Unmarshal(text, &file) == nil
		}
		file, ok := read([]byte("version: 1\nname: a\nkind: rest\nexpect:\n  - " + expect + "\ncapture:\n  - " + capture + "\n"))
		if !ok {
			return
		}
		r, err := requestFromFile(file)
		if err != nil {
			return
		}
		out, err := requestToFile(r)
		if err != nil {
			t.Fatal(err)
		}
		text, err := marshal(out)
		if err != nil {
			t.Fatalf("%#v: %v", r, err)
		}
		if file, ok = read(text); !ok {
			t.Fatalf("not readable: %s", text)
		}
		again, err := requestFromFile(file)
		if err != nil || !reflect.DeepEqual(r, again) {
			t.Fatalf("%v\n%#v\n%#v\n%s", err, r, again, text)
		}
	})
}
