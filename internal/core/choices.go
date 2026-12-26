package core

import (
	"slices"
	"strings"
)

// Look is a subject as a list offers it. Which is set for a message only.
type Look struct {
	Subject Subject
	Which   Which
}

// String is the subject in words: time, message count, last message.
func (l Look) String() string { return place(l.Subject, l.Which, "") }

// Place is what the place of a check or a capture is.
type Place int

// The places.
const (
	PlaceNone Place = iota // the subject is one value
	PlaceName              // the name of a header or a trailer
	PlacePath              // a JSON path
)

// Place is what kind of place the subject has.
func (s Subject) Place() Place {
	switch s {
	case SubjectHeader, SubjectTrailer:
		return PlaceName
	case SubjectBody, SubjectMessage:
		return PlacePath
	}
	return PlaceNone
}

// Subjects are what a check of a request of kind k can look at.
func Subjects(k Kind) []Look {
	if k == KindGRPC {
		return []Look{{Subject: SubjectStatus}, {Subject: SubjectHeader}, {Subject: SubjectTrailer}, {SubjectMessage, WhichFirst},
			{SubjectMessage, WhichLast}, {SubjectMessage, WhichAny}, {SubjectMessage, WhichEvery}, {Subject: SubjectDuration}, {Subject: SubjectMessages}}
	}
	return []Look{{Subject: SubjectStatus}, {Subject: SubjectHeader}, {Subject: SubjectBody}, {Subject: SubjectDuration}, {Subject: SubjectSize}}
}

// Sources are where a capture of a request of kind k can take its value
// from.
func Sources(k Kind) []Look {
	if k == KindGRPC {
		return []Look{{SubjectMessage, WhichFirst}, {SubjectMessage, WhichLast}, {Subject: SubjectHeader}, {Subject: SubjectTrailer}}
	}
	return []Look{{Subject: SubjectBody}, {Subject: SubjectHeader}}
}

// allConditions are the conditions, in the order a list offers them.
var allConditions = []Condition{CondEquals, CondNotEquals, CondContains, CondMatches, CondExists, CondNotExists, CondOneOf,
	CondLessThan, CondGreaterThan, CondLength, CondType}

// Conditions are the conditions that work on the subject.
func Conditions(s Subject) []Condition {
	return slices.DeleteFunc(slices.Clone(allConditions), func(c Condition) bool { return !c.worksOn(s) })
}

// worksOn reports whether the condition makes sense for the subject: a time
// or a size only takes some.
func (c Condition) worksOn(s Subject) bool {
	return (s != SubjectDuration && s != SubjectSize) || slices.Contains(measured, c)
}

// Words are the condition as a reader is told of it: does not equal.
func (c Condition) Words() string {
	switch c {
	case CondNotEquals:
		return "does not equal"
	case CondNotExists:
		return "does not exist"
	}
	return strings.ReplaceAll(string(c), "_", " ")
}
