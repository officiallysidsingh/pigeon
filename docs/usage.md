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
 pigeon                                               env: none  ? help
┌─ Collections ─────────┐┌─ Request ──────────────────────────────────┐
│  ▾ go-notify          ││ Get order                                  │
│    gRPC Notify        ││ GET  https://example.test/orders/1         │
│  ▾ orders-api         ││                                            │
│    ▾ v1               │└────────────────────────────────────────────┘
│>     GET  Get order   │┌─ Response ─────────────────────────────────┐
│    GET  List orders   ││ No response yet.                           │
│    POST Create order  ││                                            │
└───────────────────────┘└────────────────────────────────────────────┘
 enter open  / filter  n new  N folder  r rename  c copy  m move  …
```

- The top line shows the environment named in `config.yaml` (or `none`).
- **Collections**, on the left, is the workspace tree: collections, then
  their folders and requests. `▾` marks an open collection or folder and
  `▸` a closed one; requests show their method (or `gRPC`). The selected
  row starts with `>`. A file that cannot be read is marked `!`, and
  selecting it shows the problem in the request pane.
- **Request**, top right, shows the request opened with `enter`: its name,
  then the method and URL, or for gRPC the target and `service/method`.
  Editing and sending come in a later release.
- **Response**, bottom right, will show the response.
- The bottom line lists the keys that work right now: those of the pane
  with focus, or, while the filter, a prompt or help is open, that
  prompt's own keys. A message takes its place until the next key.
  Errors (for example a name that is already taken) appear there and
  change nothing.
- After a change the item created, renamed, moved or copied is selected:
  the folders above it are expanded, and a filter that would hide it is
  cleared. Renaming or moving a folder keeps the request inside it open,
  and collapsed folders stay collapsed.
- One change runs at a time. While it runs the bottom line says
  `working…` and the keys that would start another change (`n`, `N`,
  `r`, `c`, `m`, `d`) do nothing; moving around, filtering and help still
  work.

The interface is drawn in the Catppuccin Mocha theme and the pane with
focus has a mauve border. pigeon paints its own dark background on every
cell it draws and does not change the terminal's settings or colours.
With `NO_COLOR` set no colour is used and the focused pane's title starts
with `▶`.

The window must be at least 80 columns by 24 rows; a smaller one shows only
a message asking for a larger window, and every key except `q` and
`ctrl+c` is ignored until it is resized.

### Keys

| Key | Where | Action |
| --- | --- | --- |
| `tab` | anywhere | next pane |
| `shift+tab` | anywhere | previous pane |
| `q`, `ctrl+c` | anywhere | quit (`q` does nothing while typing in a field) |
| `?` | anywhere | toggle help |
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

`?` shows the same list for the pane with focus.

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

While a prompt or the filter is open, letters go into it: `q` types a `q`.
The terminal's cursor shows where, and these keys edit the text:

| Key | Action |
| --- | --- |
| `left`, `right` | move the cursor one character |
| `home`, `ctrl+a` | go to the start |
| `end`, `ctrl+e` | go to the end |
| `backspace`, `delete` | delete the character before or under the cursor |
| `ctrl+w` | delete the word before the cursor |
| `ctrl+u` | delete everything before the cursor |
| `ctrl+k` | delete everything after the cursor |

Help lists them too. Text longer than the field scrolls inside it. Pasted
text goes into the name prompts and the filter at the cursor, on one line:
line breaks and tabs become spaces and other control characters are
dropped. A paste with no prompt or filter open is ignored. `ctrl+c` always
quits.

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

Every request that `pigeon run` sends is recorded in the workspace's
`history/` directory, so that a later release can list and re-open past
requests. A request that could not be completed (a refused connection, a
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
