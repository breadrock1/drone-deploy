# Docker host access

`drone-deploy` talks to the Docker Engine API through the Go SDK. The daemon can
be reached over a local socket or over the network. This chapter shows how to
expose the daemon safely and how to point the plugin at it.

## How `drone-deploy` connects

The connection is configured per instance:

```toml
[[docker.instances]]
id = "main"
host = "unix:///var/run/docker.sock"
timeout = "100s"
```

Supported `host` schemes:

| Scheme | Transport | TLS |
|--------|-----------|-----|
| `unix://` | local Unix socket | no |
| `tcp://` | TCP | optional, via `DOCKER_CERT_PATH` |
| `https://` | TCP | same as `tcp` for the SDK |

Requests select the daemon with the `instance_id` path segment, for example
`/api/v1/instances/main/images`.

## Local socket

The default and safest option is the local socket:

```toml
host = "unix:///var/run/docker.sock"
```

The process needs permission to open the socket — normally membership in the
`docker` group:

```bash
sudo usermod -aG docker "$USER"
```

When `drone-deploy`/`deploy-server` runs in a container, mount the socket:

```bash
docker run --rm \
  -v /var/run/docker.sock:/var/run/docker.sock \
  drone-deploy
```

Anyone who can reach the Docker socket can control the host as root. Mount it
only into trusted workloads.

## Plain TCP

A daemon started with `-H tcp://0.0.0.0:2375` exposes an **unauthenticated,
root-equivalent** API. Use it only on a trusted loopback interface or inside a
dedicated network namespace. For anything else, use TLS.

## TCP with mutual TLS (recommended)

Docker's remote API authenticates with client certificates. Mutual TLS means:

- the daemon proves its identity to the client (server certificate);
- the client proves its identity to the daemon (client certificate);
- both trust the same CA.

### Generate certificates

```bash
mkdir -p certs && cd certs

# CA
openssl genrsa -aes256 -out ca-key.pem 4096
openssl req -new -x509 -days 365 -key ca-key.pem -sha256 -out ca.pem \
  -subj "/CN=drone-deploy-docker-ca"

# Server
openssl genrsa -out server-key.pem 4096
openssl req -subj "/CN=docker.example.com" -sha256 -new \
  -key server-key.pem -out server.csr

cat > server-ext.cnf <<'EOF'
subjectAltName = DNS:docker.example.com, IP:10.0.0.10
extendedKeyUsage = serverAuth
EOF

openssl x509 -req -days 365 -sha256 -in server.csr -CA ca.pem -CAkey ca-key.pem \
  -CAcreateserial -out server-cert.pem -extfile server-ext.cnf

# Client
openssl genrsa -out key.pem 4096
openssl req -subj "/CN=drone-deploy-client" -sha256 -new \
  -key key.pem -out client.csr

cat > client-ext.cnf <<'EOF'
extendedKeyUsage = clientAuth
EOF

openssl x509 -req -days 365 -sha256 -in client.csr -CA ca.pem -CAkey ca-key.pem \
  -CAcreateserial -out cert.pem -extfile client-ext.cnf
```

Keep `ca-key.pem` offline. The daemon needs `ca.pem`, `server-cert.pem` and
`server-key.pem`; the client needs `ca.pem`, `cert.pem` and `key.pem`.

### Start the daemon with TLS

```bash
dockerd \
  -H unix:///var/run/docker.sock \
  -H tcp://0.0.0.0:2376 \
  --tlsverify \
  --tlscacert=/etc/docker/certs/ca.pem \
  --tlscert=/etc/docker/certs/server-cert.pem \
  --tlskey=/etc/docker/certs/server-key.pem
```

With systemd, use a drop-in (`/etc/systemd/system/docker.service.d/override.conf`):

```ini
[Service]
ExecStart=
ExecStart=/usr/bin/dockerd -H unix:///var/run/docker.sock -H tcp://0.0.0.0:2376 --tlsverify --tlscacert=/etc/docker/certs/ca.pem --tlscert=/etc/docker/certs/server-cert.pem --tlskey=/etc/docker/certs/server-key.pem
```

```bash
sudo systemctl daemon-reload
sudo systemctl restart docker
```

### Firewall

Expose `2376` only to the machines that deploy (CI runners, the host running
`deploy-server`). Never expose `2375`.

```bash
sudo ufw allow from 10.0.0.0/24 to any port 2376 proto tcp
sudo ufw deny 2375/tcp
```

Adjust the source range or use cloud security groups; keep the daemon on the
private network.

### Point the client at the daemon

```toml
[[docker.instances]]
id = "remote"
host = "tcp://docker.example.com:2376"
timeout = "100s"
```

Put the client certificates in one directory and set two variables **in the
process environment** (`deploy-server` or the Drone plugin step):

```bash
export DOCKER_CERT_PATH=/certs   # must contain ca.pem, cert.pem, key.pem
export DOCKER_TLS_VERIFY=1
```

The file names are fixed by the Docker SDK: `ca.pem`, `cert.pem`, `key.pem`.

> The environment is process-wide. With `DOCKER_CERT_PATH` set, **every**
> `tcp://` instance uses the same certificate identity. `unix://` instances are
> not affected. Different certificates per instance would require per-instance
> TLS configuration, which is not implemented.

### Verify

```bash
docker --tlsverify \
  --tlscacert=/certs/ca.pem \
  --tlscert=/certs/cert.pem \
  --tlskey=/certs/key.pem \
  -H tcp://docker.example.com:2376 info
```

Or directly:

```bash
curl --cacert /certs/ca.pem --cert /certs/cert.pem --key /certs/key.pem \
  https://docker.example.com:2376/_ping
```

A successful response is `OK`.

## Domain names

Yes, a DNS name works:

```toml
host = "tcp://docker.example.com:2376"
```

Requirements:

1. DNS (`A`/`CNAME`) resolves `docker.example.com` to the daemon host.
2. The **server certificate** contains that name in `subjectAltName`
   (`DNS:docker.example.com`). Dialing by IP requires an IP SAN
   (`IP:10.0.0.10`).
3. The client verifies the name. A mismatch fails with
   `x509: certificate is valid for docker.example.com, not 10.0.0.10` (or the
   reverse).

Use the same name in the certificate and in `host`; do not mix IP and DNS
unless both are present in the SAN list.

## SSH

The Go client used here has no `ssh://` transport. Use an SSH tunnel that
forwards a remote Unix socket to a local path:

```bash
ssh -N -L /tmp/docker.sock:/var/run/docker.sock deployer@docker.example.com
```

Then point the instance at the local path:

```toml
host = "unix:///tmp/docker.sock"
```

Tunneling authenticates with SSH keys/agent. Restrict the remote account: the
tunnel grants full Docker control to whoever can use it.

## Password and token

The Docker Engine API has **no application-level password or token
authentication**. Options, in order of preference:

1. **Mutual TLS** — described above; the client certificate is the credential.
2. **SSH tunnel** — the SSH key is the credential.
3. **Authenticating reverse proxy** — place nginx, Traefik or `oauth2-proxy` in
   front of the daemon and terminate basic auth or a bearer token there. The
   client must send those headers; `drone-deploy` does not inject them today, so
   this option needs a client change (per-instance `auth` configuration) before
   it can be used.

Do not put credentials in the TOML file; use environment variables or Docker
secrets.

## Troubleshooting

| Symptom | Likely cause | Fix |
|---------|--------------|-----|
| `x509: certificate is valid for ..., not ...` | `host` does not match the certificate SAN | Use the DNS name present in `subjectAltName`, or regenerate the certificate with the right SAN. |
| `x509: certificate signed by unknown authority` | `DOCKER_CERT_PATH` is unset or points to the wrong CA | Set `DOCKER_CERT_PATH` to the directory with `ca.pem`. |
| `permission denied` on `/var/run/docker.sock` | User is not in the `docker` group | Add the user and re-login. |
| `connection refused` on port 2376 | Daemon is not listening on TCP | Add `-H tcp://0.0.0.0:2376` to `dockerd`. |
