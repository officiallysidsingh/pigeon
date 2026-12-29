package docs

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/cli"
	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
	"github.com/officiallysidsingh/pigeon/internal/tui"
)

// repo is the repository root, two directories above this package.
const repo = "../.."

// read returns the text of the repository file at rel.
func read(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
	require.NoError(t, err)
	return string(b)
}

// walk calls f on c and every command below it.
func walk(c *cobra.Command, f func(*cobra.Command)) {
	f(c)
	for _, sub := range c.Commands() {
		walk(sub, f)
	}
}

// section returns the lines of doc from the heading line to the next
// heading of the same or a higher level, the heading included.
func section(doc, heading string) string {
	level := len(heading) - len(strings.TrimLeft(heading, "#"))
	var out []string
	in := false
	for _, line := range strings.Split(doc, "\n") {
		if line == heading {
			in = true
		} else if in && strings.HasPrefix(line, "#") {
			if n := len(line) - len(strings.TrimLeft(line, "#")); n <= level {
				break
			}
		}
		if in {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// word reports whether doc holds text as a whole word: not part of a longer
// name made of letters, digits, underscores or hyphens.
func word(doc, text string) bool {
	return regexp.MustCompile(`(^|[^\w-])` + regexp.QuoteMeta(text) + `($|[^\w-])`).MatchString(doc)
}

// TestUsageDocumentsEveryCommandAndFlag walks the real command tree,
// including the commands and flags cobra adds. Each command's full name
// must appear in the usage guide as a whole word, and each flag, long and
// short, in the section of the first-level command it belongs to or in the
// introduction of the command line chapter, where the global flags are.
func TestUsageDocumentsEveryCommandAndFlag(t *testing.T) {
	usage := read(t, "docs/usage.md")
	root := cli.Root(cli.Deps{})
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	intro := strings.SplitN(section(usage, "## The command line"), "\n### ", 2)[0]
	n := 0
	walk(root, func(c *cobra.Command) {
		c.InitDefaultHelpFlag()
		n++
		path := c.CommandPath()
		assert.True(t, word(usage, path), "command %q is not in docs/usage.md", path)
		own := intro
		if parts := strings.Fields(path); len(parts) > 1 {
			own += "\n" + section(usage, "### "+strings.Join(parts[:2], " "))
		}
		c.LocalFlags().VisitAll(func(f *pflag.Flag) {
			assert.True(t, word(own, "--"+f.Name), "flag --%s of %q is not in its section of docs/usage.md", f.Name, path)
			if f.Shorthand != "" {
				assert.True(t, word(own, "-"+f.Shorthand+","), "flag -%s of %q is not in its section of docs/usage.md", f.Shorthand, path)
			}
		})
	})
	require.GreaterOrEqual(t, n, 9, "the walk found too few commands: run, list, version, help, completion and four shells")
}

// keyRow is one row of the key reference: the text of its keys cell, the
// context it applies in, and its action.
type keyRow struct{ keys, where, action string }

// keyReference returns the rows of the tables under "### Key reference" in
// the usage guide, up to the next heading of level 1 or 2. Every table line
// there is a row, except the header and the separator.
func keyReference(t *testing.T, usage string) []keyRow {
	t.Helper()
	var rows []keyRow
	in := false
	for _, line := range strings.Split(usage, "\n") {
		switch {
		case line == "### Key reference":
			in = true
			continue
		case strings.HasPrefix(line, "# "), strings.HasPrefix(line, "## "):
			in = false
		}
		if !in || !strings.HasPrefix(line, "|") || line == "| Keys | Where | Action |" || line == "| --- | --- | --- |" {
			continue
		}
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		require.Len(t, cells, 3, "a key row has three cells: keys, where, action: %s", line)
		require.NotEmpty(t, strings.TrimSpace(cells[0]), "a key row has no keys: %s", line)
		rows = append(rows, keyRow{strings.TrimSpace(cells[0]), strings.TrimSpace(cells[1]), strings.TrimSpace(cells[2])})
	}
	require.NotEmpty(t, rows, "docs/usage.md has no '### Key reference' tables")
	return rows
}

// quoteKeys formats keys as the key reference writes them: each in
// backticks, separated by " / ".
func quoteKeys(keys []string) string {
	q := make([]string, len(keys))
	for i, k := range keys {
		q[i] = "`" + k + "`"
	}
	return strings.Join(q, " / ")
}

// expectedKeyRows is every row the key reference must hold, with the action
// text the code gives it; an empty action means the doc words it freely.
func expectedKeyRows() []keyRow {
	var rows []keyRow
	for _, b := range tui.Keys {
		rows = append(rows, keyRow{quoteKeys(b.Keys), b.Pane, b.Action})
	}
	for _, k := range tui.FieldKeys {
		rows = append(rows, keyRow{quoteKeys(k.Keys), "text field", k.Action})
	}
	for _, k := range tui.CellKeys {
		rows = append(rows, keyRow{quoteKeys(k.Keys), "table cell", k.Action})
	}
	for _, k := range tui.AreaKeys {
		rows = append(rows, keyRow{quoteKeys(k.Keys), "text area", k.Action})
	}
	for _, set := range tui.DialogHints {
		for _, h := range set.Hints {
			keys, _ := tui.SplitHint(h)
			rows = append(rows, keyRow{hintCell(keys), dialogTitles[set.Context], ""})
		}
	}
	return rows
}

// dialogTitles says how the key reference names each context of
// tui.DialogHints: by the title its dialog shows, with what tells it from
// another dialog of that title in brackets, instead of the name the code
// uses. TestEveryDialogHasATitle keeps it complete.
var dialogTitles = map[string]string{
	"filter":                "Filter",
	"quit":                  "Quit",
	"search":                "Search",
	"name":                  "Rename / New environment",
	"new-name":              "New request / New folder / New collection",
	"kind":                  "New request (REST or gRPC)",
	"move":                  "Move",
	"delete":                "Delete",
	"save-value":            "Save",
	"delete-all":            "Delete (not empty)",
	"clear-history":         "Clear history",
	"help":                  "Help",
	"edit":                  "a request field",
	"cell":                  "a request table cell",
	"text":                  "the body or message",
	"stream-text":           "the message (stream open)",
	"busy-text":             "the body or message (call running)",
	"discard":               "Unsaved changes (request)",
	"unsaved":               "Unsaved changes (environment, settings)",
	"picker":                "Pick a method",
	"picker-busy":           "Pick a method (discovering)",
	"picker-failed":         "Pick a method (failed)",
	"picker-no-target":      "Pick a method (no server)",
	"method":                "Method",
	"cell-list":             "Subject / Condition / From",
	"value-list":            "Save a value",
	"browser":               "Choose a file",
	"browser-busy":          "Choose a file (reading)",
	"browser-failed":        "Choose a file (unreadable)",
	"browser-empty":         "Choose a file (empty)",
	"template":              "Template",
	"leave":                 "Open stream",
	"env-picker":            "Environment (list)",
	"env-picker-busy":       "Environment (list, loading)",
	"env-editor":            "Environment (editor)",
	"env-edit":              "Environment (editor, name)",
	"env-cell":              "Environment (editor, cell)",
	"settings-description":  "Settings (on the description)",
	"settings-type":         "Settings (on the auth type)",
	"settings-field":        "Settings (on an auth field)",
	"settings-secret":       "Settings (on a secret auth field)",
	"settings-variable":     "Settings (on a variable)",
	"settings-no-variables": "Settings (no variables yet)",
	"settings-edit":         "Settings (field)",
	"settings-cell":         "Settings (cell)",
	"settings-text":         "Settings (description)",
	"settings-busy":         "Settings (loading)",
	"stop-run":              "Run (stop)",
	"run":                   "Run",
	"run-field":             "Run (iterations or delay)",
	"run-file":              "Run (data file)",
	"run-no-file":           "Run (no data file)",
	"run-edit":              "Run (typing)",
	"run-busy":              "Run (reading)",
}

// TestEveryDialogHasATitle requires a title, different from every other,
// for each context of tui.DialogHints, and none for a context that is gone.
func TestEveryDialogHasATitle(t *testing.T) {
	seen := map[string]string{}
	for _, set := range tui.DialogHints {
		title, ok := dialogTitles[set.Context]
		require.True(t, ok, "dialogTitles has no title for %q", set.Context)
		assert.Empty(t, seen[title], "%q and %q share the title %q", set.Context, seen[title], title)
		seen[title] = set.Context
	}
	assert.Len(t, dialogTitles, len(tui.DialogHints), "dialogTitles names a context that is gone")
}

// hintCells says how the key reference writes the keys of a hint whose
// footer spelling is not how the guide spells keys; any other hint is the
// keys in backticks.
var hintCells = map[string]string{
	"":            "any text", // type to filter
	"↑/↓":         "`up` / `down`",
	"←/→":         "`left` / `right`",
	"←":           "`left`",
	"←/→ or r/g":  "`left` / `right` / `r` / `g`",
	"esc, q or ?": "`esc` / `q` / `?`",
}

// hintCell is the keys cell of the row for a hint whose keys are keys.
func hintCell(keys string) string {
	if cell, ok := hintCells[keys]; ok {
		return cell
	}
	return "`" + keys + "`"
}

// TestUsageDocumentsEveryKey requires the key reference to hold exactly one
// row for every binding in tui.Keys, tui.FieldKeys, tui.CellKeys,
// tui.AreaKeys and tui.DialogHints, in the context the code gives it, and
// no row for a binding that does not exist. Rows that come from Keys,
// FieldKeys, CellKeys and AreaKeys also carry the action the code gives
// them.
func TestUsageDocumentsEveryKey(t *testing.T) {
	got := keyReference(t, read(t, "docs/usage.md"))
	want := expectedKeyRows()
	identity := func(r keyRow) string { return r.where + " | " + r.keys }
	byID := map[string]keyRow{}
	for _, r := range got {
		_, dup := byID[identity(r)]
		assert.False(t, dup, "key row listed twice: %s", identity(r))
		byID[identity(r)] = r
		assert.NotEmpty(t, r.action, "key row has no action: %s", identity(r))
	}
	wantID := map[string]bool{}
	for _, w := range want {
		wantID[identity(w)] = true
		r, ok := byID[identity(w)]
		if !assert.True(t, ok, "docs/usage.md has no key row: %s", identity(w)) {
			continue
		}
		if w.action != "" {
			assert.Equal(t, w.action, r.action, "action of key row %s", identity(w))
		}
	}
	for id := range byID {
		assert.True(t, wantID[id], "docs/usage.md documents a key that is not bound: %s", id)
	}
}

// exampleBlock is a fenced yaml block that starts with "# file: <path>".
type exampleBlock struct{ path, text string }

// examples returns the fenced yaml blocks of the document whose first line
// is "# file: <path>". A block may be indented, as inside a list; the
// indentation of its fence is removed from its lines.
func examples(doc string) []exampleBlock {
	var out []exampleBlock
	var lines []string
	in, indent := false, ""
	for _, line := range strings.Split(doc, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case !in && trimmed == "```yaml":
			in, lines = true, nil
			indent = line[:len(line)-len(strings.TrimLeft(line, " "))]
		case in && trimmed == "```":
			in = false
			if len(lines) > 0 && strings.HasPrefix(lines[0], "# file: ") {
				out = append(out, exampleBlock{
					path: strings.TrimPrefix(lines[0], "# file: "),
					text: strings.Join(lines, "\n") + "\n",
				})
			}
		case in:
			lines = append(lines, strings.TrimPrefix(line, indent))
		}
	}
	return out
}

// loadExample writes the example into a fresh workspace at its path and
// loads it through the loader for its kind of file. It returns that kind:
// config, environment, collection, folder, rest or grpc.
func loadExample(t *testing.T, ex exampleBlock) string {
	t.Helper()
	root := t.TempDir()
	st, err := store.Open(root)
	require.NoError(t, err)
	full := filepath.Join(root, filepath.FromSlash(ex.path))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o700))
	require.NoError(t, os.WriteFile(full, []byte(ex.text), 0o600))
	dir, file := path.Split(ex.path)
	switch {
	case ex.path == "config.yaml":
		_, err = st.LoadConfig()
		require.NoError(t, err, ex.path)
		return "config"
	case dir == "environments/":
		_, err = st.LoadEnvironment(strings.TrimSuffix(file, ".yaml"))
		require.NoError(t, err, ex.path)
		return "environment"
	}
	require.True(t, strings.HasPrefix(ex.path, "collections/"), "%s: an example lives under collections/ or is config.yaml or an environment", ex.path)
	ref := store.Ref(strings.TrimPrefix(strings.TrimSuffix(ex.path, ".yaml"), "collections/"))
	switch file {
	case "collection.yaml":
		_, err = st.LoadCollection(store.Ref(path.Dir(string(ref))))
		require.NoError(t, err, ex.path)
		return "collection"
	case "folder.yaml":
		_, err = st.LoadFolder(store.Ref(path.Dir(string(ref))))
		require.NoError(t, err, ex.path)
		return "folder"
	}
	r, err := st.LoadRequest(ref)
	require.NoError(t, err, ex.path)
	require.NoError(t, r.Validate(), ex.path)
	return string(r.Kind)
}

// TestWorkspaceExamplesLoad loads every example in the workspace reference
// through the store's own loaders and requires each kind of file to have one.
func TestWorkspaceExamplesLoad(t *testing.T) {
	kinds := map[string]bool{}
	for _, ex := range examples(read(t, "docs/workspace.md")) {
		kinds[loadExample(t, ex)] = true
	}
	for _, k := range []string{"config", "environment", "collection", "folder", string(core.KindREST), string(core.KindGRPC)} {
		assert.True(t, kinds[k], "docs/workspace.md has no loadable example of a %s file", k)
	}
}

// TestReadmeQuickstartFileLoads loads the request files the README tells the
// reader to create.
func TestReadmeQuickstartFileLoads(t *testing.T) {
	exs := examples(read(t, "README.md"))
	kinds := map[string]bool{}
	for _, ex := range exs {
		kinds[loadExample(t, ex)] = true
	}
	assert.True(t, kinds[string(core.KindREST)], "README.md has no REST request file for the quickstart")
	assert.True(t, kinds[string(core.KindGRPC)], "README.md has no gRPC request file for the quickstart")
}

// docFiles lists the Markdown files whose links are checked.
func docFiles(t *testing.T) []string {
	t.Helper()
	files := []string{"README.md", "CONTRIBUTING.md"}
	more, err := filepath.Glob(filepath.Join(repo, "docs", "*.md"))
	require.NoError(t, err)
	for _, m := range more {
		files = append(files, "docs/"+filepath.Base(m))
	}
	return files
}

var (
	link        = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	notAnchor   = regexp.MustCompile(`[^a-z0-9 _-]`)
	headingLine = regexp.MustCompile(`^#{1,6} +(.*?) *#*$`)
)

// outsideFences returns the lines of doc that are not inside a fenced block.
func outsideFences(doc string) []string {
	var out []string
	fenced := false
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
			continue
		}
		if !fenced {
			out = append(out, line)
		}
	}
	return out
}

// anchors returns the anchors GitHub gives the headings of doc: lower case,
// punctuation dropped, spaces turned into hyphens, repeats numbered.
func anchors(doc string) map[string]bool {
	out, seen := map[string]bool{}, map[string]int{}
	for _, line := range outsideFences(doc) {
		m := headingLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		a := strings.ReplaceAll(notAnchor.ReplaceAllString(strings.ToLower(m[1]), ""), " ", "-")
		seen[a]++
		if seen[a] > 1 {
			a = fmt.Sprintf("%s-%d", a, seen[a]-1)
		}
		out[a] = true
	}
	return out
}

// TestDocsLinksResolve requires every relative link in the documents to
// point at a file that exists and, when it has a fragment, at a heading
// that exists in that file.
func TestDocsLinksResolve(t *testing.T) {
	for _, file := range docFiles(t) {
		doc := read(t, file)
		for _, line := range outsideFences(doc) {
			for _, m := range link.FindAllStringSubmatch(line, -1) {
				target := m[1]
				if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
					continue
				}
				name, frag, _ := strings.Cut(target, "#")
				dest := file
				if name != "" {
					dest = path.Join(path.Dir(file), name)
				}
				b, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(dest)))
				if !assert.NoError(t, err, "%s links to %q, which does not exist", file, target) {
					continue
				}
				if frag != "" && strings.HasSuffix(dest, ".md") {
					assert.True(t, anchors(string(b))[frag], "%s links to %q, but %s has no such heading", file, target, dest)
				}
			}
		}
	}
}

// TestDocsMentionNothingUnreleased fails when the README or the usage guide
// presents something that does not exist yet as available.
func TestDocsMentionNothingUnreleased(t *testing.T) {
	deny := []string{"releases/download", "docs/img/"}
	for _, file := range []string{"README.md", "docs/usage.md"} {
		doc := strings.ToLower(read(t, file))
		for _, d := range deny {
			assert.False(t, strings.Contains(doc, d), "%s mentions %q, which is not available yet", file, d)
		}
	}
}

// TestReadmeShowsTheDemoRecording requires the README to show the demo
// recording, and the file it points at to be a GIF.
func TestReadmeShowsTheDemoRecording(t *testing.T) {
	assert.Contains(t, read(t, "README.md"), "](docs/demo.gif)")
	assert.True(t, strings.HasPrefix(read(t, "docs/demo.gif"), "GIF8"), "docs/demo.gif is not a GIF")
}

// TestDevelopmentDocumentsEveryMakeTarget requires the development guide to
// name every target in the Makefile's .PHONY list.
func TestDevelopmentDocumentsEveryMakeTarget(t *testing.T) {
	var targets []string
	for _, line := range strings.Split(read(t, "Makefile"), "\n") {
		if rest, ok := strings.CutPrefix(line, ".PHONY:"); ok {
			targets = strings.Fields(rest)
		}
	}
	require.NotEmpty(t, targets, "the Makefile has no .PHONY line")
	dev := read(t, "docs/development.md")
	for _, target := range targets {
		assert.True(t, word(dev, "make "+target), "docs/development.md does not mention make %s", target)
	}
	assert.True(t, slices.Contains(targets, "coverage"))
}

// fencedBlocks returns the fenced blocks of doc that have no language, as
// lines.
func fencedBlocks(doc string) [][]string {
	var out [][]string
	var cur []string
	in := false
	for _, line := range strings.Split(doc, "\n") {
		switch {
		case !in && line == "```":
			in, cur = true, nil
		case in && line == "```":
			in = false
			out = append(out, cur)
		case in:
			cur = append(cur, line)
		}
	}
	return out
}

// TestReadmeScreenIsRealOutput requires the screen in the README to be made
// of lines the interface really draws: each line of it is a line of one of
// the golden files in internal/tui/testdata.
func TestReadmeScreenIsRealOutput(t *testing.T) {
	golden := map[string]bool{}
	files, err := filepath.Glob(filepath.Join(repo, "internal", "tui", "testdata", "*.golden"))
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		require.NoError(t, err)
		for _, line := range strings.Split(string(b), "\n") {
			golden[strings.TrimRight(line, " ")] = true
		}
	}
	found := false
	for _, block := range fencedBlocks(read(t, "README.md")) {
		if !strings.Contains(strings.Join(block, "\n"), "┌─") {
			continue
		}
		found = true
		for _, line := range block {
			assert.True(t, golden[strings.TrimRight(line, " ")], "README.md screen line is in no golden file: %q", line)
		}
	}
	assert.True(t, found, "README.md has no screen")
}

// editingSentence returns the sentence of the usage guide that lists the
// keys that act as commands while a field or the text area is edited: the
// text from "While editing, these keys act as commands:" to the next
// full stop that ends a line.
func editingSentence(t *testing.T, usage string) string {
	t.Helper()
	const lead = "While editing, these keys act as commands:"
	_, rest, ok := strings.Cut(strings.ReplaceAll(usage, "\n", " "), lead)
	require.True(t, ok, "docs/usage.md has no sentence starting %q", lead)
	sentence, _, _ := strings.Cut(rest, ". ")
	return sentence
}

// TestUsageListsTheKeysThatActWhileEditing requires the sentence in the
// usage guide to name exactly the keys of tui.EditCommands, plus esc, which
// stops editing, and ctrl+c, which quits.
func TestUsageListsTheKeysThatActWhileEditing(t *testing.T) {
	want := append(tui.EditCommands(), "esc", "ctrl+c")
	var got []string
	for _, m := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(editingSentence(t, read(t, "docs/usage.md")), -1) {
		got = append(got, m[1])
	}
	assert.ElementsMatch(t, want, got)
}

// TestUsageListsTheExitCodesAsTheHelpDoes checks the table under "### Exit
// codes" in the usage guide is the one pigeon run --help prints: the same
// codes with the same words, in the same order.
func TestUsageListsTheExitCodesAsTheHelpDoes(t *testing.T) {
	var rows []string
	for _, line := range strings.Split(section(read(t, "docs/usage.md"), "### Exit codes"), "\n") {
		if strings.HasPrefix(line, "|") && line != "| Code | Meaning |" && line != "| --- | --- |" {
			rows = append(rows, line)
		}
	}
	var want []string
	for _, c := range cli.ExitCodes {
		want = append(want, fmt.Sprintf("| %d | %s |", c.Code, c.Meaning))
	}
	require.Equal(t, want, rows)
}
