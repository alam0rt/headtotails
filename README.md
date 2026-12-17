# headtotails

<img width="848" height="169" alt="image" src="https://github.com/user-attachments/assets/eb84259a-0174-402d-bc64-09ec3f6c220b" />


[![Docs](https://img.shields.io/badge/docs-github%20pages-blue)](https://alam0rt.github.io/headtotails/)

**headtotails** is a lightweight Go service that exposes the [Tailscale REST API v2](https://tailscale.com/api) as a thin translation layer over the [headscale](https://github.com/juanfont/headscale) gRPC API.

It is designed to run **alongside an existing headscale server**, making headscale compatible with tooling that targets the Tailscale control-plane API — primarily the [Tailscale Kubernetes operator](https://github.com/tailscale/tailscale-kubernetes-operator), the Tailscale Terraform provider, and any other client that speaks `api.tailscale.com/api/v2/…`.

```
┌──────────────────────────────┐        ┌──────────────┐        ┌─────────────┐
│  Tailscale k8s operator /    │  REST  │              │  gRPC  │             │
│  Terraform provider / etc.   │───────▶│   headtotails    │───────▶│  headscale  │
└──────────────────────────────┘        │  :8080       │        │  :50443     │
                                        └──────────────┘        └─────────────┘
```

## Features

| Endpoint group | Status |
|---|---|
| `POST /oauth/token` (client credentials) | ✅ |
| `POST /oauth/token-exchange` (workload identity federation) | ✅ (opt-in, see `WIF_*`) |
| `GET /api/v2/tailnet/{t}/devices` (with filters and `fields=all`) | ✅ |
| `GET/DELETE /api/v2/device/{id}` | ✅ |
| `POST /api/v2/device/{id}/authorized,expire,name,tags` | ✅ |
| `GET/POST /api/v2/device/{id}/routes` | ✅ |
| `GET/POST /api/v2/tailnet/{t}/keys` | ✅ |
| `GET/DELETE /api/v2/tailnet/{t}/keys/{id}` | ✅ |
| `GET /api/v2/tailnet/{t}/users`, `GET /api/v2/users/{id}` | ✅ |
| `POST /api/v2/users/{id}/delete` | ✅ |
| `GET/POST /api/v2/tailnet/{t}/acl` | ✅ |
| `POST /api/v2/tailnet/{t}/acl/validate` | ✅ (headscale ≥ 0.29) |
| `GET /api/v2/tailnet/{t}/services` and named-service reads/deletes | ✅ always empty / `404` (headscale has no Tailscale Services) |
| `/healthz`, `/metrics` | ✅ |
| Creating services, DNS, webhooks, logging, settings, posture, OAuth apps, invites, ... | `501` (see below) |

Every path in the [Tailscale API v2 spec](https://api.tailscale.com/api/v2?outputOpenapiSchema=true)
is explicitly routed, so unsupported endpoints answer `501` with a reason
rather than `404`/`405`. This build is reconciled against
`tailscale.com/client/tailscale/v2` **v2.10.1**.

## Prerequisites

- **headscale ≥ 0.29** with `policy.mode: database` in its config (required for
  ACL read/write via gRPC). 0.28 works for everything except
  `POST /acl/validate`, which needs the `CheckPolicy` RPC added in 0.29 and
  returns `501` on older servers.
- headscale gRPC accessible (insecure or TLS) from where headtotails runs

### Why headtotails exists

The Tailscale Kubernetes operator (and other Tailscale tooling) needs **two
distinct endpoints** to function:

| Plane | Tailscale SaaS | With headscale |
|---|---|---|
| **VPN control plane** — where `tailscaled` registers WireGuard peers | `https://controlplane.tailscale.com` | your headscale URL |
| **Management API** — create auth keys, list devices, manage ACLs | `https://api.tailscale.com` | headtotails |

headscale implements the VPN control plane but not the management REST API.
The Tailscale team [explicitly declined](https://github.com/tailscale/tailscale/pull/11627)
to add headscale-specific code to the operator, suggesting instead that a REST
shim handle the translation — which is exactly what headtotails does.

With Gateway API routing both services on the same hostname, the operator
can be configured with a **single URL** for both planes:

## Configuration

headtotails is configured entirely via environment variables:

| Variable | Required | Default | Description |
|---|---|---|---|
| `HEADSCALE_ADDR` | ✅ | — | headscale gRPC address, e.g. `headscale:50443` |
| `HEADSCALE_API_KEY` | ✅ | — | headscale API key (`headscale apikeys create`) |
| `OAUTH_CLIENT_ID` | ✅ | — | OAuth client ID issued to callers |
| `OAUTH_CLIENT_SECRET` | ✅ | — | OAuth client secret |
| `OAUTH_HMAC_SECRET` | ✅ | — | 32-byte secret for signing bearer tokens |
| `TAILNET_NAME` | | `-` | Tailnet/user to scope key operations; set to your dedicated operator user in production |
| `LISTEN_ADDR` | | `:8080` | HTTP listen address |
| `TLS_CERT` | | — | Path to TLS certificate (enables HTTPS) |
| `TLS_KEY` | | — | Path to TLS private key |
| `LOG_LEVEL` | | `info` | Minimum log level (`debug`, `info`, `warn`, `error`) |
| `LOG_ADD_SOURCE` | | `false` | Include source file/line in logs |
| `ENVIRONMENT` | | `production` | Environment label emitted with each log event |
| `WIF_ENABLED` | | `false` | Enable `POST /oauth/token-exchange` (workload identity federation) |
| `WIF_ISSUER_URL` | with WIF | — | OIDC issuer whose tokens are accepted, e.g. the cluster's service-account issuer |
| `WIF_CLIENT_ID` | with WIF | — | Client ID callers must present |
| `WIF_AUDIENCE` | with WIF | — | Audience the token must carry |
| `WIF_SUBJECTS` | with WIF | — | Comma-separated subjects allowed to exchange a token, e.g. `system:serviceaccount:tailscale:operator`; entries may be `path.Match` globs |

With WIF enabled, the issuer, client ID, audience and subject allowlist are all
required, and tokens must carry `exp`. Without the audience and subject checks,
any workload the issuer signs a token for (with Kubernetes, every service
account in the cluster) could exchange it for an admin token.

### Scaling / replicas

`headtotails` can be deployed with multiple replicas, but OAuth bearer tokens are
currently stored in-memory per pod. In active-active load balancing, a token
issued by one replica may be rejected by another (`401 invalid or expired token`).

For reliable operation, use one of:
- **Single replica**
- **Sticky sessions** at the ingress/load balancer, so `/oauth/token` and
  subsequent `/api/v2/...` requests land on the same pod
- **Headscale API key auth** (stateless path used by some clients)

True active-active without stickiness would require a shared token store (or a
fully stateless token validation design).

## Quickstart (Docker)

```bash
# 1. Create a headscale API key
HEADSCALE_API_KEY=$(headscale apikeys create --expiration 8760h)

# 2. Run headtotails
docker run -d \
  -e HEADSCALE_ADDR=headscale:50443 \
  -e HEADSCALE_API_KEY="$HEADSCALE_API_KEY" \
  -e OAUTH_CLIENT_ID=my-operator \
  -e OAUTH_CLIENT_SECRET=my-secret \
  -e OAUTH_HMAC_SECRET=a-32-byte-random-secret-here!!! \
  -p 8080:8080 \
  ghcr.io/alam0rt/headtotails:latest
```

> **Next step:** headtotails is now running and serving the Tailscale management
> API. To complete the setup, configure the Tailscale Kubernetes operator to use
> headtotails — see [Usage with the Tailscale Kubernetes Operator](#usage-with-the-tailscale-kubernetes-operator) below.

## Quickstart (binary)

```bash
export HEADSCALE_ADDR=127.0.0.1:50443
export HEADSCALE_API_KEY=hskey-api-...
export OAUTH_CLIENT_ID=my-operator
export OAUTH_CLIENT_SECRET=my-secret
export OAUTH_HMAC_SECRET=a-32-byte-random-secret-here!!!

./headtotails
# {"time":"...","level":"INFO","msg":"headtotails starting","addr":":8080"}
```

### Version output

```bash
./headtotails --version
# headtotails version: dev
# target tailscale api: 2.10.1
# min headscale version: 0.29.0

./headtotails version
# headtotails version: dev
# target tailscale api: 2.10.1
# min headscale version: 0.29.0
```

Release builds inject the binary version at build time and always report the
targeted Tailscale API client version (`2.10.1`) and the minimum headscale
version required for full endpoint coverage (`0.29.0`).


## Usage with the Tailscale Kubernetes Operator

The recommended deployment routes `/api/v2` and `/oauth/token` to headtotails
via a Gateway API `HTTPRoute` on the same hostname as headscale. This gives the operator
a **single URL** for both the VPN control plane and the management API.

```
https://headscale.example.com/            → headscale:8080   (VPN control plane)
https://headscale.example.com/api/v2/    → headtotails:8080 (management API)
https://headscale.example.com/oauth/token → headtotails:8080 (OAuth2 tokens)
```

### Step 1 — Deploy headtotails

Create a dedicated headscale user for the operator (do **not** reuse an
OIDC-linked user — keep operator-managed nodes isolated):

```bash
headscale users create tailscale-operator
```

Then deploy headtotails:

```bash
cp deploy/kustomize/overlays/production/secret.env.example \
   deploy/kustomize/overlays/production/secret.env
# Fill in secret.env, then:
kubectl apply -k deploy/kustomize/overlays/production
```

### Step 2 — Apply the operator wiring overlay

Create the `operator-oauth` Secret in the `tailscale` namespace. The
`client_id` and `client_secret` must match `oauth_client_id` and
`oauth_client_secret` from your `secret.env`:

```bash
kubectl create secret generic operator-oauth \
  --namespace tailscale \
  --from-literal=client_id=<OAUTH_CLIENT_ID> \
  --from-literal=client_secret=<OAUTH_CLIENT_SECRET>
```

Then apply the operator overlay (after editing placeholders in
`deploy/kustomize/operator/*.yaml`):

```bash
kubectl apply -k deploy/kustomize/operator
```

This creates:
- A `Tailnet` CR pointing `loginUrl` at your headscale instance
- A `ProxyClass` that injects `--login-server` into every proxy pod the
  operator spawns
- A headtotails-specific `HTTPRoute` that routes `/api/v2` and `/oauth/token`
  to headtotails on the headscale hostname

### Step 3 — Configure operator login server

Set the operator login server to your shared hostname:

```bash
helm upgrade --install tailscale-operator tailscale/tailscale-operator \
  --namespace tailscale --create-namespace \
  --set-string loginServer="https://headscale.example.com" \
  --set-string oauth.clientId="<OAUTH_CLIENT_ID>" \
  --set-string oauth.clientSecret="<OAUTH_CLIENT_SECRET>"
```

The operator will then `POST /oauth/token` with the credentials from the
`operator-oauth` Secret, receive an HMAC-signed bearer token from headtotails,
and use it for all subsequent `/api/v2/…` calls.

### OIDC / Keycloak interaction

If your headscale is configured with an OIDC provider (e.g. Keycloak), the two
auth flows are **completely independent**:

- **Device registration (OIDC):** human runs `tailscale up` → headscale redirects
  browser to your OIDC provider → user logs in → headscale maps identity to a
  headscale user. headtotails is **not involved**.
- **Operator (OAuth2 client credentials):** operator POSTs `client_credentials`
  to headtotails `/oauth/token` → headtotails validates inline against
  `OAUTH_CLIENT_ID`/`OAUTH_CLIENT_SECRET` → issues HMAC token. **No OIDC
  provider involved.**

See [`deploy/kustomize/operator/`](deploy/kustomize/operator/) for all manifests.

## Kubernetes deployment (Kustomize)

```bash
# 1. Deploy headtotails
cp deploy/kustomize/overlays/production/secret.env.example \
   deploy/kustomize/overlays/production/secret.env
# Edit secret.env, then:
kubectl apply -k deploy/kustomize/overlays/production

# 2. Wire the Tailscale operator (edit headscale.example.com placeholders first)
kubectl apply -k deploy/kustomize/operator
```

For a dedicated Gateway API deployment guide with examples, see
[`docs/gateway-api-deployment.md`](docs/gateway-api-deployment.md).

## Real-World Examples

The [`examples/`](examples/) directory contains tested manifests for common
use cases. These have been verified end-to-end against headscale 0.29 with the
Tailscale Kubernetes operator.

### Expose a Service onto the tailnet

```bash
kubectl create namespace demo
kubectl apply -f examples/03-expose-service.yaml
```

The operator automatically creates an auth key via headtotails, spawns a proxy
pod, and registers the device with headscale. The service becomes reachable as
`demo-whoami` on the tailnet.

### Set up an exit node

```bash
kubectl apply -f examples/06-exit-node.yaml

# Approve exit-node routes in headscale (replace ID with yours):
kubectl exec -n headscale deployment/headscale -- \
  headscale nodes approve-routes --identifier <ID> --routes "0.0.0.0/0,::/0"

# Use from any tailnet device:
tailscale set --exit-node=exit-node-connector
```

### Subnet router

```bash
kubectl apply -f examples/05-subnet-router.yaml

# Approve the subnet routes:
kubectl exec -n headscale deployment/headscale -- \
  headscale nodes approve-routes --identifier <ID> --routes "10.0.0.0/16,10.96.0.0/12"
```

> **Note:** headscale requires manual route approval via CLI. The proxy will
> advertise routes automatically, but they won't be active until approved.

> **Note:** Do **not** set `TS_EXTRA_ARGS` in your ProxyClass. Newer tailscale
> proxy images conflict with this env var. The `Tailnet` CR's `loginUrl` field
> handles login server configuration for all proxies.

Full walkthrough with verification steps: [examples](https://alam0rt.github.io/headtotails/examples.html)

## API

### OAuth token

```bash
curl -s -X POST http://localhost:8080/oauth/token \
  -d 'grant_type=client_credentials&client_id=my-operator&client_secret=my-secret'
# {"access_token":"...","token_type":"Bearer","expires_in":3600}
```

### List devices

```bash
TOKEN=<access_token>
curl -s -H "Authorization: Bearer $TOKEN" \
  http://localhost:8080/api/v2/tailnet/-/devices
```

### Create auth key

```bash
curl -s -X POST -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  http://localhost:8080/api/v2/tailnet/-/keys \
  -d '{"capabilities":{"devices":{"create":{"reusable":false,"ephemeral":true,"preauthorized":true}}},"expirySeconds":3600}'
```

### Health check

```bash
curl http://localhost:8080/healthz
# {"status":"ok"}
```

### Prometheus metrics

```bash
curl http://localhost:8080/metrics
```

For the generated custom metric reference and production monitoring notes, see [`docs/metrics.md`](docs/metrics.md).

## Development

```bash
# Enter nix dev shell (includes go, gcc, protobuf tools)
nix develop

# Build
make build

# Unit tests
make test

# Integration tests (requires Docker/Podman)
make integration-test

# Lint
make lint

# Install git hooks (runs generate + lint + unit tests on commit)
make install-hooks
```

## Testing

```
Unit tests:        go test ./internal/...           (no Docker required)
Integration tests: HEADSCALE_INTEGRATION_TEST=1 go test -v ./integration/...
```

Integration tests spin up headscale 0.29.8 via Docker/Podman automatically using `dockertest`, build and start headtotails as a subprocess, and run the full API call sequence end-to-end.

## API coverage

headtotails routes 95 endpoints: the 93 in the Tailscale API v2 spec plus its
own OAuth token and token-exchange endpoints. **21** are implemented, backed by
headscale gRPC or by headtotails' own OAuth. **5** more, the Tailscale Services
reads, answer without a backend because headscale has no services. The
remaining **69** return `501 Not Implemented` with a JSON body explaining why.

This is intentional. headtotails is a **translation layer**, not a
reimplementation of the Tailscale SaaS platform. The unimplemented
endpoints cover features that have no headscale equivalent:

- **DNS management** -- headscale configures DNS via its YAML config file, not
  a runtime API.
- **Webhooks** -- headscale has no event bus or webhook dispatch.
- **Log streaming** -- headscale logs to stdout; there is no SIEM integration.
- **Device posture / integrations** -- SaaS-only compliance features.
- **Contacts, tailnet settings** -- SaaS billing infrastructure.
- **Tailscale Services (VIP services)** -- headscale does not implement them,
  so headtotails cannot create one. Reads answer truthfully instead of `501`:
  the list is empty and a named service is `404`. That lets the operator's
  `Tailnet` resource become ready and its cleanup paths finish, while creating a
  `ProxyGroup` Ingress or Service still fails with a clear `501`.
- **User/device invites** -- headscale creates users directly.

Returning fake data for these endpoints would be worse than returning 501,
because callers would believe they configured something when nothing changed.

The implemented endpoints cover the **Tailscale Kubernetes operator flow**
(OAuth or workload identity federation, auth keys, device listing, lookup by
machine key and deletion, and the `Tailnet` resource's readiness check) and the
**Terraform provider's core needs** (device mutations, ACL management, user
management). The operator features that need Tailscale Services, `ProxyGroup`
Ingresses and Services, cannot work with headscale; see
[`docs/k8s-operator-compatibility.md`](docs/k8s-operator-compatibility.md).

For the full endpoint-by-endpoint breakdown, see [`docs/gaps.md`](docs/gaps.md).

## Architecture

```
cmd/headtotails/main.go          binary entry-point, graceful shutdown
internal/
  config/                    env-var config (envconfig)
  headscale/client.go        HeadscaleClient interface + gRPC implementation
  translate/                 headscale proto ↔ Tailscale JSON model
  api/
    router.go                chi router, middleware wiring
    auth.go                  OAuth token endpoint, bearer middleware
    wif.go                   OAuth token exchange (workload identity federation)
    devices.go               /device and /tailnet/{t}/devices handlers
    keys.go                  /tailnet/{t}/keys handlers
    services.go              /tailnet/{t}/services reads (always empty)
    users.go                 /tailnet/{t}/users handlers
    policy.go                /tailnet/{t}/acl handlers
    metrics.go               Prometheus middleware
integration/                 end-to-end tests (dockertest + subprocess)
```

## License

MIT
