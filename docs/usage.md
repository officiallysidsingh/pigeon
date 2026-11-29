# Using pigeon

pigeon has three commands of its own, `run`, `list` and `version`, plus the
`help` and `completion` commands that come with the command line library
(see [Help](#help) and [Shell completion](#shell-completion)). Running `pigeon` with no arguments prints the help
text (the terminal UI arrives in a later release).

```
pigeon run <ref> [--env name] [--var name=value]... [--output body|full|json]
pigeon list
pigeon version
```

Two flags work with every command:

| Flag | Meaning |
| --- | --- |
| `--home <dir>` | The workspace directory. Overrides `PIGEON_HOME`; see [the workspace](workspace.md). |
| `--debug` | Write one line per request (reference, environment, outcome, duration; never URLs, headers or bodies) to `<workspace>/pigeon.log`, which is created with mode `0600`. |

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

`pigeon run` also sends saved gRPC requests, for unary methods (one request
message, one response message). The service and method are found by server
reflection or from the `.proto` files the request lists; see
[the workspace](workspace.md#a-grpc-request). A streaming method is refused
with `<service>/<method> is a streaming method`. The request message is the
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
| 2 | Bad usage: an unknown command or flag, a bad `--var` or `--output`, a request or environment that does not exist, a missing variable, an invalid file, or a workspace that cannot be opened. |
| 3 | The call could not be completed (connection refused, timeout, cancelled, and so on). |

Diagnostics are written to standard error as `pigeon: <message>`.
