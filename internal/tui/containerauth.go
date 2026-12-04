package tui

import (
	"slices"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// The auth of a collection or folder, in its settings: drawn and edited as
// a request's Auth tab is, with the same fields, labels and masking.

// authView is the auth, in three lines: its type, then its fields or, when
// a folder inherits, where its auth comes from.
func (d settingsDialog) authView(st styles, w int) []string {
	at := d.at()
	out := []string{d.labelled(st, "Auth", choiceText(string(d.authType()), at.kind == setType), at.kind == setType, false)}
	if d.auth.Type == core.AuthInherit && d.folder {
		out = append(out, sourceText(st, d.src))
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

// authType is the auth type as the settings show it. Nothing is above a
// collection, so one that inherits has no auth: its type reads none.
func (d settingsDialog) authType() core.AuthType {
	if !d.folder && d.auth.Type == core.AuthInherit {
		return core.AuthNone
	}
	return d.auth.Type
}

// authTypes are the auth types the settings offer: a request's for a
// folder, and the same without inherit for a collection.
func (d settingsDialog) authTypes() []string {
	all := choices[wAuthType].values
	if d.folder {
		return all
	}
	return slices.DeleteFunc(slices.Clone(all), func(v string) bool { return v == string(core.AuthInherit) })
}

// turnAuth is the auth type n places after the one shown. A collection
// whose file says inherit gets that back when it comes round to none, so
// that nothing has changed.
func (d settingsDialog) turnAuth(n int) core.AuthType {
	t := core.AuthType(next(d.authTypes(), string(d.authType()), n))
	if t == core.AuthNone && !d.folder && d.saved.auth.Type == core.AuthInherit {
		return core.AuthInherit
	}
	return t
}

// authText is the auth field w of a.
func authText(a core.Auth, w what) string { return texts[w].get(core.Request{Auth: a}) }

// setAuthText is a with its field w set to v.
func setAuthText(a core.Auth, w what, v string) core.Auth {
	r := core.Request{Auth: a}
	_ = texts[w].set(&r, v) // the auth fields take any text
	return r.Auth
}
