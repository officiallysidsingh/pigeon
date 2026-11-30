package core

import (
	"regexp"
	"strings"
)

// reference matches {{name}}, with optional spaces inside the braces.
var reference = regexp.MustCompile(`\{\{ *(` + namePattern + `) *\}\}`)

// namePattern is what a variable's name may be.
const namePattern = `[A-Za-z_][A-Za-z0-9_.-]*`

// MissingVariablesError means a request used variables that have no value.
type MissingVariablesError struct {
	Names []string // sorted, de-duplicated
}

// Error names every missing variable.
func (e *MissingVariablesError) Error() string {
	return "missing variables: " + strings.Join(e.Names, ", ")
}

// Scope is the set of values a {{variable}} can be looked up in. Lookup order:
// overrides, then the environment, then the collection's variables.
type Scope struct {
	overrides map[string]string
	layers    []map[string]Variable
}

// NewScope builds a scope. env may be nil. The arguments are copied, so later
// changes to them do not affect the scope. Within one layer the first
// variable of a name wins. Override values are never secret.
func NewScope(overrides map[string]string, env *Environment, collection []Variable) Scope {
	s := Scope{overrides: make(map[string]string, len(overrides))}
	for k, v := range overrides {
		s.overrides[k] = v
	}
	if env != nil {
		s.layers = append(s.layers, index(env.Variables))
	}
	s.layers = append(s.layers, index(collection))
	return s
}

func index(vars []Variable) map[string]Variable {
	m := make(map[string]Variable, len(vars))
	for _, v := range vars {
		if _, dup := m[v.Name]; !dup {
			m[v.Name] = v
		}
	}
	return m
}

func (s Scope) lookup(name string) (Variable, bool) {
	if v, ok := s.overrides[name]; ok {
		return Variable{Name: name, Value: v}, true
	}
	for _, layer := range s.layers {
		if v, ok := layer[name]; ok {
			return v, true
		}
	}
	return Variable{}, false
}

// Expand replaces every {{name}} in in with its value. A reference with no
// value is left as written and its name is returned in missing. secrets holds
// the value of each secret variable that was substituted. Both are
// de-duplicated, in first-seen order. Substituted values are not expanded
// again.
func (s Scope) Expand(in string) (out string, missing []string, secrets []string) {
	out = reference.ReplaceAllStringFunc(in, func(ref string) string {
		name := reference.FindStringSubmatch(ref)[1]
		v, ok := s.lookup(name)
		if !ok {
			missing = appendOnce(missing, name)
			return ref
		}
		if v.Secret {
			secrets = appendOnce(secrets, v.Value)
		}
		return v.Value
	})
	return out, missing, secrets
}

func appendOnce(list []string, v string) []string {
	for _, have := range list {
		if have == v {
			return list
		}
	}
	return append(list, v)
}

// Reference is one {{name}} in a text: the bytes from Start to End, and the
// name it refers to.
type Reference struct {
	Start, End int
	Name       string
}

// References finds every {{name}} in s that Expand replaces, in order.
// Other text in braces, such as {{$uuid}}, is not a reference.
func References(s string) []Reference {
	var out []Reference
	for _, m := range reference.FindAllStringSubmatchIndex(s, -1) {
		out = append(out, Reference{Start: m[0], End: m[1], Name: s[m[2]:m[3]]})
	}
	return out
}

// ValidVariableName reports whether a variable called name can be
// referred to as {{name}}.
func ValidVariableName(name string) bool { return variableName.MatchString(name) }

// variableName matches a whole variable name.
var variableName = regexp.MustCompile(`^` + namePattern + `$`)

// VariableNames lists the names r refers to, de-duplicated in first-seen
// order: in every text that is expanded when r is sent, and in its own
// auth unless it inherits.
func (r Request) VariableNames() []string {
	var names []string
	collect := func(in string) string {
		for _, ref := range References(in) {
			names = appendOnce(names, ref.Name)
		}
		return in
	}
	mapRequest(r, collect)
	if r.Auth.Type != AuthInherit {
		mapAuth(r.Auth, collect)
	}
	return names
}
