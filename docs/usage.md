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
standard output and `pigeon: <error>` on standard error. gRPC requests cannot
be run yet.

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
| 0 | Success: the call completed with a status below 400, or `list` and `version` succeeded. |
| 1 | The call completed with an error status (400 or more). The response is still printed. |
| 2 | Bad usage: an unknown command or flag, a bad `--var` or `--output`, a request or environment that does not exist, a missing variable, an invalid file, or a workspace that cannot be opened. |
| 3 | The call could not be completed (connection refused, timeout, and so on). |

Diagnostics are written to standard error as `pigeon: <message>`.
