# Architecture

pigeon is one binary with two front ends, a command line and a terminal
interface, over one engine. This guide describes the packages, the rule
that keeps them apart, how a request travels from a key press to a history
entry, how a collection is run, how gRPC works without generated code, how a stream reaches the
screen, and the rules the interface follows with the tests that hold it to
them. For using pigeon see [usage](usage.md); for the files it reads and
writes see [the workspace](workspace.md).

## Packages

| Package | What it owns |
| --- | --- |
| `cmd/pigeon` | The `main` function: builds the dependencies from the process (standard streams, environment, build information) and calls `cli.Execute`. |
| `internal/cli` | The command line, built on cobra: `run`, `list`, `version`, the global flags, the output modes, the reports of a run, the exit codes, and the wiring that starts the interface. Everything it needs from the process comes in through `Deps`. |
| `internal/tui` | The terminal interface, built on Bubble Tea v2, Bubbles v2, Lip Gloss v2 and Glamour v2. It reaches the workspace and the network only through its `Backend` interface. |
| `internal/engine` | The one send path both front ends share: load a saved request, validate it, resolve variables and auth, send it, evaluate its checks and captures, record it in the history. It also plans and runs collections and folders, opens streams, and caches gRPC discovery. |
| `internal/core` | The model and its rules, with no I/O: requests, collections, environments, results, validation, variable expansion, auth, checks of a response, redaction and history entries. |
| `internal/store` | The workspace on disk: the YAML files, references, the tree and its running order, environments, `config.yaml` and the history files, which it appends to and removes entries from under one lock. |
| `internal/rest` | Sends a resolved REST request over HTTP, and makes response bodies safe and readable to show. |
| `internal/rpc` | Talks to gRPC servers with no generated code: discovery by reflection or from `.proto` files, unary calls and streams. |
| `internal/rpc/rpctest` | A test gRPC server (`EchoService`) the gRPC tests run in memory, with its generated code in `testpb`. |
| `internal/buildinfo` | The version, commit and build date the `version` command prints, and the `pigeon/<version>` user agent requests are sent with. |
| `internal/docs` | Tests only: they keep these documents in step with the code. |

## The dependency rule

`core` imports no other package of the project. `store`, `rest` and `rpc`
import `core` and nothing else, so none of them knows about the others.
`engine` joins `store` and `rpc` to `core`, and takes the REST client as an
interface. `tui` and `cli` sit on top: `tui` depends on `engine`, and `cli`
is the only package that builds the real clients and hands them to the
engine and the interface.

```mermaid
graph TD
    main["cmd/pigeon"] --> cli
    main --> buildinfo
    cli --> tui
    cli --> engine
    cli --> rest
    cli --> rpc
    cli --> store
    cli --> buildinfo
    cli --> core
    tui --> engine
    tui --> rest
    tui --> rpc
    tui --> store
    tui --> core
    engine --> rpc
    engine --> store
    engine --> core
    rest --> core
    rpc --> core
    store --> core
```

The diagram is the import graph of the packages. To check it:

```sh
go list -f '{{.ImportPath}}: {{join .Imports " "}}' ./internal/... ./cmd/... | grep pigeon/internal
```

No test enforces the rule; the import list above is the way to check it, and
a change that adds an edge should say why in its pull request.

## One send, from a key press to a history entry

This is `ctrl+s` on a saved REST request in the interface. The command line
takes the same path from `engine.Send` on.

```mermaid
sequenceDiagram
    participant T as Terminal
    participant P as Bubble Tea
    participant U as tui.Model
    participant B as Backend
    participant E as engine.Engine
    participant S as store.Store
    participant C as core
    participant R as rest.Client

    T->>P: key press ctrl+s
    P->>U: Update(KeyPressMsg)
    U->>U: lookup(pane, "ctrl+s") in Keys, then actions
    U-->>P: command: save the request, then send
    P->>B: SaveRequest (in the command)
    P->>B: Send(ctx, ref, env)
    B->>E: Send(ctx, SendOptions)
    E->>S: LoadRequest(ref)
    E->>C: Validate()
    E->>S: environment, collection variables, auth chain
    E->>C: Resolve(request, auth, scope)
    E->>R: Send(ctx, resolved request)
    R-->>E: core.Result
    E->>C: Evaluate checks and captures, MaskResults
    E->>C: NewHistoryEntry (redacts secrets)
    E->>S: AppendHistory(entry)
    E-->>B: Result
    B-->>P: sentMsg
    P->>U: Update(sentMsg)
    U-->>P: View() draws the response
```

- `Update` looks the key up in the single table `tui.Keys`, finds the action's
  handler in `actions`, and returns a model and a command. It does no work
  itself.
- The command runs on Bubble Tea's own goroutine. It calls the `Backend`,
  which calls the engine; the result comes back to `Update` as a message.
  Each send has a number, and a message for an earlier send is dropped.
- `engine.Send` is the same function `pigeon run` calls. It loads the saved
  request, checks it with `Validate`, builds the variable scope from
  `--var` overrides, the built-in variables, the values captured before, the
  environment and the collection, resolves every string and applies auth,
  sends, evaluates the checks, keeps what was captured in memory
  (`captured.go`), redacts, and appends the entry to `history/<date>.jsonl`. A failure to record is logged and never changes the
  result.
- Redaction is `core.NewHistoryEntry`, and happens only on the way into the
  history. It replaces the values of secret variables and of auth wherever
  they appear in the entry, and the values typed under a name a secret is
  usually sent under (`core.IsSecretName`: `Authorization`, `X-API-Key`,
  `token` and the like) in headers, parameters, the URL's query, form fields
  and gRPC metadata. What is sent, the request file and what `pigeon run`
  prints are not changed.
- A request that fails validation, or has a variable with no value, is never
  sent and never recorded; `Send` returns an error and the interface shows
  `Not sent:`. A call that did not complete carries a `core.Reason` in its
  result when it timed out, was cancelled, could not connect or could not be
  built; `explain` in `internal/tui` is the one place that turns a failure
  into the words the response pane shows.

## A run of a collection

`pigeon run` of a collection or folder is in `internal/engine`, so that every
front end can use it:

- `Engine.Plan` (`plan.go`) reads the tree once and lists the requests in their
  running order, or every file that cannot be read.
- `Engine.Run` (`run.go`) prepares and sends them one after another, by the same
  steps as `engine.Send`, and calls a function of the front end as each ends. It
  keeps no response, so a long run stays small.
- `ReadData` (`data.go`) reads a data file. Each row is another time through the
  requests, and a layer of the variable scope of its own.
- Captured values live in a store of their own for each iteration and row. `Prepared`
  carries the store it reads and adds to; for a single send that is the
  engine's.

`internal/cli/runner.go` prints the lines and sets the exit code. `report.go`
keeps what the reports say of each request, already masked and without its
response, and writes the files; `junit.go` and `jsonreport.go` are the formats.

In the interface a run reaches the screen through `Backend.StartRun`
(`internal/tui/runbackend.go`):

- The engine's callback only appends to a list. A command waits in
  `Running.Next` for whatever has come since the last time and returns all of
  it as one message, so thousands of quick requests are drawn in a few batches
  and the engine never waits for the screen.
- A line keeps what it shows and the ID of its history entry, not the response.
  Opening a result reads that entry from the history.
- Each run has a number. A message of a run that was closed or replaced is
  dropped.

## gRPC without generated code

`internal/rpc` has no compiled-in knowledge of any service.

- **Discovery.** With `source: reflection` the client asks the server's
  reflection service (v1, and v1alpha when v1 is not implemented) for the list of services and each
  file that describes them, and for any file those import. With
  `source: proto` it compiles the listed `.proto` files with
  `protocompile`. Either way the result is a `Catalog`: the services, their
  methods, and a `dynamicpb` type resolver for every message in the files.
  The reflection service itself is left out of the list.
- **Caching.** A `Client` keeps each catalog by target, TLS mode, discovery
  source, proto files and import paths. `Forget` drops one, which is what
  `ctrl+r` in the method picker does.
- **Messages.** The request is JSON text. It is parsed with `protojson` into
  a `dynamicpb` message of the method's input type, sent with the generic
  `Invoke` and `NewStream` calls, and the response is read into a
  `dynamicpb` message of the output type and written back as JSON with every
  field shown. Types the server does not describe, such as
  `google.protobuf.Any` contents from the well-known packages, resolve from
  the types linked into the binary.
- **Templates.** `Skeleton` builds an example JSON message for a method's
  input type, with each field at its zero value; the interface uses it for
  `ctrl+g`.
- **Kinds.** A method is `unary`, `server stream`, `client stream` or
  `bidi`, read from its descriptor. The engine finds the kind before it
  sends, so the same key, `ctrl+s`, makes a unary call or opens a stream.

## How a stream reaches the interface

A stream is a long-lived gRPC call whose events arrive when the server
chooses. The interface never blocks on it.

- `rpc.Stream` pushes `Event`s on a channel of 64: a message sent, a message
  received, or a final `Done` that carries the result. The engine wraps it in
  a `Session`, which redacts error text and forwards every event, and the
  interface wraps that in its own `Stream` interface so that tests can fake
  it.
- **One read command per event.** `readEvent` is a command that reads exactly
  one event from the channel and returns it as a message. `Update` adds the
  message to the view and returns the next `readEvent`. When the channel
  closes, the stream has ended. No goroutine of the interface reads the
  channel except through this command, so `Update` and the order of events
  stay in one place.
- **The write queue.** `ctrl+s` and `ctrl+d` on an open stream do not call
  `Send` or `CloseSend` directly, because they can wait for room on the event
  channel. They add a write to a queue held in the model. One write runs at
  a time, as a command; when it reports back, the next starts. The messages
  go out in the order the keys were pressed, `ctrl+x` clears the queue, and
  the result of a write to a stream that has ended is dropped.
- **Recording.** When the channel closes, `Update` shows how the stream
  ended and starts one more command that records it, with its messages, in
  the history. Until that command returns, the stream is finishing: new work
  that would replace the response waits for it.
- **Draining.** An event channel must be read until it closes or the stream's
  goroutines cannot finish. When a stream is no longer shown, because
  another request was opened or the open one was deleted, `abandon` cancels
  it and reads its events to the end in a command, dropping them, and the
  stream is not recorded.
- **Bounds.** The view keeps the newest 10,000 messages and counts the
  dropped ones; `pigeon run` keeps the same number for `--output json`.

## The interface's rules

The interface is a Bubble Tea model. These rules keep it predictable, and
each is held by a test, except the first, which is held by construction.

| Rule | Why | Held by |
| --- | --- | --- |
| `Update` and `View` do no I/O. Anything that touches the disk, the network, the clipboard or the editor is a command that returns a message. | The interface never freezes, and tests can run it with an in-memory `Backend`. | Construction: the model reaches the outside only through `Backend` and commands, and the tests drive it with a fake backend and run each command themselves (`settle` in `helpers_test.go`). No test checks it directly. |
| One table for keys. Every key the interface responds to is a row of `tui.Keys`, and the footer and help are drawn from it. | A key cannot work without being listed and shown. | `TestKeysTableMatchesHandlers` (every row has a handler, every handler a row, no key means two things), `TestUnboundKeysDoNothing` (a key not in the table changes nothing), `TestEveryHintedKeyActsInItsContext` (every key the footer hints does something in the context it is hinted in), `TestDialogHintsTable`, `TestFieldKeysAreTheComponentsOnly`, `TestAreaKeysAreTheComponentsOnly`, `TestCellHintsAct` (every key hinted while a table cell is edited, and every key of `tui.CellKeys`, does something there) and, for the documentation, `TestUsageDocumentsEveryKey` in `internal/docs`. |
| Dialogs open, change and close through three helpers: `openDialog`, `keepDialog` and `closeDialog`. | A dialog never replaces another one, and closing one cancels what it owns. | `TestOnlyDialogHelpersSetTheDialog` (no other function assigns the dialog), `TestDialogsNeverReplaceEachOther`. |
| Quitting happens in `quit.go` only. | Every way out asks `Quit pigeon?` first, and saves the open request or asks about it. | `TestOnlyQuitFileQuits` (no `tea.Quit` outside `quit.go`). |
| One theme file. All colour comes from `theme.go`, in Catppuccin Mocha, and every drawn cell has a background. | The interface looks the same everywhere, and `NO_COLOR` removes every escape. | `TestNoColourLiteralsOutsideTheme`, `TestMochaPalette`, `TestEveryCellHasABackground`, `TestViewDoesNotRecolourTheTerminal`, `TestNoColorEmitsNoEscapes`, and for legibility `TestTextStylesMeetContrast` and `TestMarkdownColoursMeetContrast` (every text colour is at least 4.5 to 1 against the ground it is drawn on) and `TestSignalsDoNotRestOnColourAlone`. |
| One change to the workspace at a time. | A rename and a save cannot race. | `TestOneChangeAtATime`, `TestMutationKeysWaitForAChange`, `TestEnvironmentWritesAreOneAtATime`. |
| Text from outside is made safe before it is drawn. | A response, a name or a description cannot send escape sequences to the terminal. | `TestHostileNamesAreDrawnSafely`, `TestBoxTitlesAreCleaned`, `TestStreamMessagesAreSanitized`. |

The golden files in `internal/tui/testdata` hold whole screens, drawn
without colour at 100 by 30 or, for the dialogs added since, at the smallest
window, 80 by 24. Each is compared by the `TestGolden…` test it is named
after.
See [development](development.md#tests) for how to update them.
