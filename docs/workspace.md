# The workspace

pigeon keeps everything in plain YAML files in one directory, so a request can
be read, diffed, reviewed and fixed by hand.

## Where it lives

The store resolves the workspace root from, in order: an explicit path given
by the caller (the `--home` flag on the command line, which overrides
`PIGEON_HOME`), the `PIGEON_HOME` environment variable, then `pigeon` under
the user's home directory (`$HOME/pigeon`).

Opening the workspace creates the root and its `collections/`,
`environments/` and `history/` directories if they are missing. Directories
are created with mode `0700` and files with mode `0600`. A file is written to
a temporary file in the same directory, which is then renamed into place.

## Layout

```
~/pigeon/
  config.yaml                  settings
  environments/
    staging.yaml               an environment
  history/
    2026-11-29.jsonl           one day of sent requests
  collections/
    orders-api/
      collection.yaml          display name, description, auth, variables
      create-order.yaml        a request
      admin/                   a folder; folders nest
        folder.yaml            display name, description, auth
        cancel-order.yaml
```

- A collection is a directory directly under `collections/`.
- A folder is a directory inside a collection or another folder.
- A request is a `.yaml` file inside a collection or folder.
- `collection.yaml` and `folder.yaml` are optional. A directory without one is
  still a collection or folder, and its display name is the directory name.
- File and directory names are slugs of the display name: lower case, every
  run of characters other than `a-z` and `0-9` becomes one `-`, and an empty
  result is `untitled`. "Create order" is `create-order.yaml`. The display name
  itself is kept inside the file.
- A request cannot be named `collection` or `folder`, because those slugs are
  the metadata files. A name clash within a folder is rejected.
- Other files, such as a stray file directly under `collections/`, are ignored.
- References into the workspace may not contain `.` or `..` segments, and may
  not pass through symbolic links.

## Rules for every file

- `version: 1` is the first field. Any other value, or none, is an error that
  names the file and the version found.
- Unknown fields are an error. A malformed or empty file is an error. Every
  error names the file. A broken request shows up as broken in the tree; the
  rest of the workspace still loads.
- Durations are strings such as `30s` or `1m30s`.
- Optional fields take their default when absent.

## A REST request

```yaml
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

- `body.type` is one of `none`, `json`, `text`, `form`, `multipart`, `file`.
  `content` is used by `json` and `text`; `form` is a list of pairs;
  `multipart` is a list of parts (`name`, then `value` or `file`, and
  `enabled`); `file` names a file in `file`.
- Defaults when absent: `timeout` 30s, `follow_redirects` true, `verify_tls`
  true, `body.type` none, `enabled` true on every pair and part, `auth.type`
  inherit.
- `auth.type` is one of `inherit`, `none`, `bearer` (`token`), `basic`
  (`username`, `password`) or `api_key` (`header_name`, `header_value`).

## A gRPC request

```yaml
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

- `tls` is `plaintext`, `tls` or `tls_insecure`.
- `discovery.source` is `reflection` or `proto`; with `proto`, list at least
  one file in `proto_files` (search directories go in `import_paths`).
- Defaults when absent: `tls` plaintext, `discovery.source` reflection,
  `timeout` unset.
- An empty or blank `message` is sent as `{}`. The message is the JSON form of
  the method's input type (protobuf JSON mapping). It is the request of a
  unary or server-streaming method; for client-streaming and bidirectional
  methods it is ignored, and the messages come from standard input (see
  [streaming](usage.md#streaming-grpc-methods)).
- An unset `timeout` means 30 seconds for a unary call. A stream has no
  deadline unless `timeout` is set; then the whole stream must end within it.

## Collection and folder files

`collection.yaml`:

```yaml
version: 1
name: Orders API
description: Everything about orders
auth:
  type: bearer
  token: '{{token}}'
variables:
  - {name: base_url, value: 'https://api.example.com'}
  - {name: token, value: abc123, secret: true}
```

`folder.yaml` has the same `name`, `description` and `auth` fields, and no
`variables`.

A request with `auth.type: inherit` uses the auth of its enclosing folder, and
so on outwards to the collection. If every level inherits, there is no auth.
`none` switches auth off at that level and below.

## Environments

An environment is a named set of variables, kept in
`environments/<slug of the name>.yaml`:

```yaml
version: 1
name: staging
variables:
  - {name: base_url, value: 'https://staging.example.com'}
  - {name: token, value: abc123, secret: true}
```

- The display name is kept in `name`; the file name is its slug, so the name
  "Prod / EU" is stored in `prod-eu.yaml`. A symbolic link at that path is
  refused.
- A variable name may appear only once in an environment; a file that repeats
  one is an error. `secret` is optional and defaults to false.
- Listing environments returns the display names, sorted without regard to
  case. A file that cannot be loaded is left out of the list; loading it by
  name reports the error.
- Renaming an environment (in the interface) writes the file of the new name
  and then removes the old one; it never replaces another environment's
  file. A new spelling of the same slug (`local` to `Local`) rewrites the
  same file. When `config.yaml` names the environment, it names the new
  name afterwards; deleting the environment it names clears `environment`.

## Variables

- A reference is `{{name}}`, with optional spaces inside the braces. A name
  starts with a letter or `_` and continues with letters, digits, `_`, `.` or
  `-`. Anything else, such as `{{$uuid}}` or an unclosed `{{`, is left as
  written.
- A reference is replaced in every string of a request: the URL, parameter,
  header and form names and values, the body content, multipart part names,
  values and file paths, the body file, the gRPC target, metadata, message
  and proto file and import paths, and every auth field. The request name,
  the method and the gRPC service and method are not expanded.
- A value is substituted as it is; it is not expanded again.
- Lookup order, first match wins: overrides supplied by the caller, the
  environment, then the collection's variables. An override is never secret.
- A reference with no value stops the send, and the error names every missing
  variable, for example `missing variables: base_url, token`.
- Values of variables marked `secret`, and the credentials that auth adds,
  are collected as secrets for the request, and a redactor replaces each of
  them with `***` in any text or request it is given. Longer secrets are
  replaced first.

## Applying auth

After variables are expanded, the effective auth is applied to the request:

| Type      | Adds                                                  |
|-----------|-------------------------------------------------------|
| `bearer`  | `Authorization: Bearer <token>`                       |
| `basic`   | `Authorization: Basic <base64 of username:password>`  |
| `api_key` | `<header_name>: <header_value>`                       |

- For gRPC the same go into metadata, with lower-case names.
- An enabled header (or metadata entry) of the same name, compared without
  regard to case, already on the request wins, and auth adds nothing. A
  disabled one does not count.
- An auth setting whose token, username or header name is empty adds nothing.

## config.yaml

```yaml
version: 1
environment: staging
history_days: 30
```

The file is optional. When it is missing, or a field is absent, `environment`
is empty and `history_days` is 30.

`history_days` is how many days of history `pigeon` keeps; see
[History](#history). `0` keeps everything. The key is optional.

## History

`history/` holds one file per day, named `<YYYY-MM-DD>.jsonl` after the local
date of the send. Each line is one JSON object: a request that was sent, with
the version `"v": 1` first. New entries are appended to the end of the file
with a single write, so two pigeon processes cannot interleave a line; a
file that ends in a torn line first gets a newline. Files
are created with mode `0600`. A line that cannot be read, or that has a newer
`v`, is skipped when history is read; other files in the directory are
ignored.

```json
{"v":1,"id":"5f0c...","at":"2026-11-29T10:00:00.123456789+05:30","ref":"orders-api/create-order",
 "environment":"staging","saved":{...},"sent":{...},"result":{"kind":"rest","started":"...",
 "duration_ns":48000000,"rest":{"status":200,...,"body":"{...}","body_encoding":"utf8",
 "size":18,"truncated":false},"grpc":null,"err":""}}
```

- `saved` is the request as saved, with `{{variables}}` unresolved; `sent` is
  the resolved request. A credential typed literally into the request is `***`
  in both, so a request re-opened from history needs it typed again; using a
  variable avoids this.
- Durations are integers: nanoseconds (`duration_ns`, `timeout_ns`). Times are
  RFC 3339 with nanoseconds.
- A REST body is a string with `"body_encoding":"utf8"` when it is valid
  UTF-8, and base64 with `"body_encoding":"base64"` otherwise.
- Secret values are written as `***` (also inside binary bodies and `-bin`
  metadata), and a body or a stream's messages are
  cut at 1 MB; see [usage](usage.md#history).
- Files dated more than `history_days` days before today are deleted when
  `pigeon run` or `pigeon list` starts.
