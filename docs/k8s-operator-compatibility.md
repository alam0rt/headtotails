# Tailscale Kubernetes operator vs `headtotails` compatibility

Checked against the operator in `tailscale/tailscale` **v1.106.7**
(`cmd/k8s-operator`, `k8s-operator/`), which uses
`tailscale.com/client/tailscale/v2` **v2.10.1**, with headscale **v0.29.8**.

## Summary

Everything the operator does through the Tailscale API works, except the
features built on Tailscale Services, which headscale does not implement:
`ProxyGroup`-backed Ingresses and Services (`tailscale.com/proxy-group`) and the
HA API server proxy. Those fail with a clear `501` from headtotails rather than
appearing to work.

## What the operator calls

| Operator flow | API calls | `headtotails` |
|---|---|---|
| Authenticate with a client secret | `POST /api/v2/oauth/token` (client credentials, Basic auth first, then form) | Supported. Basic credentials are accepted form-encoded, as RFC 6749 §2.3.1 and the Go oauth2 library do them |
| Authenticate with workload identity federation | `POST /api/v2/oauth/token-exchange` (`client_id`, `jwt`; no `grant_type`) | Supported when `WIF_ENABLED=true`; see [WIF](#workload-identity-federation) |
| Mint auth keys for proxies | `POST /api/v2/tailnet/-/keys` | Supported (headscale pre-auth keys) |
| `Tailnet` resource readiness check | `GET devices`, `GET keys`, `GET vip-services` | Supported. The services list is always empty |
| Delete a proxy's device | `DELETE /api/v2/device/{nodeId}` | Supported; unknown or non-numeric IDs are `404`, which the operator treats as already deleted |
| Find and delete a device whose proxy died before recording its ID | `GET devices?machineKey=mkey:…`, then `DELETE /device/{nodeId}` | Supported: devices carry `machineKey` and `nodeId`, and the list honours the filter |
| `Recorder` status | `GET /api/v2/device/{nodeId}` (hostname, addresses) | Supported |
| `ProxyGroup` Ingress / Service, HA API server proxy | `PUT /tailnet/-/vip-services/{name}`, plus get/delete | Create is `501` (headscale has no Tailscale Services). Get and delete are `404`, so cleanup finishes |

## Tailscale Services

headscale does not implement Tailscale Services (formerly VIP services). It
cannot allocate a service VIP, advertise it to peers, or grant a node the
service-host capability. So headtotails never creates a service. It answers the
read side truthfully: the list is empty and any named service is `404`. Before
this, every services call returned `501`, which kept every `Tailnet` resource at
`InvalidOAuth` ("failed to list tailscale services") even though its
credentials were fine.

## Workload identity federation

With `WIF_ENABLED=true`, the operator can authenticate with a projected service
account token instead of a client secret. headtotails checks the token's
signature against the issuer's JWKS, its `iss`, `aud`, `exp`, and that its `sub`
is in `WIF_SUBJECTS`. All of `WIF_ISSUER_URL`, `WIF_CLIENT_ID`, `WIF_AUDIENCE`
and `WIF_SUBJECTS` are required, because otherwise any service account in the
cluster could trade its token for an admin token.

To use it, headtotails must reach the issuer's discovery document and JWKS
(for a Kubernetes issuer, that means allowing anonymous access to the service
account issuer discovery endpoints), and the operator must be given a client ID
and the projected token at `/var/run/secrets/tailscale/serviceaccount/token`.

## Other notes

| Area | Note |
|---|---|
| Operator base URL | Set `OPERATOR_LOGIN_SERVER` to the headscale URL; route `/api/v2/*` and `/oauth/*` on it to headtotails |
| Proxy login server | Proxies follow the `Tailnet` resource's `loginUrl` or the operator's login server |
| Replicas | OAuth tokens live in memory per pod: run one replica or use sticky sessions |
