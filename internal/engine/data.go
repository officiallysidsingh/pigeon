package engine

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// MaxDataFile is the largest data file that is read.
const MaxDataFile = 10 << 20

// Row is the values one row of a data file gives to variables. One is
// secret when its name is one a secret is usually sent under; the
// environment and the collection can mark others (see core.Scope).
type Row []core.Variable

// ReadData reads all of the data file at path, whose extension says what it
// is: a .csv file, whose first line names the variables, or a .json file
// with a list of objects. There is at least one row. An error starts with
// path and says where the problem is. It repeats nothing the file holds,
// names included: the first line of a file without names is a row of
// values.
func ReadData(path string) ([]Row, error) {
	rows, err := readData(path)
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		err = pathErr.Err
	}
	if err == nil && len(rows) == 0 {
		err = errors.New("no rows")
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return rows, nil
}

func readData(path string) ([]Row, error) {
	parse := map[string]func([]byte) ([]Row, error){".csv": parseCSV, ".json": parseJSON}[strings.ToLower(filepath.Ext(path))]
	if parse == nil {
		return nil, errors.New("use a .csv or .json file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxDataFile+1))
	switch {
	case err != nil:
		return nil, err
	case len(data) > MaxDataFile:
		return nil, errors.New("larger than 10 MiB")
	case !utf8.Valid(data):
		return nil, errors.New("not UTF-8 text; save it as UTF-8")
	}
	return parse(bytes.TrimPrefix(data, []byte("\ufeff")))
}

func parseCSV(data []byte) ([]Row, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1 // counted below, for an error that says more
	var names []string
	var rows []Row
	for {
		cells, err := r.Read()
		var bad *csv.ParseError
		switch {
		case errors.Is(err, io.EOF):
			return rows, nil
		case errors.As(err, &bad):
			return nil, fmt.Errorf("line %d: a quote is missing or out of place", bad.StartLine)
		}
		line, _ := r.FieldPos(0)
		if names == nil {
			if n, problem := badName(cells); problem != "" {
				return nil, fmt.Errorf("line %d: column %d %s", line, n, map[string]string{
					invalidName: "is not a name a variable can have", repeatedName: "has the same name as an earlier one"}[problem])
			}
			names = cells
			continue
		}
		if len(cells) != len(names) {
			return nil, fmt.Errorf("line %d has %s, not %d", line, cellCount(len(cells)), len(names))
		}
		row := make(Row, len(cells))
		for i, cell := range cells {
			row[i] = rowValue(names[i], cell)
		}
		rows = append(rows, row)
	}
}

func cellCount(n int) string {
	if n == 1 {
		return "1 cell"
	}
	return fmt.Sprintf("%d cells", n)
}

// The problems badName finds.
const (
	invalidName  = "invalid"
	repeatedName = "repeated"
)

// badName finds the first of names, counted from 1, that no variable can
// have or that came before. The problem is "" when there is none.
func badName(names []string) (n int, problem string) {
	seen := map[string]bool{}
	for i, name := range names {
		switch {
		case !core.ValidVariableName(name):
			return i + 1, invalidName
		case seen[name]:
			return i + 1, repeatedName
		}
		seen[name] = true
	}
	return 0, ""
}

func rowValue(name, value string) core.Variable {
	return core.Variable{Name: name, Value: value, Secret: core.IsSecretName(name)}
}

func parseJSON(data []byte) ([]Row, error) {
	var list json.RawMessage
	var bad *json.SyntaxError
	if err := json.Unmarshal(data, &list); errors.As(err, &bad) {
		before := data[:max(0, min(int(bad.Offset)-1, len(data)))]
		return nil, fmt.Errorf("line %d: not valid JSON", 1+bytes.Count(before, []byte("\n")))
	}
	var objects []json.RawMessage
	if list[0] != '[' {
		return nil, errors.New("not a list of objects")
	}
	_ = json.Unmarshal(list, &objects) // a valid list
	var rows []Row
	for i, object := range objects {
		if object[0] != '{' {
			return nil, fmt.Errorf("row %d is not an object", i+1)
		}
		row, err := jsonRow(object)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", i+1, err)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// jsonRow is the values of object, which is valid JSON. It is read piece by
// piece, since a map would hide a name given twice.
func jsonRow(object []byte) (Row, error) {
	d := json.NewDecoder(bytes.NewReader(object))
	_, _ = d.Token() // the {
	var names []string
	var row Row
	for d.More() {
		name, _ := d.Token()
		var value json.RawMessage
		_ = d.Decode(&value)
		names = append(names, name.(string))
		if value[0] != 'n' { // null gives no value
			row = append(row, rowValue(name.(string), jsonText(value)))
		}
	}
	switch n, problem := badName(names); problem {
	case invalidName:
		return nil, fmt.Errorf("name %d is not one a variable can have", n)
	case repeatedName:
		return nil, fmt.Errorf("name %d is the same as an earlier one", n)
	}
	return row, nil
}

// jsonText is a text without its quotes, and any other value as it is
// written, without the spaces between its parts.
func jsonText(value []byte) string {
	if value[0] == '"' {
		var s string
		_ = json.Unmarshal(value, &s)
		return s
	}
	var b bytes.Buffer
	_ = json.Compact(&b, value)
	return b.String()
}
