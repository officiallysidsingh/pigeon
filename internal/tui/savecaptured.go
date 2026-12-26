package tui

import (
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// What s says in the Tests tab when it saves nothing.
const (
	nothingCaptured = "Nothing was captured"
	notInHistory    = "History holds no captured values to save; send the request again"
)

// valueFoundMsg says what environment env holds under the name of v, a value
// captured by send number gen: nothing when have is nil.
type valueFoundMsg struct {
	gen  int
	env  string
	v    core.Variable
	have *core.Variable
	err  error
}

// valueKeptMsg reports v saved to the environment env.
type valueKeptMsg struct {
	env string
	v   core.Variable
	err error
}

// onTests reports whether the response's Tests tab is shown.
func (r response) onTests() bool {
	return (r.answered() || r.stream.phase == streamEnded) && r.tab < len(r.view.labels) && strings.HasPrefix(r.view.labels[r.tab], testsLabel)
}

// capturedVars are the values res captured, as variables: of several of one
// name the last, as a request that uses it gets. One is secret when its
// capture is, or when it holds a secret, which what is shown of it masks.
func capturedVars(res core.Result) []core.Variable {
	var out []core.Variable
	for _, c := range res.Captures {
		if c.State == core.CheckPassed {
			whole := strings.HasPrefix(c.Value, strings.TrimSuffix(c.Shown, "…"))
			out = withVariable(out, core.Variable{Name: c.Capture.Name, Value: c.Value, Secret: c.Capture.Secret || !whole})
		}
	}
	return out
}

// canSaveValue reports whether s saves a value: the Tests tab of a response
// of this session shows one.
func canSaveValue(m Model) bool {
	return m.resp.onTests() && !m.viewingHistory() && len(capturedVars(m.resp.res)) > 0
}

// saveValue saves a value the response captured to the environment it was
// sent with: the only one, or the one picked from a list.
func (m Model) saveValue() (Model, tea.Cmd) {
	if !m.resp.onTests() {
		return m, nil
	}
	vars := capturedVars(m.resp.res)
	switch {
	case m.viewingHistory():
		m.message = notInHistory
	case len(vars) == 0:
		m.message = nothingCaptured
	case m.resp.env == "":
		m.message = "Sent with no environment to save it to; pick one (" + keyFor(actEnvPicker) + ") and send again"
	case len(vars) == 1:
		return m.findValue(vars[0])
	default:
		d := valueList{vars: vars}
		for _, v := range vars {
			d.items = append(d.items, v.Name)
		}
		m, _ = m.openDialog(d)
	}
	return m, nil
}

// findValue looks up, in a command, what the environment holds under the
// name of v.
func (m Model) findValue(v core.Variable) (Model, tea.Cmd) {
	m.busy = true
	b, gen, env := m.backend, m.resp.gen, m.resp.env
	return m, func() tea.Msg {
		msg := valueFoundMsg{gen: gen, env: env, v: v}
		e, err := b.LoadEnvironment(env)
		if msg.err = err; err != nil {
			return msg
		}
		if i := slices.IndexFunc(e.Variables, func(have core.Variable) bool { return have.Name == v.Name }); i >= 0 {
			msg.have = &e.Variables[i]
		}
		return msg
	}
}

// gotValueFound saves the value when its name is free, and asks first when
// it is not or the value is a secret, which the file will hold as it is.
// Nothing is asked about a response no longer shown.
func (m Model) gotValueFound(msg valueFoundMsg) (Model, tea.Cmd) {
	m.busy = false
	switch have := msg.have; {
	case msg.err != nil:
		m.failValue(msg.env, msg.err)
	case msg.gen != m.resp.gen:
	case have != nil && have.Value == msg.v.Value && (have.Secret || !msg.v.Secret):
		m.message = quoted(msg.v.Name) + " is already saved in environment " + quoted(msg.env)
	case have != nil || msg.v.Secret:
		return m.ask(saveValueDialog{env: msg.env, v: msg.v, replaces: have != nil}), nil
	default:
		return m.keepValue(msg.env, msg.v)
	}
	return m, nil
}

// keepValue writes v to the environment env in a command.
func (m Model) keepValue(env string, v core.Variable) (Model, tea.Cmd) {
	m.busy = true
	b := m.backend
	return m, func() tea.Msg { return valueKeptMsg{env: env, v: v, err: b.KeepVariable(env, v)} }
}

// gotValueKept says that the value is saved, or why not.
func (m Model) gotValueKept(msg valueKeptMsg) Model {
	m.busy = false
	if msg.err != nil {
		m.failValue(msg.env, msg.err)
		return m
	}
	m.message = "Saved " + quoted(msg.v.Name) + " to environment " + quoted(msg.env)
	m.forgetKnown()
	return m
}

// failValue says why nothing was saved to the environment env.
func (m *Model) failValue(env string, err error) {
	if errors.Is(err, store.ErrNotFound) {
		m.message, m.failed = "Environment "+quoted(env)+", which this was sent with, is gone", true
		return
	}
	m.fail(err)
}

// quoted is a name in quotes, made safe to draw.
func quoted(name string) string { return `"` + clean(name) + `"` }

// valueList picks which captured value to save.
type valueList struct {
	options
	vars []core.Variable
}

func (d valueList) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	if o, ok := d.moved(msg.String()); ok {
		d.options = o
		return m.keepDialog(d), nil
	}
	switch msg.String() {
	case "esc":
		return m.closeDialog(), nil
	case "enter":
		if m.busy {
			return m, nil // asked again once the change running has finished
		}
		return m.closeDialog().findValue(d.vars[d.cursor])
	}
	return m, nil
}

func (d valueList) view(st styles, w int) (string, []string) {
	return "Save a value", d.lines(st, w, d.context(), func(_ int, label string) string { return label })
}

func (valueList) boxWidth() int { return methodListWidth }

func (valueList) typing() bool { return false }

func (valueList) context() string { return "value-list" }

func (valueList) caret() *tea.Cursor { return nil }

// saveValueDialog asks before v replaces a variable of the environment env,
// or puts a secret in its file.
type saveValueDialog struct {
	env      string
	v        core.Variable
	replaces bool
}

func (d saveValueDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	yes := msg.String() == "y"
	if yes && m.busy {
		return m, nil // asked again once the change running has finished
	}
	m = m.closeDialog()
	if !yes {
		return m, nil
	}
	return m.keepValue(d.env, d.v)
}

// question is what the dialog asks. It never holds the value.
func (d saveValueDialog) question() string {
	q := "Save " + quoted(d.v.Name) + " to"
	if d.replaces {
		q = "Replace " + quoted(d.v.Name) + " in"
	}
	q += " environment " + quoted(d.env) + "?"
	if d.v.Secret {
		q += " Its file will hold the real value."
	}
	return q + " y/n"
}

func (d saveValueDialog) view(st styles, w int) (string, []string) {
	out := []string{""}
	for _, l := range wrapWords(d.question(), w-1) {
		out = append(out, " "+l)
	}
	return "Save", append(out, "", hintLine(st, d.context(), "   "))
}

func (saveValueDialog) typing() bool { return false }

func (saveValueDialog) context() string { return "save-value" }

func (saveValueDialog) caret() *tea.Cursor { return nil }
