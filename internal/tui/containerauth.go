package tui

import (
	"strings"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// The auth of a collection or folder, in its settings: drawn and edited as
// a request's Auth tab is, with the same fields, labels and masking.

// authView is the auth, in three lines: its type, then its fields or, when
// it inherits, where it comes from.
func (d settingsDialog) authView(st styles, w int) []string {
	at := d.at()
	typ := strings.ReplaceAll(clean(string(d.auth.Type)), "_", " ")
	out := []string{d.labelled(st, "Auth", typ, at.kind == setType, false)}
	if inherits := d.auth.Type == core.AuthInherit; inherits && d.folder {
		out = append(out, sourceText(st, d.src))
	} else if inherits {
		out = append(out, pad("", valueX)+st.dim.Render("a collection that inherits has no auth"))
	}
	for _, f := range authFields[d.auth.Type] {
		focused := at.kind == setField && at.what == f
		v := authText(d.auth, f)
		text := fit(clean(v), w-valueX)
		if secretFields[f] {
			text = fit(masked(st, v, d.shown && focused, clean), w-valueX)
		}
		out = append(out, d.labelled(st, labels[f], text, focused, focused && d.edit.on))
	}
	for len(out) < authLines {
		out = append(out, "")
	}
	return out
}

// labelled is a line of the auth: label, then text, marked when focused,
// or the field being edited.
func (d settingsDialog) labelled(st styles, label, text string, focused, editing bool) string {
	if editing {
		text = d.edit.f.View()
	} else {
		text = st.element(text, focused)
	}
	return gutter(focused) + pad(label, labelW) + " " + text
}

// authText is the auth field w of a.
func authText(a core.Auth, w what) string { return texts[w].get(core.Request{Auth: a}) }

// setAuthText is a with its field w set to v.
func setAuthText(a core.Auth, w what, v string) core.Auth {
	r := core.Request{Auth: a}
	_ = texts[w].set(&r, v) // the auth fields take any text
	return r.Auth
}
