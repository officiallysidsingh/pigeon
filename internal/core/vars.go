package core

import (
	"regexp"
	"strings"
)

// reference matches {{name}}, with optional spaces inside the braces, for a
// name a variable may have or that of a built-in one.
var reference = regexp.MustCompile(`\{\{ *(` + namePattern + `|` + builtinPattern + `) *\}\}`)

// namePattern is what a variable's name may be.
const namePattern = `[A-Za-z_][A-Za-z0-9_.-]*`

// MissingVariablesError means a request used variables that have no value.
type MissingVariablesError struct {
	Names []string // sorted, de-duplicated
}

// Error names every variable that has no value, each as it is written in a
// request: "no value for {{a}}, {{b}}".
func (e *MissingVariablesError) Error() string {
	return "no value for {{" + strings.Join(e.Names, "}}, {{") + "}}"
}

// Scope is the set of values a {{variable}} can be looked up in. Lookup order:
// overrides, then the values captured from responses (see WithValues), then
// the environment, then the collection's variables. The names of the built-in
// variables (see WithBuiltins) are none that the others can have, but for the
// overrides.
type Scope struct {
	overrides map[string]string
	layers    []map[string]Variable
}

// NewScope builds a scope. env may be nil. The arguments are copied, so later
// changes to them do not affect the scope. Within one layer the first
// variable of a name wins. An override is secret when the environment or the
// collection marks a variable of its name as secret, and not otherwise.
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

// WithValues is s with vars, captured from responses or taken from a data
// file, looked up after the overrides and before the rest. One is secret when it says so, or when the
// environment or the collection marks a variable of its name as secret. s is
// not changed.
func (s Scope) WithValues(vars []Variable) Scope {
	captured := index(vars)
	for name, v := range captured {
		v.Secret = v.Secret || s.secret(name)
		captured[name] = v
	}
	s.layers = append([]map[string]Variable{captured}, s.layers...)
	return s
}

// WithBuiltins is s with values, the built-in variables of one send as
// Builtins makes them. They are not secret. s is not changed.
func (s Scope) WithBuiltins(values map[string]string) Scope {
	builtins := make(map[string]Variable, len(values))
	for name, v := range values {
		builtins[name] = Variable{Name: name, Value: v}
	}
	s.layers = append([]map[string]Variable{builtins}, s.layers...)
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
		return Variable{Name: name, Value: v, Secret: s.secret(name)}, true
	}
	for _, layer := range s.layers {
		if v, ok := layer[name]; ok {
			return v, true
		}
	}
	return Variable{}, false
}

// secret reports whether the environment or the collection marks a variable
// called name as secret.
func (s Scope) secret(name string) bool {
	for _, layer := range s.layers {
		if layer[name].Secret {
			return true
		}
	}
	return false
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
// Other text in braces, such as {{$other}}, is not a reference.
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
