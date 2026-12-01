# Configuration

Configuration is read with Viper from a TOML file and environment variables.

1. The file is always named `development.toml` and is searched in `.`,
   `./configs`, `../configs` and `../../configs`.
2. Environment variables use the `PLUGIN_` prefix; `.` is replaced with `_`.
   They override values from the file.
3. The `drone-deploy` plugin accepts `-d` / `--dotenv` to load a `.env` file
   first. `deploy-server` has no flags and always loads `.env` if present.
4. A missing config file is not an error: the service falls back to environment
   variables.

## Environment variables

| Variable | Config key | Meaning |
|----------|------------|---------|
| `PLUGIN_DEPLOY_PROJECT` | `deploy.project` | Compose project name. |
| `PLUGIN_DEPLOY_SERVICE` | `deploy.service` | Compose service name. |
| `PLUGIN_DEPLOY_CONTAINER` | `deploy.container` | Optional container selector. |
| `PLUGIN_DEPLOY_IMAGE` | `deploy.image` | Target image tag. |
| `PLUGIN_INSTANCE_ID` | `deploy.instance_id` | Default Docker instance id. |
| `PLUGIN_HTTP_ADDRESS` | `server.http.address` | HTTP listen address. |

The CLI flag `--instance-id` overrides `deploy.instance_id`.

## Sections

| Section | Keys | Purpose |
|---------|------|---------|
| `[[docker.instances]]` | `id`, `host`, `timeout` | One Docker daemon and its client settings. |
| `[docker.instances.registry]` | `host`, `username`, `password` | Registry credentials for image pulls. |
| `[docker.instances.healthcheck]` | `start_retry`, `retry_delay` | Container health check after start. |
| `[server.http]` | `address` | `deploy-server` listen address, e.g. `:8080`. |
| `[deploy]` | `project`, `service`, `container`, `image`, `instance_id` | Defaults for the Drone plugin. |
| `[otlp]` | app/log/trace/meter settings | Logging, tracing and metrics. |

`docker.instances` is an **array**, and Viper cannot override array elements
from environment variables. Configure the daemons in the TOML file only.

## Docker host

`host` accepts:

- `unix:///var/run/docker.sock` — local socket;
- `tcp://docker.example.com:2376` — remote daemon, optionally with TLS;
- `https://docker.example.com:2376` — same as `tcp` for the SDK.

TLS for `tcp`/`https` instances is enabled through the process environment:

```bash
export DOCKER_CERT_PATH=/certs   # must contain ca.pem, cert.pem, key.pem
export DOCKER_TLS_VERIFY=1
```

The environment is process-wide, so all `tcp://` instances share one
certificate identity; `unix://` instances are unaffected. See
[Docker host access](docker-host.md) for daemon setup and certificate
generation.

## Example

```toml
[[docker.instances]]
id = "main"
host = "unix:///var/run/docker.sock"
timeout = "100s"

[docker.instances.registry]
host = "registry.example.com:5000"
username = "deployer"
password = "change-me"

[docker.instances.healthcheck]
start_retry = 5
retry_delay = "5s"

[server.http]
address = ":8080"

[deploy]
project = "shop"
service = "web"
container = "app"
image = "registry.example.com:5000/shop-web:1.0.0"
instance_id = "main"
```

Keep credentials in `.env` or environment variables rather than in a committed
configuration file.
