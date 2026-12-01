# Architecture

The code follows a clean/hexagonal split: the use cases depend only on
interfaces, and the Docker SDK lives in the single infrastructure adapter.

```
cmd/
├── drone-deploy/        # Drone CI plugin: Cobra entry point
├── deploy-server/       # HTTP server: Fiber routes, forms, lifecycle
├── config.go            # Viper configuration and env bindings
├── pool.go              # builds one docker client per configured instance
└── root.go              # root Cobra command and flags
internal/
├── application/
│   ├── usecase/         # DeployManager, DockerManager: orchestration
│   └── services/manager/ # interfaces, Pool, DeployParams, ContainerInfo
├── shared/kernel/       # type aliases (Ctx, ContainerID, ...), FromContainerInspect
└── infrastucture/docker/ # the only adapter: Docker Engine SDK client
```

> The directory `internal/infrastucture/` is intentionally spelled that way.

## Layers

- **`internal/application/services/manager`** defines `IDeployManager`, composed
  of `IRegistryManager`, `IServiceManager` and `IContainerManager`, plus the
  `Pool` that maps an instance id to a client.
- **`internal/application/usecase`** contains `DeployManager` (release and
  rollback) and `DockerManager` (image/container operations). They accept the
  pool and never import the Docker SDK.
- **`internal/infrastucture/docker`** implements all three manager interfaces on
  top of the Docker Engine SDK. Container lookup filters on the compose label
  `com.docker.compose.service=<service>`.
- **`internal/shared/kernel`** holds thin type aliases (`Ctx`, `ContainerID`,
  `ImageTag`, ...) and `FromContainerInspect`, which maps a Docker inspect
  response onto the `ContainerDetails` used to rebuild a container.

## Instance pool

Configuration declares one or more Docker daemons under `[[docker.instances]]`.
At startup `cmd.BuildDockerPool` creates a client per instance and registers it
under its `id`. HTTP requests select the daemon with the `instance_id` path
segment:

```
/api/v1/instances/{instance_id}/images
```

## Request flow

```text
HTTP request (Fiber, /api/v1/instances/:instance_id)
   → route handler (validates form / params)
       → usecase.DockerManager or DeployManager
           → manager.Pool.Get(instance_id)
               → docker.Client (Docker Engine SDK)
                   → dockerd (unix:// or tcp://)
```

## Binaries

- **`drone-deploy`** — reads configuration, runs the release once, exits.
- **`deploy-server`** — starts the Fiber server, handles signals, shuts down
  gracefully. It can also serve the built mdBook.
