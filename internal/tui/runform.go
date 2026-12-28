package tui

import (
	"cmp"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

// runChoices is what to run and how.
type runChoices struct {
	ref        store.Ref // the collection or folder
	name       string    // its name, made safe to draw
	env        string    // "" for none
	iterations int
	data       string // the path of the data file; "" for none
	delay      time.Duration
	bail       bool // stop at the first failure
}

// The lines of the choices, from the top. The first can only be read.
const (
	runRequests = iota
	runEnv
	runIterations
	runData
	runDelay
	runFailure
	runFieldCount
)

// runLabels are what the lines are called.
var runLabels = [runFieldCount]string{"Requests", "Environment", "Iterations", "Data file", "Delay", "On a failure"}

// The width of the dialog, the cell its values start at, and how many lines
// what is wrong with one gets: few enough for the smallest window.
const (
	runFormWidth    = 66
	runValueX       = 19
	runProblemLines = 2
)

// readingRun is what is said while the files are read before a run.
const readingRun = "Reading the files…"

// maxIterations is the most often a run can be repeated.
const maxIterations = 1_000_000

// What the choices say is wrong.
var (
	errIterations    = errors.New("use a whole number from 1 to 1000000")
	errNothingToSend = errors.New("there is no request to send here")
)


// runForm asks how to run a collection or folder. It has a number, so that
// answers for one that was closed are dropped.
type runForm struct {
	runChoices
	id       int
	field    int
	counted  bool // the requests were counted, or could not be
	count    int
	envs     []string // what there is to change the environment to
	rows     int      // of the data file
	reading  bool     // the data file is being read, to count them
	editing  bool     // the field is being typed
	input    field
	problems [runFieldCount]error
	starting bool // the files are being read, to run
}

// runFormMsg is what choices number id show of the workspace.
type runFormMsg struct {
	id      int
	count   int
	planErr error
	envs    []string
	envErr  error
}

// runRowsMsg says how many rows the data file at path has.
type runRowsMsg struct {
	id   int
	path string
	rows int
	err  error
}

// openRun shows the results of the run there is, while it goes on or when
// they are of the container selected, or else asks how to run that one.
func (m Model) openRun() (Model, tea.Cmd) {
	r, ok := m.selected()
	ref := containerOf(r)
	switch {
	case m.run.going() || (ok && m.run.kept && m.run.ref == ref):
		m.run.on = true
		return m, nil
	case !ok:
		return m.nothingSelected(), nil
	}
	m.runForms++
	d := runForm{id: m.runForms, field: runEnv,
		runChoices: runChoices{ref: ref, name: clean(findNode(m.nodes, ref).Name), env: m.env, iterations: 1}}
	m, _ = m.openDialog(d) // a key of the sidebar: no dialog is open
	b := m.backend
	return m, func() tea.Msg {
		plan, planErr := b.Plan(d.ref)
		envs, envErr := b.Environments()
		return runFormMsg{id: d.id, count: len(plan.Requests), planErr: planErr, envs: envs, envErr: envErr}
	}
}

// runForm is the choices numbered id, open or waiting for the file browser.
func (m Model) runForm(id int) (runForm, bool) {
	d, ok := m.dlg.(runForm)
	if b, browsing := m.dlg.(fileBrowser); browsing && b.back != nil {
		d, ok = *b.back, true
	}
	return d, ok && d.id == id
}

// setRunForm puts d where runForm found it.
func (m Model) setRunForm(d runForm) Model {
	if b, browsing := m.dlg.(fileBrowser); browsing {
		b.back = &d
		return m.keepDialog(b)
	}
	return m.keepDialog(d)
}

func (m Model) gotRunForm(msg runFormMsg) Model {
	d, ok := m.runForm(msg.id)
	if !ok {
		return m
	}
	d.counted, d.count, d.envs = true, msg.count, append([]string{""}, msg.envs...)
	d.problems[runRequests], d.problems[runEnv] = msg.planErr, msg.envErr
	return m.setRunForm(d)
}

func (m Model) gotRunRows(msg runRowsMsg) Model {
	d, ok := m.runForm(msg.id)
	if !ok || d.data != msg.path {
		return m
	}
	d.reading, d.rows, d.problems[runData] = false, msg.rows, msg.err
	return m.setRunForm(d)
}

func (d runForm) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	k := msg.String()
	switch {
	case d.editing:
		return d.editKey(m, msg)
	case k == "esc":
		if d.starting {
			m.resp.stream.pending = pendingAction{} // what the run waited for, if it did
		}
		return m.closeDialog(), nil
	case d.starting:
		return m, nil
	case k == "ctrl+s":
		return d.start(m)
	case k == "enter" && d.field == runData:
		return d.browse(m)
	}
	return m.keepDialog(d.pressed(m, k)), nil
}

// pressed is d after k, a key that starts nothing.
func (d runForm) pressed(m Model, k string) runForm {
	switch k {
	case "up", "k":
		d.field = max(d.field-1, runEnv)
	case "down", "j":
		d.field = min(d.field+1, runFailure)
	case "left":
		return d.change(-1)
	case "right", "space":
		return d.change(1)
	case "enter":
		if d.field == runIterations || d.field == runDelay {
			d.editing = true
			d.input = newField(m.st, "", d.typed(d.field), m.runFieldWidth())
			return d
		}
		return d.change(1)
	case "x":
		if d.field == runData {
			d.data, d.reading, d.problems[runData] = "", false, nil
		}
	}
	return d
}

// runFieldWidth is how wide a value is typed in.
func (m Model) runFieldWidth() int { return min(runFormWidth, m.width-4) - 3 - runValueX }

// change picks the environment by places after this one, going round, or the
// other thing to do on a failure.
func (d runForm) change(by int) runForm {
	switch {
	case d.field == runFailure:
		d.bail = !d.bail
	case d.field == runEnv && len(d.envs) > 1:
		n := len(d.envs)
		d.env = d.envs[(max(slices.Index(d.envs, d.env), 0)+by+n)%n]
		d.problems[runEnv] = nil
	}
	return d
}

// typed is the text line i, one that is typed, is typed from.
func (d runForm) typed(i int) string {
	switch {
	case i == runIterations:
		return strconv.Itoa(d.iterations)
	case d.delay == 0:
		return ""
	}
	return d.delay.String()
}

// editKey handles a key while a field is being typed.
func (d runForm) editKey(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		d.editing, d.problems[d.field] = false, nil
		return m.keepDialog(d), nil
	case "enter":
		return m.keepDialog(d.taken()), nil
	case "ctrl+s":
		if d = d.taken(); d.editing {
			return m.keepDialog(d), nil
		}
		return d.start(m.keepDialog(d))
	}
	var cmd tea.Cmd
	d.input, cmd = d.input.Update(msg)
	d.problems[d.field] = nil
	return m.keepDialog(d), cmd
}

// taken is d with what was typed as the value, or, when it is none, still
// being typed and saying why.
func (d runForm) taken() runForm {
	text := strings.TrimSpace(d.input.Value())
	var err error
	switch {
	case d.field == runIterations:
		var n int
		if n, err = strconv.Atoi(text); err != nil || n < 1 || n > maxIterations {
			d.problems[d.field] = errIterations
			return d
		}
		d.iterations = n
	case text == "":
		d.delay = 0
	default:
		var delay time.Duration
		if delay, err = parseTimeout(text); err != nil {
			d.problems[d.field] = err
			return d
		}
		d.delay = delay
	}
	d.editing, d.problems[d.field] = false, nil
	return d
}

// browse picks the data file with the file browser, which comes back here.
func (d runForm) browse(m Model) (Model, tea.Cmd) {
	return m.browseFrom(fileBrowser{back: &d}, d.data)
}

// chose is the choices with the file at path, whose rows are counted in a
// command.
func (d runForm) chose(m Model, path string) (Model, tea.Cmd) {
	d.data, d.reading, d.rows, d.problems[runData] = path, true, 0, nil
	b, id := m.backend, d.id
	return m.keepDialog(d), func() tea.Msg {
		rows, err := b.ReadData(path)
		return runRowsMsg{id: id, path: path, rows: len(rows), err: err}
	}
}

// leadsTo is the browser that picks the data file.
func (runForm) leadsTo(next dialog) bool {
	_, ok := next.(fileBrowser)
	return ok
}

// resized fits the field being typed to the window.
func (d runForm) resized(m Model) dialog {
	if d.editing {
		d.input = d.input.resize(m.runFieldWidth())
	}
	return d
}

// paste puts pasted text in the field being typed.
func (d runForm) paste(m Model, msg tea.PasteMsg) Model {
	if !d.editing {
		return m
	}
	d.input, _ = d.input.Update(msg)
	d.problems[d.field] = nil
	return m.keepDialog(d)
}

func (runForm) boxWidth() int { return runFormWidth }

func (d runForm) view(st styles, w int) (string, []string) {
	body := []string{""}
	for i := range runFieldCount {
		mark := "   "
		if i == d.field {
			mark = " > "
		}
		value := d.value(st, i)
		line := mark + pad(runLabels[i], runValueX-len(mark)) + truncate(value, w-runValueX-1)
		if i == d.field && !d.editing {
			line = st.paint(st.choice, line)
		}
		body = append(append(body, line), d.problemLines(st, i, w)...)
	}
	body = append(body, "")
	if d.starting {
		body[len(body)-1] = " " + st.busy.Render(readingRun)
	}
	return `Run "` + d.name + `"`, append(body, hintLines(st, d.context(), w)...)
}

// value is what line i shows.
func (d runForm) value(st styles, i int) string {
	if d.editing && i == d.field {
		return d.input.View()
	}
	switch i {
	case runRequests:
		return d.requests()
	case runEnv:
		if d.env == "" {
			return noEnvironment
		}
		return st.env.Render(clean(d.env))
	case runData:
		return d.dataText()
	case runFailure:
		if d.bail {
			return "go on  [stop]"
		}
		return "[go on]  stop"
	}
	return cmp.Or(d.typed(i), "none")
}

// requests says how many there are to send.
func (d runForm) requests() string {
	switch {
	case !d.counted:
		return "…"
	case d.problems[runRequests] != nil && !errors.Is(d.problems[runRequests], errNothingToSend):
		return "cannot be read"
	case d.count == 0:
		return "none"
	}
	return strconv.Itoa(d.count)
}

// dataText names the data file and says how many rows it has.
func (d runForm) dataText() string {
	name := clean(filepath.Base(d.data))
	switch {
	case d.data == "":
		return "none"
	case d.reading:
		return name + " (reading…)"
	case d.problems[runData] != nil:
		return name
	}
	return name + " (" + plural(d.rows, "row") + ")"
}

// problemLines say what is wrong with line i, under its value.
func (d runForm) problemLines(st styles, i, w int) []string {
	if d.problems[i] == nil {
		return nil
	}
	lines := wrapWords(friendly(d.problems[i]), w-runValueX-2)
	if len(lines) > runProblemLines {
		lines = lines[:runProblemLines]
		lines[runProblemLines-1] += "…"
	}
	for j, l := range lines {
		lines[j] = strings.Repeat(" ", runValueX) + st.err.Render(l)
	}
	return lines
}

func (d runForm) typing() bool { return d.editing }

// context is the entry in DialogHints for the focused line.
func (d runForm) context() string {
	switch {
	case d.starting:
		return "run-busy"
	case d.editing:
		return "run-edit"
	case d.field == runData && d.data != "":
		return "run-file"
	case d.field == runData:
		return "run-no-file"
	case d.field == runIterations, d.field == runDelay:
		return "run-field"
	}
	return "run"
}

// caret is in the field being typed, below the lines before it.
func (d runForm) caret() *tea.Cursor {
	if !d.editing {
		return nil
	}
	c := d.input.Cursor()
	c.X += runValueX
	c.Y += 1 + d.field
	for i := range d.field {
		c.Y += len(d.problemLines(styles{plain: true}, i, runFormWidth-2))
	}
	return c
}
