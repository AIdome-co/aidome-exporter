# Contributing

## Set up

You need Go (the version in `go.mod`), Python 3 and
[pre-commit](https://pre-commit.com).

```bash
pre-commit install
make test
```

`make help` lists the other targets.

To build and try the release files, install Docker and
[GoReleaser](https://goreleaser.com/install/), then run `make snapshot` and
`test/install/run.sh compose`.

## Pull requests

- Branch from `main` and keep each pull request to one change.
- The title follows [Conventional Commits](https://www.conventionalcommits.org),
  for example `feat: add proxy support` or `fix(client): honor the timeout`.
  Pull requests are squash-merged, so the title becomes the commit message and
  decides the next version number.
- Add or update tests for every behavior change.
- All checks must pass.

## Secrets

Never commit keys, tokens or passwords, including in test data. Use obviously
fake values in examples.
