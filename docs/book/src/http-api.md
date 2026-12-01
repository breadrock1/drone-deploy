# HTTP API

`deploy-server` exposes a Fiber HTTP API. Business endpoints live under
`/api/v1/instances/{instance_id}`; `instance_id` is the `id` of an entry in
`[[docker.instances]]`.

Swagger UI: `/api/swagger/index.html`. The specification is generated from
handler annotations with `make swagger`.

## System endpoints

| Method | Path | Purpose |
|--------|------|---------|
| `GET` | `/` | Home page, or the built book when `static/index.html` exists. |
| `GET` | `/health` | Liveness probe. |
| `GET` | `/monitor` | Fiber runtime monitor. |
| `GET` | `/metrics` | Prometheus metrics. |

## Images

| Method | Path | Purpose |
|--------|------|---------|
| `GET` | `/api/v1/instances/{instance_id}/images` | List images known to the daemon. |
| `POST` | `/api/v1/instances/{instance_id}/images/add` | Pull an image from the registry. |

`POST .../images/add` body:

```json
{
  "tag": "registry.example.com:5000/shop-web:1.0.0"
}
```

`GET .../images` response:

```json
[
  {
    "id": "sha256:abc...",
    "repo_tags": ["registry.example.com:5000/shop-web:1.0.0"],
    "size": 123456789,
    "created": 1700000000,
    "containers": 1
  }
]
```

## Containers

| Method | Path | Purpose |
|--------|------|---------|
| `GET` | `/api/v1/instances/{instance_id}/containers` | List containers. |
| `POST` | `/api/v1/instances/{instance_id}/containers/{container_id}/restart` | Restart a container by id. |

`GET .../containers` response:

```json
[
  {
    "container_id": "3f2a...",
    "container_name": "/shop-web-1",
    "image_id": "sha256:abc...",
    "image_tag": "registry.example.com:5000/shop-web:1.0.0"
  }
]
```

`POST .../containers/{container_id}/restart` has no body.

## Deploy

| Method | Path | Purpose |
|--------|------|---------|
| `POST` | `/api/v1/instances/{instance_id}/release` | Pull an image and roll the compose service over to it. |

Body:

```json
{
  "project": "shop",
  "service": "web",
  "container": "app",
  "image": "registry.example.com:5000/shop-web:1.0.0"
}
```

`service` and `image` are required; `project` and `container` are optional
selectors. See [Deploy flow and rollback](deploy-flow.md) for the sequence and
failure behaviour.

Success response:

```json
{
  "status": 200,
  "message": "release deploy has been finished"
}
```

`200` means the request completed, **not** necessarily that the new image is
running. It is returned when:

- the new image was rolled out to every matched container;
- the rollout failed and the service was rolled back to the previous image;
- the service matched zero containers and the image pull succeeded (nothing to
  do).

A `500` means the container lookup failed, or both the rollout and the rollback
failed. Callers that need to know which image is live must check the containers
separately.

## Errors

Validation failures return `400`; failures of the release flow return `500` as
described above. Handlers currently send a **plain-text** error body
(`SendString`), for example:

```text
service and image fields are required
```

Swagger displays the JSON error envelope (`form.BadRequestError`,
`form.InternalServerError`) used across Ozon services — treat Swagger as the
schema reference and the plain-text body as the current wire format.

A missing `instance_id` in the pool surfaces as `500` through the manager layer.
