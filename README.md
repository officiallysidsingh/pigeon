# pigeon

pigeon is a terminal client for testing REST and gRPC APIs, written in Go.
It is for developers who test services from the terminal and want a
keyboard-driven alternative to a graphical API client, and who want to run
the same saved request from a script or a CI job with one command. Requests,
environments and history are plain files in one directory.

![pigeon running a collection, opening the request that failed, and doing the same run on the command line](docs/demo.gif)

## Features

- Collections of saved requests, organised in folders, kept as YAML files you
  can read, diff and edit by hand.
- REST: method, URL, query parameters, headers, and a JSON, text, form,
  multipart or file body; bearer, basic and API key auth, set once on a
  collection or folder and inherited.
- gRPC without generated code: services and methods are found by server
  reflection or from `.proto` files; unary calls and all three kinds of
  streaming; plaintext or TLS.
- Environments and variables (`{{base_url}}`) that you switch between, with
  secret values masked on screen and replaced in the history. `{{$uuid}}` and
  three more are built in, with a new value for each send.
- Checks on a response (its status, headers, body, time and size), written in
  the interface or in the request's file. A value captured from one response,
  such as an order's id, can be used in the next request.
- A history of every request sent, kept for 30 days by default. Reopen an
  entry as a request, delete one entry, or clear it all. A value typed under
  a name a secret is usually sent under (`Authorization`, `X-API-Key`,
  `?token=`) is replaced there too.
- A terminal interface in the Catppuccin Mocha theme, which honours
  `NO_COLOR`. It shows the keys that work where you are, and asks before it
  deletes a request, a collection or history, and before it quits.
- `pigeon run <request>` prints the response and any check that failed, and
  sets an exit code a script can act on, in three output modes.
- `pigeon run <folder>` sends a whole collection or folder in the order you set,
  passes captured values on, and says what passed. It can repeat for each row of
  a CSV or JSON file, and write a JUnit or JSON report for CI. In the interface
  `R` does the same, showing each result as it arrives, to be opened from there.
- Linux and macOS.

```
 pigeon                                                                 env: local (ctrl+e)  ? help
┌─ ▶ Collections ───────┐┌─ Request · Create order ────────────────────────────────────────────────┐
│  ▾ go-notify          ││                                                                         │
│    gRPC Notify        ││  POST ▾      {{base_url}}/v1/orders                         ctrl+s send │
│  ▾ orders-api         ││                                                                         │
│    ▾ v1               ││  [Body]  Params   Headers (2)   Auth   Settings   Tests                 │
│      GET  Get order   ││                                                                         │
│    GET  List orders   ││  Type             json                                                  │
│>   POST Create order  ││  {                                                                      │
│                       ││    "item": "book",                                                      │
│                       ││    "qty": 2                                                             │
│                       ││  }                                                                      │
│                       ││                                                                         │
│                       │└─────────────────────────────────────────────────────────────────────────┘
│                       │┌─ Response ────────────────────────────────── 201 Created · 48ms · 212 B ┐
│                       ││ [Body]  Headers (6)                                                     │
│                       ││                                                                         │
│                       ││ {                                                                       │
│                       ││   "id": "ord_81f2",                                                     │
│                       ││   "status": "pending"                                                   │
│                       ││ }                                                                       │
│                       ││                                                                         │
└───────────────────────┘└─────────────────────────────────────────────────────────────────────────┘
 enter open  n new  N new folder  / filter  H history  tab pane  ? help  q quit  r rename
```

## Install

With Homebrew, on macOS or Linux:

```sh
brew install officiallysidsingh/tap/pigeon
```

This installs `pigeon` and its bash, zsh and fish completions. The binaries
are also on the [releases page](https://github.com/officiallysidsingh/pigeon/releases),
with their checksums.

The other two ways build from source and need Go 1.27.5 or newer (the version
in `go.mod`).

With `go install`:

```sh
go install github.com/officiallysidsingh/pigeon/cmd/pigeon@latest
```

This puts `pigeon` in `$(go env GOPATH)/bin`, which must be on your `PATH`.

From a clone:

```sh
git clone https://github.com/officiallysidsingh/pigeon.git
cd pigeon
make build
```

This builds `bin/pigeon`. Where the quickstart says `pigeon`, run
`bin/pigeon` if you did not put it on your `PATH`.

## Quickstart

### From the command line

The first part needs an HTTP server to call. In a separate terminal, start
one on port 8000, for example with Python, and leave it running:

```sh
python3 -m http.server 8000 --bind 127.0.0.1
```

1. Choose a workspace and make a collection directory in it. The directories
   `environments/` and `history/` are created when pigeon first opens the
   workspace.

   ```sh
   export PIGEON_HOME="$HOME/pigeon-demo"
   mkdir -p "$PIGEON_HOME/collections/demo"
   ```

2. Save this request as `$PIGEON_HOME/collections/demo/hello.yaml`:

   ```yaml
   # file: collections/demo/hello.yaml
   version: 1
   name: Hello
   kind: rest
   rest:
     method: GET
     url: '{{base_url}}/'
   ```

3. List the saved requests. Each is named by its path below `collections/`.

   ```sh
   pigeon list
   ```

   It prints `demo/hello`.

4. Run the request, giving a value for the variable in its URL.

   ```sh
   pigeon run demo/hello --var base_url=http://127.0.0.1:8000
   ```

   The response body is printed. Add `--output full` to see the status and
   headers too, or `--output json` for one JSON object. The exit code is 0
   for a status below 400.

5. Add a check to the end of `hello.yaml` and run it again:

   ```yaml
   expect:
     - {status: 200}
     - {duration: {less_than: 2s}}
   ```

   When a check fails the exit code is 1 and standard error says why. See
   [checks and captures](docs/workspace.md#checks-and-captures).

### In the interface

This part uses the server from above and a new workspace.

1. Start pigeon on a new workspace:

   ```sh
   pigeon --home "$HOME/pigeon-demo-ui"
   ```

2. Press `N`, type `demo` and press `enter`. This creates a collection.
3. Press `n`, press `enter` to choose REST, type `hello` and press `enter`.
   The new request opens with its URL ready to type.
4. Type `http://127.0.0.1:8000/` and press `enter`.
5. Press `ctrl+s`. The request is saved and sent, and the response appears
   below it.
6. Press `?` for the keys that work where you are. Press `q` and then `y`
   to quit.

### A gRPC request

This needs a running gRPC server with reflection enabled that registers the
standard health service, `grpc.health.v1.Health`, and listens on
`127.0.0.1:50051`: the server must listen on that address. Nothing else is
needed: pigeon finds the method by reflection.

1. Save this request as `$PIGEON_HOME/collections/demo/health.yaml`, in the
   workspace of the first part:

   ```yaml
   # file: collections/demo/health.yaml
   version: 1
   name: Health
   kind: grpc
   grpc:
     target: 127.0.0.1:50051
     service: grpc.health.v1.Health
     method: Check
     message: '{"service": ""}'
   ```

2. Run it:

   ```sh
   pigeon run demo/health
   ```

   A server that is serving prints:

   ```
   {
     "status": "SERVING"
   }
   ```

To use the same request in the interface, start `pigeon` on the first part's
workspace (`pigeon`, with `PIGEON_HOME` still exported, or
`pigeon --home "$HOME/pigeon-demo"`). There `ctrl+p` lists the server's
methods and `ctrl+s` sends it.

## Documentation

- [Using pigeon](docs/usage.md): the interface, every key, and every command,
  flag, output mode and exit code.
- [The workspace](docs/workspace.md): the files pigeon reads and writes, and
  how variables and auth work.
- [Architecture](docs/architecture.md): the packages, and how a request
  travels through them.
- [Development](docs/development.md): tools, tests and how to run them.

## Status

pigeon is in its 0.x series: the file format, keys and command-line flags may
still change between minor versions. See the [changelog](CHANGELOG.md).

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Please read the
[Code of Conduct](CODE_OF_CONDUCT.md) first.

## License

MIT, see [LICENSE](LICENSE).
