# Deploy flow and rollback

A deploy is driven by `DeployManager` in `internal/application/usecase`. The same
code path runs for the Drone plugin and for `POST /api/v1/instances/{instance_id}/release`.

## Sequence

1. **Find the service containers.** `GetServiceContainersInfo` lists containers
   filtered by the compose label `com.docker.compose.service=<service>` and
   inspects each one.
   Inspection happens once here, before the rollout starts.
2. **Pull the image.** The registry credentials from
   `[docker.instances.registry]` are sent as `RegistryAuth`. A failed pull
   (including a manifest error reported inside the pull stream) aborts the
   rollout; when at least one container matched, that failure triggers the
   rollback path below.
3. **Roll over each container, serially.** For every container:
   1. force-remove it (`RemoveContainer`);
   2. recreate it with the same name, environment, command, entrypoint, labels,
      port bindings, mounts and networks, built from the inspect response by
      `kernel.FromContainerInspect` (`BuildContainer`);
   3. start it (`StartContainer`);
   4. health-check it (`CheckStatus`) with `healthcheck.start_retry` attempts and
      `healthcheck.retry_delay` between them. A container in `restarting` or
      `exited` is a failure.

Containers are processed one after another — the service is partially down
during the rollout. This is **not zero-downtime**; use a second replica or a
maintenance window if availability matters.

## Rollback

If any step of the rollout fails:

1. `BuildRollbackParams` takes the previous image from
   `details[0].Config.Image`.
2. The container list is fetched again.
3. `Rollback` drops containers that already run the old image (they are done)
   and calls `Deploy` again for the rest, restoring the previous image.

Rollback uses the same serial remove/recreate/start/health-check path, so it
carries the same downtime characteristics.

If the rollback succeeds, `ReleaseDeploy` returns `nil` and the HTTP handler
answers `200` with `release deploy has been finished` — the service is back on
the previous image. The handler answers `500` only when the container lookup
fails, or when the rollout and the rollback both fail. A service that matches
zero containers returns `200` after a successful pull: there is nothing to roll
back.

## Selecting the daemon

Every call resolves the client from the instance pool by `instance_id`. The
plugin chooses it with `--instance-id` (which overrides
`deploy.instance_id`): `cmd.BuildDockerPool` registers one client per
`[[docker.instances]]` entry.

## Health checks and timeouts

- `timeout` is passed to the Docker client for API requests.
- `healthcheck.start_retry` and `healthcheck.retry_delay` control how long a new
  container is given to reach a running state before the deploy is considered
  failed.
