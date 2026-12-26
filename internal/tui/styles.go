package tui

import (
	"image/color"
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/officiallysidsingh/pigeon/internal/rest"
)

// styles is how each part of the interface is drawn, by role, from one
// Theme. With plain set no colour or attribute is ever applied. Every text
// colour has a contrast of at least 4.5 to 1 with the ground it is drawn
// on, which TestTextStylesMeetContrast checks; only border lines are
// fainter.
type styles struct {
	plain bool
	theme Theme

	// The grounds a line is painted on: the window, the header and footer
	// bar, a dialog, the selected sidebar row and the choice in a dialog. Each
	// is the SGR sequence paint applies; empty when plain.
	window, bar, dialog, selection, choice string
	// The dimmed text colour as Lip Gloss writes it, and what paint writes
	// in its place on each ground it is too faint on.
	faint string
	lift  map[string]string

	text, dim, key, app, env, err, busy lipgloss.Style
	// The active tab and the others, a {{variable}} reference, the mark of
	// a request with edits not saved, and a gRPC method's kind.
	tabOn, tabOff, variable, modified, kind lipgloss.Style
	// The same two for a tab that holds a failure.
	tabOnFailed, tabOffFailed lipgloss.Style
	// A secret value drawn masked, and how many variables have no value.
	secret, unresolved lipgloss.Style
	// The sequence that starts a {{variable}} that has no value: the
	// unresolved colour, underlined.
	underlined string
	// The status of a history entry whose call did not complete.
	failed lipgloss.Style
	// A stream message sent and received, and its time.
	sent, received, stamp lipgloss.Style
	// A status of each class: 2xx, 3xx, 4xx and 5xx; and a gRPC status, OK
	// or any other.
	ok, redirect, clientErr, serverErr, codeOK, codeErr lipgloss.Style
	// Syntax colouring: strings, numbers, true, false and null, object keys
	// and the names of tags and attributes, keywords, punctuation and
	// comments. Everything else is text.
	synString, synNumber, synConst, synName, synKeyword, synPunct, synComment lipgloss.Style
	// The border and title of a pane without focus, of the pane with focus,
	// and of a dialog.
	border, title, focusBorder, focusTitle, dialogBorder, dialogTitle lipgloss.Style
	// The search matches in a response: the one in hand and the others, as
	// the SGR sequence that draws them. They stand on their own ground,
	// whatever the text is coloured as; without colour a match is drawn in
	// reverse video, and the one in hand underlined too.
	hit, hitCurrent string
	// A heading inside help and a dialog: the colour of a title, bold.
	heading lipgloss.Style
}

// newStyles returns the styles for a terminal: plain ones when noColor is
// set, otherwise those of the Mocha theme.
func newStyles(noColor bool) styles {
	if noColor {
		// every style is left as the zero style, which draws nothing
		return styles{plain: true}
	}
	t := Mocha
	fg := lipgloss.NewStyle().Foreground
	ground := func(bg color.Color) ansi.Style { return ansi.NewStyle().BackgroundColor(bg).ForegroundColor(t.Text) }
	st := styles{
		theme:        t,
		window:       ground(t.Base).String(),
		bar:          ground(t.Mantle).String(),
		dialog:       ground(t.Surface0).String(),
		selection:    ground(t.Surface0).Bold().String(),
		choice:       ground(t.Surface1).Bold().String(),
		text:         fg(t.Text),
		dim:          fg(t.Overlay2),
		key:          fg(t.Lavender),
		app:          fg(t.Mauve).Bold(true),
		env:          fg(t.Green),
		err:          fg(t.Red).Bold(true),
		busy:         fg(t.Peach),
		border:       fg(t.Surface2),
		title:        fg(t.Subtext0),
		heading:      fg(t.Subtext0).Bold(true),
		focusBorder:  fg(t.Mauve),
		focusTitle:   fg(t.Mauve).Bold(true),
		dialogBorder: fg(t.Lavender),
		dialogTitle:  fg(t.Lavender).Bold(true),
		tabOn:        fg(t.Mauve).Bold(true).Underline(true),
		tabOff:       fg(t.Overlay2),
		variable:     fg(t.Flamingo),
		modified:     fg(t.Peach),
		kind:         fg(t.Overlay2),
		secret:       fg(t.Overlay2),
		unresolved:   fg(t.Red),
		underlined:   ansi.NewStyle().ForegroundColor(t.Red).Underline(true).String(),
		failed:       fg(t.Red),
		hit:          hitGround(t, t.Peach),
		hitCurrent:   hitGround(t, t.Yellow),
	}
	return st.withContent(t).withLift(t)
}

// hitGround is the colours of a search hit: dark text on a bright ground.
func hitGround(t Theme, bg color.Color) string {
	return ansi.NewStyle().ForegroundColor(t.Base).BackgroundColor(bg).String()
}

// withLift sets what paint does with dimmed text on the grounds it is too
// faint on: overlay2 becomes subtext0 on a dialog and on a selected row,
// which are on surface0, and subtext1 on a dialog's choice, on surface1.
func (st styles) withLift(t Theme) styles {
	seq := func(c color.Color) string { return ansi.NewStyle().ForegroundColor(c).String() }
	st.faint = seq(t.Overlay2)
	st.lift = map[string]string{st.dialog: seq(t.Subtext0), st.selection: seq(t.Subtext0), st.choice: seq(t.Subtext1)}
	return st
}

// withContent sets the styles of what the response shows: the status
// classes and the syntax colours.
func (st styles) withContent(t Theme) styles {
	fg := lipgloss.NewStyle().Foreground
	st.ok, st.redirect, st.clientErr, st.serverErr = fg(t.Green), fg(t.Sky), fg(t.Peach), fg(t.Red)
	st.codeOK, st.codeErr = fg(t.Green), fg(t.Red)
	st.tabOnFailed, st.tabOffFailed = fg(t.Red).Bold(true).Underline(true), fg(t.Red)
	st.sent, st.received, st.stamp = fg(t.Sapphire), fg(t.Green), fg(t.Overlay2)
	st.synString, st.synNumber, st.synConst = fg(t.Green), fg(t.Peach), fg(t.Peach)
	st.synName, st.synKeyword = fg(t.Blue), fg(t.Mauve)
	st.synPunct, st.synComment = fg(t.Overlay2), fg(t.Overlay2)
	return st
}

// paint puts s on ground, one of the grounds in st: every cell of s that
// its own styles leave without a background gets the ground's background,
// and text without a colour gets the text colour. Dimmed text gets the
// brighter colour the ground needs, if it needs one. Without colour s is
// returned as it is.
func (st styles) paint(ground, s string) string {
	if st.plain {
		return s
	}
	if lifted, ok := st.lift[ground]; ok {
		// Lip Gloss writes a style that only sets the text colour as
		// exactly this sequence; TestTextStylesMeetContrast fails if not.
		s = strings.ReplaceAll(s, st.faint, lifted)
	}
	// Lip Gloss ends every styled segment with exactly ansi.ResetStyle, so
	// matching it exactly finds every place the ground must come back;
	// TestEveryCellHasABackground fails if Lip Gloss ever resets otherwise.
	return ground + strings.ReplaceAll(s, ansi.ResetStyle, ansi.ResetStyle+ground) + ansi.ResetStyle
}

// missing draws s, a {{variable}} that has no value: in the unresolved
// colour and underlined, so that it does not differ from a variable with a
// value by its colour alone. It is one run of text, which Lip Gloss's own
// underline is not.
func (st styles) missing(s string) string {
	if st.plain {
		return s
	}
	return st.underlined + s + ansi.ResetStyle
}

// mark draws s, a search match, over any colours it has: the one in hand, or
// another. Without colour that is reverse video, and the one in hand is
// underlined too.
func (st styles) mark(s string, current bool) string {
	switch {
	case st.plain && current:
		return "\x1b[7;4m" + s + "\x1b[24;27m"
	case st.plain:
		return "\x1b[7m" + s + "\x1b[27m"
	case current:
		return ansi.ResetStyle + st.hitCurrent + s + ansi.ResetStyle
	}
	return ansi.ResetStyle + st.hit + s + ansi.ResetStyle
}

// method is the style of a request's label.
func (st styles) method(label string) lipgloss.Style {
	if st.plain {
		return st.text
	}
	return st.text.Foreground(MethodColor(st.theme, label))
}

// modifiedMark marks a request with edits not saved.
const modifiedMark = "●"

// namedKeys are the words of a hint that name a key, or join two.
var namedKeys = []string{"enter", "esc", "tab", "space", "left", "right", "home", "end", "backspace", "delete", "or"}

// keyWord reports whether w, a word of a hint, names keys and not what they
// do: a key with a modifier, or named keys and single characters, alone or
// joined with /.
func keyWord(w string) bool {
	w = strings.TrimSuffix(w, ",")
	if strings.Contains(w, "+") {
		return true
	}
	for _, part := range strings.Split(w, "/") {
		if utf8.RuneCountInString(part) > 1 && !slices.Contains(namedKeys, part) {
			return false
		}
	}
	return true
}

// SplitHint splits a hint into its keys and its action. A hint is its keys,
// one or more words that keyAfter takes for keys, then an action of one or
// more words. "type to filter" names no key and is all action.
func SplitHint(h string) (keys, action string) {
	words := strings.Split(h, " ")
	n := 0
	for n < len(words)-1 && keyAfter(words[:n], words[n]) {
		n++
	}
	return strings.Join(words[:n], " "), strings.Join(words[n:], " ")
}

// keyAfter reports whether w goes on with the keys before it, or starts
// them when there are none. A key's name that is also a word, such as
// delete, goes on only when it is joined to them, by a comma or by "or":
// "backspace, delete" is two keys, and in "Y delete everything" Y is the
// only one.
func keyAfter(before []string, w string) bool {
	if !keyWord(w) {
		return false
	}
	if len(before) == 0 || !slices.Contains(namedKeys, strings.TrimSuffix(w, ",")) || w == "or" {
		return true
	}
	last := before[len(before)-1]
	return strings.HasSuffix(last, ",") || last == "or"
}

// hint draws one hint of the footer, a dialog or help: its keys in the key
// style and what they do dimmed.
func (st styles) hint(h string) string {
	keys, action := SplitHint(h)
	if keys == "" {
		return st.dim.Render(action)
	}
	return st.key.Render(keys) + st.dim.Render(" "+action)
}

// hints draws hints separated by sep.
func (st styles) hints(hints []string, sep string) string {
	out := make([]string, len(hints))
	for i, h := range hints {
		out[i] = st.hint(h)
	}
	return strings.Join(out, st.dim.Render(sep))
}

// displayWidth is how many cells s takes on screen, measured by grapheme
// cluster: an emoji joined of several, a flag or a letter with a combining
// accent is one character, as wide as the terminal draws it.
func displayWidth(s string) int { return lipgloss.Width(s) }

// cutCells cuts s after its first n cells. head is those cells, then mark
// if anything was cut, and rest is what follows them. A character is a
// grapheme cluster as wide as displayWidth counts it, and is never split:
// one that the cut would split is in neither part, and split reports it.
// Every escape sequence of s is in both parts, so that each keeps its
// colours and ends them.
func cutCells(s string, n int, mark string) (head, rest string, split bool) {
	var h, r strings.Builder
	w, cut := 0, false
	for len(s) > 0 {
		seq, width := nextCell(s, nil)
		s = s[len(seq):]
		switch {
		case seq[0] == ansi.ESC:
			h.WriteString(seq)
			r.WriteString(seq)
		case !cut && w+width <= n:
			h.WriteString(seq)
			w += width
		case !cut:
			cut, split = true, w < n
			h.WriteString(mark)
			if !split {
				r.WriteString(seq)
			}
		default:
			r.WriteString(seq)
		}
	}
	return h.String(), r.String(), split
}

// cellsBetween is the cells of s from cell from up to cell to, with the
// escape sequences of all of s.
func cellsBetween(s string, from, to int) string {
	head, _, _ := cutCells(s, to, "")
	_, rest, _ := cutCells(head, from, "")
	return rest
}

// firstCells is the first n cells of s, which is at least that wide. A
// wide character that the cut would split is left out, and a space stands
// in its half, so that what follows starts in the right cell.
func firstCells(s string, n int) string {
	head, _, _ := cutCells(s, n, "")
	return pad(head, n)
}

// fromCell is s without its first n cells. A wide character that the cut
// would split is left out, and a space stands in its half, so that the
// rest is as wide as it was.
func fromCell(s string, n int) string {
	if n >= displayWidth(s) {
		return ""
	}
	_, rest, split := cutCells(s, n, "")
	if split {
		return " " + rest
	}
	return rest
}

// pad fills s with spaces to width cells.
func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(width-displayWidth(s), 0))
}

// truncate cuts s to width cells, ending it with … when anything was cut.
// It never splits a grapheme cluster: one that does not fit is left out.
func truncate(s string, width int) string {
	if displayWidth(s) <= width {
		return s
	}
	if width < 1 {
		return ""
	}
	head, _, _ := cutCells(s, width-1, "…")
	return head
}

// fit makes s exactly width cells wide.
func fit(s string, width int) string { return pad(truncate(s, width), width) }

// clean makes text from a file or an error safe to draw: control and escape
// characters become visible text, and so do newlines and tabs.
func clean(s string) string {
	s = rest.Sanitize(s)
	return strings.NewReplacer("\n", `\n`, "\t", `\t`).Replace(s)
}
