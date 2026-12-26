package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// The entries of expect and capture are read from and written to YAML nodes
// rather than structures: which fields an entry may have depends on what it
// checks, a value keeps the type it is written with, and an error names the
// entry. No error repeats a value, which may be a secret.

// unfinished is the field that holds the condition of a check with no value
// yet. An empty value would be read back as the empty text, which is a value.
const unfinished = "unfinished"

// whereField is the field that holds a subject's Where, for those that have
// one in a check.
var whereField = map[core.Subject]string{core.SubjectHeader: "name", core.SubjectTrailer: "name",
	core.SubjectBody: "path", core.SubjectMessage: "path"}

// captureField is whereField for a capture.
var captureField = map[core.Subject]string{core.SubjectHeader: "header", core.SubjectTrailer: "trailer",
	core.SubjectBody: "path", core.SubjectMessage: "path"}

var subjects = []core.Subject{core.SubjectStatus, core.SubjectHeader, core.SubjectTrailer, core.SubjectBody,
	core.SubjectMessage, core.SubjectDuration, core.SubjectSize, core.SubjectMessages}

// valueConditions are the conditions that take a value.
var valueConditions = []core.Condition{core.CondEquals, core.CondNotEquals, core.CondContains, core.CondMatches,
	core.CondOneOf, core.CondLessThan, core.CondGreaterThan, core.CondLength, core.CondType}

// readEntries reads each entry of the list called list with read.
func readEntries[T any](list string, nodes []yaml.Node, read func(*yaml.Node) (T, error)) ([]T, error) {
	var out []T
	for i := range nodes {
		err := noAliases(&nodes[i])
		var v T
		if err == nil {
			v, err = read(&nodes[i])
		}
		if err != nil {
			return nil, fmt.Errorf("%s, entry %d: %w", list, i+1, err)
		}
		out = append(out, v)
	}
	return out, nil
}

func noAliases(n *yaml.Node) error {
	if n.Kind == yaml.AliasNode {
		return errors.New("aliases cannot be used here")
	}
	for _, c := range n.Content {
		if err := noAliases(c); err != nil {
			return err
		}
	}
	return nil
}

// field is one field of a mapping.
type field struct {
	name  string
	value *yaml.Node
}

// fieldsOf are the fields of the mapping n, in order.
func fieldsOf(n *yaml.Node) ([]field, error) {
	var out []field
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i]
		if k.Kind != yaml.ScalarNode {
			return nil, errors.New("has a field whose name is not text")
		}
		if slices.ContainsFunc(out, func(f field) bool { return f.name == k.Value }) {
			return nil, fmt.Errorf("%q is given twice", k.Value)
		}
		out = append(out, field{k.Value, n.Content[i+1]})
	}
	return out, nil
}

func (f field) text(to *string) error {
	if f.value.Kind != yaml.ScalarNode {
		return fmt.Errorf("%s must be text", f.name)
	}
	*to = f.value.Value
	return nil
}

func (f field) flag(to *bool) error {
	if f.value.ShortTag() != "!!bool" || f.value.Decode(to) != nil {
		return fmt.Errorf("%s must be true or false", f.name)
	}
	return nil
}

// which reads one of allowed, which the error lists as the text list does.
func (f field) which(to *core.Which, list string, allowed ...core.Which) error {
	w := core.Which(f.value.Value)
	if !slices.Contains(allowed, w) {
		return fmt.Errorf("which must be %s", list)
	}
	*to = w
	return nil
}

func checkFromNode(n *yaml.Node) (core.Check, error) {
	c := core.Check{Enabled: true}
	if n.Kind != yaml.MappingNode {
		return c, errors.New("must be a mapping, as in {status: 200}")
	}
	fields, err := fieldsOf(n)
	if err != nil {
		return c, err
	}
	for _, f := range fields {
		switch s := core.Subject(f.name); {
		case f.name == "enabled":
			err = f.flag(&c.Enabled)
		case !slices.Contains(subjects, s):
			err = fmt.Errorf("unknown subject %q", f.name)
		case c.Subject != "":
			err = fmt.Errorf("has two subjects, %s and %s", c.Subject, s)
		default:
			c.Subject = s
			err = readSubject(&c, f.value)
		}
		if err != nil {
			return c, err
		}
	}
	if c.Subject == "" {
		return c, errors.New("has no subject, as in {status: 200}")
	}
	return c, nil
}

// readSubject reads what follows the subject of c: its condition, and where
// to look. A status may be followed by the value it equals.
func readSubject(c *core.Check, n *yaml.Node) error {
	switch {
	case n.Kind == yaml.MappingNode:
	case c.Subject != core.SubjectStatus:
		return fmt.Errorf("%s takes a condition, as in {contains: text}", c.Subject)
	case n.Kind != yaml.ScalarNode:
		return errors.New("status takes a value or a condition")
	default:
		return readCondition(c, field{string(core.CondEquals), n})
	}
	fields, err := fieldsOf(n)
	if err != nil {
		return err
	}
	for _, f := range fields {
		if err := readSubjectField(c, f); err != nil {
			return err
		}
	}
	if c.Condition == "" {
		return errors.New("has no condition, as in {equals: 1}")
	}
	return nil
}

func readSubjectField(c *core.Check, f field) error {
	switch {
	case f.name == whereField[c.Subject]:
		return f.text(&c.Where)
	case f.name == "which" && c.Subject == core.SubjectMessage:
		return f.which(&c.Which, "first, last, any or every", core.WhichFirst, core.WhichLast, core.WhichAny, core.WhichEvery)
	}
	return readCondition(c, f)
}

// readCondition reads the condition f is, with its value.
func readCondition(c *core.Check, f field) error {
	cond, value, err := conditionOf(f)
	switch {
	case err != nil:
		return err
	case c.Condition != "":
		return fmt.Errorf("has two conditions, %s and %s", c.Condition, cond)
	}
	c.Condition, c.Value = cond, value
	return nil
}

func conditionOf(f field) (cond core.Condition, value string, err error) {
	cond = core.Condition(f.name)
	switch {
	case f.name == unfinished:
		cond = core.Condition(f.value.Value)
		if !slices.Contains(valueConditions, cond) {
			err = errors.New("unfinished must name a condition")
		}
	case cond == core.CondExists:
		var there bool
		if err = f.flag(&there); !there {
			cond = core.CondNotExists
		}
	case !slices.Contains(valueConditions, cond):
		err = fmt.Errorf("unknown condition %q", f.name)
	case isNull(f.value) && f.value.Value == "": // nothing after the colon
	case cond.TextOnly():
		err = f.text(&value)
	default:
		value, err = literalFromNode(f.value)
	}
	return cond, value, err
}

func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null" }

// literalFromNode is the value of n as core.Check holds it: a text as it is
// where that is not taken for anything else, and JSON otherwise.
func literalFromNode(n *yaml.Node) (string, error) {
	if n.Kind == yaml.ScalarNode && isText(n) {
		return core.LiteralOf(n.Value), nil
	}
	return jsonFromNode(n)
}

// isText reports whether the scalar n is a text. A date is one.
func isText(n *yaml.Node) bool {
	return !slices.Contains([]string{"!!int", "!!float", "!!bool", "!!null"}, n.ShortTag())
}

// jsonFromNode writes n as JSON, its names in their order.
func jsonFromNode(n *yaml.Node) (string, error) {
	switch n.Kind {
	case yaml.SequenceNode:
		items := make([]string, len(n.Content))
		for i, c := range n.Content {
			var err error
			if items[i], err = jsonFromNode(c); err != nil {
				return "", err
			}
		}
		return "[" + strings.Join(items, ",") + "]", nil
	case yaml.MappingNode:
		fields, err := fieldsOf(n)
		if err != nil {
			return "", err
		}
		items := make([]string, len(fields))
		for i, f := range fields {
			v, err := jsonFromNode(f.value)
			if err != nil {
				return "", err
			}
			items[i] = core.QuoteJSON(f.name) + ":" + v
		}
		return "{" + strings.Join(items, ",") + "}", nil
	}
	return jsonScalar(n)
}

func jsonScalar(n *yaml.Node) (string, error) {
	switch {
	case isText(n):
		return core.QuoteJSON(n.Value), nil
	case isNull(n):
		return "null", nil
	case n.ShortTag() == "!!bool":
		return strings.ToLower(n.Value), nil
	case !json.Valid([]byte(n.Value)):
		return "", errors.New("numbers are written as JSON writes them, as in 16, 0.5 or 1000")
	}
	return n.Value, nil
}

func captureFromNode(n *yaml.Node) (core.Capture, error) {
	c := core.Capture{Enabled: true}
	if n.Kind != yaml.MappingNode {
		return c, errors.New("must be a mapping, as in {name: id, from: body, path: $.id}")
	}
	fields, err := fieldsOf(n)
	if err != nil {
		return c, err
	}
	if i := slices.IndexFunc(fields, func(f field) bool { return f.name == "from" }); i >= 0 {
		c.From = core.Subject(fields[i].value.Value)
	}
	if captureField[c.From] == "" {
		return c, errors.New("from must be body, header, trailer or message")
	}
	for _, f := range fields {
		if err := readCaptureField(&c, f); err != nil {
			return c, err
		}
	}
	return c, nil
}

func readCaptureField(c *core.Capture, f field) error {
	switch {
	case f.name == "from": // read first
		return nil
	case f.name == "name":
		return f.text(&c.Name)
	case f.name == captureField[c.From]:
		return f.text(&c.Where)
	case f.name == "which" && c.From == core.SubjectMessage:
		return f.which(&c.Which, "first or last", core.WhichFirst, core.WhichLast)
	case f.name == "secret":
		return f.flag(&c.Secret)
	case f.name == "enabled":
		return f.flag(&c.Enabled)
	}
	return fmt.Errorf("unknown field %q", f.name)
}

// checkToNode writes c on one line. A status that equals a value is written
// in short, as {status: 201}.
func checkToNode(c core.Check) yaml.Node {
	name, value := string(c.Condition), literalToNode(c)
	switch {
	case !c.Condition.TakesValue():
		name, value = string(core.CondExists), boolNode(c.Condition == core.CondExists)
	case c.Value == "":
		name, value = unfinished, textNode(name)
	}
	spec := flowMap()
	if c.Where != "" {
		add(spec, whereField[c.Subject], textNode(c.Where))
	}
	if c.Which != "" {
		add(spec, "which", textNode(string(c.Which)))
	}
	add(spec, name, value)
	if c.Subject == core.SubjectStatus && name == string(core.CondEquals) && value.Kind == yaml.ScalarNode {
		spec = value
	}
	entry := flowMap()
	add(entry, string(c.Subject), spec)
	if !c.Enabled {
		add(entry, "enabled", boolNode(false))
	}
	return *entry
}

func captureToNode(c core.Capture) yaml.Node {
	n := flowMap()
	add(n, "name", textNode(c.Name))
	add(n, "from", textNode(string(c.From)))
	if c.Where != "" {
		add(n, captureField[c.From], textNode(c.Where))
	}
	if c.Which != "" {
		add(n, "which", textNode(string(c.Which)))
	}
	if c.Secret {
		add(n, "secret", boolNode(true))
	}
	if !c.Enabled {
		add(n, "enabled", boolNode(false))
	}
	return *n
}

func flowMap() *yaml.Node { return &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle} }

func add(m *yaml.Node, name string, value *yaml.Node) {
	m.Content = append(m.Content, textNode(name), value)
}

func scalar(tag, value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value}
}

// textNode is s as a text, which is quoted when it would be read as
// anything else.
func textNode(s string) *yaml.Node { return scalar("!!str", strings.ToValidUTF8(s, "\uFFFD")) }

func boolNode(b bool) *yaml.Node { return scalar("!!bool", fmt.Sprint(b)) }

// literalToNode is the value of c, as the type it stands for.
func literalToNode(c core.Check) *yaml.Node {
	if c.Condition.TextOnly() || !json.Valid([]byte(c.Value)) {
		return textNode(c.Value)
	}
	dec := json.NewDecoder(strings.NewReader(c.Value))
	dec.UseNumber()
	return nodeFromJSON(dec)
}

// nodeFromJSON is the next value of dec, which holds valid JSON, its names
// in their order.
func nodeFromJSON(dec *json.Decoder) *yaml.Node {
	tok, _ := dec.Token() // the JSON is valid
	switch v := tok.(type) {
	case json.Delim:
		n := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		if v == '{' {
			n.Kind = yaml.MappingNode
		}
		for dec.More() {
			n.Content = append(n.Content, nodeFromJSON(dec))
		}
		_, _ = dec.Token() // the closing bracket
		return n
	case json.Number:
		if strings.ContainsAny(v.String(), ".eE") {
			return scalar("!!float", v.String())
		}
		return scalar("!!int", v.String())
	case bool:
		return boolNode(v)
	case string:
		return textNode(v)
	}
	return scalar("!!null", "null")
}
