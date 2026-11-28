# pigeon

An open-source terminal client for testing REST and gRPC APIs, built in Go
with [Bubble Tea](https://github.com/charmbracelet/bubbletea). It works as a
keyboard-driven Postman alternative and as a single command for scripts and
CI.

## Status

pigeon is being designed and there is nothing to install yet. This README
describes what the first release is planned to contain and will be replaced
by real usage instructions as the code lands.

## Planned for the first release

- **Collections:** saved requests organised in folders, with search and a
  history of what was sent.
- **REST:** method, URL, query parameters, headers and a JSON, text or form
  body; responses show status, time, size, headers and a formatted body.
- **gRPC:** services and methods discovered through server reflection or
  from `.proto` files, request messages written as JSON, metadata, plaintext
  or TLS, unary calls and all three kinds of streaming.
- **Environments:** named sets of variables such as `{{base_url}}` that you
  switch between, for example local and staging.
- **Auth:** bearer token, basic and API key header.
- **Without the interface:** `pigeon run <request> --env staging` prints the
  response and sets an exit code, for scripts and CI.

Requests, environments and history are kept as plain files in `~/pigeon`.

## License

MIT, see [LICENSE](LICENSE).
