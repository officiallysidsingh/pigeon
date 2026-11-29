# The workspace

pigeon keeps everything in plain YAML files in one directory, so a request can
be read, diffed, reviewed and fixed by hand.

## Where it lives

The store resolves the workspace root from, in order: an explicit path given
by the caller, the `PIGEON_HOME` environment variable, then `pigeon` under
the user's home directory (`$HOME/pigeon`).

Opening the workspace creates the root and its `collections/`,
`environments/` and `history/` directories if they are missing. Directories
are created with mode `0700` and files with mode `0600`. A file is written to
a temporary file in the same directory, which is then renamed into place.

## Layout

```
~/pigeon/
  config.yaml                  settings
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
so on outwards to the collection.

## config.yaml

```yaml
version: 1
environment: staging
history_days: 30
```

The file is optional. When it is missing, or a field is absent, `environment`
is empty and `history_days` is 30.
