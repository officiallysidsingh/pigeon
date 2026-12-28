package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
)

func dataFile(t *testing.T, name, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	return path
}

func v(name, value string) core.Variable { return core.Variable{Name: name, Value: value} }

func TestReadDataCSV(t *testing.T) {
	text := "\ufeffname,note\r\nada,\"a, \"\"b\"\"\nc\"\r\n\r\nbob,\r\n"
	for _, name := range []string{"users.csv", "USERS.CSV"} {
		rows, err := engine.ReadData(dataFile(t, name, text))
		require.NoError(t, err)
		require.Equal(t, []engine.Row{{v("name", "ada"), v("note", "a, \"b\"\nc")}, {v("name", "bob"), v("note", "")}}, rows)
	}
}

func TestReadDataJSON(t *testing.T) {
	rows, err := engine.ReadData(dataFile(t, "users.json", "\ufeff"+`[
  {"text": "a \"b\" é", "n": 1.0, "big": 12345678901234567890, "yes": true, "none": null, "list": [1, {"a": "<b>"}]},
  {}
]`))
	require.NoError(t, err)
	require.Equal(t, []engine.Row{{v("text", `a "b" é`), v("n", "1.0"), v("big", "12345678901234567890"), v("yes", "true"),
		v("list", `[1,{"a":"<b>"}]`)}, nil}, rows)
}

func TestReadDataMarksSecretsByName(t *testing.T) {
	rows, err := engine.ReadData(dataFile(t, "users.csv", "user,password\nada,pw\n"))
	require.NoError(t, err)
	require.Equal(t, []engine.Row{{v("user", "ada"), {Name: "password", Value: "pw", Secret: true}}}, rows)
}

// TestReadDataRefusals: every file holds "hush", which no error may repeat.
func TestReadDataRefusals(t *testing.T) {
	for _, tt := range []struct{ name, text, want string }{
		{"a.txt", "hush", "use a .csv or .json file"},
		{"a.csv", "", "no rows"},
		{"a.csv", "hush\n", "no rows"},
		{"a.csv", "a,b\n1,2\nhush\n", "line 3 has 1 cell, not 2"},
		{"a.csv", "a\nhush,2\n", "line 2 has 2 cells, not 1"},
		{"a.csv", "a,hush!\n1,2\n", "line 1: column 2 is not a name a variable can have"},
		{"a.csv", "hush,b,hush\n1,2,3\n", "line 1: column 3 has the same name as an earlier one"},
		{"a.csv", "a\n1\n\"hush\n", "line 3: a quote is missing or out of place"},
		{"a.csv", "a\nhush\xff\n", "not UTF-8 text; save it as UTF-8"},
		{"a.json", "", "line 1: not valid JSON"},
		{"a.json", "[{\"a\": 1},\n{\"a\": hush}]", "line 2: not valid JSON"},
		{"a.json", "[{\"a\": 1}]\nhush", "line 2: not valid JSON"},
		{"a.json", `{"a": "hush"}`, "not a list of objects"},
		{"a.json", `[]`, "no rows"},
		{"a.json", `[{"a": 1}, "hush"]`, "row 2 is not an object"},
		{"a.json", `[{"a": 1}, {"b": 1, "hush!": 2}]`, "row 2: name 2 is not one a variable can have"},
		{"a.json", `[{"hush": 1, "b": 1, "hush": null}]`, "row 1: name 3 is the same as an earlier one"},
	} {
		path := dataFile(t, tt.name, tt.text)
		_, err := engine.ReadData(path)
		require.EqualError(t, err, path+": "+tt.want, tt.text)
	}
	missing := filepath.Join(t.TempDir(), "a.csv")
	_, err := engine.ReadData(missing)
	require.EqualError(t, err, missing+": no such file or directory")
	dir := filepath.Join(t.TempDir(), "d.csv")
	require.NoError(t, os.Mkdir(dir, 0o700))
	_, err = engine.ReadData(dir)
	require.EqualError(t, err, dir+": is a directory")
	_, err = engine.ReadData(dataFile(t, "a.csv", "a\n"+strings.Repeat("x", engine.MaxDataFile)))
	require.ErrorContains(t, err, "larger than 10 MiB")
	_, err = engine.ReadData(dataFile(t, "a.csv", "a\n"+strings.Repeat("x", engine.MaxDataFile-2)))
	require.NoError(t, err)
}
