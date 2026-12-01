# Development

The repository uses Go `1.25.7` (`go.mod`).

## Commands

| Command | Purpose |
|---------|---------|
| `make build` | Build `bin/drone-deploy` and `bin/deploy-server`. |
| `make run` | Build and run the Drone plugin binary. |
| `make test` | `go test -race ./...`. |
| `make unit-tests` | `go test -v ./internal/...`. |
| `make swagger` | Regenerate `docs/swagger` with `swag init`. |
| `make mockery` | Regenerate mocks from `.mockery.yml`. |
| `make docs` | Build this book into `static/`. |
| `make docs-serve` | Serve the book locally for editing. |

Direct commands are also fine:

```bash
go build -o bin/drone-deploy ./cmd/drone-deploy
go build -o bin/deploy-server ./cmd/deploy-server
go vet ./...
go test ./...
```

## Tests

- Unit tests live next to the code (`*_test.go`).
- Route tests live under `tests/routes` and use mocked managers.
- Docker integration tests need a reachable daemon and **skip** when the socket
  is unavailable.

## Swagger

Annotations live on the handlers in `cmd/deploy-server/httpserver`. After
changing them run:

```bash
make swagger
```

The generated package `docs/swagger` is imported by `deploy-server`; committing
the regenerated files keeps the served spec in sync.

## Documentation

Sources are in `docs/book/src`; `SUMMARY.md` is the table of contents. mdBook is
required locally (`mdbook --version`). The build output goes to `static/`,
which `deploy-server` serves at `/` when `static/index.html` exists.
