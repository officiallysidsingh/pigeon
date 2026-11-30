# Using pigeon

pigeon has three commands of its own, `run`, `list` and `version`, plus the
`help` and `completion` commands that come with the command line library
(see [Help](#help) and [Shell completion](#shell-completion)). Running
`pigeon` with no arguments opens [the interface](#the-interface).

```
pigeon run <ref> [--env name] [--var name=value]... [--output body|full|json] [--no-history]
pigeon list
pigeon version
```

Two flags work with every command:

| Flag | Meaning |
| --- | --- |
| `--home <dir>` | The workspace directory. Overrides `PIGEON_HOME`; see [the workspace](workspace.md). |
| `--debug` | Write one line per request (reference, environment, outcome, duration; never URLs, headers or bodies) to `<workspace>/pigeon.log`, which is created with mode `0600`. |

## The interface

`pigeon` with no arguments (and optionally `--home <dir>` or `--debug`)
opens a full-screen interface in the terminal. Quitting with `q` or
`ctrl+c` puts the terminal back as it was, and so does a crash.

```
 pigeon                                                  env: staging ▾  ? help
┌─ ▶ Collections ──────┐┌─ Request · Get order ────────────────────────────────┐
│  ▾ go-notify         ││ GET      https://example.test/orders/1      [ Send ] │
│    gRPC Notify       ││[Body]  Params   Headers   Auth   Settings            │
│  ▾ orders-api        ││ Type             none                                │
│    ▾ v1              │└──────────────────────────────────────────────────────┘
│>     GET  Get order  │┌─ Response ───────────────────────────────────────────┐
│    GET  List orders  ││ No response yet.                                     │
│    POST Create order ││                                                      │
└──────────────────────┘└──────────────────────────────────────────────────────┘
 enter open  / filter  n new  N folder  r rename  c copy  m move  d delete
```

- The top line shows the active environment, `env: <name> ▾`, or
  `env: none`; `ctrl+e` changes it (see [environments](#environments)).
- **Collections**, on the left, is the workspace tree: collections, then
  their folders and requests (`H` shows the [history](#browsing-the-history)
  there instead). `▾` marks an open collection or folder and
  `▸` a closed one; requests show their method (or `gRPC`). The selected
  row starts with `>`. A file that cannot be read is marked `!`, and
  selecting it shows the problem in the request pane.
- **Request**, top right, is an editor for the request opened with
  `enter` (see [editing a request](#editing-a-request) and
  [gRPC in the interface](#grpc-in-the-interface)); its name is in the
  pane's title, and on the right of the title how many of its variables
  have no value, for example `2 unresolved variables`.
- **Response**, bottom right, shows what came back from the last send (see
  [the response](#the-response)).
- The bottom line lists the keys that work right now: those of the pane
  with focus, or, while the filter, a prompt or help is open, that
  prompt's own keys. A message takes its place until the next key.
  Errors (for example a name that is already taken) appear there and
  change nothing.
- After a change the item created, renamed, moved or copied is selected:
  the folders above it are expanded, and a filter that would hide it is
  cleared. Renaming or moving a folder keeps the request inside it open,
  and collapsed folders stay collapsed.
- One change runs at a time, and saving a request counts as one, and so do
  choosing, saving and deleting an environment, saving a collection's or
  folder's settings and re-opening a history entry. While it runs the
  bottom line says `working…` and the keys that would start another change
  (`n`, `N`, `r`, `c`, `m`, `d`, `ctrl+s`, `o` in the history, and `enter`,
  `ctrl+s` or `y` in the environment and settings dialogs) do nothing;
  moving around, filtering and help still work.
- While a gRPC stream is open, opening or creating another request,
  renaming, moving or deleting the open request (or a folder or collection
  holding it) and quitting first ask `A stream is open. Cancel it? y/n`
  (see [leaving a stream](#leaving-an-open-stream)). Duplicating it does
  not ask and leaves the stream alone.

The interface is drawn in the Catppuccin Mocha theme and the pane with
focus has a mauve border. pigeon paints its own dark background on every
cell it draws and does not change the terminal's settings or colours.
With `NO_COLOR` set no colour is used and the focused pane's title starts
with `▶`.

The window must be at least 80 columns by 24 rows; a smaller one shows only
a message asking for a larger window, and every key except `q` and
`ctrl+c` is ignored until it is resized. Quitting there still saves the
open request first. When it cannot be saved, the question
`Discard unsaved changes to "<name>"? y/n` and `y discard   n cancel`
appear under the message (cut to the window's width): `y` quits without
the edits, `n` keeps them, and pressing `q` or `ctrl+c` again leaves the
question asked.

### Keys

| Key | Where | Action |
| --- | --- | --- |
| `tab` | anywhere | next pane |
| `shift+tab` | anywhere | previous pane |
| `q`, `ctrl+c` | anywhere | quit (`q` does nothing while typing in a field) |
| `?` | anywhere | toggle help |
| `ctrl+s` | anywhere | send the request, saving it first; on a stream, the message |
| `ctrl+x` | anywhere | cancel the request being sent, or the stream |
| `ctrl+d` | anywhere | close the sending side of the stream |
| `esc` | anywhere | stop looking up the method; in the history, go back to the collections |
| `ctrl+e` | anywhere | pick the environment |
| `up` / `k` | sidebar | move the selection up |
| `down` / `j` | sidebar | move the selection down |
| `left` / `h` | sidebar | collapse, or go to the container |
| `right` / `l` | sidebar | expand |
| `enter` | sidebar | open the request, or toggle a folder |
| `/` | sidebar | filter by name; esc clears |
| `n` | sidebar | new request (asks REST or gRPC, then the name) |
| `N` | sidebar | new folder; with nothing selected, new collection |
| `r` | sidebar | rename |
| `c` | sidebar | duplicate |
| `m` | sidebar | move (pick a destination folder) |
| `d` | sidebar | delete, after a confirmation naming the item |
| `e` | sidebar | edit the settings of the collection or folder |
| `H` | sidebar | show the history |
| `up` / `k` | history | select the newer entry |
| `down` / `j` | history | select the older entry |
| `enter` | history | view the entry: the request sent and what came back |
| `o` | history | re-open the entry as a new request |
| `/` | history | filter by the text shown; esc clears |
| `H` | history | go back to the collections |
| `up` / `k` | request | move to the row above |
| `down` / `j` | request | move to the row below |
| `[` | request | previous tab |
| `]` | request | next tab |
| `enter` / `i` | request | edit the field, or change the setting |
| `space` | request | toggle the row or setting |
| `left` | request | previous method or choice; the cell to the left |
| `right` | request | next method or choice; the cell to the right |
| `a` | request | add a row below |
| `x` | request | delete the row |
| `ctrl+o` | request | edit the body in $EDITOR |
| `ctrl+p` | request | pick a gRPC method |
| `ctrl+g` | request | replace the gRPC message with a template |
| `v` | request | reveal or hide the focused secret |
| `up` / `k` | response | scroll up |
| `down` / `j` | response | scroll down |
| `pgup` | response | scroll up a page |
| `pgdown` | response | scroll down a page |
| `home` / `g` | response | go to the top |
| `end` / `G` | response | go to the end |
| `left` | response | scroll left |
| `right` | response | scroll right |
| `[` | response | previous response tab |
| `]` | response | next response tab |
| `z` | response | expand the response to the whole window, or restore it |
| `y` | response | copy the body, or the gRPC message |

"history" is the sidebar while it shows the history.

`?` shows help over the panes: the keys that work anywhere, then those of
the pane with focus (the history's, while the sidebar shows it), then the
keys of text fields and of the text area, one key on each line. When it
does not fit the window it scrolls: `up`/`down`, `pgup`/`pgdown` and
`home`/`end` move it, and its last line says `↓ more` while there is more
below. `esc` or `?` closes it. The bottom line shows as many of the pane's
hints as fit. `ctrl+p`, `ctrl+g`, `ctrl+d`, `ctrl+s`, `ctrl+x` and `ctrl+e`
also work while a field or the text area is being edited.

Prompts take their own keys, which they and the bottom line show:

- **Filter** (`/`): typing filters the tree to the items whose name, or the
  name of something inside them, contains the text, ignoring case. `enter`
  keeps the filter and gives the keys back to the tree; `esc` clears it.
- **Names** (`n`, `N`, `r`): type the name, `enter` to confirm, `esc` to
  cancel. Renaming starts with the current name; confirming it unchanged
  changes nothing. A folder name that starts with `/` (for example
  `/My API`) creates a collection instead.
- **REST or gRPC** (`n`): `left`/`right` or `r`/`g` to choose, `enter` to
  go on, `esc` to cancel.
- **Move** (`m`): `up`/`down` (or `k`/`j`) to choose the collection or
  folder, `enter` to move, `esc` to cancel. Collections cannot be moved.
- **Delete** (`d`): the question names the item (a very long name is
  shortened with `…`), and the last line reads `y delete   n cancel`.
  `y` deletes; any other key cancels. Deleting a collection or folder
  deletes everything in it.
- **Pick a method** (`ctrl+p`, gRPC): typing filters the list, `up`/`down`
  choose, `enter` picks, `ctrl+r` discovers again and `esc` closes; see
  [picking a method](#picking-a-method).
- **Template** (`ctrl+g`, gRPC): `Replace the message with a template? y/n`;
  `y` replaces it, any other key keeps it.
- **Open stream**: `A stream is open. Cancel it? y/n`; `y` cancels the
  stream, `n` (or any other key) stays.
- **Environment** (`ctrl+e`), the **environment editor** and the
  **settings** of a collection or folder (`e`): see
  [environments](#environments) and
  [collection and folder settings](#collection-and-folder-settings).

While a prompt or the filter is open, letters go into it: `q` types a `q`.
The terminal's cursor shows where, and these keys edit the text:

| Key | Action |
| --- | --- |
| `left`, `right` | move the cursor one character |
| `home` | go to the start |
| `end` | go to the end |
| `backspace`, `delete` | delete the character before or under the cursor |
| `ctrl+w` | delete the word before the cursor |
| `ctrl+u` | delete everything before the cursor |
| `ctrl+k` | delete everything after the cursor |

In the body's text area these work too:

| Key | Action |
| --- | --- |
| `up`, `down` | move the cursor a line |
| `enter` | start a new line |
| `tab` | insert two spaces |

Help lists them too. Text longer than the field scrolls inside it. Pasted
text goes into the name prompts and the filter at the cursor, on one line:
line breaks and tabs become spaces and other control characters are
dropped. A paste into the body's text area keeps its lines: `\r\n` and
`\r` become line breaks, tabs become two spaces (as the `tab` key types)
and other control characters are dropped. A paste with nothing being
edited is ignored. `ctrl+c` always quits, after saving or asking as `q`
does.

### Editing a request

```
┌─ Request · ● Create order ─────────────────────────────────────────────┐
│ POST     {{base_url}}/v1/orders                               [ Send ] │
│[Body]  Params   Headers (2)   Auth   Settings                          │
│ Type             json                                                  │
│>{                                                                      │
│   "item": "book",                                                      │
│   "qty": 2                                                             │
│ }                                                                      │
└────────────────────────────────────────────────────────────────────────┘
```

The first line holds the method, the URL and `[ Send ]`; the second the
tabs, where `Params` and `Headers` show how many rows are enabled. `[` and
`]` change tab. The rest of the pane is the active tab:

- **Body**: the type (none, json, text, form, multipart or file), then the
  JSON or text in a text area, the form or the multipart parts in a
  table, or the path of the file to send. Changing the type keeps what the
  other types held.
- **Params** and **Headers**: tables of name, value and an enabled mark.
- **Auth**: the type (inherit, none, bearer, basic or api key) and its
  fields. With `inherit` the line below says where the auth comes from,
  for example `inherits bearer auth from collection "orders-api"`, or
  `none set above`. The token, the password and the API key value are
  masked (see [secrets](#secrets)).
- **Settings**: the timeout (a duration such as `30s`), whether to follow
  redirects, and whether to verify TLS certificates.

`up`/`down` (or `k`/`j`) move between the method, the URL and the rows of
the tab; the row with focus starts with `>`. `enter` or `i` edits the text
there, with the terminal's cursor in it, and `esc` stops editing, keeping
the text (in a one-line field `enter` stops too). While editing, letters
are typed, `tab` does nothing in a field and indents in the text area, and
only `ctrl+s`, `ctrl+x`, `ctrl+o`, `ctrl+c` and `esc` act as commands. On
the method, `left`/`right` cycle through GET, POST, PUT, PATCH, DELETE,
HEAD and OPTIONS, and `enter` lets you type any other method. On a type or
a yes/no setting, `enter` or `space` changes it (`left`/`right` too, for a
type). In a table `a` adds a row below, `x` deletes the row, `space`
enables or disables it and `left`/`right` move between its cells.
`{{name}}` references are coloured where the engine fills them in: the URL,
the tables, the body's text, the gRPC target, metadata and paths, and the
auth fields. A reference with a value in the active environment or the
collection's variables is drawn in the variable colour, one with none in
red, and the pane's title says how many have none, for example
`2 unresolved variables`. A gRPC message keeps its JSON colours, so its
references are not marked there, but they are counted in the title. Text
in braces that is not a reference, such as `{{$uuid}}`, is left as it is.
While a field is being edited its text is not marked. What the variables
can be is read again when a request is opened, when the environment
changes, as you edit the request and when an environment or a
collection's settings are saved; if it cannot be read the bottom line says
why and nothing is marked as having no value. The count is made by the
same rules a send uses, so it includes variables the auth inherited from a
folder or the collection needs. Sending still checks the variables and reports the missing ones
(see [sending](#sending)).

A request with edits not saved is marked `●` before its name, in the
sidebar and in the pane's title; editing a value back to what it was
clears the mark. Edits are saved when the request is sent, when another
request is opened, before the request is renamed, moved or duplicated, and
when quitting; deleting it drops them. A request that is not valid (for
example with no URL) is not saved: the bottom line shows the first
problem, and how many more there are, and you stay on the request with
your edits. Quitting (from any pane, help included) then asks
`Discard unsaved changes to "<name>"? y/n`; `y` quits without them, and
`n` or any other key keeps them. Renaming or moving the request, or a folder above
it, keeps the edits.

`ctrl+o` on the body's text, or while editing it, opens the text in your
editor: the command in `$EDITOR` (for example `code --wait`), or `vi`. The
text is written to a file only you can read, in a new private temporary
directory, and the terminal is handed to the editor; when it exits the
file is read back and the directory deleted. If the editor fails, the text
stays as it was and the bottom line says why. The temporary directory is
removed in every case.

Some bodies are edited only this way, because the text area could not
hold them exactly: a body of 10,000 lines or more, and a body the text
area would change in any way when loading it, for example one with a
carriage return (as in Windows line endings), a tab, another control
character, the replacement character U+FFFD or bytes that are not UTF-8. On such a body `enter` and `i`
leave it as it is and the bottom line says
`this body has tabs or special characters: press ctrl+o to edit it in your editor`
(or that it is too long). It is shown read-only, with tabs as spaces and
other special characters made visible as text such as `\x1b`, and it is
saved byte for byte as it is unless your editor returns different text.

#### Secrets

The bearer token, the basic password and the API key value are drawn as
`••••••••` (eight bullets, whatever their length) unless they are empty or
hold a single reference such as `{{token}}`, which shows nothing secret and
is drawn as it is. `v` on such a field shows it until the focus leaves it
(another row, another tab or another pane) or `v` is pressed again. While
one of these fields is edited each character shows as a bullet unless it
was revealed with `v` first, whatever it held: text typed over `{{token}}`
may be a secret. Nothing secret is copied or written to a file for your
editor: `y` and `ctrl+o` do nothing on these fields.

### Sending

`ctrl+s` saves the open request and sends it with the environment shown
at the top, then records it in the [history](#history) as `pigeon run`
does. While it runs the response pane shows `Sending…` and the time
taken; `ctrl+x` cancels it, and a second `ctrl+s` does nothing. Opening
another request cancels a send that is running.

### The response

The response pane's title shows the status, coloured by its class (2xx
green, 3xx sky, 4xx peach, 5xx red), the time taken and the size, as in
`201 Created · 48ms · 212 B`. Its tabs are **Body** and **Headers**
(`[`/`]`):

- The body is formatted for its type (JSON is indented) and coloured when
  it is JSON, XML, HTML or another type the interface knows, unless it is
  larger than 1 MiB. A body that is not text reads
  `binary body, <content type>, <size>`, and one cut at 10 MB starts with
  `showing the first 10 MB of <size>`.
- The headers are one `Name: value` line each.

Control characters and escape sequences in the response are shown as
text (`\x1b`), never sent to the terminal. Lines are not wrapped:
`up`/`down`, `pgup`/`pgdown`, `home`/`end` (or `g`/`G`) scroll, and
`left`/`right` scroll sideways. `z` expands the response to the whole
window and restores it; `tab` restores it and moves on.

`y` copies the body as it came (indented when it is JSON) to the
clipboard, with the terminal's OSC 52 escape and the system clipboard;
the bottom line says `copied`, or why it failed.

When nothing was sent (a missing variable, a body that is not valid JSON,
an environment that does not exist) the pane says `Not sent:` and why;
when the request did not complete it says `Failed:` and the error.

### gRPC in the interface

A gRPC request opens in the same editor as a REST request, and is saved,
marked `●` and checked the same way.

```
┌─ Request · Notify ──────────────────────────────────────────────────────┐
│>localhost:50051                        notify.v1.Notifier/Send [ Send ] │
│[Message]  Metadata (1)   Auth   Settings                                │
│ {                                                                       │
│   "text": "hello"                                                       │
│ }                                                                       │
└─────────────────────────────────────────────────────────────────────────┘
```

The first line holds the target, the method as `service/method` (or
`pick a method` when none is chosen) and `[ Send ]`. When the pane is too
narrow the method loses the start of its service, as `…Notifier/Send`, so
that its own name stays visible. `enter` on the target edits it; `enter`
on the method opens the picker. The tabs are:

- **Message**: the request message as JSON, coloured, in the same text area
  as a REST body and under the same rule: a message the text area cannot
  hold exactly is edited only with `ctrl+o`.
- **Metadata**: a table of names, values and enabled marks, as headers are.
- **Auth**: as for REST.
- **Settings**: the TLS mode (plaintext, tls or tls insecure), the discovery
  source (reflection or proto), and, for proto, the proto files and the
  import paths, one path a row (`a` adds, `x` deletes; `{{variables}}`
  may be used), then the timeout. A blank timeout means none for a stream
  and 30 seconds for a unary call, as the field says when it is empty.

#### Picking a method

`ctrl+p` saves the request (a request that cannot be saved says why in the
bottom line instead) and opens **Pick a method**, which shows
`Discovering…` while it asks the server by reflection, or reads the proto
files; `esc` cancels it. Then it lists every method as `service/method`,
with its kind beside it (`unary`, `server stream`, `client stream` or
`bidi`), in the order the server gives them:

```
┌─ Pick a method ──────────────────────────────────────────────────────────┐
│                                                                          │
│ /                                                                        │
│                                                                          │
│ > notify.v1.Notifier/Send                                  unary         │
│   notify.v1.Notifier/Watch                                 server stream │
│                                                                          │
│ type to filter · ↑/↓ choose · enter pick · ctrl+r rediscover · esc close │
└──────────────────────────────────────────────────────────────────────────┘
```

Typing filters the list to the names that hold the text, ignoring case.
What discovery learned is kept for the session; `ctrl+r` forgets it and
asks again. A failure, such as a server that is down, is shown in the
picker, with `ctrl+r retry`.

Picking a method sets the request's service and method. When the message
is empty (or only spaces) it is filled with a template of the method's
input: every field at its zero value, as in `pigeon run`'s templates.
Otherwise it is kept, and the bottom line says
`ctrl+g replaces the message with a template`.

`ctrl+g` puts that template in the message: it saves the request and
looks the method up, and while it does the bottom line says
`looking up the method…`; `ctrl+x` or `esc` stops it, and another
`ctrl+g` does nothing. Then an empty message is filled at once, and another
one is replaced after `Replace the message with a template? y/n`. The
result is dropped, changing nothing, if anything moved on meanwhile: another
request or method was chosen, a dialog opened, or a send started; opening a
dialog, another request, a send or quitting also stops the look-up. With no
method chosen `ctrl+g` says `pick a method first (ctrl+p)`, and while a
stream is open it says `ctrl+g works once the stream has ended`.

#### Unary calls

`ctrl+s` saves the request and finds out what kind of method it calls,
showing `Discovering…` (`ctrl+x` cancels); a unary method is then sent as
a REST request is, and recorded in the history. A request with no method
says `Not sent: pick a method first (ctrl+p)`.

The response's title shows the status and the time taken, as
`OK · 12ms` (OK in green, any other code in red). Its tabs are
**Message**, **Headers** and **Trailers**. The message is indented and
coloured; for an error status the Message tab shows the status's message
and then each detail, indented when it is JSON. `y` copies the message as
it came, or the status's message and details.

#### Streams

For a streaming method `ctrl+s` opens a stream (the title says
`opening…`), and the response pane shows its messages as they arrive:

```
┌─ Response ────────────────────────────────────── streaming · 4 messages ┐
│[Messages]                                                               │
│ #1  10:00:00.120  ↑                                                     │
│   {                                                                     │
│     "text": "hello"                                                     │
│   }                                                                     │
│                                                                         │
│ #2  10:00:00.245  ↓                                                     │
│   {                                                                     │
│     "text": "hello",                                                    │
│     "metadataKeys": [                                                   │
└─────────────────────────────────────────────────────────────────────────┘
```

Each message has its number, counted from 1 across both directions, its
time in your time zone, and `↑` for a message sent (sapphire) or `↓` for one
received (green), then its JSON, indented. A message larger than 64 KiB is
shown cut, uncoloured, with `… message truncated for display (<size>)`.
The view follows the newest message until you scroll up; `G` or `end`
follows it again, and so does scrolling down to the end. The newest 10,000
messages are kept; once more have arrived the first line says how many
earlier ones were dropped, and the numbers go on counting.

While the stream is open only the **Messages** tab exists. When it ends
the title shows the status, how many messages there were and how long it
took (`OK · 4 messages · 1500ms`), and **Headers** and **Trailers** appear;
an error status's message and details follow the messages. A stream that
failed without a status shows `Failed:` and why, and the title
`ended · <n> messages`. The stream is then recorded in the history, with
the messages kept; a failure to record is shown in the bottom line.

`ctrl+x` cancels the stream (the title says `closing…` until its last
events are in). Until the stream has closed and been recorded the bottom
line says `finishing the stream…`. While it is open the request's fields other than the
message cannot be changed: the bottom line says
`cancel the stream (ctrl+x) to edit the request`. Edits to the message
are kept and saved once the stream has ended.

#### Composing messages

For client streaming and bidirectional methods the Message tab composes the
next message. `ctrl+s`, in the tab or while editing the message, sends it on
the open stream without saving anything, and the text stays for the next
one. A message that is not valid for the method shows
`invalid message: <reason>` in the bottom line and the stream stays open.
`ctrl+d` closes the sending side (`sending side closed`), which tells the
server you are done; after it `ctrl+s` sends nothing and says
`sending side closed`. Sends and the close happen one at a time, in the
order you pressed the keys, however quickly; `ctrl+x` drops any still
waiting. A server-streaming method takes only its first message, so there
`ctrl+s` and `ctrl+d` say `this method takes a single request message`.

#### Leaving an open stream

Opening or creating another request, renaming, moving or deleting the open
request (or what holds it), and quitting all ask
`A stream is open. Cancel it? y/n` first. `y` cancels the stream, waits
for it to close and be recorded, and only then goes on; when quitting,
unsaved edits are saved or asked about after that. `n` stays. Duplicating
the open request does not ask.

While a stream is finishing (closing after `ctrl+x`, or being recorded
after it ended) those actions do not ask: the bottom line says
`finishing the stream…` and the latest one waits, then runs once the
stream is recorded, closing any prompt you opened meanwhile. `q` or
`ctrl+c` again does not quit sooner, and `ctrl+s` sends nothing until the
stream is recorded. If the open
request is removed meanwhile, a waiting quit still happens, while a
waiting change to that request is dropped and the bottom line says so. If
the open request is deleted from outside pigeon while its stream is open,
the stream is cancelled and not recorded; a leave question that was open
is closed, and the quit or the other request it was asked for goes on.
When a question cannot be shown because another is open, the bottom line
says `answer the open question first`.

### Environments

`ctrl+e` opens the environment picker, anywhere (also while editing a
field, but not over another prompt):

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
opens with the cursor on it. Typing filters the list, `up`/`down` choose and `enter` makes
the chosen one active: it is written to `config.yaml`, and the top line
changes once it is written. `ctrl+n` asks for the name of a new
environment and opens the editor on it; `ctrl+t` opens the editor on the
chosen environment; `ctrl+d` asks `Delete environment "<name>"? y/n` and
deletes it on `y`. Deleting the active environment makes it `none`.
Plain letters are typed into the filter, so these are `ctrl` keys. `esc`
closes the picker.

At start-up the environment named in `config.yaml` is used if it still
exists; otherwise `none` is used, and `config.yaml` is left as it is until
you pick one. The environment can be changed while a request is being sent
or a stream is open; the change applies to the next send.

The **environment editor** fills the window. It holds the name, then a
table of variables with their name, value and whether they are secret:

- `up`/`down` (or `k`/`j`) move between the name and the rows, and
  `left`/`right` between a row's name and value.
- `enter` (or `i`) edits the name or the cell; `enter` or `esc` stops
  editing, keeping the text.
- `a` adds a row below and edits its name; `x` deletes the row.
- `space` or `s` marks the row secret, or not. A secret value is drawn as
  `••••••••` unless it is empty or a single reference; `v` on it shows it
  until the focus leaves the row, and while it is edited each character
  shows as a bullet unless it was shown first. Marking or unmarking a row
  secret hides its value again, and `v` does nothing on a value that is
  not secret.
- `ctrl+s` saves the environment (it never sends the request while the
  editor is open); `esc` closes the editor, asking
  `Discard changes to environment "<name>"? y/n` when there are changes.
  Quitting (`ctrl+c`, or `q` in a window too small to draw the editor) asks
  the same question first: `y` drops the changes and goes on quitting,
  which may then ask about the open request; `n` returns to the editor.
  Quitting while the environment is being saved waits for the save (the
  bottom line says `saving…`), then quits, or, if the save failed, stays
  in the editor showing why.

Saving checks the environment first and highlights what is wrong: it needs
a name, every variable needs a name that can be referred to (a letter or
`_`, then letters, digits, `_`, `.` or `-`), and no two variables may have
the same name. A changed name renames the environment, and the active
environment follows it; a name another environment has is refused with
`something with that name already exists here`. After a save, and after a
delete, what the open request's variables can be is read again.

### Collection and folder settings

`e` on a collection or folder opens its settings (on a request the bottom
line says `settings are for collections and folders`). The dialog fills
the window and shows:

- the name, which is changed with `r` in the sidebar, not here;
- the **description**, rendered as Markdown: headings, lists, quotes, code,
  emphasis and links, which show their text and their address. `pgup` and
  `pgdown` scroll a long one. `enter` on it edits the Markdown as written,
  in place, as the body's text is edited; `esc` stops and shows it
  rendered again. `ctrl+o` edits it in your editor, in a file named
  `description.md`, and text the text area could not hold exactly is
  edited only that way;
- the **auth**, as on a request's Auth tab: `left`/`right`, `space` or
  `enter` change the type and `enter` edits a field, masked as there (`v`
  shows it). For a folder `inherit` says where the auth comes from; for a
  collection `inherit` means no auth;
- for a collection, its **variables**, in the same table as the
  environment editor (`a`, `x`, `s`, `v`).

`ctrl+s` saves; `esc` closes, asking
`Discard changes to the settings of "<name>"? y/n` when there are changes.
Quitting asks it too, and waits for a save that is running, as in the
environment editor.
Variables are checked as an environment's are. After a save the sidebar is
read again, and so are where the open request's inherited auth comes from
and what its variables can be.

A description is made safe to draw before it is rendered: control
characters, escape sequences among them, show as text such as `\x1b`, and
links are never sent to the terminal as hyperlinks. With `NO_COLOR` it
keeps its structure (`# ` before headings, `•` before list items, `│ `
before quotes, code indented) with no colour at all.

### Browsing the history

`H` in the sidebar shows the [history](#history) there instead of the
collections, read afresh each time, newest first, up to 200 entries:

```
┌─ ▶ History ─────────────────────────┐
│── 2026-11-30 ──                     │
│> 14:05  POST /v1/orders             │
│  09:41  notify.v1.Notifier/Send     │
│── 2026-11-29 ──                     │
│  23:59  GET /v1/orders?page=2       │
```

Each entry shows the local time it was sent, then the method and the path
and query of the address sent, or the gRPC service and method (the
service's last name only when the pane is narrow). A line with the date
comes before the first entry of each day. An entry whose call failed (it
could not be completed, a status of 400 or more, or a gRPC status other
than `OK`) is drawn in red. `up`/`down` (or `k`/`j`) select an entry,
`/` filters by the text shown (`enter` keeps the filter, `esc` clears it),
and `H` or `esc` goes back to the collections. An empty history says
`No history yet. Send a request to see it here.`

`enter` shows the entry: the request pane shows the request as it was
sent, its title `History · <name> · <date time>`, and the response pane
what came back, as after a send (a stream with the messages recorded).
Values are shown as stored, secrets already replaced by `***`. Nothing can
be edited or sent there: the bottom line says
`a history entry cannot be edited; o in the history re-opens it`. Showing
an entry follows the same rules as opening a request: edits to the open
request are saved first, and an open stream asks first.

`o` re-opens the entry as a new request, `<name> (from history)`, made from
the request as it was saved, so its variables, such as `{{token}}`, are
kept. It goes in the collection or folder it came from, or, when that has
gone, in a collection named `Scratch` (created when needed). When the name
is taken it tries `(from history 2)`, then 3, up to 20. The sidebar goes
back to the collections with the new request selected and open.

## pigeon run

Sends the saved request `<ref>` (for example `orders-api/create-order`) and
prints the response. Variables are filled in from `--var`, then from the
environment named by `--env`, then from the collection. Secret values never
appear in error messages: they are shown as `***`. The response itself is
printed exactly as received.

| Flag | Meaning |
| --- | --- |
| `--env <name>` | Take variables from this environment. A name that does not exist is an error. |
| `--var name=value` | Set a variable; repeat for more. A later flag for the same name wins. Without an `=` (`invalid --var: use name=value`) or with an empty name (`invalid --var: name is empty`) it is a usage error; the message never repeats the value. |
| `-o, --output <mode>` | What to print: `body` (the default), `full` or `json`. Anything else is a usage error. |
| `--no-history` | Do not record this request in the [history](#history). |

### Output modes

`body` prints the response body bytes and nothing else, so it can be piped:

```
$ pigeon run demo/get
{"hello":"world"}
```

`full` prints the status line, the headers, a blank line and the body on
standard output, and the duration and size on standard error:

```
$ pigeon run demo/get --output full
HTTP/1.1 200 OK
Content-Type: application/json

{"hello":"world"}
5ms  18 B
```

Sizes below 1024 bytes are shown as `<n> B`, larger ones as `<x.y> kB` or
`<x.y> MB` (base 1024).

`json` prints one JSON object and a newline. `headers` is a list of
`{"name","value"}`. `body` is a string when the body is valid UTF-8; otherwise
it is base64 and an extra `"body_encoding":"base64"` key follows it. `error`
is empty unless the call could not be completed, in which case `status` is 0:

```
$ pigeon run demo/get --output json
{"kind":"rest","status":200,"status_text":"OK","headers":[{"name":"Content-Type","value":"application/json"}],"body":"{\"hello\":\"world\"}\n","size":18,"truncated":false,"duration_ms":5,"error":""}
```

When the call could not be completed, `body` and `full` print nothing on
standard output and `pigeon: <error>` on standard error.

### gRPC requests

`pigeon run` also sends saved gRPC requests. This section is about unary
methods (one request message, one response message); streaming methods are
described [below](#streaming-grpc-methods). The service and method are found
by server reflection or from the `.proto` files the request lists; see
[the workspace](workspace.md#a-grpc-request). The request message is the
JSON form of the method's input type; an empty message is sent as `{}`. The
call times out after the request's `timeout`, or after 30 seconds when it sets
none. The metadata values are never shown in pigeon's own error messages.

A status the server answers with, an error status included, is a completed
call. The call is not completed (exit code 3) when the connection fails
(`connect to <target>: <reason>`), the call times out (`timed out after
<timeout>`), is cancelled (`cancelled`), the message is not valid
(`invalid message: <reason>`), or the service or method cannot be found.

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

### Streaming gRPC methods

`pigeon run` works the same way for the three kinds of streaming method:

- **Server streaming**: the request's `message` is sent as the one request
  (empty means `{}`), and the messages the server streams back are printed as
  they arrive. Standard input is not read.
- **Client streaming** and **bidirectional**: the request's `message` is
  ignored. Each line of standard input is one message: it is trimmed, blank
  lines are skipped, and every other line is sent as soon as it is read. The
  end of input closes the sending side, which tells the server that no more
  messages are coming. Messages the server sends are printed as they arrive,
  while input is still being read.

A line that cannot be sent is reported on standard error, and reading goes
on. Nothing from the line itself is ever shown, since it may hold a secret:
a line that is not valid JSON for the method's input type is reported as
`pigeon: line <n>: invalid message at column <c>` (or
`pigeon: line <n>: invalid message` when the parser gives no position), and
a line longer than 1 MiB as `pigeon: line <n>: line too long`. The request's
own saved `message`, for a unary or server-streaming method, is reported in
full (`invalid message: <reason>`, with secret values shown as `***`).
When the stream ends before the input does, the rest of the input is not
read. A stream has no deadline unless the request sets `timeout`; Ctrl-C
cancels it.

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
the last 10,000 messages are kept; `dropped` counts the earlier ones that were
left out:

```
$ pigeon run demo/count --output json
{"kind":"grpc","headers":[{"name":"content-type","value":"application/grpc"}],"code":"OK","message":"","details":[],"trailers":[],"messages":[{"direction":"sent","at":"2026-11-29T10:00:00.001Z","json":{"n":3,"intervalMs":0}},{"direction":"received","at":"2026-11-29T10:00:00.002Z","json":{"number":1}},{"direction":"received","at":"2026-11-29T10:00:00.003Z","json":{"number":2}},{"direction":"received","at":"2026-11-29T10:00:00.004Z","json":{"number":3}}],"dropped":0,"duration_ms":4,"error":""}
```

The exit code follows how the stream ended: 0 for `OK`, 1 for an error
status, 3 when it could not be completed (`connect to <target>: <reason>`,
`timed out after <timeout>`, `cancelled`). When any input line was rejected
and the stream otherwise succeeded, the exit code is 2.

## History

Every request that `pigeon run` or the interface sends is recorded in the
workspace's `history/` directory; the interface
[lists and re-opens](#browsing-the-history) past requests. A request that could not be completed (a refused connection, a
timeout, a gRPC method that cannot be discovered) is recorded too, with its
error; a request that was never sent, because a variable is missing or the
reference is wrong, is not. A stream is recorded once, when it ends. Pass
`--no-history` to record nothing for one run.

An entry holds the request as saved (variables unresolved), the request as
sent, the response, the environment and the time. Every secret value used by
the request (secret variables and the credentials that auth added) is
replaced by `***` everywhere in the entry: in the saved and the sent request,
and in the response headers, trailers, status message, body and stream
messages, including a binary body and the decoded value of a gRPC `-bin`
header or trailer. What `pigeon run` prints is never changed. A response body,
or the messages of a stream together, longer than 1 MB (1048576 bytes) are cut
at that size and marked truncated.

The saved request keeps its `{{variables}}` as written, so use a variable for
a credential. A credential typed literally into a request (a bearer token, a
password, an API key value) is replaced by `***` in history, so a request
re-opened from history needs it typed again.

History is kept for 30 days, or for `history_days` days when
[`config.yaml`](workspace.md#configyaml) sets it (0 keeps everything). Every
`pigeon run` and `pigeon list` removes older day files first; a problem doing
so never makes the command fail. If an entry cannot be written, `pigeon run`
still finishes as before: for a stream it prints `pigeon: history: <error>`
on standard error.

The files are `history/<YYYY-MM-DD>.jsonl`, one JSON object per line and one
file per day, in local time. See [the workspace](workspace.md#history).

## pigeon list

Prints the reference of every request, one per line, collection by
collection, folders before requests. A file that cannot be read is not
printed; it is reported on standard error as `pigeon: <path>: <error>`, and
the exit code is still 0.

```
$ pigeon list
demo/get
orders-api/admin/cancel-order
orders-api/create-order
```

## pigeon version

Prints the version, commit and build date on one line. It does not open the
workspace.

```
$ pigeon version
pigeon v0.1.0 (commit 1a2b3c4, built 2026-11-29)
```

## Help

`pigeon help [command]` (or `pigeon <command> --help`) prints the usage of a
command and its flags.

## Shell completion

`pigeon completion bash|zsh|fish|powershell` prints a completion script for
that shell on standard output. For example, in bash:

```
$ source <(pigeon completion bash)
```

Run `pigeon completion <shell> --help` for how to install it permanently.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success: the call completed with a status below 400 (REST) or `OK` (gRPC), or `list` and `version` succeeded. |
| 1 | The call completed with an error status: 400 or more (REST) or any gRPC code other than `OK`. The response is still printed (for `body` of a gRPC error status, only the one line on standard error). |
| 2 | Bad usage: an unknown command or flag, a bad `--var` or `--output`, a request or environment that does not exist, a missing variable, an invalid file, or a workspace that cannot be opened. Also a stream that ended with `OK` after a line of standard input was rejected. |
| 3 | The call could not be completed (connection refused, timeout, cancelled, and so on). |

Diagnostics are written to standard error as `pigeon: <message>`.
