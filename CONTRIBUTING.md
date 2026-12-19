# Contributing

Thanks for helping with **pigeon**. Please read the
[Code of Conduct](CODE_OF_CONDUCT.md) first.

## Workflow

1. Fork and clone the repository, then create a branch from `main`.
2. Set up your tools and learn how the tests are organised in
   [docs/development.md](docs/development.md); how the code is laid out is in
   [docs/architecture.md](docs/architecture.md).
3. Make your change with tests, written before the code they test. Statement
   coverage of `internal/` must stay at 100%.
4. Update the documentation the change affects. The docs describe only what
   the code does, so a change of behaviour or a default needs its document
   changed in the same pull request.
5. Before opening a pull request, run:

   ```bash
   make lint
   make test
   make coverage   # fails below 100%
   make tidy-check
   make vuln
   make proto-check   # when you changed the test proto
   ```

   [docs/development.md](docs/development.md) says what each does and which
   tools they need. The tests in `internal/docs` fail when a command, flag,
   key, example file, link or Make target changes without its document.

6. Open a pull request describing what changed and why. Use
   [Conventional Commits](https://www.conventionalcommits.org) style subjects
   (`feat:`, `fix:`, `docs:`, ...). CI runs the same checks on the pull
   request, and they must pass on a branch that is up to date with `main`
   before it can be merged.

Maintainers: how a release is made is in the Releasing section of
[docs/development.md](docs/development.md#releasing).

## Reporting issues

Open an issue with steps to reproduce, expected and actual behaviour, and the
pigeon commit, Go version and OS you used (`pigeon version` prints the
first). Do not include tokens, passwords or
other secrets.

## License

By contributing you agree your work is licensed under the
[MIT License](LICENSE).
