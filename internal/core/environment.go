package core

// Environment is a named set of variables, such as "local" or "staging".
type Environment struct {
	Name      string
	Variables []Variable
}
