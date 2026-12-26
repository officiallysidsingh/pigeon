package core

// Subject is what a check looks at, or where a capture takes its value from.
type Subject string

// The subjects. A capture takes its value from a header, a trailer, the
// body or a message.
const (
	SubjectStatus   Subject = "status"
	SubjectHeader   Subject = "header"
	SubjectTrailer  Subject = "trailer"
	SubjectBody     Subject = "body"
	SubjectMessage  Subject = "message"
	SubjectDuration Subject = "duration"
	SubjectSize     Subject = "size"
	SubjectMessages Subject = "messages" // how many messages were received
)

// Condition is what must be true of a subject.
type Condition string

// The conditions.
const (
	CondEquals      Condition = "equals"
	CondNotEquals   Condition = "not_equals"
	CondContains    Condition = "contains"
	CondMatches     Condition = "matches"
	CondExists      Condition = "exists"
	CondNotExists   Condition = "not_exists"
	CondOneOf       Condition = "one_of"
	CondLessThan    Condition = "less_than"
	CondGreaterThan Condition = "greater_than"
	CondLength      Condition = "length"
	CondType        Condition = "type"
)

// TakesValue reports whether the condition compares with a value.
func (c Condition) TakesValue() bool { return c != CondExists && c != CondNotExists }

// TextOnly reports whether the condition's value is always text, never
// read as JSON: [0-9] is a pattern and not a list.
func (c Condition) TextOnly() bool { return c == CondMatches || c == CondType }

// Which says which of the messages received a check or a capture is about.
type Which string

// The messages. An empty Which is the first.
const (
	WhichFirst Which = "first"
	WhichLast  Which = "last"
	WhichAny   Which = "any"
	WhichEvery Which = "every"
)

// Check is one thing a right response looks like.
type Check struct {
	Subject Subject `json:"subject"`
	// Where is the name of a header or a trailer, or the JSON path of a
	// value in the body, whose whole text an empty path means, or in a
	// message.
	Where     string    `json:"where,omitempty"`
	Which     Which     `json:"which,omitempty"` // messages only
	Condition Condition `json:"condition"`
	// Value is what to compare with, as typed: JSON when it is JSON, and
	// text otherwise. An empty one is not finished; the empty text is "".
	Value   string `json:"value,omitempty"`
	Enabled bool   `json:"enabled"`
	// AsText is set by Resolve when Value held a variable. Variables hold
	// text, so the value is then compared as text: 42 is 42 and "42".
	AsText bool `json:"as_text,omitempty"`
}

// Capture keeps a value of the response as a variable.
type Capture struct {
	Name    string  `json:"name"`
	From    Subject `json:"from"`
	Where   string  `json:"where,omitempty"` // as in Check
	Which   Which   `json:"which,omitempty"` // first or last, messages only
	Secret  bool    `json:"secret,omitempty"`
	Enabled bool    `json:"enabled"`
}

func mapChecks(in []Check, f func(string) string) []Check {
	return mapSlice(in, func(c Check) Check {
		c.Where, c.Value = f(c.Where), mapValue(c, f)
		return c
	})
}

func mapCaptures(in []Capture, f func(string) string) []Capture {
	return mapSlice(in, func(c Capture) Capture { c.Where = f(c.Where); return c })
}

// mapValue is the value of c with f applied to every text and number in
// it, not to how JSON writes them, so that a quote in what f returns
// breaks nothing. A value f does not change is returned as it is written.
func mapValue(c Check, f func(string) string) string {
	if c.Value == "" || c.Condition.TextOnly() {
		return f(c.Value)
	}
	v, changed := mapLiteral(readLiteral(c.Value), f)
	switch text, isText := v.(string); {
	case !changed:
		return c.Value
	case isText:
		return LiteralOf(text)
	}
	return compactJSON(v)
}

// activeChecks are the checks and captures of r that are on, as sending it
// needs them, with the checks marked whose value holds a variable and the
// captures that take a secret.
func activeChecks(r Request, s Scope) (checks []Check, captures []Capture) {
	for _, c := range r.Expect {
		if c.Enabled {
			c.AsText = len(References(c.Value)) > 0
			checks = append(checks, c)
		}
	}
	for _, c := range r.Capture {
		if c.Enabled {
			c.Secret = isSecretCapture(c, s)
			captures = append(captures, c)
		}
	}
	return checks, captures
}
