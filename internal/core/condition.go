package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"regexp/syntax"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// found is what the subject of a check turned out to be. With problem set
// it could not be looked at, which no condition passes, not even that
// there is nothing.
type found struct {
	value   any // as decodeJSON reads it
	ok      bool
	text    string // how to show it, when not as JSON
	exact   string // how to show it when the condition fails, when not as text
	problem string
}

// judge is a check made ready: its path, pattern and value read once, for
// however many values it is asked about. With problem set it cannot work.
type judge struct {
	Check
	problem string
	path    jsonPath
	pattern *regexp.Regexp
	want    any
	asText  bool // compare as text, whatever the types
}

// typeNames are the values the condition type takes.
var typeNames = []string{"string", "number", "boolean", "object", "array", "null"}

// typeName is which of typeNames v is.
func typeName(v any) string {
	switch v.(type) {
	case string:
		return "string"
	case json.Number:
		return "number"
	case bool:
		return "boolean"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	}
	return "null"
}

// words is a condition as a reason names it.
func (c Condition) words() string { return strings.ReplaceAll(string(c), "_", " ") }

// Problem is why the check cannot work on a request of kind k, whatever the
// response, or "" when it can. A check with a problem fails.
func (c Check) Problem(k Kind) string { return newJudge(c, k).problem }

func newJudge(c Check, k Kind) judge {
	j := judge{Check: c, asText: c.AsText || c.textSubject(k)}
	for _, step := range []func(Kind) error{j.readSubject, j.readCondition, j.readValue} {
		if err := step(k); err != nil {
			j.problem = err.Error()
			break
		}
	}
	return j
}

// textSubject reports whether the subject of c is always a text.
func (c Check) textSubject(k Kind) bool {
	switch c.Subject {
	case SubjectHeader, SubjectTrailer:
		return true
	case SubjectBody:
		return c.Where == ""
	case SubjectStatus:
		return k == KindGRPC
	}
	return false
}

// subjectKinds are the kinds of request each subject is for; "" is both.
var subjectKinds = map[Subject]Kind{SubjectStatus: "", SubjectHeader: "", SubjectDuration: "", SubjectBody: KindREST, SubjectSize: KindREST,
	SubjectTrailer: KindGRPC, SubjectMessage: KindGRPC, SubjectMessages: KindGRPC}

func (j *judge) readSubject(k Kind) error {
	only, known := subjectKinds[j.Subject]
	switch {
	case !known:
		return fmt.Errorf("unknown subject %q", j.Subject)
	case only != "" && only != k:
		return fmt.Errorf("%s works on %s requests only", j.Subject, map[Kind]string{KindREST: "REST", KindGRPC: "gRPC"}[only])
	}
	return j.readWhere()
}

func (j *judge) readWhere() error {
	switch j.Subject {
	case SubjectHeader, SubjectTrailer:
		if j.Where == "" {
			return fmt.Errorf("no %s name", j.Subject)
		}
	case SubjectBody, SubjectMessage:
		if j.Where != "" {
			return j.readPath()
		}
		if j.Subject == SubjectMessage {
			return errors.New("no path")
		}
	}
	return nil
}

func (j *judge) readPath() error {
	var err error
	if j.path, err = parsePath(j.Where); err != nil {
		return fmt.Errorf("bad path: %w", err)
	}
	return nil
}

// measured are the conditions that work on a time or a size.
var measured = []Condition{CondEquals, CondNotEquals, CondExists, CondNotExists, CondOneOf, CondLessThan, CondGreaterThan}

func (j *judge) readCondition(Kind) error {
	switch {
	case conditions[j.Condition] == nil:
		return fmt.Errorf("unknown condition %q", j.Condition)
	case j.unit() != nil && !slices.Contains(measured, j.Condition):
		return fmt.Errorf("%s does not work on %s", j.Condition.words(), j.Subject)
	case j.Condition.TakesValue() && j.Value == "":
		return errors.New("no value")
	}
	return nil
}

// readValue reads the value the condition compares with.
func (j *judge) readValue(k Kind) error {
	j.want = readLiteral(j.Value)
	switch j.Condition {
	case CondMatches:
		return j.readPattern()
	case CondType:
		if !slices.Contains(typeNames, j.Value) {
			return errors.New("type is string, number, boolean, object, array or null")
		}
	case CondOneOf:
		return j.readList()
	case CondLessThan, CondGreaterThan, CondLength:
		if j.unit() == nil {
			return j.readNumber()
		}
		return j.measure(&j.want)
	default:
		if _, isText := j.want.(string); !isText && j.textSubject(k) {
			j.want = strings.TrimSpace(j.Value) // to the letter, as the text is
		}
		return j.measure(&j.want)
	}
	return nil
}

func (j *judge) readList() error {
	list, ok := j.want.([]any)
	if !ok {
		return errors.New("one of needs a list, as in [200, 201]")
	}
	for i := range list {
		if err := j.measure(&list[i]); err != nil {
			return err
		}
	}
	return nil
}

func (j *judge) readPattern() error {
	var err error
	if j.pattern, err = regexp.Compile(j.Value); err != nil {
		var s *syntax.Error
		errors.As(err, &s) // Compile returns no other
		return fmt.Errorf("bad pattern: %s: `%s`", s.Code, s.Expr)
	}
	return nil
}

// readNumber requires the value to be a number. A variable holds text, so
// one is read from it.
func (j *judge) readNumber() error {
	if s, ok := j.want.(string); ok && j.AsText {
		j.want = readLiteral(s)
	}
	if _, ok := j.want.(json.Number); !ok {
		return fmt.Errorf("%s needs a number", j.Condition.words())
	}
	return nil
}

// unit is how a value of the subject is written, for a time or a size, and
// nil for the others.
func (j *judge) unit() func(string) (int64, error) {
	switch j.Subject {
	case SubjectDuration:
		return parseTime
	case SubjectSize:
		return ParseSize
	}
	return nil
}

func parseTime(s string) (int64, error) {
	d, err := time.ParseDuration(strings.TrimSpace(s))
	if err != nil || d < 0 {
		return 0, errors.New("write a time as 500ms or 2s")
	}
	return int64(d), nil
}

// measure turns v from what a time or a size is written as into a number,
// and leaves the value of any other subject alone.
func (j *judge) measure(v *any) error {
	unit := j.unit()
	if unit == nil || !j.Condition.TakesValue() {
		return nil
	}
	n, err := unit(plainText(*v))
	*v = wholeNumber(n)
	return err
}

func wholeNumber(n int64) json.Number { return json.Number(strconv.FormatInt(n, 10)) }

// verdict is whether what was found passes, and if not, why.
func (j *judge) verdict(f found) (pass bool, reason string) {
	switch {
	case j.problem != "":
		return false, j.problem
	case f.problem != "":
		return false, f.problem
	case j.Condition == CondNotExists && !f.ok:
		return true, ""
	case !f.ok:
		return false, "nothing found"
	}
	if pass, reason = conditions[j.Condition](j, f); pass {
		return true, ""
	}
	return false, reason
}

// conditions decide on something that was found. The reason is why it does
// not pass.
var conditions = map[Condition]func(j *judge, f found) (pass bool, reason string){
	CondEquals:    equals,
	CondNotEquals: func(j *judge, f found) (bool, string) { return !j.same(f.value, j.want), "got " + f.show() },
	CondContains:  contains,
	CondMatches:   matches,
	CondExists:    func(*judge, found) (bool, string) { return true, "" },
	CondNotExists: func(_ *judge, f found) (bool, string) { return false, "got " + f.show() },
	CondOneOf:     oneOf,
	CondLessThan:  func(j *judge, f found) (bool, string) { return j.compare(f, -1) },
	CondGreaterThan: func(j *judge, f found) (bool, string) {
		return j.compare(f, 1)
	},
	CondLength: length,
	CondType: func(j *judge, f found) (bool, string) {
		return typeName(f.value) == j.Value, "got " + typeName(f.value)
	},
}

// show is the value found as a reason shows it.
func (f found) show() string {
	if f.exact != "" {
		return f.exact
	}
	return compactJSON(f.value)
}

// kinds are the names a reader has for the types of values; null needs none.
var kinds = map[string]string{"string": " (text)", "number": " (number)", "boolean": " (boolean)", "object": " (object)", "array": " (list)"}

// typed is the value found with its type.
func (f found) typed() string { return f.show() + kinds[typeName(f.value)] }

// same reports whether a and b are the same value or, when they are
// compared as text, are written the same.
func (j *judge) same(a, b any) bool {
	return sameValue(a, b) || j.asText && sameValue(asTexts(a), asTexts(b))
}

// asTexts is v with every value in it as a text.
func asTexts(v any) any {
	switch v := v.(type) {
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = asTexts(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			out[k] = asTexts(item)
		}
		return out
	}
	return plainText(v)
}

func equals(j *judge, f found) (bool, string) {
	if j.same(f.value, j.want) {
		return true, ""
	}
	want, got := found{value: j.want}, f
	switch {
	case j.unit() != nil:
		return false, "expected " + plainText(readLiteral(j.Value)) + ", got " + got.show()
	case j.asText:
		return false, "expected " + compactJSON(plainText(j.want)) + ", got " + got.show()
	case typeName(want.value) != typeName(got.value):
		return false, "expected " + want.typed() + ", got " + got.typed()
	}
	return false, "expected " + want.show() + ", got " + got.show()
}

func contains(j *judge, f found) (bool, string) {
	switch v := f.value.(type) {
	case string:
		return strings.Contains(v, plainText(j.want)), f.show() + " does not contain it"
	case []any:
		return slices.ContainsFunc(v, func(item any) bool { return j.same(item, j.want) }), f.show() + " does not contain it"
	}
	return false, "contains works on text and lists, got " + f.typed()
}

func matches(j *judge, f found) (bool, string) {
	s, ok := f.value.(string)
	if !ok {
		return false, "matches works on text, got " + f.typed()
	}
	return j.pattern.MatchString(s), f.show() + " does not match"
}

func oneOf(j *judge, f found) (bool, string) {
	list, _ := j.want.([]any) // readValue saw to it
	return slices.ContainsFunc(list, func(item any) bool { return j.same(f.value, item) }), "got " + f.show()
}

// compare reports whether the number found is on the side of the value:
// -1 for less and 1 for more.
func (j *judge) compare(f found, side int) (bool, string) {
	n, ok := f.value.(json.Number)
	if !ok {
		return false, j.Condition.words() + " works on numbers, got " + f.typed()
	}
	want, _ := j.want.(json.Number) // readValue saw to it
	return compareNumbers(n, want) == side, "got " + f.show()
}

func length(j *judge, f found) (bool, string) {
	n := 0
	switch v := f.value.(type) {
	case string:
		n = utf8.RuneCountInString(v)
	case []any:
		n = len(v)
	case map[string]any:
		n = len(v)
	default:
		return false, "length works on text, lists and objects, got " + f.typed()
	}
	return sameValue(wholeNumber(int64(n)), j.want), fmt.Sprintf("the length is %d", n)
}
