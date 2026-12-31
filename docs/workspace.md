# The workspace

pigeon keeps everything in plain YAML files in one directory, so a request can
be read, diffed, reviewed and fixed by hand. The command line and the
interface read and write the same files; see [usage](usage.md).

## Where it lives

The workspace root is, in order of precedence:

1. the `--home` flag;
2. the `PIGEON_HOME` environment variable;
3. `pigeon` in your home directory (`$HOME/pigeon`).

Starting `pigeon`, or running any command that opens the workspace, creates
the root and its `collections/`, `environments/` and `history/` directories
when they are missing. `pigeon version` does not open the workspace.

## Layout

```
~/pigeon/
  config.yaml                  settings
  pigeon.log                   written only with --debug
  environments/
    staging.yaml               an environment
  history/
    2026-11-29.jsonl           one day of sent requests
  collections/
    orders-api/
      collection.yaml          name, description, auth, variables, order
      create-order.yaml        a request
      admin/                   a folder; folders nest
        folder.yaml            name, description, auth, order
        cancel-order.yaml
```

- A collection is a directory directly under `collections/`.
- A folder is a directory inside a collection or another folder.
- A request is a `.yaml` file inside a collection or folder.
- `collection.yaml` and `folder.yaml` are optional. A directory without one is
  still a collection or folder, with an empty description, `inherit` auth and
  (for a collection) no variables; its name is the directory name.
- File and directory names are slugs of the name: its letters, in lower
  case, and its digits are kept, in any script, with the marks that combine
  with them; every other run of characters (spaces, punctuation, symbols,
  emoji) becomes one `-`, and none is left at either end. "Create order" is
  `create-order.yaml`, "注文" is `注文.yaml` and "Заказ №5" is `заказ-5.yaml`.
  The name is first put in Unicode's composed form (NFC), so a name gives the
  same slug however its accents were typed. Characters that draw nothing by
  themselves are left out: variation selectors (the one that turns "❤" into
  the emoji "❤️"), fillers, a mark with no letter or digit before it, and any
  marks beyond sixteen on one letter, which file systems refuse. A
  slug is at most 150 bytes, cut between characters and never between a
  letter and its marks, so a long name still gives a file name every file
  system takes. A name with no letter or digit, such as "🐦" or "❤️", is
  `untitled`. The name itself is kept inside the file, whole.
- When the slug is already used in the same place by an item with another
  name, the new item gets the slug with `-2`, then `-3`, and so on: "🐦" and
  "🚀" in one collection are `untitled.yaml` and `untitled-2.yaml`. A moved
  request or folder keeps its file name, with a number added in the same way
  when the destination needs it.
- Two items in the same place cannot have the same name. Requests and folders
  share the names of a place, as collections share those of the workspace.
  Names are compared without regard to case or to how accents were typed, so
  "Café" and "CAFÉ" are the same name; creating, renaming to or moving in a
  second one is refused with `"<name>" already exists here`.
- A request cannot be named `collection` or `folder`, because those slugs are
  the metadata files.
- A request is referred to by its reference: its path below `collections/`
  without the extension, such as `orders-api/admin/cancel-order`.
- Other files, such as a stray file directly under `collections/` or a file
  without the `.yaml` extension, are ignored.
- References may not contain `.` or `..` segments, and may not pass through
  symbolic links. A symbolic link inside `collections/` is not listed.

## Rules for every file

These apply to `config.yaml`, request files, `collection.yaml`,
`folder.yaml` and environment files.

- `version: 1` is the first field. Any other value, or none, is an error that
  names the file and the version found.
- Unknown fields are an error, so a misspelt field is reported instead of
  ignored. A malformed or empty file is an error. Every error names the file.
- Durations are strings that Go's `time.ParseDuration` reads, such as `30s`
  or `1m30s`.
- Optional fields take their default when absent.
- A broken request shows up as broken (`!`) in the interface's tree and as an
  error line in `pigeon list`; the rest of the workspace still loads.

## config.yaml

```yaml
# file: config.yaml
version: 1
environment: staging
history_days: 30
```

| Field | Meaning | Default |
| --- | --- | --- |
| `environment` | The active environment of the interface: the name of a file in `environments/`. `pigeon run` does not read it; it uses `--env`. | none |
| `history_days` | How many days of history to keep. `0` keeps everything. | `30` |

The file is optional. When it is missing, `environment` is empty and
`history_days` is 30. The interface writes it when you pick an environment.

## Request files

A request file has a `name`, a `kind` (`rest` or `grpc`), the section for that
kind, an optional `auth`, and optional
[checks and captures](#checks-and-captures). A section for the other kind is
ignored.

### A REST request

```yaml
# file: collections/orders-api/create-order.yaml
version: 1
name: Create order
kind: rest
rest:
  method: POST
  url: '{{base_url}}/v1/orders'
  params:
    - {name: dry_run, value: "false", enabled: true}
  headers:
    - {name: Content-Type, value: application/json, enabled: true}
  body:
    type: json
    content: |
      {"item": "book", "qty": 2}
  timeout: 30s
  follow_redirects: true
  verify_tls: true
auth:
  type: bearer
  token: '{{token}}'
```

| Field | Meaning | Default |
| --- | --- | --- |
| `name` | The display name. Required to send. | none |
| `kind` | `rest`. Required. | none |
| `rest.method` | The HTTP method: a word of letters, digits and the punctuation that HTTP allows in one (RFC 9110, a token). Spaces around it are ignored and it is sent in upper case: `get` is sent as `GET`, ` purge ` as `PURGE`. A method with a space inside or another character is not sent. The file keeps what was typed. | `GET` |
| `rest.url` | The address, with `{{variables}}`. It must be an `http` or `https` URL with a host once variables are filled in. Required to send. | none |
| `rest.params` | Query parameters added to the URL, a list of pairs. | none |
| `rest.headers` | Request headers, a list of pairs. `User-Agent: pigeon/<version>` and `Accept-Encoding: gzip` are sent unless an enabled header of the same name is listed. | none |
| `rest.body` | The body; see below. | `type: none` |
| `rest.timeout` | How long the whole request may take. `0s` also means the default. | `30s` |
| `rest.follow_redirects` | Whether to follow redirects. | `true` |
| `rest.verify_tls` | Whether to verify the server's TLS certificate. | `true` |
| `auth` | See [auth](#auth). | `type: inherit` |

A **pair** is `{name, value, enabled}`; `enabled` defaults to `true`, and a
pair with `enabled: false` is kept in the file but not sent. A query
parameter, header, form field, multipart part or gRPC metadata entry whose
`name` is empty is not sent either.

`body.type` is one of:

| Type | Fields | What is sent |
| --- | --- | --- |
| `none` | | No body. |
| `json` | `content` | The text, which must be valid JSON; `Content-Type: application/json` unless a header sets one. An empty `content` sends no body. |
| `text` | `content` | The text, as `text/plain; charset=utf-8` unless a header sets a type. |
| `form` | `form`, a list of pairs | The pairs as `application/x-www-form-urlencoded`. |
| `multipart` | `parts`, a list of parts | A multipart form. A part is `name`, then `value` or `file` (a path read when sending), and `enabled`. |
| `file` | `file` | The contents of the file at that path. |

```yaml
rest:
  method: POST
  url: '{{base_url}}/upload'
  body:
    type: multipart
    parts:
      - {name: title, value: Report, enabled: true}
      - {name: attachment, file: ./report.pdf, enabled: true}
```

### A gRPC request

```yaml
# file: collections/go-throttle/check-rate-limit.yaml
version: 1
name: Check rate limit
kind: grpc
grpc:
  target: '{{throttle_addr}}'
  tls: plaintext
  discovery:
    source: reflection
    proto_files: []
    import_paths: []
  service: ratelimiter.v1.RateLimiterService
  method: CheckRateLimit
  metadata:
    - {name: x-api-key, value: '{{api_key}}', enabled: true}
  message: |
    {"client_id": "10.0.0.1", "route": "/v1/orders"}
  timeout: 30s
auth:
  type: none
```

| Field | Meaning | Default |
| --- | --- | --- |
| `name` | The display name. Required to send. | none |
| `kind` | `grpc`. Required. | none |
| `grpc.target` | The server address, `host:port`. Required to send. pigeon ignores any gRPC service config published for the target in DNS. | none |
| `grpc.tls` | `plaintext`, `tls` or `tls_insecure` (TLS without verifying the certificate). | `plaintext` |
| `grpc.discovery.source` | How the method is found: `reflection` or `proto`. | `reflection` |
| `grpc.discovery.proto_files` | The `.proto` files to read, for `proto`. At least one is required with `proto`. | none |
| `grpc.discovery.import_paths` | Directories to search for imports, for `proto`. With none, the directory of each proto file is searched. | none |
| `grpc.service` | The full service name, such as `ratelimiter.v1.RateLimiterService`. | none |
| `grpc.method` | The method name. | none |
| `grpc.metadata` | Request metadata, a list of pairs. The `user-agent` is always `pigeon/<version> grpc-go/<version>`. | none |
| `grpc.message` | The request message as JSON (the protobuf JSON mapping of the method's input type). | `{}` when empty or blank |
| `grpc.messages` | The messages `pigeon run` and [the Runner](usage.md#the-runner) send to a client-streaming or bidirectional method: a list of texts, each as `message`. | none |
| `grpc.timeout` | How long a call may take. | unset |
| `auth` | See [auth](#auth). | `type: inherit` |

- `message` is the request of a unary or server-streaming method. For
  client-streaming and bidirectional methods it is ignored: `pigeon run` sends
  the list `messages`, or without one what standard input holds; see
  [streaming gRPC requests](usage.md#streaming-grpc-requests). The other methods
  ignore `messages`. The interface does not show the list, and keeps it.
  pigeon v0.3.0 and older refuse a file that has it.

  ```yaml
  messages:
    - '{"text": "hello"}'
    - '{"text": "{{name}}"}'
  ```

- An unset `timeout` means 30 seconds for a unary call. A stream has no
  deadline unless `timeout` is set; then the whole stream must end within it.
- With `source: proto` the files are read when the method is looked up, not
  when the request file is loaded; relative paths are relative to the
  directory pigeon is run in.
- A reflection source needs the server to have reflection enabled.

### Checks and captures

A request of either kind can say what a right response looks like, in
`expect`, and which values of it to keep, in `capture`. Both are optional
lists beside `auth`:

```yaml
# file: collections/orders-api/get-order.yaml
version: 1
name: Get order
kind: rest
rest:
  method: GET
  url: '{{base_url}}/v1/orders/42'
expect:
  - {status: 200}
  - {header: {name: Content-Type, contains: application/json}}
  - {body: {path: $.status, equals: pending}}
  - {body: {path: $.items, length: 2}}
  - {body: {path: '$.items[*].id', contains: 7}}
  - {body: {path: $.error, exists: false}}
  - {body: {contains: internal}, enabled: false}
  - {duration: {less_than: 500ms}}
capture:
  - {name: order_id, from: body, path: $.id}
  - {name: session, from: header, header: X-Session, secret: true}
```

[`pigeon run`](usage.md#checks-and-captures-in-pigeon-run) reports them and
exits by them. The interface edits them in
[the Tests tab](usage.md#checks-and-captures) of a request, shows how they
ended in that of the response, and records it in the history. pigeon v0.2.0 and older refuse a file that has either list.

An entry of `expect` is one subject with one condition. `enabled: false`
switches it off. `status: 200` is short for `status: {equals: 200}`. The
subjects are:

| Subject | Requests | What it is | Other fields |
| --- | --- | --- | --- |
| `status` | both | The status: a number for REST, a name such as `NOT_FOUND` for gRPC. | |
| `header` | both | The value of a response header. When it is sent several times, one value that passes is enough. | `name`, in any case |
| `trailer` | gRPC | The same for a trailer. | `name` |
| `body` | REST | A value in the JSON body, or without `path` the whole body as text. | `path` |
| `message` | gRPC | A value in a message received. | `path`; `which`: `first` (the default), `last`, `any` or `every` |
| `duration` | both | How long the call took, written `500ms` or `2s`. | |
| `size` | REST | The bytes received, written `2048`, `2KiB` or `1.5MiB`. | |
| `messages` | gRPC | How many messages were received. | |

| Condition | Passes when |
| --- | --- |
| `equals`, `not_equals` | It is, or is not, the same value. The order of the fields of an object does not matter, and `1` equals `1.0`. |
| `contains` | The text has this text in it, or the list has this value. |
| `matches` | The text matches this [Go regular expression](https://pkg.go.dev/regexp/syntax), anywhere in it. |
| `exists: true`, `exists: false` | There is a value, or there is none. `null` is a value. |
| `one_of` | It equals one value of this list. |
| `less_than`, `greater_than` | The number, time or size is below, or above. |
| `length` | It has this many characters, items or fields. |
| `type` | It is a `string`, `number`, `boolean`, `object`, `array` or `null`. |

`duration` and `size` take the conditions that compare: all but `contains`,
`matches`, `length` and `type`.

- **A check that cannot be made fails**, and says why. That is so when
  nothing is found (except for `exists: false`), when the body is not JSON or
  was cut at 10 MiB, when a path or a pattern is wrong, when the condition
  does not fit the value (`less_than` on text), and when no value is given yet
  (`equals:` with nothing after it, which pigeon writes as
  `{unfinished: equals}`).
- **Text and numbers differ in JSON**: `equals: 5` does not pass for `"5"`,
  and the failure says so. Quote a value to make it text. Headers, trailers
  and the whole body are always text, so there `equals: 5` passes for `5`,
  and `less_than` always fails.
- **A path** is a JSONPath of [RFC 9535](https://www.rfc-editor.org/rfc/rfc9535),
  which starts with `$`. One that can lead to several values, such as
  `$.items[*].id`, gives the list of them, and nothing when there is none.
  Such a path is refused for a response with thousands of lists inside each
  other. Numbers of any size are compared exactly, except by a filter inside
  a path: `$[?@.id==9007199254740993]` also finds `9007199254740992`, so use
  `equals` for a large one.
- **Variables** work in `name`, `path` and the value. A value that uses one is
  compared as text, since a variable holds text: `equals: '{{id}}'` passes for
  `42` and for `"42"`. A variable without a value stops the request from being
  sent, unless the entry is switched off.
- **`every`** fails when no message was received. Every message of a stream is
  checked, also those too old to be shown.
- Numbers are written as JSON writes them: `0x10`, `1_000`, `+5` and `.5` are
  refused. A date is text. A subject or condition given twice, and more than
  one in an entry, make the file invalid; so does a YAML alias here.

An entry of `capture` is:

| Field | Meaning |
| --- | --- |
| `name` | The name of the value: one a [variable](#variables) can have. |
| `from` | `body`, `header`, `trailer` or `message`. |
| `path` | For `body` and `message`: where the value is. Without one, `body` is the whole body. |
| `header`, `trailer` | For `from: header` and `from: trailer`: its name. The first value counts. |
| `which` | For `message`: `first` (the default) or `last`. |
| `secret` | Whether the value is a secret; see below. |
| `enabled` | `false` switches it off. |

Text is kept without its quotes, and an object or a list as JSON. A capture
that finds nothing, or `null`, fails, as does a secret object or list with
more than 10,000 texts in it. Later requests use a captured value as a
[variable](#variables): in the interface, and in the same iteration of a
[run](usage.md#running-a-collection). `pigeon run` of one request ends after it,
so there a value is only reported.

A captured value is a secret, shown as `***`, when `secret` is `true`, when
its name is one a secret is usually sent under
([the list](usage.md#what-is-replaced): `token`, `access_token` and so on),
when it comes from the `Set-Cookie` header, or when the environment or the
collection marks a variable of that name as `secret`. A request that uses a
captured value with a secret somewhere in it, such as a link with a token, has
all of it masked in the history too.

## Collection and folder files

```yaml
# file: collections/orders-api/collection.yaml
version: 1
name: Orders API
description: Everything about orders
auth:
  type: bearer
  token: '{{token}}'
variables:
  - {name: base_url, value: 'https://api.example.com'}
  - {name: token, value: abc123, secret: true}
order: [create-order, admin]
```

```yaml
# file: collections/orders-api/admin/folder.yaml
version: 1
name: Admin
description: Calls that need an admin token
auth:
  type: bearer
  token: '{{admin_token}}'
```

| Field | In | Meaning | Default |
| --- | --- | --- | --- |
| `name` | both | The display name. | the directory name |
| `description` | both | Markdown text, shown in the interface. | empty |
| `auth` | both | See [auth](#auth). | `type: inherit` |
| `variables` | collection only | A list of `{name, value, secret}`. `secret` is optional. | none |
| `order` | both | See [the running order](#the-running-order). | none |

A collection's variables are the lowest level of the
[lookup order](#variables). A name that appears twice in a collection takes
its first value.

### The running order

`order` lists the requests and folders directly inside, by their file names
without `.yaml`, in the order they belong in. Requests and folders can be
mixed, so that a request to log in comes before a folder that needs it:
`order: [login, orders]`. The interface's sidebar, `pigeon list` and
a run of a collection or folder, by [`pigeon run`](usage.md#running-a-collection)
or in [the Runner](usage.md#the-runner), follow it.

- What the list leaves out comes after what it names: folders first, then
  requests, each by name. Without a list everything is in that order.
- A name that is not there is passed over, and `pigeon list` and `pigeon run`
  report it. A name
  given twice is an error in the file.
- Collections have no order: they are listed by name.
- Moving an item in the sidebar (`J` and `K`) writes the names of everything
  beside it, and creates `folder.yaml` when the folder has none. The whole file
  is written again, as when its settings are saved, so comments typed into it
  are lost.
- Where there is a list, pigeon keeps it right: a renamed item keeps its place,
  a duplicate follows the original when that is listed, and an item moved
  elsewhere or deleted is taken out. An item that is new in a place is not
  added, so it comes after what is listed. Files changed by hand or by another
  program are not followed.
- pigeon v0.3.0 and older do not know the field. They show a collection or
  folder that has it as broken and cannot send its requests.

## Environment files

An environment is a named set of variables, kept in
`environments/<slug of the name>.yaml`:

```yaml
# file: environments/staging.yaml
version: 1
name: staging
variables:
  - {name: base_url, value: 'https://staging.example.com'}
  - {name: token, value: abc123, secret: true}
```

- The display name is kept in `name`. A new environment is written to the
  file its slug gives, by the [same rule](#layout) as a request's: "Prod / EU"
  is stored in `prod-eu.yaml` and "本番" in `本番.yaml`. When another
  environment has that file, the new one gets the slug with `-2`, then `-3`,
  and so on: "🐦" and "🚀" are `untitled.yaml` and `untitled-2.yaml`.
- An environment is chosen by its `name`, whatever its file is called: the
  interface, `--env` and `config.yaml` all use the name, compared without
  regard to case or to how accents were typed. So a file you named yourself,
  `prod.yaml` holding `name: Production`, is the environment "Production",
  and a file written by an earlier version under another slug is still
  found.
- Its file name, exactly as written and without the extension, is accepted
  too when no environment has that name: with the file above, `--env prod`
  and `environment: prod` in `config.yaml` choose "Production", unless
  another environment is called "prod", which then wins. `Prod` does not
  choose it, and a name is never turned into a slug to look for a file: with
  "🐦" in `untitled.yaml`, `--env 🚀` is not found. The interface shows the
  environment under its own name. A file with no `name` is called by its
  file name, and listed under it.
- Two environments cannot have the same name; creating or renaming to a
  second one is refused with `"<name>" already exists here`. Only names
  count for that, not file names. A symbolic link where the slug of the name
  would be is refused.
- A variable name may appear only once in an environment; a file that repeats
  one is an error. `secret` is optional and defaults to `false`.
- The interface lists the display names sorted without regard to case. A file
  that cannot be loaded is left out of the list; choosing it by its file
  name reports the error.
- Saving an environment in the interface writes the file its name gives and,
  when it was in another file (it was renamed, or its file was not named by
  this rule), removes that one; it never replaces another environment's file.
  A new spelling of the same slug (`local` to `Local`) rewrites the same
  file. When `config.yaml` names the environment, it names the new name
  afterwards; deleting the environment it names clears `environment`.
- Values of `secret` variables are stored in the file as written. The mark
  hides them on screen and in the [history](#history); it does not encrypt
  the file. Do not commit files that hold real secrets.

## Variables

- A reference is `{{name}}`, with optional spaces inside the braces. A name
  starts with a letter or `_` and continues with letters, digits, `_`, `.` or
  `-`, or is one of the [built-in names](#built-in-variables). Anything else,
  such as `{{$other}}` or an unclosed `{{`, is left as written.
- A reference is replaced in every string of a request: the URL, parameter,
  header and form names and values, the body content, multipart part names,
  values and file paths, the body file, the gRPC target, metadata, messages
  and proto file and import paths, and every auth field. The request name,
  the method and the gRPC service and method are not expanded.
- A value is substituted as it is; it is not expanded again.
- Lookup order, first match wins: values given with `--var`, those of the row of
  a [data file](usage.md#data-files), values
  [captured](#checks-and-captures) from responses, the environment
  (`--env` on the command line, the active one in the interface), then the
  collection's variables. A value given with `--var` is secret when the
  environment or the collection marks a variable of that name as secret, and
  not otherwise.
- A captured value is kept in memory only, for the requests of the same
  collection sent with the same environment. A later capture of the name
  replaces it; one that fails leaves it. It is forgotten when pigeon closes,
  when you change the variable of its name in the environment or the
  collection, whose new value then counts, and when the environment or the
  collection is renamed or deleted.
- A reference with no value stops the send, and the error names every
  variable that has none: the interface says
  `No value for {{base_url}}, {{token}}.` and `pigeon run` prints
  `no value for {{base_url}}, {{token}}` and how to give them one.
- Values of variables marked `secret`, the credentials that auth adds, and
  the password in the user information of the URL or the gRPC target
  (`http://user:password@host/`), with the `Basic` credential made of it,
  are collected as secrets for the request,
  and a redactor replaces each of them with `***` in the history. Longer
  secrets are replaced first.

### Built-in variables

These have a value without anyone setting one:

| Reference | Value | Example |
| --- | --- | --- |
| `{{$uuid}}` | A random UUID (version 4) | `3f2b8c1e-7a4d-4e59-9c06-1d2f5a8b7c90` |
| `{{$timestamp}}` | The time in seconds since 1970 | `1798365600` |
| `{{$isoTimestamp}}` | The time in UTC, with milliseconds | `2026-12-27T10:00:00.000Z` |
| `{{$randomInt}}` | A whole number from 0 to 1000 | `417` |

- They work wherever a variable does. Each has one value for a whole send, so
  a check can compare the answer with the id that was sent:

  ```yaml
  # file: collections/orders-api/echo.yaml
  version: 1
  kind: rest
  name: Echo
  rest:
    method: GET
    url: 'http://127.0.0.1:8000/echo'
    headers:
      - {name: X-Request-Id, value: '{{$uuid}}'}
  expect:
    - {header: {name: X-Request-Id, equals: '{{$uuid}}'}}
  ```

- The next send has new values, and so does an entry of the history that is
  reopened as a request. The entry itself shows the values that were sent.
- `--var '$uuid=order-1'` gives one a fixed value for that run. An environment
  or a collection cannot: `$` is not allowed in the names of their variables.

## Auth

`auth` is `type` and the fields of that type:

| Type | Fields | Adds |
| --- | --- | --- |
| `inherit` | | Uses the level above; see below. |
| `none` | | Nothing, and switches auth off at this level and below. |
| `bearer` | `token` | `Authorization: Bearer <token>` |
| `basic` | `username`, `password` | `Authorization: Basic <base64 of username:password>` |
| `api_key` | `header_name`, `header_value` | `<header_name>: <header_value>` |

- Every auth field may use `{{variables}}`.
- A request with `auth.type: inherit`, or no `auth`, uses the auth of its
  enclosing folder, and so on outwards to the collection. If every level
  inherits, there is no auth.
- Nothing is above a collection, so `inherit` there means no auth, as
  `none` does. The interface's settings show such a collection's type as
  `none`, offer `none` where a folder's offer `inherit`, and leave the
  file's `inherit` alone unless the type is changed.
- An `auth` block must have a `type`. A request whose block lacks one cannot
  be sent.
- Auth is applied after variables are expanded. For gRPC the same go into
  metadata, with lower-case names.
- An enabled header (or metadata entry) of the same name, compared without
  regard to case, already on the request wins, and auth adds nothing. A
  disabled one does not count.
- An auth setting whose token, username or header name is empty adds nothing.

## History

`history/` holds one file per day, named `<YYYY-MM-DD>.jsonl` after the local
date of the send. Each line is one JSON object: a request that was sent, with
the version `"v": 1` first. This is the shape of a line, shortened:

```json
{"v":1,"id":"5f0c...","at":"2026-11-29T10:00:00.123456789+05:30","ref":"orders-api/create-order",
 "environment":"staging","saved":{...},"sent":{...},"result":{"kind":"rest","started":"...",
 "duration_ns":48000000,"rest":{"status":200,...,"body":"{...}","body_encoding":"utf8",
 "size":18,"truncated":false},"grpc":null,"err":""}}
```

- `result.reason` is written only for a call that did not complete for one of
  these reasons, which the interface words itself: `timeout`, `canceled`,
  `refused`, `no_host`, `connect`. A request that is refused before it is
  sent is not in the history at all. A
  line without it, as every line written before it existed, is read as having
  none; `err` holds the error text either way.
- `result.checks` and `result.captures` say how the request's
  [checks and captures](#checks-and-captures) ended, and are written only when
  it has some. Each has the `check` or `capture`, a `state` (`passed`,
  `failed`, or `not_checked` for a call that did not complete) and a `reason`;
  a check has `got`, what was found, and a capture `value`. Values are masked
  like the rest of the line and cut at 1 KiB. Older versions of pigeon read
  such a line and ignore both.

- `saved` is the request as saved, with `{{variables}}` unresolved; `sent` is
  the resolved request, with `http://` in front of a URL that named no
  scheme and the method as it was sent (without spaces around it, in upper
  case: a method saved as ` purge ` is `PURGE` in `sent` and as typed in
  `saved`). A credential typed literally into the request, the password
  of a URL such as `http://user:password@host/`, and a value typed under a
  name a secret is usually sent under (`Authorization`, `X-API-Key`,
  `?token=` and the like), is `***`
  in both, so a request reopened from history needs it typed again; using a
  variable avoids this.
- Durations are integers: nanoseconds (`duration_ns`, `timeout_ns`). Times are
  RFC 3339 with nanoseconds.
- A REST body is a string with `"body_encoding":"utf8"` when it is valid
  UTF-8, and base64 with `"body_encoding":"base64"` otherwise.
- Secret values are written as `***` (also inside binary bodies and `-bin`
  metadata), and a body or a stream's messages are cut at 1 MiB; see
  [history and redaction](usage.md#history-and-redaction) for what that does
  and does not cover.
- New entries are appended to the end of the file with a single write, so two
  pigeon processes cannot interleave a line; a file that ends in a torn line
  first gets a newline.
- A line that cannot be read, that has a newer `v`, or whose `sent` is not a
  `rest` or `grpc` request with its section, is skipped when history is read;
  other files in the directory are ignored.
- Files dated more than `history_days` days before today are deleted when
  `pigeon run`, `pigeon list` or the interface starts.
- In the interface, `d` on an entry of the history removes its line from
  its day file, and the file when no line is left; the other lines are kept
  as they are, a line that cannot be read included. `D` removes every day
  file. Deleting a collection removes the entries sent from its requests.
  See [history and redaction](usage.md#history-and-redaction).

## Permissions

Directories are created with mode `0700`, and files, including history and
`pigeon.log`, with mode `0600`. A file is written to a temporary file in the
same directory, which is then renamed into place, so a crash does not leave a
half-written file; a file written this way has mode `0600`.

## What is checked when a file loads

Loading a file checks that it is well formed: the YAML parses, the `version`
is 1, no field is unknown, a duration parses, a request has a known `kind`,
and its checks and captures are ones pigeon knows. A mistake in those is
reported by its entry, as in `expect, entry 2: unknown condition "equal"`. An environment file also may not repeat a variable name.

Loading does not check that a request can be sent. That is checked when you
send it with `pigeon run` or `ctrl+s`: a request needs a name, a method and a
URL (REST) or a target (gRPC), a known body type, TLS mode and auth type,
and, with `source: proto`, at least one proto file. All the problems are
reported together, by `pigeon run` as `<reference>: <problem>; <problem>`
(a request that lacks only its URL or target as
`<reference> has no URL; add one in collections/<reference>.yaml or in the interface`),
and nothing is sent or recorded in the history. A URL that is not `http` or `https` is
reported when the request is built.

The interface checks the same before it saves a request, except for the
URL, the target and the proto files: a request that lacks them is a draft,
and is saved with `url: ""`, `target: ""` or `proto_files: []`, which load
like any other value. `pigeon list`
lists a draft, and `pigeon run` refuses it as above, with exit code 2. In a
[run](usage.md#running-a-collection) of the collection it fails and the others are
sent.

The auth of a collection or folder is not checked this way: an unknown
`auth.type` there is not reported, and because the first level that is not
`inherit` decides the auth, it also hides the auth set at the levels above
it. This is a known limitation.

Variable names are checked only in the interface's editors, which refuse to
save a name that cannot be referred to.
