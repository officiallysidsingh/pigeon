# Using pigeon

## Overview

pigeon is used in two ways. Both read and write the same
[workspace](workspace.md), so a request created in one is available in the
other.

- **The interface.** `pigeon` with no arguments opens a full-screen
  terminal interface for browsing, editing and sending requests, one at a time
  or a whole collection or folder. See [the interface](#the-interface).
- **The command line.** `pigeon run <request>` sends one saved request and
  prints the response, and `pigeon run <folder>` sends all of a collection or
  folder and prints how each request ended, for scripts and CI. See
  [the command line](#the-command-line).

```
pigeon [--home <dir>] [--debug]
pigeon run <request> [--env name] [--var name=value]... [--output body|full|json] [--no-history]
pigeon run <request or folder> [--bail] [--iterations n] [--delay time]
           [--data file] [--report junit|json=path]
pigeon list
pigeon version
pigeon help [command]
pigeon completion bash|zsh|fish|powershell
```

A request is named by its reference: the path of its file below
`collections/`, without the extension, such as `orders-api/create-order`.
`pigeon list` prints the references of every request.

Four environment variables are read:

| Variable | Used for |
| --- | --- |
| `PIGEON_HOME` | The workspace directory, when `--home` is not given. Without either, the workspace is `pigeon` in your home directory. |
| `NO_COLOR` | When set to any non-empty value, the interface uses no colour. |
| `VISUAL` | The editor `ctrl+o` opens; see [editing a REST request](#editing-a-rest-request). |
| `EDITOR` | The editor `ctrl+o` opens when `VISUAL` is not set. |

## The interface

### Starting the interface

`pigeon` with no arguments, and optionally `--home <dir>` or `--debug`,
opens the interface in the terminal's alternate screen. Quitting with `q` or
`ctrl+c`, which asks `Quit pigeon?` first, puts the terminal back as it was,
and so does a crash. A workspace
directory that does not exist is created.

### The layout

```
 pigeon                                                                 env: local (ctrl+e)  ? help
┌─ ▶ Collections ───────┐┌─ Request · Get order ───────────────────────────────────────────────────┐
│  ▾ go-notify          ││                                                                         │
│    gRPC Notify        ││  GET ▾       https://example.test/orders/1                  ctrl+s send │
│  ▾ orders-api         ││                                                                         │
│    ▾ v1               ││  [Body]  Params   Headers   Auth   Settings   Tests                     │
│>     GET  Get order   ││                                                                         │
│    GET  List orders   ││  Type             none                                                  │
│    POST Create order  ││                                                                         │
│                       ││                                                                         │
│                       ││                                                                         │
│                       ││                                                                         │
│                       ││                                                                         │
│                       ││                                                                         │
│                       │└─────────────────────────────────────────────────────────────────────────┘
│                       │┌─ Response ──────────────────────────────────────────────────────────────┐
│                       ││ No response yet.                                                        │
│                       ││                                                                         │
│                       ││                                                                         │
│                       ││                                                                         │
│                       ││                                                                         │
│                       ││                                                                         │
│                       ││                                                                         │
│                       ││                                                                         │
│                       ││                                                                         │
│                       ││                                                                         │
│                       ││                                                                         │
│                       ││                                                                         │
└───────────────────────┘└─────────────────────────────────────────────────────────────────────────┘
 enter open  n new  N new folder  / filter  H history  tab pane  ? help  q quit  r rename
```

- The top line shows the active environment and the key that changes it,
  `env: <name> (ctrl+e)`, or `env: none (ctrl+e)` (see
  [environments and variables](#environments-and-variables)).
- **Collections**, on the left, is the workspace tree: collections, then
  their folders and requests in their running order (`H` shows the [history](#history) there
  instead). `▾` marks an open collection or folder and `▸` a closed one;
  requests show their method, or `gRPC`. The selected row starts with `>`. A
  file that cannot be read is marked `!`, and selecting it shows the problem
  in the request pane in the words of `pigeon list`
  (`collections/api/bad.yaml, line 5: unknown field "metod"`).
- **Request**, top right, is an editor for the request opened with `enter`;
  its name is in the pane's title, and on the right of the title is how many
  of its variables have no value, for example `2 variables with no value`. See
  [editing a REST request](#editing-a-rest-request) and
  [editing a gRPC request](#editing-a-grpc-request).
- **Response**, bottom right, shows what came back from the last send. See
  [sending and the response](#sending-and-the-response).
- The bottom line hints the keys that do something where you are: it changes
  with the pane that has focus, with what is selected or focused in it, and
  with what is running. `c duplicate` shows only on a request, `a add`,
  `x remove` and `space on/off` only on a table, the gRPC keys only in a gRPC
  request, `↑/↓ scroll` only when the response is longer than its pane. The
  hints come in order of use: first the keys of a call that is running
  (`ctrl+x cancel`, and on a stream `ctrl+s send message` and
  `ctrl+d done sending`), then what the pane is for (`ctrl+s send` and
  `enter edit` in the request pane), then the keys that work in every pane,
  then the ones used least. The hint says what the key does on what is
  focused: `enter open` on a request and `enter open/close` on a collection
  or folder; `enter edit` on a text, `enter change` on a choice and
  `enter toggle` on a checkbox. A hint such as `[ ] tabs` or `g/G top/end`
  names two keys. When the window is too narrow for all of them, hints are
  left out from the end, but the first one, `? help` and `q quit` always
  stay. In a dialog the last hint, the way out (`esc close`), stays, and the
  ones before it go first; the dialog itself still lists every key. The line
  is not
  the whole list: [help](#help) shows every key of the pane. While the
  filter, a prompt or help is open, the line shows that prompt's own keys
  instead. A message takes its place until the next key. Errors, for example
  a name that is already taken, appear there and change nothing.

### Panes and focus

`tab` moves the focus to the next pane and `shift+tab` to the previous one.
The title of the pane with focus starts with `▶`, and in colour its border is
mauve as well. Each pane
has its own keys, listed in the [key reference](#key-reference); a few keys
work in every pane.

The interface is driven with the keyboard only. There is no mouse support:
clicking and the scroll wheel do nothing in it, and selecting text with the
mouse is left to your terminal.

One change to the workspace runs at a time. Saving a request counts as one,
and so do choosing, saving and deleting an environment, saving the settings
of a collection or folder, and reopening a history entry. While one runs the
bottom line says `working…` and the keys that would start another change
(`n`, `N`, `r`, `c`, `m`, `d`, `ctrl+s`, `o` on a history entry, and `enter`,
`ctrl+s` or `y` in the environment and settings dialogs) do nothing. Moving
around, filtering and help still work.

### The sidebar

`up`/`down` (or `k`/`j`) select a row, `right` or `l` opens a collection or
folder, `left` or `h` closes it or goes to the one holding the selected row,
and `enter` opens a request, or opens or closes a folder.
`g` or `home` selects the first row and `G` or `end` the last, and `pgup`
and `pgdown` move a page of the list; the history takes the same keys. They
are in help, not in the bottom line. When the list is longer than the
sidebar, its last row reads `↓ 3 more` while rows are hidden below, and its
first `↑ 2 more` once it has scrolled; the number counts the row the cue
stands on, and the selection is never on a cue. The history shows the same.

- **Filter** (`/`): typing filters the tree to the items whose name, or the
  name of something inside them, contains the text, ignoring case, and
  selects the first item whose own name matches. A collection or folder whose
  name matches is shown with everything in it. `enter` keeps the filter and
  gives the keys back to the tree, with the match still selected; `esc`
  clears it. A kept filter is shown above the tree as
  `/<text>  (esc clears)`: `esc` in the tree clears it and shows the whole
  tree again, with the selection on the same item (the folders above it are
  opened), and `/` edits it. When the sidebar is too narrow to show 12 cells
  of a long filter beside that, the row ends with `(esc)` instead. While a
  filter is kept the collections and folders it shows stay open: `enter`
  does not close them, and `left` or `h` on one goes to the one holding it,
  so nothing turns out collapsed when the filter is cleared. Folders inside
  a folder whose own name matches open and close as usual.
- **New request** (`n`): choose REST or gRPC with `left`/`right` or `r`/`g`,
  press `enter`, then type the name and press `enter`. It is created in the
  selected collection or folder, or in the one holding the selected request,
  and opened with its URL (for gRPC, its target) ready to type: the request
  pane has the focus and the line is being edited, so the next keys go into
  it, whatever they are.
- **New folder** (`N`): type the name and press `enter`. It is created in the
  same place as a new request, which the prompt's title names:
  `New folder in "orders-api"`. A name that starts with `/`, for example
  `/My API`, creates a collection instead, as the prompt says under its
  field: what follows the first `/` is the collection's name, so `/` alone
  creates nothing and says `Type a name first`. With nothing selected the prompt is `New collection`, and `N`
  creates one; the bottom line then hints it as `N new collection`.
- **Rename** (`r`): starts with the current name; confirming it unchanged
  changes nothing.
- **Duplicate** (`c`): copies the selected request as `<name> copy`.
- **Move** (`m`): `up`/`down` (or `k`/`j`) choose the destination collection
  or folder, `enter` moves, `esc` cancels. The one the item is in now comes
  first, marked `(current)`, and is the one chosen to start with: `enter`
  on it closes the dialog and changes nothing. Collections cannot be moved.
- **Reorder** (`J` and `K`, or `shift+down` and `shift+up`): moves the selected
  request or folder down or up among those beside it. The order is saved in the
  file of the collection or folder that holds them; see
  [the running order](workspace.md#the-running-order). At either end the bottom
  line says `Already last here` or `Already first here`. It does not leave its
  folder: that is `m`. While a filter hides rows it says
  `Clear the filter first (esc)`, and on a collection
  `Collections are in alphabetical order`.
- **Delete** (`d`): the question says what the item is and names it, as
  `Delete request "Get order"? This cannot be undone.`, shortening a very
  long name with `…`; the last line reads `y delete   n cancel`. `y` deletes;
  any other key cancels. Deleting a collection or folder deletes everything
  in it, so the question counts the folders and requests inside, at any
  depth: `Delete collection "api" with its 2 folders and 18 requests? This
  cannot be undone.` It then takes a capital `Y`, and the last line reads
  `Y delete everything   n cancel`: `y` deletes nothing and makes the
  question say `Press Y (shift+y) to delete everything.`, and any other key
  cancels. An empty collection or folder is asked about as a request is.
  Deleting a collection also deletes its [history](#history): every entry
  sent from one of its requests. When it has any the question says so,
  `Delete collection "api" with its 2 folders, 18 requests and its history?`
  (or `Delete collection "api" and its history?` for an empty one), and takes
  a capital `Y`. When the history cannot be counted the question says it goes
  too. Entries are matched by the collection's name on disk as it is now, so
  those sent before the collection was renamed stay. If the collection is
  deleted and its history cannot be, the bottom line says so. Deleting a
  request or a folder leaves the history alone: it is the only way back to a
  request deleted by mistake.
- **Run** (`R`): sends everything in the selected collection or folder, one
  request after another; see [the Runner](#the-runner).
- **Settings** (`e`): opens the settings of the selected collection or folder;
  see [collection and folder settings](#collection-and-folder-settings).

A key that has nothing to act on says so on the bottom line. With no row
selected, `n`, `enter`, `r`, `c`, `m`, `d` and `R` say `Nothing is selected.`, and
`Nothing is selected. Press N to create a collection.` when there are no
collections yet. `enter` on a prompt whose name is empty or only spaces says
`Type a name first` and leaves the prompt open.

The method drawn beside the open request is the one in the request pane,
saved or not: after changing `GET` to `POST` the row reads
`POST ● List orders` until the request is saved.

A name can be in any script. Two items in the same place cannot have the
same name, compared without regard to case: the bottom line then says
`"<name>" already exists here` and the prompt stays open with what was typed,
to be changed. Spaces before and after a name are not part of it. How a name becomes a file name, and so the
[reference](#the-command-line) `pigeon run` takes, is in
[the workspace layout](workspace.md#layout).

After a change, the item created, renamed, moved or copied is selected: the
folders above it are expanded, and a filter that would hide it is cleared.
Renaming or moving a folder keeps the request inside it open, and collapsed
folders stay collapsed. When a change is made but the running order cannot be
saved after it, the change stays and the bottom line says so:
`Renamed, but the order could not be saved: ` and why.

While a gRPC stream is open, opening or creating another request, renaming,
moving or deleting the open request (or a folder or collection holding it)
and quitting first ask `A stream is open. Cancel it? y/n`; see
[leaving an open stream](#leaving-an-open-stream). Duplicating the open
request does not ask and leaves the stream alone.

### Editing a REST request

```
┌─ Request · Create order ────────────────────────────────────────────────┐
│                                                                         │
│  POST ▾      {{base_url}}/v1/orders                         ctrl+s send │
│                                                                         │
│  [Body]  Params   Headers (2)   Auth   Settings   Tests                 │
│                                                                         │
│  Type             json                                                  │
│  {                                                                      │
│    "item": "book",                                                      │
│    "qty": 2                                                             │
│  }                                                                      │
└─────────────────────────────────────────────────────────────────────────┘
```

The first line holds the method, the URL and, dimmed, `ctrl+s send`, the key
that sends the request (it is a reminder, not something to select, and its
place is blank whenever `ctrl+s` would not send: while a send runs or a stream
finishes, on a stream that takes no more messages, and in a history entry). A request
with no URL yet shows `Type a URL, e.g. https://api.example.com/users` there,
dimmed, until you type one; it is never saved or sent. Below it is the tab
bar, where `Params`, `Headers` and `Tests` show how many rows are enabled; when
that does not fit, only the active tab does. The active
tab is bold and underlined; without colour it is in brackets, as the drawings
here show it. `[` and `]` change tab from anywhere in the pane, and so do
`left` and `right` on the tab bar (see below). In a window of 30 rows or more
a blank line stands above the first line, above the tab bar and below it; a
shorter window leaves them out so that no row of the tab is lost. The rest of
the pane is the active tab:

- **Body**: the type (none, json, text, form, multipart or file), then the
  JSON or text in a text area, the form or the multipart parts in a table,
  or the path of the file to send. Changing the type keeps what the other
  types held. On the path of a file, and on the `File` cell of a multipart
  part, `enter` opens the file browser and `i` types the path instead (see
  [Choosing a file](#choosing-a-file)).
- **Params** and **Headers**: tables of name, value and an enabled mark.
  Two headers are sent without being listed: `User-Agent: pigeon/<version>`
  and `Accept-Encoding: gzip`. An enabled header of the same name replaces
  either; a `User-Agent` header with an empty value sends none.
- **Auth**: the type (inherit, none, bearer, basic or api key) and its
  fields. A setting picked from a list, as the type is, reads `‹ inherit ›`
  while it has the focus: `left` and `right` change it. With `inherit` the line below says where the auth comes from, for
  example `inherits bearer auth from collection "orders-api"`, or
  `none set above`. The token, the password and the API key value are masked;
  see [secrets and masking](#secrets-and-masking).
- **Settings**: the timeout (a duration such as `30s`), whether to follow
  redirects, and whether to verify TLS certificates. A timeout that is not
  a duration is not thrown away: `enter` leaves the field open with what
  you typed and the bottom line says
  `Not a duration. Examples: 30s, 2m, 500ms`. Put it right, or press `esc`
  for the timeout it had; until then the request keeps that one.
- **Tests**: what a right answer looks like, and the values to take from it;
  see [checks and captures](#checks-and-captures).

The arrow keys move the focus the way they point, and what has it starts
with `>`. A request opens with the focus on its URL, the text changed most
(on the target, for gRPC). On the first line `left`/`right` move between the
method and the URL. `down` (or `j`) from either goes to the tab bar, where `left`/`right`
change tab, going round at the ends, and the bottom line shows `←/→ tabs`.
`down` again, or `enter`, goes into the tab, and `up`/`down` (or `k`/`j`)
move between its rows. `up` from the first row is the tab bar again, and
`up` from there the place on the first line you left. `enter` or `i` edits the text
there, with the terminal's cursor in it. In a one-line field (the URL, a
table cell, a field of a tab) `enter` stops editing and keeps the text, and
`esc` stops and puts back what the field held when you started, so the
request is no more changed than it was; the bottom line shows
`enter done  esc cancel`. In the body's text area, where `enter` starts a new
line, `esc` stops editing and keeps the text (`esc done`). While editing,
letters are typed, and `tab` goes on to the next cell in a table (see below),
does nothing in any other field and indents in the text area.
While editing, these keys act as commands: `ctrl+s`, `ctrl+x`, `ctrl+o`,
`ctrl+p`, `ctrl+g`, `ctrl+d`, `ctrl+e`, `esc` and `ctrl+c`. Every other key
types. One of them changes with the place: in a one-line field `ctrl+e`
goes to the end of the line, as `ctrl+a` goes to its start, and only in the
body's text area does it pick the environment. The cursor also moves a word
at a time; see the keys of [text fields](#text-fields). In a one-line field
a word ends at a space and at each of `/ ? & = . : # @ - _`, so that the
word keys stop at every part of a URL: from the end of
`http://127.0.0.1:8080/one/two?a=b`, back a word goes to before `b`, `a`,
`two`, `one`, `8080`, `1`, `0`, `0`, `127` and `http`; forward a word goes to
the end of each; and deleting a word takes `b`, then `a=`, then `two?`. In a
field that hides its value they go to its ends and delete all of it.

The same holds in the prompts and the filter: letters go into them, so `q`
types a `q`, and the terminal's cursor shows where. Text longer than the
field scrolls inside it. Pasted text goes into the name prompts and the
filter at the cursor, on one line: line breaks and tabs become spaces and
other control characters are dropped, and so are the line breaks around the
text, which a copied line often ends with. The spaces around it go too when
the field is empty, as for a URL copied with a space before it; in a field
that holds text they are kept, since there they may be meant. A paste into the body's
text area keeps its lines: `\r\n` and `\r` become line breaks, tabs become
two spaces (as the `tab` key types) and other control characters are dropped.
A paste onto a one-line text of the request that is not being edited (the
URL, a table cell, a field of a tab) starts editing it, with the pasted text
after what is there. Anywhere else a paste with nothing being edited is
ignored: pasted text never runs a command.

On the method, which is followed by a dimmed `▾`, `enter`, `i` or `space`
opens **Method**, a list of GET, POST, PUT, PATCH, DELETE, HEAD and OPTIONS,
then `Custom…`, with the request's method chosen. `up`/`down` (or `k`/`j`)
move, `enter` picks, and `esc` closes the list with nothing changed.
`Custom…` lets you type any other method: any word made
of letters, digits and the characters ``! # $ % & ' * + - . ^ _ ` | ~`` is
sent, in upper case (`purge` is sent as `PURGE`). Spaces and other
characters are refused with `Not sent: Unsupported method`. A method typed
this way is listed too, above `Custom…`. A history entry has no `▾` and no
list. `left` and
`right` do not change the method: they move along the first line. On a type or a
yes/no setting, `enter` or `space` changes it (`left`/`right` too, for a
type). A table has a dimmed line of headings over its columns, `Name` and
`Value` (and `File` for the parts of a multipart body); the focus never
goes there. On a tab that is a table (Params, Headers, a form body, a gRPC
request's Metadata) `a` adds a row below the focused one and starts editing
its name, wherever the focus is on the tab: on the method or the URL it adds the
row at the end of the table;
ending the edit with the row still empty (`esc`, or `enter` with nothing
typed) takes the new row away again, and so does sending or quitting while
it is still empty: a new row with nothing in it is never saved. While a
cell is edited the bottom line shows `enter done  tab next  esc cancel`:
`tab` keeps the text and edits the next cell, the value after the name and
then the name of the row below. From the last cell of the last row `tab`
adds a row and edits its name; when the row it leaves is empty it stops editing instead, as
`enter` does, so pressing `tab` on through a new row you did not fill ends
the editing and takes that row away, and empty rows never pile up.
`shift+tab` goes back: to the name from the value, and to the last cell of
the row above from a name; on the first cell of the table it stays where it
is. `esc` after `tab` puts back only the cell being edited; the cells
`tab` left keep their text. Outside editing `tab` and `shift+tab` change
pane as everywhere. A row with no name is kept but not sent: while it has
other text its name reads, dimmed, `no name, not sent`, which is only shown
and never saved. `space`
enables or disables the row and `left`/`right` move between its cells. `x`
deletes the row, and the bottom line says `Row "X-Trace" removed · u undo`:
`u` puts the row back where it was. Only the last row deleted can be put
back, and only until you change tab or change the body's or the auth's type
(or any other choice); the bottom line shows `u undo` for as long as it can.
After that `u` says `Nothing to undo.`

A request with edits not saved is marked `●` before its name, in the sidebar
and in the pane's title; editing a value back to what it was clears the
mark. Edits are saved when the request is sent, when another request is
opened, before the request is renamed, moved or duplicated, and when
quitting; deleting the request drops them. While a stream of the request is
open its edits are not saved, so a duplicate made then is of the request as
it was last saved, and the bottom line says
`Copied as last saved; the edits here are not saved while the stream is open.` A request that is not finished is
saved like any other: one with no URL yet, or a gRPC request with no target,
no method picked, or its discovery set to proto files with none listed yet,
can be left and come back to. What it lacks is checked
when it is sent; see [sending and the response](#sending-and-the-response).
Only a request that cannot be written is not saved, for example one whose
method was emptied: the bottom line shows the first problem and how many
more there are, and you stay on the request with your edits. Renaming or
moving the request, or a folder above it, keeps the edits.

Quitting with `q` or `ctrl+c`, from any pane and from help, first asks
**Quit**, `Quit pigeon?`, so that a key pressed by mistake does not end the
session: `y` or `enter` quits, and `n` or `esc` stays, with nothing changed
and nothing saved. `ctrl+c` again quits too. `q` asks only where it is not
typed into a field; `ctrl+c` asks from anywhere, closing a dialog that has
nothing to lose.

After the answer the open request is saved, finished or not, and pigeon
quits. Quitting asks one question, not two: when it has another to ask, that
one is asked instead of `Quit pigeon?`, and its answer goes on quitting. So
a request that is known not to be saveable (its method was emptied, or
another change is still running) asks
`"<name>" could not be saved: <reason>. Discard it?`, with the reason the
bottom line gave: `y` quits without the edits, and
`n` or any other key keeps them and stays. The same question follows
`Quit pigeon?` only when the file turns out not to be writable, which cannot
be known before trying. The environment editor and the
settings dialogs can still save theirs, and ask about that instead; see
[environments and variables](#environments-and-variables) and
[collection and folder settings](#collection-and-folder-settings); an open
stream asks whether to cancel it, and a [run](#the-runner) that goes on whether
to stop it. A quit that waits for one of those dialogs
to finish saving asks `Quit pigeon?` once it has.

`ctrl+o` on any other row says `Only text can be opened in the editor`.
`ctrl+o` on the body's text, or while editing it, opens the text in your
editor: the command in `$VISUAL`, or in `$EDITOR` when that is not set
(for example `code --wait`), or `vi`. The
text is written to a file only you can read, in a new private temporary
directory, and the terminal is handed to the editor; when it exits the file
is read back and the directory deleted. If the editor fails, the text stays
as it was and the bottom line says why. The temporary directory is removed
in every case.

Some bodies are edited only this way, because the text area could not hold
them exactly: a body of 10,000 lines or more, and a body the text area would
change in any way when loading it, for example one with a carriage return (as
in Windows line endings), a tab, another control character, the replacement
character U+FFFD or bytes that are not UTF-8. On such a body `enter` and `i`
leave it as it is and the bottom line says
`this body has tabs or special characters: press ctrl+o to edit it in your editor`
(or that it is too long). It is shown read-only, with tabs as spaces and
other special characters made visible as text such as `\x1b`, and it is saved
byte for byte as it is unless your editor returns different text.

#### Choosing a file

On the path of a file body and on the `File` cell of a multipart part,
`enter` opens a browser instead of the field:

```
┌─ /home/u ────────────────────────────────────────────────────────────────┐
│                                                                          │
│   docs/                                                                  │
│ > link-docs/                                                             │
│   locked/                                                                │
│   a.txt                                                              3 B │
│   b.json                                                             2 B │
│   broken                                                     broken link │
│   link-a                                                             3 B │
│                                                                          │
│ ↑/↓ move · enter open · ← parent · H hidden · esc close                  │
└──────────────────────────────────────────────────────────────────────────┘
```

The title is the directory shown, cut from the left when it is long.
Directories come first and end with `/`; a file has its size, and a link is
followed (one that leads nowhere says `broken link` and cannot be opened).
`up`/`down` (or `k`/`j`), `pgup`/`pgdown` and `g`/`G` move. `enter` or
`right` enters a directory, `left` or `backspace` goes to its parent, and
`enter` on a file chooses it: its full path goes into the cell, and the
browser closes. `esc` closes it with nothing changed. Names that start with
a dot are hidden until `H` is pressed; `H` again hides them, and while they
are shown a line under the list says so.

The browser starts in the directory of the path already in the cell when
that path is absolute and its directory exists, otherwise in your home
directory, or the directory pigeon was started in when there is none. A
directory that cannot be read shows why (the title has its path); `left`
still goes back.

The data file of [a run](#the-runner) is chosen in the same browser, which then
goes back to the run's choices.

`i` types the path instead, as in any other field. That is the way to enter
a path with a `{{variable}}` in it, or one relative to the directory pigeon
is started in. A paste on the cell starts typing too. A history entry has no
browser.

### Checks and captures

The **Tests** tab, the last of every request, holds two tables: the checks, which
say what a right answer looks like, and the captures, which take a value out of
it. The fields, the conditions and how values compare are in
[the workspace guide](workspace.md#checks-and-captures).

```
┌─ ▶ Request · Create order ──────────────────────────┐
│  POST ▾      {{base_url}}/v1/orders     ctrl+s send │
│  Body  Params  Headers  Auth  Settings [Tests (4)]  │
│       Check   Where         Condition  Value        │
│  [x]  status                equals     201          │
│ ![x]  body   >$.[           exists                  │
│  [ ]  time                  less than  500ms        │
│       Capture    From    Where               Secret │
│  [x]  order_id   body    $.id                [ ]    │
│  [x]  session    header  X-Session           [x]    │
└─────────────────────────────────────────────────────┘
```

The keys are those of the other tables: `a` adds a row to the table the focus is
in, or a check from anywhere else on the tab, `x` removes one, `u` puts it back
and `space` switches it on or off. The differences are:

- **`enter` on a subject, a condition or a source** (`Check`, `Condition` and
  `From`) opens a list of what fits the request; on `Secret` it switches the
  mark. On the other cells it edits the text. A cell that does not apply, as
  the place of a status, is blank and passed over, and `tab` while typing goes
  to the next cell that holds text.
- **A new check** reads `status equals`, with the cursor in its value. To check
  something else press `enter`, which keeps the row as it is, and go left to the
  subject. `esc` with nothing typed takes the new row away. A new capture is of
  the body (the first message, for gRPC), with the cursor in its name.
- **Another subject** keeps the place, the condition and the value as far as they
  apply to it; the rest is cleared, and so is the value when the condition
  chosen takes none (`exists` and `does not exist`).
- **A row that cannot work**, with no value, a wrong path or a wrong regular
  expression, has a `!` before it, and with the focus on it the bottom line says
  why: `This check will fail: no value`. It is saved all the same and fails
  when the request is sent. A row that is switched off is not marked. What
  a `{{variable}}` holds is not looked at before the request is sent.

After a send the response pane has a last tab, **Tests**, too, which says how
each ended:

```
┌─ Response ─ 1 check failed · 201 Created · 48ms · 212 B ┐
│  Body   Headers (6)  [Tests (3/4)]                      │
│ PASS  status equals 201                                 │
│ FAIL  body $.status equals pending                      │
│       got "shipped"                                     │
│ PASS  time less than 500ms  48ms                        │
│                                                         │
│ Captured                                                │
│ order_id  ord_81f2                                      │
└─────────────────────────────────────────────────────────┘
```

- The tab counts the checks that passed and the values captured, out of all that
  are switched on, in red when one failed. The pane's title starts with how many
  failed, so you see it without leaving the body.
- When all checks pass on an error status, such as a 404 you expect, the status
  is not coloured as an error.
- A capture that found nothing is listed as failed; a secret shows as `***`.
- `----` and `not checked` mark what could not be checked because the response
  broke off. A call that brought no answer has no tabs, and the pane says
  `Not checked: 2 checks and 1 capture.` under the reason. A stream is judged
  when it ends.

[`pigeon run`](#checks-and-captures-in-pigeon-run) prints the same results.

A captured value can be used right away: `{{order_id}}` has a value in every
request of the same collection sent with the same environment, until pigeon
closes. [Variables](workspace.md#variables) says when it is forgotten sooner.
To keep one, press `s` on the Tests tab of the response: it is written to the
environment **the request was sent with**, even when you have picked another
since. With several values a list asks which. pigeon asks before it replaces
another value, and always before it saves a secret, because the environment's
file holds the real value; the variable is then marked secret. A request sent
with no environment has nowhere to save to, and a history entry does not hold
the whole value.

### Editing a gRPC request

A gRPC request opens in the same editor as a REST request, and is saved,
marked `●` and checked the same way.

```
┌─ ▶ Request · Notify ────────────────────────────────────────────────────┐
│                                                                         │
│   localhost:50051                   notify.v1.Notifier/Send ctrl+s send │
│                                                                         │
│  [Message]  Metadata   Auth   Settings   Tests                          │
│                                                                         │
│ >{                                                                      │
│    "text": "hello"                                                      │
└─────────────────────────────────────────────────────────────────────────┘
```

The first line holds the target, the method as `service/method` (or
`pick a method` when none is chosen) and `ctrl+s send`. A request with no
target yet shows `host:port, e.g. localhost:50051` in its place, dimmed, or
just `e.g. localhost:50051` where there is less room.
When the pane is too
narrow the method loses the start of its service, as `…Notifier/Send`, so
that its own name stays visible. `enter` on the target edits it; `enter` on
the method opens the picker. `left`/`right` move between the two, and `down`
goes to the tab bar, as in a REST request. The tabs are:

- **Message**: the request message as JSON, coloured, in the same text area
  as a REST body and under the same rule: a message the text area cannot hold
  exactly is edited only with `ctrl+o`.
- **Metadata**: a table of names, values and enabled marks, as headers are.
- **Auth**: as for REST.
- **Settings**: the TLS mode (plaintext, tls or tls insecure), the discovery
  source (reflection or proto), and, for proto, the proto files and the
  import paths, one path a row (`a` adds, `x` deletes; `{{variables}}` may be
  used), then the timeout. A blank timeout means none for a stream and 30
  seconds for a unary call, as the field says when it is empty.
- **Tests**: as for REST; see [checks and captures](#checks-and-captures).

#### Picking a method

`ctrl+p` saves the request (a request that cannot be saved says why in the
bottom line instead) and opens **Pick a method**, which shows `Discovering…`
while it asks the server by reflection, or reads the proto files; `esc`
cancels it. With no target yet nothing is discovered, whichever the source
(for `proto` too, though the files could be read without a server): the
dialog says `Enter the server address (host:port) first.`, and `esc` closes
it and starts editing the target, so that the address can be typed at once. The saved request is checked whole before anything is discovered: with
the source `proto` and no proto file listed the dialog says
`Proto discovery needs at least one proto file`. Then it lists every method as `service/method`, with its kind
beside it (`unary`, `server stream`, `client stream` or `bidi`), in the order
the server gives them:

```
┌─ Pick a method ──────────────────────────────────────────────────────────┐
│                                                                          │
│ /                                                                        │
│                                                                          │
│ > grpc.health.v1.Health/Check                              unary         │
│   grpc.health.v1.Health/List                               unary         │
│   grpc.health.v1.Health/Watch                              server stream │
│                                                                          │
│ type to filter · ↑/↓ choose · enter pick · ctrl+r rediscover · esc close │
└──────────────────────────────────────────────────────────────────────────┘
```

Typing filters the list to the names that hold the text, ignoring case. What
discovery learned is kept for the session; `ctrl+r` forgets it and asks
again. A failure is shown in the picker in the words the response pane uses
for it, such as
`Could not connect to 127.0.0.1:50051: connection refused. Is the server running?`
for a server that is down, with `ctrl+r retry`.

Picking a method sets the request's service and method. When the message is
empty (or only spaces) it is filled with a template of the method's input:
every field at its zero value. A message that is still the template of the
method chosen before, exactly as it was filled in, is replaced with the new
method's template too. Anything else is kept, and the bottom line says
`Message kept. ctrl+g replaces it with the new method's template`.

`ctrl+g` puts that template in the message: it saves the request and looks
the method up, and while it does the bottom line says
`looking up the method…`; `ctrl+x` or `esc` stops it, and another `ctrl+g`
does nothing. Then an empty message is filled at once, and another one is
replaced after `Replace the message with a template? y/n`. The result is
dropped, changing nothing, if anything moved on meanwhile: another request
or method was chosen, a dialog opened, or a send started; opening a dialog,
another request, a send or quitting also stops the look-up. With no method
chosen `ctrl+g` says `pick a method first (ctrl+p)`, and while a stream is
open it says `ctrl+g works once the stream has ended`.

### Sending and the response

`ctrl+s` saves the open request and sends it with the environment shown at
the top, then records it in the [history](#history) as `pigeon run` does.
While it runs the response pane shows `Sending…` and the time taken, in
the units the title will give it (`Sending… 300ms`, `Sending… 1.2s`);
`ctrl+x` cancels it, and a second `ctrl+s` does nothing. Opening another
request cancels a send that is running.

The response pane's title shows the status, coloured by its class (2xx
green, 3xx sky, 4xx peach, 5xx red), the time taken and the size, as in
`201 Created · 48ms · 212 B`. A request with [checks](#checks-and-captures) that
failed says so first: `1 check failed · 201 Created`. The time is said in the
unit that fits it:
`48ms` below a second, `5.0s` from one second and `1m 05s` from a minute.
Its tabs are **Body** and **Headers**,
and **Tests** when the request has checks or captures (`[`/`]`); the active tab is bold and underlined, or in brackets without
colour. `up` from the top of the response moves to the tabs, which then
start with `>`: there `left`/`right` change tab, going round at the ends,
and `down` or `enter` comes back to the response. Every other key of the
pane works from the tabs as well. In a window of 30 rows or more a blank
line stands under the tabs. Every new response opens on
its first tab, whichever tab the last one was left on, so that a body or an
error is never hidden behind the headers:

- The body is formatted for its type (JSON is indented) and coloured when it
  is JSON, XML, HTML or another type the interface knows, unless it is larger
  than 1 MiB. A body that is not text reads
  `binary body, <content type>, <size>`, and one cut at 10 MiB starts with
  `showing the first 10 MiB of <size>`.
- The headers are one `Name: value` line each.

Control characters and escape sequences in the response are shown as text
(`\x1b`), never sent to the terminal. Long lines are wrapped to the pane, on
whole characters, in the body, the headers, the trailers and the messages of
a stream; each row that continues a line starts with a dim `↪ `. `w` turns
wrapping off, for the rest of the session and for every response, and on
again; the bottom line hints `w unwrap` while lines are wrapped and `w wrap`
while they are cut. `y` still copies the text as it is, not as it is wrapped.
`up`/`down`, `pgup`/`pgdown`, `home`/`end` (or `g`/`G`) scroll. With wrapping
off a line wider than the pane is cut: it ends with a dim `…` in its last
cell, `left`/`right` scroll it sideways, and once scrolled it starts with a
`…` too; a wide character is never drawn by halves. (`left` and `right` do
nothing while lines are wrapped.) When the tab has more rows than the pane,
its bottom border says which lines are in view, as `1-12 of 250,001`, counting
the lines of the text, not the rows they wrap to (`messages 1-8 of 13` on a
stream); it says nothing when everything fits. `z` expands the response to
the whole window and restores it; `tab` restores it and moves on.

`/` searches the tab shown, in a response and in the response of a history
entry, and nowhere else (in the tree `/` is still the filter). The prompt
opens in the bottom border, and while it is open every printable key types,
`q`, `n` and `w` too. It matches the text literally, not as a pattern, and
ignores case unless the query has a capital letter. `enter` keeps the search
and jumps to the first match at or below the top line shown; when there is
none below, it wraps to the first match and says `Search wrapped to the top`.
`esc` clears the prompt without searching. With a search kept, every match is
marked (in reverse video with `NO_COLOR`), the one in hand brighter, and the
bottom border says where it is, as `match 3 of 17 · 120-131 of 250,001`.
`n` and `N` go to the next and the previous match, wrapping round (`Search
wrapped to the top` or `to the bottom`); `esc` clears the search. A query that
is nowhere in the tab says `No match for "xyz"`. Matches are found in the
text as it is shown, not in the escape codes of its colours, and a match
split across two rows of a wrapped line is marked on both. In a stream the
search follows the messages as they arrive. Switching tabs with `[` and `]`
keeps the query and searches the tab now shown.

A Headers or Trailers tab with nothing in it says `No headers.` or
`No trailers.`

`y` copies what the tab shows to the clipboard, with the terminal's OSC 52
escape and the system clipboard:

- **Body**, or a gRPC call's **Message**: the text as it came (indented when
  it is JSON), not made safe to draw. A body that is not text is not copied:
  `The body is not text, so it cannot be copied`.
- **Headers** and **Trailers**: one `Name: value` line each, as drawn.
- **Tests**: the lines as drawn, a captured secret as `***`.
- **Messages**, of a stream that is running or has ended, or of one in the
  history: one line of JSON for each message the tab still holds, oldest
  first, such as
  `{"direction":"received","at":"2026-11-30T10:00:00.002Z","message":{"number":2}}`.
  `direction` is `sent` or `received`, `at` is in UTC, and `message` is the
  message on one line (a string when it is not JSON).

The bottom line says what was copied once the clipboard has taken it:
`Copied the body`, `Copied the message`, `Copied 6 headers`,
`Copied 2 trailers`, `Copied the test results` or `Copied 13 messages`. A copy that is not the whole
thing says so: `Copied the first 10 MiB of the body` for a body that was cut
at the limit, and `Copied the last 10000 of 12345 messages` for a stream
that no longer holds its first messages.

The terminal is asked only for text of up to 100 KiB: a longer escape is
dropped or cut by many terminals. When the system clipboard did not take
the text the terminal has still been asked, and the line says only that:
`Sent the body to the terminal (OSC 52); no system clipboard` on a machine
that has none, or
`Sent the body to the terminal (OSC 52); the system clipboard could not be written`.
Text too long to send that way is then not copied at all:
`Too large to send to the terminal's clipboard (2.3 MiB); no system clipboard`.
See [copying over SSH](#copying-over-ssh). On a tab with nothing to copy, and
before there is a response, `y` says `Nothing to copy`.

When a send brings no response, the pane says which kind of failure it was
on one line, then what happened and, where there is something to do, what to
do next:

| The pane says | When |
|---|---|
| `Not sent:` `The request has no URL. Select the URL line and press enter.` | a REST request has no URL yet |
| `Not sent:` `The request has no server address. Select the target line and press enter.` | a gRPC request has no target yet |
| `Not sent:` `No value for {{base_url}}, {{trace}}. Pick an environment (ctrl+e) or add them to one.` | variables of the request have no value |
| `Not sent:` `The JSON body is not valid at line 1, column 1: <detail>. (Body tab)` | the body's type is `json` and its text is not JSON |
| `Not sent:` `The URL must start with http:// or https://.` | the URL is for something else, such as `ftp://x` or `mailto:a@b.c` |
| `Not sent:` and the problem | anything else that stops the send, such as an environment that does not exist |
| `Timed out:` `No complete response after 2s. The timeout is in the Settings tab.` | the request's timeout passed |
| `Cancelled after 1.2s.` | `ctrl+x` cancelled it; this is a note, not in the error colour |
| `Failed:` `Could not connect to 127.0.0.1:1: connection refused. Is the server running?` | nothing listens at the address |
| `Failed:` `Could not connect to <host>: no such host.` | the name has no address |
| `Failed:` `Could not connect to <host>: <error>` | the connection failed another way, a TLS certificate that is not trusted included |
| `Failed:` and the error | any other failure |

These lines are wrapped to the pane as wide as it is, and wrapped again when
the window changes size. The host is the one the request names, with its variables resolved and its
secrets replaced by `***`. For a gRPC request the name of a server that does
not exist is reported as `no such host` too, and `<error>` is the cause
alone, without what the gRPC library wraps it in. When nothing was sent the request is saved all the
same.

A REST request that fails after its response began (the timeout passes, or
the connection drops, while the body is still arriving) shows the headers and
the part of the body that arrived, under the failure on one or more lines, as
`Timed out: No complete response after 2s. …`, and the line
`Received before the failure:`. Its title says `failed after 200 OK` in the
error colour in place of the status, or `cancelled after 200 OK`, as a note,
when `ctrl+x` cancelled it.

A URL that names no scheme is sent with `http://` in front:
`localhost:8080/health` goes to `http://localhost:8080/health`, and
`//host/x` to `http://host/x`. The saved request keeps what you typed, and
the history shows the URL that was used. See
[a URL without a scheme](#a-url-without-a-scheme) for what is refused.

#### Unary gRPC calls

`ctrl+s` saves the request and finds out what kind of method it calls,
showing `Discovering…` (`ctrl+x` cancels); a unary method is then sent as a
REST request is, and recorded in the history. A request with nothing filled
in asks for the server address first (`Not sent:` `The request has no server
address. Select the target line and press enter.`); one with an address and no
method says `Not sent:` `Pick a method first (ctrl+p).`

The response's title shows the status and the time taken, as `OK · 12ms` (OK
in green, any other code in red). Its tabs are **Message**, **Headers** and
**Trailers**. The message is indented and coloured; for an error status the
Message tab shows the status's message and then each detail, indented when it
is JSON. `y` copies the message as it came, or the status's message and
details.

### Streams

For a streaming method `ctrl+s` opens a stream (the title says
`opening…`), and the response pane shows its messages as they arrive:

```
┌─ Response ────────────────────────────────────── streaming · 4 messages ┐
│ [Messages]                                                              │
│                                                                         │
│ #1  10:00:00.120  ↑                                                     │
│   {                                                                     │
│     "text": "hello"                                                     │
│   }                                                                     │
│                                                                         │
│ #2  10:00:00.245  ↓                                                     │
│   {                                                                     │
│     "text": "hello",                                                    │
│     "metadataKeys": [                                                   │
│       "user-agent"                                                      │
│     ]                                                                   │
└─────────────────────────────────────────────────────────────────────────┘
```

Each message has its number, counted from 1 across both directions, its time
in your time zone, and `↑` for a message sent (sapphire) or `↓` for one
received (green), then its JSON, indented. A message larger than 64 KiB is
shown cut, uncoloured, with `… message truncated for display (<size>)`. The
view follows the newest message until you scroll up; `G` or `end` follows it
again, and so does scrolling down to the end. The newest 10,000 messages are
kept; once more have arrived the first line says how many earlier ones were
dropped, and the numbers go on counting.

Until the first message the pane says which keys work on the stream:
`No messages yet. ctrl+s sends the message above · ctrl+d finishes sending · ctrl+x cancels`,
or `No messages yet. ctrl+x cancels` for a server-streaming method and once
the sending side is closed (with the response expanded to the whole window
it says `the message`, without `above`). The bottom line starts with the same keys while
the stream is open, in every pane.

While the stream is open only the **Messages** tab exists. When it ends the
title shows the status, how many messages there were and how long it took
(`OK · 4 messages · 1.5s`), and **Headers** and **Trailers** appear; an
error status's message and details follow the messages. A stream that failed
without a status shows why after the messages, worded as for any other send,
and the title `ended · <n> messages`; one that was cancelled shows the note
`Cancelled after <time>.` and the title `cancelled · <n> messages`. The stream is then recorded in the history, with the
messages kept; a failure to record is shown in the bottom line.

`ctrl+x` cancels the stream (the title says `closing…` until its last events
are in). Until the stream has closed and been recorded the bottom line says
`finishing the stream…`. While it is open the request's fields other than the
message cannot be changed: the bottom line says
`Cancel the stream (ctrl+x) to edit the request`. A field or a table cell
still being edited when the stream opens is left then, with its text, as
`enter` leaves it. Edits to the message are
kept, and once the stream has ended they are saved as any other edits are:
when the request is next sent, when another is opened, or on quitting.

#### Composing messages

For client streaming and bidirectional methods the Message tab composes the
next message. `ctrl+s`, in the tab or while editing the message, sends it on
the open stream without saving anything, and the text stays for the next one.
It is sent as you typed it: variables are not replaced in it. A list of
[`messages`](workspace.md#a-grpc-request) in the request's file is for
`pigeon run` and [the Runner](#the-runner): it is not shown or sent here, and
saving the request keeps it.
A message that is not valid for the method shows `The message is not valid
JSON for this method (line 2, column 24).` in the bottom line, with its position
when the parser gives one and never the text found there, and the stream stays
open. `ctrl+d` closes the sending
side (`Sending side closed`), which tells the server you are done; after it
`ctrl+s` sends nothing and says `Sending side closed`. Sends and the close
happen one at a time, in the order you pressed the keys, however quickly;
`ctrl+x` drops any still waiting. A server-streaming method takes only its
first message, so there `ctrl+s` and `ctrl+d` say
`This method takes a single request message`.

#### Leaving an open stream

Opening or creating another request, renaming, moving or deleting the open
request (or what holds it), and quitting all ask
`A stream is open. Cancel it? y/n` first. `y` cancels the stream, waits for
it to close and be recorded, and only then goes on; when quitting, unsaved
edits are saved or asked about after that. `n` stays. Duplicating the open
request does not ask.

While a stream is finishing (closing after `ctrl+x`, or being recorded after
it ended) those actions do not ask: the bottom line says
`finishing the stream…` and the latest one waits, then runs once the stream
is recorded, closing any prompt you opened meanwhile. `q` or `ctrl+c` again
does not quit sooner, and `ctrl+s` sends nothing until the stream is
recorded. If the open request is removed meanwhile, a waiting quit still
happens, while a waiting change to that request is dropped and the bottom
line says so. If the open request is deleted from outside pigeon while its
stream is open, the stream is cancelled and not recorded; a leave question
that was open is closed, and the quit or the other request it was asked for
goes on. When a question cannot be shown because another is open, the bottom
line says `answer the open question first`.

### The Runner

`R` on a collection or folder in the sidebar runs everything in it, in the
[running order](workspace.md#the-running-order), as
[`pigeon run`](#running-a-collection) does. On a request it runs the folder
or collection that holds it. First it asks how:

```
┌─ Run "orders-api" ─────────────────────────────────────────────┐
│                                                                │
│   Requests        3                                            │
│ > Environment     staging                                      │
│   Iterations      1                                            │
│   Data file       users.csv (2 rows)                           │
│   Delay           none                                         │
│   On a failure    [go on]  stop                                │
│                                                                │
│ ↑/↓ move · ←/→ change · ctrl+s run · esc cancel                │
└────────────────────────────────────────────────────────────────┘
```

- **Environment** starts as the active one. Changing it here is for this run
  only.
- **Iterations** and **Delay** are typed: `enter`, the value, `enter`. A delay
  is written as `500ms` or `2s`. They do what `--iterations` and `--delay` do.
- **Data file** is a CSV or JSON file, chosen with `enter` in the
  [file browser](#choosing-a-file); `x` takes it out. Everything runs once for
  each of its rows, as described in [data files](#data-files).
- **On a failure** goes on with the next request, or stops the run there, as
  `--bail` does.

`ctrl+s` saves the open request, reads every file, and only then sends the first
request. When something cannot be read, nothing is sent, and the reason is shown
under the line it belongs to.

The results then fill the window, each as it arrives:

```
┌─ Run · orders-api · staging ──────────────────────────────────────── 4 of 6 ┐
│ Row 1 of 2                                                                  │
│   PASS  v1/get-order  200     48ms  2 checks                                │
│   FAIL  list-orders   200     48ms  1 check failed                          │
│   ERR   create-order                Not sent: No value for {{path}}.        │
│                                                                             │
│ Row 2 of 2                                                                  │
│ > PASS  v1/get-order  200     48ms  2 checks                                │
│   ...   list-orders                                                         │
│                                                                             │
│ 2 passed, 2 failed                                                    144ms │
└─────────────────────────────────────────────────────────────────────────────┘
```

- `PASS`, `FAIL`, `ERR` and `SKIP` mean what they do in
  [`pigeon run`](#running-a-collection). `STOP` is a request that was
  cancelled, and `...` the one being sent.
- The newest result stays selected until you move; `G` follows the run again.
  When a line has no room for the whole reason, it is shown above the totals
  while that result is selected.
- `f` shows only what failed, and everything again.
- `enter` opens a result: its entry in the [history](#history), with the request
  as it was sent, the response and the checks. `H` goes back to the results. The
  run goes on meanwhile, and the top line shows how far it is, `run 4 of 6`. A
  request that was not sent has no entry, and neither has one whose entry was
  deleted since; the bottom line says so.
- `ctrl+x` stops the run: the request being sent is cancelled, and the results
  stay. `esc` or `q` asks `Stop the run? y/n` first, and quitting asks too.
- Once the run has ended, `r` runs again with the same choices, reading the files
  afresh, and `esc` closes the results. They are not kept after that, but the
  history has every request that was sent.

A value [captured](#checks-and-captures) in a run is used by the requests after it
in that run only: the values the interface holds are neither used nor changed.
Reports for CI are written by [`pigeon run`](#reports-of-a-run) only.

### Environments and variables

An environment is a named set of variables. `ctrl+e` opens the environment
picker anywhere (also while editing a field, but not over another prompt):

```
┌─ Environment ────────────────────────────────────────┐
│                                                      │
│ /                                                    │
│                                                      │
│   none                                               │
│ > staging ✓                                          │
│   local                                              │
│                                                      │
│ type to filter · ↑/↓ choose · enter select           │
│ ctrl+n new · ctrl+t edit · ctrl+d delete · esc close │
└──────────────────────────────────────────────────────┘
```

It lists `none`, then the environments by name; `✓` (in green) marks the
active one, `none` included when no environment is active, and the picker
opens with the cursor on it. Typing filters the list, `up`/`down` choose and
`enter` makes the chosen one active: it is written to `config.yaml`, and the
top line changes once it is written. `ctrl+n` asks for the name of a new
environment and opens the editor on it; saving it there also makes it the
active one. `ctrl+t` opens the editor on the
chosen environment; `ctrl+d` asks `Delete environment "<name>"? y/n` and
deletes it on `y`. Deleting the active environment makes it `none`. Plain
letters are typed into the filter, so these are `ctrl` keys. `esc` closes the
picker.

At start-up the environment named in `config.yaml` is used if it still
exists, found as `--env` finds one: by its name or, when no environment has
that name, by its file name exactly as written. The top line shows the
environment's own name. Otherwise `none` is used. Either way `config.yaml`
is left as it is until you pick one. The environment can be changed while a request is being sent or
a stream is open; the change applies to the next send.

The **environment editor** fills the window. It holds the name, then a table
of variables with their name, value and whether they are secret:

- `up`/`down` (or `k`/`j`) move between the name and the rows, and
  `left`/`right` between a row's name and value.
- `enter` (or `i`) edits the name or the cell; `enter` stops editing,
  keeping the text, and `esc` stops without it.
- `a` adds a row below and edits its name; `x` deletes the row. A new row
  left with no name and no value when its editing ends is taken away again.
- While a cell is edited, `tab` keeps the text and edits the next cell, and
  `shift+tab` the one before, as in [a request's tables](#editing-a-rest-request):
  from the last cell of the last row `tab` adds a row, or stops editing when
  the row it leaves is empty.
- `space` or `s` marks the row secret, or not. See
  [secrets and masking](#secrets-and-masking).
- `ctrl+s` saves the environment (it never sends the request while the editor
  is open); `esc` closes the editor, asking `Save changes to "<name>"?`
  when there are changes: `s` saves them and closes, `d` drops them and
  closes, and `esc` returns to the editor (the last line reads
  `s save   d discard   esc cancel`; no other key answers). A save that
  cannot be done, because a variable has no name for example, returns to
  the editor, which says why.
  Quitting (`ctrl+c`, or `q` in a window too small to draw the editor) asks
  the same question first, also when the only change is text still being
  typed in the name or a cell, which `s` saves with the rest: `s` saves and `d` drops the changes, and either
  goes on quitting, which
  may then ask about the open request; `esc` returns to the editor. Quitting
  while the environment is being saved waits for the save (the bottom line
  says `saving…`), then asks `Quit pigeon?`, or, if the save failed, stays in
  the editor showing why. With no changes, `ctrl+c` closes the editor and
  asks `Quit pigeon?`.

Saving checks the environment first and highlights what is wrong: it needs a
name, every variable needs a name that can be referred to (a letter or `_`,
then letters, digits, `_`, `.` or `-`), and no two variables may have the
same name. A changed name renames the environment, and the active
environment follows it; a name another environment has is refused with
`"<name>" already exists here`. After a save, and after a
delete, what the open request's variables can be is read again.

Saving a new environment makes it the active one, whichever was active
before: it is written to `config.yaml`, the top line shows it, and the bottom
line says `Saved and switched to environment "<name>"`. If `config.yaml`
cannot be written the environment is saved all the same, the one that was
active stays, and the bottom line says
`Saved environment "<name>", but could not switch to it:` and why. Saving an
environment that already existed says `Saved environment "<name>"` and
leaves the active one alone.

#### Variables in a request

A reference such as `{{base_url}}` is replaced when the request is sent; see
[variables](workspace.md#variables) for where values come from. In the
editor, references are coloured where the engine fills them in: the URL, the
tables, the checks and captures, the body's text, the gRPC target, metadata and paths, and the auth
fields. A reference with a value in the active environment, the
collection's variables or [captured](#checks-and-captures) from a response is drawn in the variable colour, one with none in red
and underlined, and the pane's title says how many have none, for example
`2 variables with no value`. A gRPC message keeps its JSON colours, so its
references are not marked there, but they are counted in the title.
`{{$uuid}}`, `{{$timestamp}}`, `{{$isoTimestamp}}` and `{{$randomInt}}` are
[built in](workspace.md#built-in-variables) and always have a value. Other text
in braces, such as `{{$other}}`, is left as it is. While
a field is being edited its text is not marked.

What the variables can be is read again when a request is opened, when the
environment changes, as you edit the request, when a send captures a value and
when an environment or a collection's settings are saved; if it cannot be read the bottom line says
why and nothing is marked as having no value. The count is made by the same
rules a send uses, so it includes variables the auth inherited from a folder
or the collection needs. Sending still checks the variables and reports the
missing ones.

### Secrets and masking

The bearer token, the basic password and the API key value are drawn as
`••••••••` (eight bullets, whatever their length) unless they are empty or
hold a single reference such as `{{token}}`, which shows nothing secret and
is drawn as it is. `v` on such a field shows it until the focus leaves it
(another row, another tab or another pane) or `v` is pressed again. While one
of these fields is edited each character shows as a bullet unless it was
revealed with `v` first, whatever it held: text typed over `{{token}}` may be
a secret. Nothing secret is copied or written to a file for your editor: `y`
and `ctrl+o` do nothing on these fields.

The value of a variable marked secret, in an environment or in a
collection's variables, is masked the same way: `••••••••` unless it is empty
or a single reference. `v` shows it until the focus leaves the row, and while
it is edited each character shows as a bullet unless it was shown first.
Marking or unmarking a row secret hides its value again, and `v` does nothing
on a value that is not secret.

What is masked on screen and what is replaced in the history are separate
things; see [history and redaction](#history-and-redaction).

### Collection and folder settings

`e` on a collection or folder opens its settings (on a request the bottom
line says `Settings are for collections and folders`). The dialog fills the
window and shows:

- the name, which is changed with `r` in the sidebar, not here;
- the **description**, rendered as Markdown: headings, lists, quotes, code,
  emphasis and links, which show their text and their address. `pgup` and
  `pgdown` scroll a long one. `enter` on it edits the Markdown as written, in
  place, as the body's text is edited; `esc` stops and shows it rendered
  again. `ctrl+o` edits it in your editor, in a file named `description.md`,
  and text the text area could not hold exactly is edited only that way;
- the **auth**, as on a request's Auth tab: `left`/`right`, `space` or
  `enter` change the type and `enter` edits a field, masked as there (`v`
  shows it); `enter` then keeps the text and `esc` puts back what the field
  held. For a folder `inherit` says where the auth comes from. Nothing
  is above a collection, so its types are none, bearer, basic and api key;
  a collection whose file says `inherit` has no auth and reads `none`;
- for a collection, its **variables**, in the same table as the environment
  editor (`a`, `x`, `s`, `v`, and `tab` and `shift+tab` while a cell is
  edited).

The keys at the bottom of the dialog, and the bottom line, are those of the
row with the focus: `a add` and `x remove` show on a variable, `v reveal` on a
secret, `ctrl+o editor` on the description.

`ctrl+s` saves; `esc` closes, asking
`Save changes to the settings of "<name>"?` when there are changes, with
`s save   d discard   esc cancel`, as the environment editor does; the
question is drawn over the dialog, which stays in view behind it. Text
still being typed counts here too, and is saved with the rest.
Quitting asks it too, and waits for a save that is running, as in the
environment editor. Variables are checked as an environment's are. After a
save the sidebar is read again, and so are where the open request's inherited
auth comes from and what its variables can be.

A description is made safe to draw before it is rendered: control
characters, escape sequences among them, show as text such as `\x1b`, and
links are never sent to the terminal as hyperlinks. With `NO_COLOR` it keeps
its structure (`# ` before headings, `•` before list items, `│ ` before
quotes, code indented) with no colour at all.

### History

`H` in the sidebar shows the [history](#history-and-redaction) there instead
of the collections, read afresh each time, newest first, up to 200 entries:

```
┌─ ▶ History ──────────────────────────┐
│── 2026-12-01 ──                      │
│  21:05 500 GET /boom  Break it       │
│> 21:04 ERR GET /health  Health       │
│  20:12 NOT_FOUND Echo/Fail  Fail     │
│  20:10 OK Health/Check  Health check │
```

Each entry reads, from the left: the local time it was sent; how the call
ended; the method and the path and query of the address sent, or the gRPC
service and method (the service's last name, without its package); and,
dimmed, the name of the request it was sent from. A line with the date comes
before the first entry of each day.

How the call ended is the status of the response (`200`, `404`, `500`), the
gRPC status code (`OK`, `NOT_FOUND`), `STOPPED` for a call or a stream you
cancelled with `ctrl+x`, or `ERR` for a call that did not complete
otherwise: nothing answered, it timed out, the connection broke, or it was
cut short before a response or a gRPC status came. It is always there as
text, and with colour it has the colour of its class as well: green for 2xx
and `OK`, sky for 3xx, peach for 4xx, red for 5xx, for any other gRPC status
and for `ERR`. A `!` stands before it (`!200`) when a
[check or a capture](#checks-and-captures) failed, and the filter `failed` finds
those rows; an error status whose checks all passed has the colour of plain
text. `STOPPED` is no failure and has the colour of plain text; a
`CANCELLED` is a gRPC status a server answered with, as any other. A
stream reads as any other call does.

A narrow sidebar cuts the row. The address is cut with `…` to leave room for
the name; a name that would be left with fewer than six cells is not shown
(one that fits whole always is), and at 80 columns there is room for none.
When two rows of the list would read the same though they went to different
places, the same method and path on two hosts or the same gRPC method on two
servers, those rows say where they went: `GET a.example.com/orders`,
`OK localhost:50051 Echo/Say`.

`up`/`down` (or `k`/`j`) select an entry and `/` filters (`enter` keeps the
filter, which then shows as `/<text>  (esc clears)`, and `esc` clears it; the
next `esc` goes back). The filter matches everything a row can show,
whether or not the pane has room for it: the time, how the call ended, the
method, the address with its host or target, the gRPC service with its
package, and the request's name. `H` goes back to the collections, and so
does `esc` once no filter is kept.
An empty history says `No history yet. Send a request to see it here.`
When a day of the history cannot be read, the other days are listed and the
bottom line says `1 day of history could not be read: ` and why.

`d` deletes the selected entry, after asking
`Delete this entry? This cannot be undone.`: `y` deletes and any other key
cancels. The entry that was below it is then selected, or the one above when
it was the last. `D` deletes all the history, not only the 200 entries listed
or those a filter shows: it asks **Clear history**,
`Delete all 431 history entries? This cannot be undone.`, with the number
there really are, and takes a capital `Y` as deleting a collection does.
When a day cannot be read it goes too, and the question says so. With no
history, `D` says `There is no history to clear.` Neither can be undone, and
an entry that is shown in the panes when it is deleted stays there until you
leave it. When something cannot be deleted the bottom line says why and the
entries stay. Deleting a collection deletes its history with it; see
[the sidebar](#the-sidebar).

`enter` shows the entry: the request pane shows the request as it was sent,
its title `History · <name> · <date time>`, and the response pane what came
back, as after a send (a stream with the messages recorded). Values are shown
as stored, secrets already replaced by `***`. Nothing can be edited or sent
there: the first line has no `ctrl+s send`, the bottom line hints no key that
sends, and asking for either says
`A history entry cannot be edited; o reopens it`. With the focus in the
request or the response pane the bottom line starts `o reopen  H back`: `o`
reopens the entry shown, as it does in the list, and `H` goes back to the
list, showing it again if the sidebar had gone back to the collections. From an
entry opened in the results of [a run](#the-runner), `H` goes back to those.
Showing an entry follows the same rules as opening a request: edits to the
open request are saved first, and an open stream asks first.

`o` reopens the entry. When the request it was sent from is still there and
still saved exactly as it was when it was sent, that request itself is
opened, and the bottom line says
`Opened "<name>": it has not changed since this call`. Edits to it that are
not saved yet count: they are saved first, and when they cannot be saved the
history stays, with why in the bottom line. While a stream of it is open its
edits are not saved, so a copy is made. Otherwise (it was edited, renamed,
moved or deleted since, or a credential was typed into it, which the history
keeps only as `***`) a new request is made, `<name> (from history)`, from the
request as it was saved, so its variables, such as `{{token}}`, are kept.
It goes in the collection or folder it came from, or, when that has gone, in
a collection named `Scratch` (created when needed). When the name is taken it
tries `(from history 2)`, then 3, up to 20. Either way the sidebar goes back
to the collections with the request selected and open.

### Help

`?` shows help over the panes, one key on each line: the keys of the pane
with focus first (the history's, while the sidebar shows it), then those of
every other pane, then the keys that work while a text field, a table cell
or the text area is edited, then those that work anywhere. When it does not fit
the window it scrolls: `up`/`down`, `pgup`/`pgdown` and `home`/`end` move it,
and its last line says `↓ more` while there is more below. `esc`, `q` or `?`
closes it; `q` asks to quit only once help is closed, and `ctrl+c` asks from
anywhere. Help lists every key of every pane, whether or not the bottom line
hints it at the moment, but `o` and `H` of the request and the response,
which it lists only while a history entry is shown there.
The keys that act while a field is edited are listed in
[editing a REST request](#editing-a-rest-request).

### Small windows and NO_COLOR

The window must be at least 80 columns by 24 rows; a smaller one shows only a
message asking for a larger window (and saying `Press q to quit.`), and every
key except `q` and `ctrl+c` is ignored until it is resized. Quitting there asks too:
`Quit pigeon?` and `y quit   n stay` appear under the message, `y` quits and
`n` stays (`enter` and `esc` do nothing there), and `ctrl+c` again quits. The
open request is still saved first. When it cannot be saved, the question
`"<name>" could not be saved: <reason>. Discard it?` and
`y discard   n cancel` appear
under the message (cut to the window's width): `y` quits without the edits,
`n` keeps them, and pressing `q` or `ctrl+c` again leaves that question asked.
The question of the environment editor and of the settings is shown the
same way, with its own keys, `s`, `d` and `esc`.

A window of fewer than 30 rows leaves out the blank lines that a taller one
puts around the request's first line and tab bar and under the response's
tabs; everything else is drawn the same.

With `NO_COLOR` set to a non-empty value no colour is used, and the only
text attributes are those of a search match: reverse video, and underlined too
for the match in hand. Nothing is shown by colour alone, so the screen reads
the same: the
focused pane's title starts with `▶`, the active tab is in brackets (in
colour it is bold and underlined instead), the
selected row starts with `>`, and the title of the request pane counts the
variables that have no value (their underline goes with the colour).

### The theme

The interface is drawn in one theme, Catppuccin Mocha, and it cannot be
changed. pigeon paints its own dark background on every cell it draws and
does not change the terminal's settings or colours; the pane with focus has a
mauve border. Requests in the sidebar are coloured by method: GET green,
POST yellow, PUT blue, PATCH mauve, DELETE red, HEAD and OPTIONS teal, gRPC
sapphire. Colours are 24-bit; terminals that show fewer get the nearest ones.

Every text colour has a contrast of at least 4.5 to 1 (WCAG AA) with the
background it is drawn on. Dimmed text, such as hints, inactive tabs, times
and masked secrets, is overlay2 on the window and a step brighter inside
dialogs and on the selected row, whose background is lighter. Only border
lines are fainter than that. The figure holds in 24-bit colour: a terminal
that shows 256 colours (tmux by default, and macOS Terminal.app) gets the
nearest ones, and dimmed text comes out slightly lower there, about 4.4 to 1.

### Key reference

Every key the interface responds to is in the tables below, and only here.
Each row has the keys, where they work, and what they do. A row with several
keys lists alternatives. In the first six tables, where is a pane (`history`
is the sidebar while it shows the history, `runner` the results of a run); in the others it names a text
field or a dialog.

#### Anywhere

Keys that work in every pane. While the results of a [run](#the-runner) fill the
window, the keys under [Runner](#runner) take their place; `?` and `ctrl+c` still work.

| Keys | Where | Action |
| --- | --- | --- |
| `tab` | anywhere | next pane |
| `shift+tab` | anywhere | previous pane |
| `q` / `ctrl+c` | anywhere | quit |
| `?` | anywhere | toggle help |
| `ctrl+s` | anywhere | send the request, saving it first; on a stream, the message |
| `ctrl+x` | anywhere | cancel the request being sent, or the stream |
| `ctrl+d` | anywhere | close the sending side of the stream |
| `esc` | anywhere | stop looking up the method |
| `ctrl+e` | anywhere | pick the environment |

#### Sidebar

Keys of the collections tree.

| Keys | Where | Action |
| --- | --- | --- |
| `up` / `k` | sidebar | move the selection up |
| `down` / `j` | sidebar | move the selection down |
| `g` / `home` | sidebar | select the first row |
| `G` / `end` | sidebar | select the last row |
| `pgup` | sidebar | move the selection up a page |
| `pgdown` | sidebar | move the selection down a page |
| `left` / `h` | sidebar | collapse, or go to the container |
| `right` / `l` | sidebar | expand |
| `enter` | sidebar | open the request, or toggle a folder |
| `/` | sidebar | filter by name; esc clears |
| `esc` | sidebar | clear the filter kept with enter; the selection stays on the same item |
| `n` | sidebar | new request (asks REST or gRPC, then the name) |
| `N` | sidebar | new folder; with nothing selected, new collection |
| `r` | sidebar | rename |
| `c` | sidebar | duplicate |
| `m` | sidebar | move (pick a destination folder) |
| `J` / `shift+down` | sidebar | move the item down in the running order |
| `K` / `shift+up` | sidebar | move the item up in the running order |
| `d` | sidebar | delete, after a confirmation naming the item |
| `e` | sidebar | edit the settings of the collection or folder |
| `H` | sidebar | show the history |
| `R` | sidebar | run the collection or folder, or go back to the run going on |

#### History

Keys of the sidebar while it shows the history.

| Keys | Where | Action |
| --- | --- | --- |
| `up` / `k` | history | select the newer entry |
| `down` / `j` | history | select the older entry |
| `g` / `home` | history | select the first entry, the newest |
| `G` / `end` | history | select the last entry, the oldest |
| `pgup` | history | select the entry a page up |
| `pgdown` | history | select the entry a page down |
| `enter` | history | view the entry: the request sent and what came back |
| `o` | history | reopen the entry: the request it was sent from when that is unchanged, or else a copy |
| `d` | history | delete the entry, after a confirmation |
| `D` | history | delete all the history, after a confirmation |
| `/` | history | filter by time, status, address or request name; esc clears |
| `H` | history | go back to the collections |
| `esc` | history | clear the filter kept with enter; with none, back to the collections |

#### Request

Keys of the request pane.

| Keys | Where | Action |
| --- | --- | --- |
| `up` / `k` | request | move to the row above; to the tab bar from the first row, and on to the first line |
| `down` / `j` | request | move to the row below; to the tab bar from the first line |
| `[` | request | previous tab |
| `]` | request | next tab |
| `enter` | request | edit the field, pick the method, browse for a file, or change the setting |
| `i` | request | type into the field, also where enter browses for a file; elsewhere as enter |
| `space` | request | toggle the row or setting; pick the method |
| `left` | request | left on the first line; previous tab on the tab bar; previous choice or cell |
| `right` | request | right on the first line; next tab on the tab bar; next choice or cell |
| `a` | request | add a row below and edit its name |
| `x` | request | delete the row |
| `u` | request | put back the row just deleted |
| `ctrl+o` | request | edit the body in your editor |
| `ctrl+p` | request | pick a gRPC method |
| `ctrl+g` | request | replace the gRPC message with a template |
| `v` | request | reveal or hide the focused secret |
| `o` | request | reopen the history entry shown, as o does in the history |
| `H` | request | go back to the history from the entry shown |

#### Response

Keys of the response pane.

| Keys | Where | Action |
| --- | --- | --- |
| `up` / `k` | response | scroll up; from the top, go to the tabs |
| `down` / `j` | response | scroll down; from the tabs, back to the response |
| `pgup` | response | scroll up a page |
| `pgdown` | response | scroll down a page |
| `home` / `g` | response | go to the top |
| `end` / `G` | response | go to the end |
| `left` | response | scroll left; previous tab on the tabs |
| `right` | response | scroll right; next tab on the tabs |
| `[` | response | previous response tab |
| `]` | response | next response tab |
| `enter` | response | back to the response from its tabs |
| `z` | response | expand the response to the whole window, or restore it |
| `w` | response | wrap long lines of the response, or cut them, for this session |
| `/` | response | search the tab for text; enter keeps the search, esc clears it |
| `n` | response | go to the next match of the search kept |
| `N` | response | go to the previous match of the search kept |
| `esc` | response | clear the search kept; with none, stop looking up the method |
| `y` | response | copy what the tab shows |
| `s` | response | save a captured value to the environment it was sent with (Tests tab) |
| `o` | response | reopen the history entry whose response is shown, as o does in the history |
| `H` | response | go back to the history from the response of an entry |

#### Runner

Keys of the results of a [run](#the-runner). While they fill the
window, only these, `?` and `ctrl+c` work.

| Keys | Where | Action |
| --- | --- | --- |
| `up` / `k` | runner | select the result above |
| `down` / `j` | runner | select the result below |
| `pgup` | runner | select the result a page up |
| `pgdown` | runner | select the result a page down |
| `g` / `home` | runner | select the first result |
| `G` / `end` | runner | select the newest result, and follow the run again |
| `enter` | runner | open the result: the request sent and what came back; H comes back here |
| `f` | runner | show only what failed, or everything |
| `ctrl+x` | runner | stop the run; its results stay |
| `r` | runner | run again with the same choices, once the run has ended |
| `esc` / `q` | runner | close the results; while the run goes on, stop it, after a confirmation |

#### Text fields

Editing keys of the name prompts and the filter, and of every one-line field.
Any other key types its text. A word ends at a space and at each of
`/ ? & = . : # @ - _`, as it does when a request's fields are edited
(a hidden value is one word). Terminals send the
word keys in different forms, so each is bound in all of them: `alt` or
`ctrl` with an arrow, and `alt+b` and `alt+f`, which is what option with an
arrow sends in the macOS Terminal.

| Keys | Where | Action |
| --- | --- | --- |
| `left` / `right` | text field | move the cursor one character |
| `alt+left` / `alt+b` | text field | move the cursor back a word |
| `alt+right` / `alt+f` | text field | move the cursor forward a word |
| `ctrl+left` / `ctrl+right` | text field | move the cursor back or forward a word |
| `home` / `ctrl+a` | text field | go to the start |
| `end` | text field | go to the end |
| `ctrl+e` | text field | go to the end of a one-line field; in the body's text it picks the environment |
| `backspace` / `delete` | text field | delete the character before or under the cursor |
| `ctrl+w` / `alt+backspace` | text field | delete the word before the cursor |
| `ctrl+u` | text field | delete everything before the cursor |
| `ctrl+k` | text field | delete everything after the cursor |

#### Table cells

Keys of a table cell while it is edited, besides those of text fields: in a
request's tables, and in the variables of an environment or a collection.

| Keys | Where | Action |
| --- | --- | --- |
| `tab` | table cell | keep the text and edit the next cell that holds text; after the last cell of the last row, add a row and edit it, unless nothing was typed in that row |
| `shift+tab` | table cell | keep the text and edit the cell before that holds text |

#### Body text area

Editing keys of the body's text area, besides those of text fields.

| Keys | Where | Action |
| --- | --- | --- |
| `up` / `down` | text area | move the cursor a line |
| `enter` | text area | start a new line |
| `tab` | text area | insert two spaces |

#### Dialogs

The filter, the prompts, the questions and the dialogs take their own keys,
which they and the bottom line show. In these rows, where is the title the
dialog shows, with what tells it from another of the same title in brackets;
the list that follows the table says when each one appears. A key that is
not listed for a dialog is not used by it.


| Keys | Where | Action |
| --- | --- | --- |
| any text | Filter | filter the tree, or the history, by the text |
| `enter` | Filter | keep the filter and give the keys back to the list |
| `esc` | Filter | clear the filter |
| any text | Search | search the response tab shown for the text |
| `enter` | Search | keep the search and jump to the first match |
| `esc` | Search | clear the search |
| `enter` | Rename / New environment | confirm the name |
| `esc` | Rename / New environment | cancel |
| `enter` | New request / New folder / New collection | create it with that name |
| `esc` | New request / New folder / New collection | cancel |
| `left` / `right` / `r` / `g` | New request (REST or gRPC) | choose REST or gRPC |
| `enter` | New request (REST or gRPC) | go on to the name |
| `esc` | New request (REST or gRPC) | cancel |
| `up` / `down` | Move | choose the destination (`k` and `j` work too) |
| `enter` | Move | move the item |
| `esc` | Move | cancel |
| `up` / `down` | Method | choose a method (`k` and `j` work too) |
| `enter` | Method | pick the method, or type one after `Custom…` |
| `esc` | Method | close the list, nothing changed |
| `up` / `down` | Subject / Condition / From | choose an item (`k` and `j` work too) |
| `enter` | Subject / Condition / From | put it in the cell |
| `esc` | Subject / Condition / From | close the list, nothing changed |
| `up` / `down` | Save a value | choose a value (`k` and `j` work too) |
| `enter` | Save a value | save it to the environment the request was sent with |
| `esc` | Save a value | close the list, nothing saved |
| `up` / `down` | Choose a file | move (`k` and `j` work too; `pgup`/`pgdown` a page, `g`/`G` to the first and last) |
| `enter` | Choose a file | enter the directory, or choose the file (`right` works too) |
| `left` | Choose a file | go to the parent directory (`backspace` works too) |
| `H` | Choose a file | show or hide the names that start with a dot |
| `esc` | Choose a file | close the browser, nothing changed |
| `esc` | Choose a file (reading) | close the browser |
| `left` | Choose a file (unreadable) | go to the parent directory |
| `esc` | Choose a file (unreadable) | close the browser |
| `H` | Choose a file (empty) | show or hide the names that start with a dot |
| `left` | Choose a file (empty) | go to the parent directory |
| `esc` | Choose a file (empty) | close the browser |
| `y` | Delete | delete the item |
| `n` | Delete | cancel (any other key does too) |
| `y` | Save | save the captured value |
| `n` | Save | cancel (any other key does too) |
| `Y` | Delete (not empty) | delete the item and everything in it |
| `n` | Delete (not empty) | cancel (any key other than `Y` or `y` cancels) |
| `Y` | Clear history | delete all the history |
| `n` | Clear history | cancel (any key other than `Y` or `y` cancels) |
| `up` / `down` | Help | scroll (`pgup`, `pgdown`, `home` and `end` work too) |
| `esc` / `q` / `?` | Help | close help |
| `enter` | a request field | stop editing, keeping the text |
| `esc` | a request field | stop editing and put back what the field held |
| `ctrl+s` | a request field | send the request |
| `enter` | a request table cell | stop editing, keeping the text |
| `tab` | a request table cell | keep the text and edit the next cell (`shift+tab` the one before) |
| `esc` | a request table cell | stop editing and put back what the cell held |
| `ctrl+s` | a request table cell | send the request |
| `esc` | the body or message | stop editing, keeping the text |
| `ctrl+s` | the body or message | send the request |
| `ctrl+o` | the body or message | edit the text in your editor |
| `esc` | the message (stream open) | stop editing, keeping the text |
| `ctrl+s` | the message (stream open) | send the message |
| `ctrl+d` | the message (stream open) | close the sending side of the stream |
| `ctrl+x` | the message (stream open) | cancel the stream |
| `ctrl+o` | the message (stream open) | edit the text in your editor |
| `esc` | the body or message (call running) | stop editing, keeping the text |
| `ctrl+x` | the body or message (call running) | cancel the request being sent, or the stream |
| `ctrl+o` | the body or message (call running) | edit the text in your editor |
| `y` | Quit | quit (`enter` and `ctrl+c` do too) |
| `n` | Quit | stay (`esc` does too) |
| `y` | Run (stop) | stop the run; when quitting, quit too |
| `n` | Run (stop) | let it go on (any other key does too) |
| `y` | Unsaved changes (request) | discard the changes and go on |
| `n` | Unsaved changes (request) | keep the changes (any other key does too) |
| `s` | Unsaved changes (environment, settings) | save the changes, then close |
| `d` | Unsaved changes (environment, settings) | drop the changes and close |
| `esc` | Unsaved changes (environment, settings) | go back to the dialog, the changes kept |
| any text | Pick a method | filter the methods |
| `up` / `down` | Pick a method | choose a method |
| `enter` | Pick a method | pick the method |
| `ctrl+r` | Pick a method | discover the methods again |
| `esc` | Pick a method | close the picker |
| `esc` | Pick a method (discovering) | cancel the discovery and close the picker |
| `ctrl+r` | Pick a method (failed) | try again |
| `esc` | Pick a method (failed) | close the picker |
| `esc` | Pick a method (no server) | close the picker |
| `y` | Template | replace the message with the template |
| `n` | Template | keep the message (any other key does too) |
| `y` | Open stream | cancel the stream and go on |
| `n` | Open stream | stay (any other key does too) |
| any text | Environment (list) | filter the environments |
| `up` / `down` | Environment (list) | choose an environment |
| `enter` | Environment (list) | make the chosen environment active |
| `ctrl+n` | Environment (list) | create an environment |
| `ctrl+t` | Environment (list) | edit the chosen environment |
| `ctrl+d` | Environment (list) | delete the chosen environment, after a question |
| `esc` | Environment (list) | close the picker |
| `esc` | Environment (list, loading) | close the picker while it loads |
| `up` / `down` | Environment (editor) | move between the name and the rows (`k` and `j` work too) |
| `enter` | Environment (editor) | edit the name or the cell (`i` works too) |
| `a` | Environment (editor) | add a row below and edit its name |
| `x` | Environment (editor) | delete the row |
| `s` | Environment (editor) | mark the row secret, or not (`space` works too) |
| `v` | Environment (editor) | show or hide a secret value |
| `ctrl+s` | Environment (editor) | save the environment |
| `esc` | Environment (editor) | close the editor, asking first when there are changes |
| `enter` | Environment (editor, name) | stop editing, keeping the text |
| `esc` | Environment (editor, name) | stop editing and put back what the field held |
| `ctrl+s` | Environment (editor, name) | save the environment |
| `enter` | Environment (editor, cell) | stop editing, keeping the text |
| `tab` | Environment (editor, cell) | keep the text and edit the next cell (`shift+tab` the one before) |
| `esc` | Environment (editor, cell) | stop editing and put back what the cell held |
| `ctrl+s` | Environment (editor, cell) | save the environment |
| `up` / `down` | Settings (on the description) | move to the auth and, in a collection, on to the variables |
| `enter` | Settings (on the description) | edit the description |
| `ctrl+o` | Settings (on the description) | edit the description in your editor |
| `ctrl+s` | Settings (on the description) | save the settings |
| `esc` | Settings (on the description) | close the settings, asking first when there are changes |
| `up` / `down` | Settings (on the auth type) | move between the description, the auth and the variables |
| `left` / `right` | Settings (on the auth type) | choose the auth type |
| `ctrl+s` | Settings (on the auth type) | save the settings |
| `esc` | Settings (on the auth type) | close the settings, asking first when there are changes |
| `up` / `down` | Settings (on an auth field) | move between the description, the auth and the variables |
| `enter` | Settings (on an auth field) | edit the field |
| `ctrl+s` | Settings (on an auth field) | save the settings |
| `esc` | Settings (on an auth field) | close the settings, asking first when there are changes |
| `up` / `down` | Settings (on a secret auth field) | move between the description, the auth and the variables |
| `enter` | Settings (on a secret auth field) | edit the field |
| `v` | Settings (on a secret auth field) | show or hide the value |
| `ctrl+s` | Settings (on a secret auth field) | save the settings |
| `esc` | Settings (on a secret auth field) | close the settings, asking first when there are changes |
| `up` / `down` | Settings (on a variable) | move between the variables, and back to the auth |
| `enter` | Settings (on a variable) | edit the name or the value (`left` / `right` moves between them) |
| `a` | Settings (on a variable) | add a variable below |
| `x` | Settings (on a variable) | delete the variable |
| `s` | Settings (on a variable) | mark the variable secret, or not |
| `v` | Settings (on a variable) | show or hide a secret value |
| `ctrl+s` | Settings (on a variable) | save the settings |
| `esc` | Settings (on a variable) | close the settings, asking first when there are changes |
| `up` / `down` | Settings (no variables yet) | move back to the auth |
| `a` | Settings (no variables yet) | add the first variable |
| `ctrl+s` | Settings (no variables yet) | save the settings |
| `esc` | Settings (no variables yet) | close the settings, asking first when there are changes |
| `enter` | Settings (field) | stop editing, keeping the text |
| `esc` | Settings (field) | stop editing and put back what the field held |
| `ctrl+s` | Settings (field) | save the settings |
| `enter` | Settings (cell) | stop editing, keeping the text |
| `tab` | Settings (cell) | keep the text and edit the next cell (`shift+tab` the one before) |
| `esc` | Settings (cell) | stop editing and put back what the cell held |
| `ctrl+s` | Settings (cell) | save the settings |
| `esc` | Settings (description) | stop editing and show the description rendered |
| `ctrl+o` | Settings (description) | edit the description in your editor |
| `ctrl+s` | Settings (description) | save the settings |
| `esc` | Settings (loading) | close the settings while they load, or after an error |
| `up` / `down` | Run | move between the choices |
| `left` / `right` | Run | choose the environment, or what to do on a failure |
| `ctrl+s` | Run | start the run |
| `esc` | Run | close the choices; nothing is sent |
| `up` / `down` | Run (iterations or delay) | move between the choices |
| `enter` | Run (iterations or delay) | type the value |
| `ctrl+s` | Run (iterations or delay) | start the run |
| `esc` | Run (iterations or delay) | close the choices; nothing is sent |
| `up` / `down` | Run (data file) | move between the choices |
| `enter` | Run (data file) | choose another file |
| `x` | Run (data file) | run without a data file |
| `ctrl+s` | Run (data file) | start the run |
| `esc` | Run (data file) | close the choices; nothing is sent |
| `up` / `down` | Run (no data file) | move between the choices |
| `enter` | Run (no data file) | choose the file |
| `ctrl+s` | Run (no data file) | start the run |
| `esc` | Run (no data file) | close the choices; nothing is sent |
| `enter` | Run (typing) | keep what was typed |
| `esc` | Run (typing) | keep the value there was |
| `ctrl+s` | Run (typing) | keep what was typed and start the run |
| `esc` | Run (reading) | close the choices; nothing is sent |

- **Filter**: The filter (`/`).
- **Rename / New environment**: The name prompt of a rename (`r`) and of a new environment.
- **New request / New folder / New collection**: The name prompt of a new request (`n`), folder or collection
  (`N`).
- **New request (REST or gRPC)**: The REST or gRPC choice (`n`).
- **Move**: The move dialog (`m`).
- **Method**: The method list (`enter` on the method of a REST request).
- **Subject / Condition / From**: The list of a cell of the Tests tab that is
  picked (`enter` on it).
- **Save a value**: The list of captured values (`s` on the Tests tab of a
  response that captured several).
- **Save**: The question before a captured value replaces a variable, or a
  secret is saved.
- **Choose a file**: The file browser (`enter` on the path of a file body or
  on the `File` cell of a multipart part). Its title is the directory shown.
- **Choose a file (reading)**: The file browser, while it reads its first
  directory.
- **Choose a file (unreadable)**: The file browser, in a directory that
  cannot be read.
- **Choose a file (empty)**: The file browser, in a directory that shows
  nothing: it is empty, or holds only names that start with a dot.
- **Delete**: The delete question (`d`), for a request or an empty collection
  or folder.
- **Delete (not empty)**: The delete question, for a collection or folder with
  something in it.
- **Help**: Help (`?`).
- **a request field**: While a field of the request is edited.
- **a request table cell**: While a cell of one of the request's tables is edited.
- **the body or message**: While the body's text, or a gRPC message, is edited.
- **the message (stream open)**: While the message is edited and an open stream takes messages.
- **the body or message (call running)**: While the text is edited and a request is being sent, or a stream
  is open that takes no message: one the server alone writes to, or one whose sending side is closed.
- **Quit**: The question asked before quitting (`q` or `ctrl+c`).
- **Unsaved changes (request)**: The question about a request whose changes could not be saved,
  asked before quitting.
- **Unsaved changes (environment, settings)**: The question about unsaved changes to an environment or to
  settings.
- **Pick a method**: Pick a method (`ctrl+p`), with the methods listed.
- **Pick a method (discovering)**: Pick a method, while it discovers.
- **Pick a method (failed)**: Pick a method, after a failure.
- **Pick a method (no server)**: Pick a method, for a request with no target yet.
- **Template**: The template question (`ctrl+g`).
- **Open stream**: The question about an open stream.
- **Environment (list)**: The environment picker (`ctrl+e`).
- **Environment (list, loading)**: The environment picker, while it loads.
- **Environment (editor)**: The environment editor.
- **Environment (editor, name)**: The environment editor, while its name is edited.
- **Environment (editor, cell)**: The environment editor, while a cell of its variables is
  edited.
- **Settings (on the description)**, **(on the auth type)**, **(on an auth field)**,
  **(on a secret auth field)**, **(on a variable)**, **(no variables yet)**: The settings of
  a collection or folder (`e`), by what the focus is on. The keys listed are the ones
  for that row.
- **Settings (field)**: The settings, while an auth field is edited.
- **Settings (cell)**: The settings, while a cell of the variables is edited.
- **Settings (description)**: The settings, while the description is edited.
- **Settings (loading)**: The settings, while they load or after an error.
- **Run**, **(iterations or delay)**, **(data file)**, **(no data file)**: How to run a
  collection or folder (`R`), by what the focus is on.
- **Run (typing)**: The same, while the iterations or the delay are typed.
- **Run (reading)**: The same, while the files are read before the run starts.
- **Run (stop)**: The question asked before a run that goes on is stopped.

## The command line

Every command takes the two global flags:

| Flag | Meaning |
| --- | --- |
| `--home <dir>` | The workspace directory. Overrides `PIGEON_HOME`; see [the workspace](workspace.md). |
| `--debug` | Write one line per request (reference, environment, outcome, duration; never URLs, headers or bodies) to `<workspace>/pigeon.log`, which is created with mode `0600`. |

Every command also takes `-h, --help`, which prints its usage.

The flags of `pigeon completion <shell>` are `-h, --help` and
`--no-descriptions`.

### pigeon run

`pigeon run <request>` sends the saved request and prints the response.
`<request>` is the request's reference: its path below `collections/`,
without `.yaml`, as printed by `pigeon list` (for example
`orders-api/create-order`). Variables are filled in from `--var`, then from
the environment named by `--env`, then from the collection. `pigeon run`
does not use the environment chosen in the interface with `ctrl+e`: without
`--env` it uses no environment, whatever `config.yaml` names. Secret values
never appear in error messages: they are shown as `***`. A call that could
not connect names the server the request names, never the whole URL (for
example `could not connect to 127.0.0.1:1: connection refused`). The
response itself is printed exactly as received.

Given a collection or folder, such as `pigeon run orders-api`, it sends every
request in it: see [running a collection](#running-a-collection).

`pigeon run --help` shows examples and the [exit codes](#exit-codes).

The reference is looked up as you typed it. When no request is there, it is
looked up once more in Unicode's composed form (NFC), the form pigeon names
files in, so `pigeon run café/menü` finds the request whether your terminal
passes `é` as one character or as `e` and a combining accent.

| Flag | Meaning |
| --- | --- |
| `--env <name>` | Take variables from this environment. A name that does not exist is an error, which lists the environments there are. |
| `--var name=value` | Set a variable; repeat for more. A later flag for the same name wins. Without an `=` (`invalid --var: use name=value`) or with an empty name (`invalid --var: name is empty`) it is a usage error; the message never repeats the value. |
| `-o, --output <mode>` | What to print: `body` (the default), `full` or `json`. Anything else is a usage error. For a [run](#running-a-collection) `json` is its [report](#reports-of-a-run). |
| `--no-history` | Do not record what is sent in the [history](#history-and-redaction). |
| `--bail` | Stop the [run](#running-a-collection) at the first failure. |
| `--iterations <n>` | Run everything `n` times, 1 or more. |
| `--delay <time>` | Wait between one request of a run and the next, for example `500ms` or `2s`. |
| `--data <file>` | Run once for each row of a `.csv` or `.json` [data file](#data-files). |
| `--report <format>=<path>` | Write a [report](#reports-of-a-run) of the run, `junit=<path>` or `json=<path>`; repeat for more. |

#### When nothing is sent

Each of these is one line on standard error, starting with `pigeon: `, and
exit code 2. Nothing is sent or recorded in the history.

| Message | Meaning |
| --- | --- |
| `give a request or folder to run, for example: pigeon run demo/hello (see: pigeon list)` | `pigeon run` was given nothing to run. |
| `no request "api/nope" (see: pigeon list)` | No request has that reference. |
| `no request "collections/api/get-ok.yaml"; did you mean api/get-ok? (see: pigeon list)` | What was given is the path of a request, not its reference: without a leading `./` or `collections/`, and a trailing `/`, `.yaml` or `.yml`, it is one. |
| `no request "api/get-okk"; did you mean api/get-ok? (see: pigeon list)` | Exactly one thing in the same place, a request or a folder, has a name one typing mistake away, or two when the name typed is longer than six characters. |
| `no request "collections/api"; did you mean the collection api? (see: pigeon list)` | What was given is the path of a collection, or of a folder (`the folder api/sub`), not its reference. |
| `"Get ok" is not a reference; did you mean api/get-ok? (see: pigeon list)` | What was given is the display name of exactly one request, compared without regard to case. Its reference is offered. |
| `"Get user" is a name, not a reference; did you mean one of: api/a, api/b? (see: pigeon list)` | Several requests have that display name. At most five are listed, then `…`. |
| `"Get ok" is not a reference; references look like api/get-ok (see: pigeon list)` | What was given cannot be a reference (for example it has no `/`, or a part of it is `..`) and is none of the above. The example is the first reference of the workspace. |
| `no value for {{base_url}}; pass --env <name> (available: local, staging) or --var base_url=…` | The request uses a variable nothing gives a value. Up to three variables are spelled out as `--var a=… --var b=…`. At most five environments are listed, then `…`; `(available: …)` is left out when there are none. |
| `no value for {{base_url}} in environment "local"; pass --var base_url=… or another --env (available: local, staging)` | The same when `--env` was given. `or another --env (…)` is left out when there is no other environment. |
| `no environment "nope" (available: local, staging)` | `--env` names no environment. With no environments at all it ends `; this workspace has none`. |
| `collections/api/bad.yaml, line 5: unknown field "metod"` | A file the request needs cannot be loaded: its path below the workspace, the line when the problem has one, and the problem. A value found where another kind belongs is described (`cannot construct text`), never repeated. |
| `api/draft has no URL; add one in collections/api/draft.yaml or in the interface` | The request is a draft: a REST request without a URL, or a gRPC one without a target (`api/draft has no target (host:port); add one in …`). |
| `api/draft: url is required; unknown body type "xml"` | Anything else that keeps the request from being sent as it is saved, every problem at once; see [the workspace](workspace.md#what-is-checked-when-a-file-loads). |

A name from the workspace is cut to 40 characters, then `…`, and put in
quotes when it holds a space or a quote.

#### Running a collection

`pigeon run` with the reference of a collection or folder sends every request
in it, one after another, in the
[running order](workspace.md#the-running-order), and prints a line as each one
ends:

```
$ pigeon run orders-api --env staging
  PASS  login                201    48ms   2 checks
  PASS  orders/create-order  201    62ms   3 checks
  FAIL  orders/get-order     200    31ms
        check failed: body $.status equals pending: got "shipped"
  SKIP  events/upload        no messages to send
  ERR   health-check         no value for {{health_url}}

5 requests: 2 passed, 2 failed, 1 skipped   142ms
```

| Word | Meaning |
| --- | --- |
| `PASS` | It succeeded: every check and capture passed or, without checks, the status is not an error. |
| `FAIL` | A check or capture failed or, without checks, the status is an error. |
| `ERR` | The call did not complete, or the request could not be sent. Both count as failed. |
| `SKIP` | A client-streaming or bidirectional gRPC method whose request has no [`messages`](workspace.md#a-grpc-request): a run never reads standard input. |
| `STOPPED` | It was cancelled while it was running. |

- Names leave out the reference of what is run. Response bodies are not
  printed; `--output full` adds the checks and captures that passed.
- A failure does not end the run, unless `--bail` is given. What was then not
  reached is counted as `not run`.
- A value [captured](#checks-and-captures) from one response is there for the
  requests after it. Each iteration starts with none, so a capture that failed
  cannot leave the value of the iteration before. The interface's captured
  values are neither used nor changed.
- `--iterations 3` runs everything three times, each under a line such as
  `Iteration 2 of 3`. `--delay` also waits between two iterations, and `--bail`
  ends all of them.
- Every request is recorded in the history, unless `--no-history` is given.
- A gRPC stream is read to its end. Without a `timeout` in the request it gets
  30 seconds in a run.
- The time at the end is that of the whole run.
- Everything is read before the first request is sent. When a file of the
  collection or folder, or of one above it, cannot be read, each is named on
  standard error, then `pigeon: nothing was sent`. A name in a running order
  that is not there is only reported.
- One request with `--bail`, `--iterations`, `--delay`, `--data` or `--report` is a
  run too, and prints these lines instead of its response.
- When a request and a folder have the same reference, which only happens to
  files made by hand, it means the request. A `/` at the end asks for the
  folder: `pigeon run api/orders/`.

The [exit code](#exit-codes) of a run is 0 when nothing failed and at least one
request was sent, 1 when something failed, and 3 when the only failures are
calls that did not complete, or when the run was cancelled. It is 2 when the
run did not start, when there are no requests in it, and when all of them were
skipped, and also when nothing failed but a report could not be written.

#### Data files

`--data users.csv` runs everything once for each row of the file, with the
row's values as variables:

```
$ cat users.csv
user,password
ada,first-pw
bob,second-pw
$ pigeon run orders-api/login --data users.csv
Row 1 of 2
  PASS  orders-api/login  200    48ms

Row 2 of 2
  FAIL  orders-api/login  401    12ms

2 requests: 1 passed, 1 failed   61ms
```

- **CSV** (`.csv`): the first line names the variables. A cell with a comma, a
  quote or a line break in it is put in quotes, and a quote in it is doubled.
  Every line has as many cells as the first; empty lines are passed over.
- **JSON** (`.json`): a list of objects, such as `[{"user": "ada", "age": 36}]`.
  Text is used without its quotes, a number exactly as it is written, and an
  object or a list as JSON. `null` gives no value.
- A row's value goes before a [captured](#checks-and-captures) one and those of
  the environment and the collection; only `--var` goes before it. It is a secret
  when the environment or the collection marks a variable of its name as one, or
  when its name is one a secret is usually sent under
  ([the list](#what-is-replaced)).
- Each row starts without captured values. With `--iterations 2` all rows are
  run, then all again.
- The file is UTF-8, at most 10 MiB, and its names are ones a
  [variable](workspace.md#variables) can have, each once. All of it is checked
  before anything is sent. An error gives the line or the row and never what is
  written there: `pigeon: users.csv: line 3 has 1 cell, not 2`.

#### Reports of a run

`--report junit=<path>` writes a report CI systems show, and `--report
json=<path>` one for programs. `--output json` prints the JSON report on standard
output, when the run has ended, in place of the lines.

```sh
pigeon run orders-api --env ci --report junit=results.xml
```

- A report is written when the run ends, also when something failed, or when it
  was stopped or cancelled. It replaces the file that is there. That it can be
  written is checked before anything is sent; it cannot replace the data file or
  another report.
- It has the results as pigeon shows them: secrets are `***` and long values are
  cut, and there is no response body and no header. A secret pigeon does not know
  to be one is not replaced; see
  [what redaction cannot catch](#what-redaction-cannot-catch).
- **JUnit** has a `testsuite` for each iteration and row, and a `testcase` for
  each request. What the lines call `FAIL` is a `failure`; `ERR` and `STOPPED`
  are an `error`; `SKIP`, and what was not run, are `skipped`. Iterations or rows
  that never began share one entry.
- **JSON** is one object on one line:

```
{"version":1,"run":"orders-api","environment":"ci","started":"2026-12-28T10:00:00Z","duration_ms":142,"cancelled":false,
"totals":{"requests":1,"passed":1,"failed":0,"errors":0,"skipped":0,"stopped":0,"not_run":0},
"iterations":[{"iteration":1,"requests":[
{"ref":"orders-api/login","kind":"rest","method":"POST","address":"http://127.0.0.1:8000/login","status":201,"result":"passed","reason":"","started":"2026-12-28T10:00:00Z","duration_ms":48}]}]}
```

`result` is `passed`, `failed`, `error`, `skipped`, `stopped` or `not_run`, and
`reason` says why it is not `passed`. A gRPC request has a `code`, such as
`"OK"`, in place of `status`. With a data file each iteration has the number of
its `row`. `checks` and `captures` are there when the request has some, as in
[the JSON of one request](#checks-and-captures-in-pigeon-run), but a long captured
value is cut. `address` is left out for a request that was not sent.

#### REST requests

`body` prints the response body bytes and nothing else, so it can be piped:

```
$ pigeon run demo/get
{"hello":"world"}
```

`full` prints the status line, the headers, a blank line and the body on
standard output, and the duration and size on standard error. A body that
does not end with a newline gets one, so that what follows starts its own
line; `body` prints the bytes exactly as received, and adds nothing:

```
$ pigeon run demo/get --output full
HTTP/1.1 200 OK
Content-Type: application/json

{"hello":"world"}
5ms  18 B
```

Sizes below 1024 bytes are shown as `<n> B`, larger ones as `<x.y> KiB` or
`<x.y> MiB` (units of 1024).

The duration is in the unit that fits it: `48ms` below a second, `5.0s` from
one second and `1m 05s` from a minute. It is for reading; `--output json`
gives it as a number, `duration_ms`, in whole milliseconds.

At most 10 MiB (10485760 bytes) of a response body are kept; for a gzip
response that is 10 MiB of the decoded body. When a body is longer, `body`
and `full` print the first 10 MiB and then one line on standard error,
`pigeon: body truncated at 10 MiB`; the exit code does not change. `json`
prints no warning: its `truncated` is `true` instead. `size`, and the size
`full` prints, count the bytes received over the network, not the bytes
printed.

`json` prints one JSON object and a newline. `headers` is a list of
`{"name","value"}`. `body` is a string when the body is valid UTF-8;
otherwise it is base64 and an extra `"body_encoding":"base64"` key follows
it. `error` is empty unless the call could not be completed, in which case
`status` is 0, unless the response had begun: then `status`, `headers`,
`body` and `size` hold what arrived before the failure:

```
$ pigeon run demo/get --output json
{"kind":"rest","status":200,"status_text":"OK","headers":[{"name":"Content-Type","value":"application/json"}],"body":"{\"hello\":\"world\"}\n","size":18,"truncated":false,"duration_ms":5,"error":""}
```

When the call could not be completed, `body` and `full` print nothing on
standard output and `pigeon: <error>` on standard error, and `json` carries
the same text in `error`. A connection that could not be made is reported as
`could not connect to <host>: connection refused`,
`could not connect to <host>: no such host`, or
`could not connect to <host>: <cause>` for anything else, a TLS certificate
that is not trusted included; `<host>` is the host and port of the request's
URL. A request that
reaches its `timeout` fails with `timed out after <timeout>`. When the call
fails after the response began, for example when the timeout passes while the
body is still arriving, `body` and `full` first print what arrived, as they
print a whole response, and then `pigeon: <error>` on standard error; the
exit code is 3 all the same.

#### Unary gRPC requests

`pigeon run` also sends saved gRPC requests. The service and method are
found by server reflection or from the `.proto` files the request lists; see
[the workspace](workspace.md#a-grpc-request). The request message is the
JSON form of the method's input type; an empty message is sent as `{}`. The
call times out after the request's `timeout`, or after 30 seconds when it
sets none. The metadata values are never shown in pigeon's own error
messages.

A status the server answers with, an error status included, is a completed
call. The call is not completed (exit code 3) when the connection fails
(`could not connect to <target>: connection refused`, `: no such host` or
`: <cause>`, worded as for REST, with the request's target), the call times out
(`timed out after <timeout>`), is cancelled (`cancelled`), the message is not
valid (`invalid message: <reason>`; it is checked against the method's
input type, which is known only after the method has been looked up on the
server, so the call is recorded), or the service or method cannot be found.

`body` prints the response message as JSON, indented, and nothing else:

```
$ pigeon run demo/health
{
  "status": "SERVING"
}
```

On an error status it prints nothing on standard output and
`pigeon: <CODE>: <message>` on standard error, and exits with code 1:

```
$ pigeon run demo/find-order
pigeon: NOT_FOUND: order 42 does not exist
```

`full` prints `gRPC <CODE>` (for an error status `gRPC <CODE>: <message>`),
the response headers as `Name: Value`, the trailers under a `trailers:` line
(left out when there are none), a blank line, the response message, and one
`detail: <json>` line for each error detail the server attached. The duration
goes to standard error, without a size:

```
$ pigeon run demo/health --output full
gRPC OK
content-type: application/grpc
trailers:
x-request-id: 7f3a

{
  "status": "SERVING"
}
5ms
```

Values of binary metadata (names ending in `-bin`) are shown base64 encoded.

`json` prints the same object as for REST with different keys: `kind` is
`grpc`, and `status`, `status_text`, `body`, `size` and `truncated` are left
out. After `headers` come `code` (`OK`, `NOT_FOUND`, ... the canonical name),
`message`, `details` (a list of strings), `trailers` (a list of
`{"name","value"}`) and `messages` (a list of `{"direction","at","json"}`,
where `at` is an RFC 3339 time with nanoseconds and `json` is the message as a
JSON value, not a string). The lists are never `null`:

```
$ pigeon run demo/health --output json
{"kind":"grpc","headers":[{"name":"content-type","value":"application/grpc"}],"code":"OK","message":"","details":[],"trailers":[],"messages":[{"direction":"received","at":"2026-11-29T10:00:00.000000123Z","json":{"status":"SERVING"}}],"duration_ms":5,"error":""}
```

#### Streaming gRPC requests

`pigeon run` works the same way for the three kinds of streaming method:

- **Server streaming**: the request's `message` is sent as the one request
  (empty means `{}`), and the messages the server streams back are printed
  as they arrive. Standard input is not read.
- **Client streaming** and **bidirectional**: the request's `message` is
  ignored. When its file has a list of
  [`messages`](workspace.md#a-grpc-request), those are sent, in order, and
  standard input is not read. Otherwise each line of standard input is one message: it is trimmed, blank
  lines are skipped, and every other line is sent as soon as it is read. The
  end of input closes the sending side, which tells the server that no more
  messages are coming. Messages the server sends are printed as they arrive,
  while input is still being read. When standard input is a terminal, so that
  you are the one typing the messages, pigeon first says so on standard
  error, once, as soon as the server has been reached:
  `pigeon: reading messages from the terminal, one JSON object per line; ctrl+d to finish`.
  Input from a pipe or a file is read without that line.

All of a list of `messages` is checked before any is sent. One that is not valid
for the method is reported by its number and position, never its text
(`pigeon: invalid message 2 at column 5`), with exit code 3.

A line that cannot be sent is reported on standard error, and reading goes
on. Nothing from the line itself is ever shown, since it may hold a secret: a
line that is not valid JSON for the method's input type is reported as
`pigeon: line <n>: invalid message at column <c>` (or
`pigeon: line <n>: invalid message` when the parser gives no position), and a
line longer than 1 MiB as `pigeon: line <n>: line too long`. The request's
own saved `message`, for a unary or server-streaming method, is reported in
full (`invalid message: <reason>`, with secret values shown as `***`). When
the stream ends before the input does, the rest of the input is not read. A
stream has no deadline unless the request sets `timeout`; Ctrl-C cancels it.

```
$ printf '{"text":"a"}\n{"text":"b"}\n' | pigeon run demo/chat
{"text":"a"}
{"text":"b"}
```

`body` prints each received message as one line of compact JSON, as it
arrives; sent messages are not printed. A stream that ends with an error
status adds `pigeon: <CODE>: <message>` on standard error:

```
$ pigeon run demo/count
{"number":1}
{"number":2}
{"number":3}
```

`full` prints the same lines on standard output, and when the stream ends two
lines on standard error: `gRPC <CODE>` (for an error status
`gRPC <CODE>: <message>`), then the duration and how many messages were sent
and received:

```
$ pigeon run demo/count --output full
{"number":1}
{"number":2}
{"number":3}
gRPC OK
12ms  sent 1  received 3
```

`json` prints nothing until the stream ends, then the same object as for a
unary call, in which `messages` lists the sent and received messages in the
order they happened, followed by `dropped`. To keep memory bounded, at most
the last 10,000 messages are kept; `dropped` counts the earlier ones that
were left out:

```
$ pigeon run demo/count --output json
{"kind":"grpc","headers":[{"name":"content-type","value":"application/grpc"}],"code":"OK","message":"","details":[],"trailers":[],"messages":[{"direction":"sent","at":"2026-11-29T10:00:00.001Z","json":{"n":3,"intervalMs":0}},{"direction":"received","at":"2026-11-29T10:00:00.002Z","json":{"number":1}},{"direction":"received","at":"2026-11-29T10:00:00.003Z","json":{"number":2}},{"direction":"received","at":"2026-11-29T10:00:00.004Z","json":{"number":3}}],"dropped":0,"duration_ms":4,"error":""}
```

Without [checks](#checks-and-captures-in-pigeon-run), the exit code follows
how the stream ended: 0 for `OK`, 1 for an error
status, 3 when it could not be completed (`could not connect to <target>: <cause>`,
`timed out after <timeout>`, `cancelled`). When any input line was rejected
and the stream otherwise succeeded, the exit code is 2.

#### Checks and captures in pigeon run

When a request has [checks or captures](workspace.md#checks-and-captures),
`pigeon run` prints the ones that failed on standard error after the response,
one line each, and exits with 1:

```
pigeon: check failed: body $.status equals pending: got "shipped"
pigeon: capture failed: order_id from body $.id: nothing found
```

`full` also prints those that passed (`pigeon: check passed: status equals 200`,
`pigeon: captured: order_id from body $.id: ord_81f2`) and, for a call that did
not complete, `pigeon: not checked: …` and `pigeon: not captured: …`. Standard
output is the same as without checks.

With checks, the status alone no longer decides: a request that expects a 404
and gets one succeeds. With captures only, the status must be a success as
well. A gRPC error status is still reported on standard error in `body` mode,
even when the checks expect it.

`json` prints nothing about them on standard error. Its object has `checks`
and `captures` at the end, each only when there are some:

```
"checks":[{"subject":"body","where":"$.status","condition":"equals","value":"pending","state":"failed","got":"\"shipped\"","reason":""}],
"captures":[{"name":"order_id","state":"passed","value":"ord_81f2","reason":""}]
```

`state` is `passed`, `failed` or `not_checked`. `got` is what was found: a
value as JSON, or a time or size with its unit. `reason` says why a check
failed when `got` does not. `which`, `message` (the number of the message that
failed) and `want` (the value expected, when its type is the difference) are
there when they apply. A captured value is whole and, unless it is a secret, as
received.

In all of these a secret value is `***`, and a captured secret has
`"secret":true` in `json`. An expected or found value is cut at 1 KiB.

### pigeon list

Prints the reference of every request, one per line, collection by
collection, each in its [running order](workspace.md#the-running-order), or
folders before requests when it has none. A file that cannot be read is not
printed; it is reported on standard error by its path below the workspace,
with the line when the problem has one, as in
`pigeon: collections/api/bad.yaml, line 5: unknown field "metod"`, and the
exit code is still 0. A name in a running order that is not there is reported
in the same way:
`pigeon: collections/api/collection.yaml: order names "logn", which is not there`.

```
$ pigeon list
demo/get
orders-api/admin/cancel-order
orders-api/create-order
```

### pigeon version

Prints the version, commit and build date on one line. It does not open the
workspace.

```
$ pigeon version
pigeon dev (commit none, built unknown)
```

A build made with `make build` reports `dev`; `VERSION=<v> make build`
stamps another version.

### pigeon help

`pigeon help [command]` (or `pigeon <command> --help`) prints the usage of a
command and its flags.

### pigeon completion

`pigeon completion <shell>` prints a completion script for that shell on
standard output; `--no-descriptions` leaves the descriptions out. The shells
are:

| Command | Shell |
| --- | --- |
| `pigeon completion bash` | bash |
| `pigeon completion zsh` | zsh |
| `pigeon completion fish` | fish |
| `pigeon completion powershell` | PowerShell |

For example, in bash:

```
$ source <(pigeon completion bash)
```

Run `pigeon completion <shell> --help` for how to install it permanently.

With the script loaded, `pigeon run <tab>` completes the references of the
workspace's collections, folders and requests, `--env <tab>` the names of its environments and
`-o <tab>` the output modes. The workspace is the one `--home` or
`PIGEON_HOME` names, or the default one, and is only read: completing never
creates it, and a workspace that cannot be read completes nothing.

### Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success: every check passed or, without checks, a status below 400 or OK. |
| 1 | A check or capture failed or, without checks, the status is an error. |
| 2 | Bad usage: no such request or environment, a variable with no value. |
| 3 | The call could not be completed: connection refused, timed out, cancelled. |

`pigeon run --help` prints the same table. The codes of a run are
[a little different](#running-a-collection): there a request that cannot be sent
is a failure, 1. For everything else, in more detail:

- **0** is also the exit code of `list`, `version`, `help` and `completion`
  when they succeed.
- **0** and **1** follow the request's
  [checks](#checks-and-captures-in-pigeon-run) when it has any: 0 when all
  pass, whatever the status. A failed capture is always 1. Without checks an
  error status is 400 or more (REST) or anything but `OK` (gRPC).
- **1**: the response is still printed (for `body` of a gRPC error status,
  only the one line on standard error).
- **2** covers every case in which nothing is sent, that is, in which the
  request is refused before any connection is made: an unknown command or
  flag, a bad `--var` or `--output`, a request or environment that does not
  exist, a request that cannot be sent as it is saved
  (`api/draft has no URL; …`), a variable with no value, a request that is
  refused before it is sent (a URL for another scheme or that is not one, a
  method that is not a token, a body that is not valid JSON), an
  invalid file, or a workspace that cannot be opened; see
  [when nothing is sent](#when-nothing-is-sent). It is also the exit code of
  a stream that ended with `OK` after a line of standard input was rejected.
- **3**: connection refused, timeout, cancelled, and so on. A gRPC message
  that is not valid JSON for the method is 3 too, and is recorded in the
  history: the method's input type is only known once the server has been
  asked for the method, so by then a connection was attempted.

### Standard input and output

- The response, or the lines of a run, go to standard output, so `pigeon run`
  can be piped. For one request with `--output full` the duration and size go to standard error instead, so that
  standard output holds only the response.
- Diagnostics are written to standard error as `pigeon: <message>`.
- Standard input is read only for client-streaming and bidirectional gRPC
  methods sent on their own whose request has no `messages`, one message per
  line. When it is a terminal, one line on standard error says that pigeon is
  waiting for messages.
- Ctrl-C cancels a call that is running, and with it the run it is part of.
- `pigeon` with no command opens the interface; the commands never do.

## History and redaction

Every request that `pigeon run` or the interface sends is recorded in the
workspace's `history/` directory; the interface [lists and reopens](#history)
past requests. A request that could not be completed (a refused connection, a
timeout, a gRPC method that cannot be discovered) is recorded too, with its
error and, when a REST response had begun, with what arrived of it; a request
that was never sent, because a variable is missing, the reference is wrong or
the request is refused before it is sent (`Not sent:` in the interface), is not. A stream is recorded once, when it ends. Pass
`--no-history` to record nothing for one run. A stream that could not be
opened is recorded as a call that did not complete, by both.

An entry holds the request as saved (variables unresolved), the request as
sent, the response, the environment and the time. The files are
`history/<YYYY-MM-DD>.jsonl`, one JSON object per line and one file per day,
in local time. See [the workspace](workspace.md#history).

### What is replaced

Every secret value used by the request is replaced by `***` everywhere in the
entry. A secret value is the value of a variable marked `secret` that the
request used, a credential that auth added (a bearer token, a basic
password, an API key value), or the password in the user information of the
URL or the gRPC target, as `http://user:password@host/` has one: history
keeps `http://user:***@host/`, whether the password was typed there or came
from a variable, and whether or not the URL is a valid one. The
`Authorization: Basic` value that is sent for such a URL is a secret too, so
a server that echoes it does not put it in the history. The request that is
sent has the password, and so does your own request file. The replacement applies in the saved and the
sent request, and in the response headers, trailers, status message, body and
stream messages, including a binary body and the decoded value of a gRPC
`-bin` header or trailer. The response `pigeon run` prints is never changed.

A value [captured](workspace.md#checks-and-captures) as a secret is replaced in
the same way, the response it came from included, when it is three characters
or more; of a captured object or list, so is every text in it. A shorter one is
replaced in the capture only.

The saved request keeps its `{{variables}}` as written, so use a variable for
a credential. A credential typed literally into a request (a bearer token, a
password, an API key value) is replaced by `***` in history, so a request
reopened from history as a copy needs it typed again; and since the copy
kept is then not the request as saved, `o` always makes a copy of such a
request. The same holds for a password typed into the URL: the copy has
`***` where the password was, and it must be typed again. One written as a
variable, `http://user:{{password}}@host/`, is kept as the variable.

A password in a URL, like every secret, is replaced wherever the same text
occurs in the entry, so a very short or common one (`guest`) masks more than
itself. A password with an unencoded `/`, `?` or `#` in it is not a password
by the rules of a URL, which ends the host there, and is not masked:
percent-encode it (`%2F`, `%3F`, `%23`). History lines written by earlier
versions of pigeon are not rewritten.

A value typed under a name that a secret is usually sent under is taken for
one as well, without a variable. The names are `authorization`,
`proxy-authorization`, `cookie`, `x-api-key`, `api-key`, `apikey`,
`x-auth-token`, `token`, `access-token`, `refresh-token`, `id-token`,
`password`, `passwd`, `secret` and `client-secret`, in any case and with `_`
for `-` (`X_API_KEY`, `Access-Token`). They count as the name of a header, of
a row of **Params**, of a query parameter written in the URL
(`?token=abc`), of a URL-encoded form field, of a multipart text part (not a
file part), and of a gRPC metadata key: in the request only, so a response
header such as `Set-Cookie` is not masked by its name. Only the whole name
counts: `tokens` and `x-token-count` are not on the list.

Such a value reads `***` in its field, in the saved and the sent request, and
wherever the same text occurs in the rest of the entry. `Authorization` and
`Proxy-Authorization` keep their scheme word: `Bearer abc123` reads
`Bearer ***`. A value of one or two characters is replaced in its own field
only, since replacing it everywhere would blank out unrelated text; an empty
one is left. A row that is switched off is masked too. A value that is only
a variable, `{{api_key}}` or `Bearer {{token}}`, is kept as written in the
saved request, and what it stood for is replaced in the sent request and the
response, whether or not the variable is marked `secret`; one that mixes text
and a variable is replaced whole. As with a credential typed into auth, `o`
then always makes a copy, and the value must be typed again. A `Cookie`
value is one secret: a single cookie of it that a server sends back alone is
not found.

This list is a safety net, not a guarantee. A secret typed literally under
any other name, or inside a body, is not known to be one and is kept as it
is: use a variable marked `secret` for it. The error text of a
call that failed has the same values replaced, in the interface and in what
`pigeon run` prints.

A response body, or the messages of a stream together, longer than 1 MiB
(1048576 bytes) are cut at that size and marked truncated.

### What redaction cannot catch

Redaction replaces the exact text of the values it knows to be secret, and
nothing else. It does not hide:

- a secret that was never marked: a plain variable, or a value typed into a
  header, a query parameter, a body or the path of a URL rather than into an
  auth field or as the password of a URL's user information;
- a value set with `--var` for a name that no variable marked `secret` has.
  A `--var` value is secret, and replaced like any other, when the selected
  environment or the collection marks a variable of that name as secret;
- a secret the server returns in another form, such as base64-encoded, hashed
  or cut in pieces, because only the exact text, its JSON-escaped spelling and
  its percent-encoded spellings in a URL (as a query value and in a path, with
  upper-case hex digits as pigeon writes them) are replaced;
- anything else in a response that is sensitive, such as a session token or
  personal data: bodies and headers are stored as received, apart from the
  replacements above.

History files are created with mode `0600`, readable only by you.

### Keeping and removing history

History is kept for 30 days, or for `history_days` days when
[`config.yaml`](workspace.md#configyaml) sets it (0 keeps everything). Every
`pigeon run`, every `pigeon list` and every start of the interface removes
older day files first; a problem doing
so never makes the command fail. If an entry cannot be written, `pigeon run`
still finishes as before: for a stream it prints `pigeon: history: <error>`
on standard error.

In the interface, `d` in the [history](#history) deletes one entry and `D`
all of it, and deleting a collection deletes the entries sent from its
requests. Deleting an entry rewrites its day file without that line, and
removes the file when no line is left; lines pigeon cannot read (cut short,
or written by a newer version) are kept as they are. `D` removes every day
file whole. There is no command for it.

## Common problems

### No value for a variable

The response pane says
`No value for {{base_url}}. Pick an environment (ctrl+e) or add it to one.`,
and `pigeon run` prints
`pigeon: no value for {{base_url}}; pass --env <name> (available: local, staging) or --var base_url=…`
and exits with 2 (with `--env local` given:
`no value for {{base_url}} in environment "local"; pass --var base_url=… or another --env (available: local, staging)`).
The request uses `{{base_url}}` and nothing gives it a value. In the interface
the request pane underlines such a variable and its title counts them.

- If an environment defines it, make that environment active: `ctrl+e` in
  the interface, `--env <name>` on the command line. The two are separate:
  the environment chosen in the interface is not used by `pigeon run`, which
  needs `--env` every time.
- If none does, add it: `ctrl+e`, then `ctrl+t` on an environment (or
  `ctrl+n` for a new one), or add it to the collection's variables with `e`
  on the collection. On the command line `--var base_url=<value>` gives it a
  value for one run.

See [environments and variables](#environments-and-variables).

### No request with that reference

`pigeon run` takes a reference, not the name the interface shows. A request
called "Get ok" in the collection `api` is `api/get-ok`:

```
$ pigeon run "Get ok"
pigeon: "Get ok" is not a reference; did you mean api/get-ok? (see: pigeon list)
$ pigeon run api/get-okk
pigeon: no request "api/get-okk"; did you mean api/get-ok? (see: pigeon list)
```

`pigeon list` prints every reference, and with
[completion](#pigeon-completion) loaded `pigeon run <tab>` completes them.
See [when nothing is sent](#when-nothing-is-sent).

### Could not connect

`pigeon: could not connect to 127.0.0.1:8000: connection refused` (in the
interface, `Could not connect to 127.0.0.1:8000: connection refused. Is the
server running?`) means nothing listens at that address: the server is not
running, or it listens on another port or address. `no such host` means the
name has no address; check the spelling and the value of the variable the
URL or target is made of. The exit code is 3.

### pigeon run seems to hang

A client-streaming or bidirectional gRPC method reads its messages from
standard input. Run from a terminal with nothing piped in, pigeon says
`pigeon: reading messages from the terminal, one JSON object per line; ctrl+d to finish`
and waits for you: type one message per line, then press `ctrl+d`. The line
is printed only once the server has been reached; when it cannot be, pigeon
says `could not connect to …` and exits instead. To send
none, press `ctrl+d` at once or run it with `< /dev/null`. To send the same
messages every time, put them in the request's file as
[`messages`](workspace.md#a-grpc-request).

### A URL without a scheme

A URL such as `localhost:8080/health` or `{{host}}/health` names no scheme,
so it is sent with `http://` in front, in the interface and by `pigeon run`.
The file keeps the URL as it was typed. For HTTPS, write `https://` yourself.

A URL has a scheme when it starts with a name and `://`, as `https://x` and
`ftp://x` do. Without that, what stands before a colon is taken for a host
and what follows for its port, so `localhost:8080`, `example.com:443/x` and
`[::1]:8080/x` all get `http://`. The decision is made after the variables
are filled in: `{{base_url}}/x` gets `http://` when `base_url` is
`api.test`, and nothing when it is `https://api.test`.

A URL for anything but HTTP is not sent. The interface says
`Not sent: The URL must start with http:// or https://.` and `pigeon run`
prints `pigeon: the URL must start with http:// or https://`. That covers a
scheme with `://` other than `http` and `https` (`ftp://`, `ws://`,
`file:///`), and a URL that starts with `mailto:`, `tel:`, `data:`,
`javascript:`, `file:`, `about:`, `blob:`, `urn:` or `sms:`: those are not
taken for a host and a port, unless a port is what follows. `data:8080` and
`file:8080/x` are hosts called `data` and `file` and get `http://`: digits
after the colon, and then the end, `/`, `?` or `#`.

A URL that is not one at all, such as `host:port/x` or `http://`, is not
sent either. The interface says `Not sent: Invalid URL "host:port/x"` and
`pigeon run` prints `pigeon: invalid URL "host:port/x"`: the URL is quoted
as it was typed, not with the `http://` that was tried in front.

### Emoji or wide characters push a border out of line

pigeon gives every character the width Unicode gives it: two cells for a
Chinese, Japanese or Korean character and for an emoji, and two for an emoji
made of several joined together (a family, a flag, a skin tone), which it
never splits when a name is cut to fit. A terminal, or a tmux older than the
terminal inside it, that draws a joined emoji as its parts side by side
shows that row wider than pigeon counted, and the border after it moves. The
file is not affected. Use a terminal that draws such emoji as one character,
or leave them out of names.

### Copying over SSH

`y` copies in two ways at once: it sends the terminal the OSC 52 escape, and
it writes the system clipboard of the machine pigeon runs on. Over SSH that
machine is the remote one, which usually has no clipboard you can reach, so
the text arrives only if your terminal accepts OSC 52. A terminal does not
answer the escape, so the bottom line cannot say whether it worked: instead
of `Copied the body` it says
`Sent the body to the terminal (OSC 52); no system clipboard`. Text longer
than 100 KiB is not sent to the terminal, so over SSH it is not copied:
`Too large to send to the terminal's clipboard (2.3 MiB); no system clipboard`.

- Use a terminal that supports OSC 52 and has it turned on.
- Inside tmux, let programs set the clipboard: `set -g set-clipboard on`.
