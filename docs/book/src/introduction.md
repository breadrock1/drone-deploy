# Introduction

`drone-deploy` rolls a `docker-compose` service over to a new Docker image. It is
two binaries in one repository:

- **`drone-deploy`** — a single-shot Drone CI plugin. It executes once, deploys
  the image, and exits; it is not a daemon.
- **`deploy-server`** — a long-running Fiber HTTP API that exposes the same
  use cases (list images, pull an image, list/restart containers, release a
  deploy) and serves this book.

Both binaries talk to the Docker Engine API directly through the Go SDK. There
is no `docker-compose` binary involved.

## Endpoints of `deploy-server`

| Endpoint                              | Purpose                                                       |
|---------------------------------------|---------------------------------------------------------------|
| [`/health`](/health)                  | Liveness                                                      |
| [`/monitor`](/monitor)                | Fiber runtime monitor                                         |
| [`/metrics`](/metrics)                | Prometheus metrics                                            |
| [`/api/swagger`](/api/swagger)        | Swagger UI                                                    |

## How a rollout works

The plugin finds the containers of a compose service, pulls the new image, and
then for each container **serially**: inspects it, force-removes it, recreates it
with the same name, configuration, network and mounts, starts it, and waits for
it to pass a health check. On failure it rolls back to the previous image.

This is **not a zero-downtime rollout** — containers are stopped and removed one
at a time.

## Running from the container image

The published image starts **`deploy-server`** by default. The image also
contains `/app/bin/drone-deploy`, so the Drone plugin can still be run from it by
overriding the entrypoint:

```bash
docker run --rm \
  --entrypoint /app/bin/drone-deploy \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -e PLUGIN_DEPLOY_SERVICE=web \
  -e PLUGIN_DEPLOY_IMAGE=registry.example.com:5000/shop-web:1.0.0 \
  drone-deploy
```

In a Drone pipeline, set `entrypoint: ["/app/bin/drone-deploy"]` on the step, or
build a dedicated plugin image whose entrypoint is `drone-deploy`. Without the
override a CI step starts the HTTP server and never finishes.

## Documentation

This book is built with [mdBook](https://rust-lang.github.io/mdBook/). Sources
live in `docs/book/src`; build the HTML with `make docs` (output: `static/`).
