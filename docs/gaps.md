## Tailscale API v2 vs. headtotails coverage

Cross-referencing the [Tailscale API v2 OpenAPI spec](https://api.tailscale.com/api/v2?outputOpenapiSchema=true)
(93 endpoints), the `tailscale.com/client/tailscale/v2` client library (v2.10.1),
and the headtotails router.

Every endpoint in the spec is explicitly registered, so an unsupported call gets
`501` with a reason rather than a `404` from the catch-all or a `405` from a
neighbouring route.

### 🟢 Implemented (backed by headscale gRPC)

| Endpoint | Method | Client method | headscale gRPC |
|---|---|---|---|
| `/oauth/token` | POST | `tailscale.OAuth` auth flow | HMAC token (headtotails-native) |
| `/tailnet/{t}/keys` | GET | `Keys().List()` | `ListPreAuthKeys` |
| `/tailnet/{t}/keys` | POST | `Keys().Create()` | `CreatePreAuthKey` |
| `/tailnet/{t}/keys/{id}` | GET | `Keys().Get()` | `ListPreAuthKeys` (filter) |
| `/tailnet/{t}/keys/{id}` | DELETE | `Keys().Delete()` | `DeletePreAuthKey` |
| `/tailnet/{t}/devices` | GET | `Devices().List()` | `ListNodes` |
| `/device/{id}` | GET | `Devices().Get()` | `GetNode` |
| `/device/{id}` | DELETE | `Devices().Delete()` | `DeleteNode` |
| `/device/{id}/authorized` | POST | `Devices().SetAuthorized()` | `RegisterNode` |
| `/device/{id}/expire` | POST | — | `ExpireNode` |
| `/device/{id}/name` | POST | `Devices().SetName()` | `RenameNode` |
| `/device/{id}/tags` | POST | `Devices().SetTags()` | `SetTags` |
| `/device/{id}/routes` | GET | `Devices().SubnetRoutes()` | `GetNode` (route fields) |
| `/device/{id}/routes` | POST | `Devices().SetSubnetRoutes()` | `SetApprovedRoutes` |
| `/tailnet/{t}/users` | GET | `Users().List()` | `ListUsers` |
| `/users/{id}` | GET | `Users().Get()` | `ListUsers` (filter) |
| `/users/{id}/delete` | POST | — | `DeleteUser` |
| `/tailnet/{t}/acl` | GET | `PolicyFile().Get()` / `.Raw()` | `GetPolicy` |
| `/tailnet/{t}/acl` | POST | `PolicyFile().Set()` | `SetPolicy` |
| `/tailnet/{t}/acl/validate` | POST | `PolicyFile().Validate()` | `CheckPolicy` (headscale ≥ 0.29) |

**20 endpoints implemented**, all backed by headscale v0.29 gRPC calls.

### 🟡 501 Not Implemented — no headscale gRPC backing

All of the following endpoints are registered in the router and return `501 Not Implemented` with a JSON error body explaining why. headscale does not expose equivalent functionality via gRPC, so headtotails cannot translate these requests.

#### Device mutations (SaaS-only)

| Endpoint | Method | Client method | Reason |
|---|---|---|---|
| `/device/{id}/ip` | POST | `Devices().SetIPv4Address()` | Tailscale SaaS IP assignment; headscale assigns IPs at registration |
| `/device/{id}/key` | POST | `Devices().SetKey()` | SaaS key expiry management; no headscale gRPC equivalent |
| `/device/{id}/attributes` | GET | `Devices().GetPostureAttributes()` | Device posture is a SaaS-only feature |
| `/device/{id}/attributes/{key}` | POST | `Devices().SetPostureAttribute()` | Device posture is a SaaS-only feature |
| `/device/{id}/attributes/{key}` | DELETE | `Devices().DeletePostureAttribute()` | Device posture is a SaaS-only feature |
| `/device/{id}/device-invites` | GET/POST | — | SaaS invite flow; headscale has no invite concept |
| `/tailnet/{t}/device-attributes` | PATCH | — | Bulk posture attribute update; SaaS-only |

#### DNS (8 endpoints)

| Endpoint | Method | Client method | Reason |
|---|---|---|---|
| `/tailnet/{t}/dns/nameservers` | GET/POST | `DNS().Nameservers()` / `SetNameservers()` | headscale manages DNS via config file, not a runtime API |
| `/tailnet/{t}/dns/preferences` | GET/POST | `DNS().Preferences()` / `SetPreferences()` | Same |
| `/tailnet/{t}/dns/searchpaths` | GET/POST | `DNS().SearchPaths()` / `SetSearchPaths()` | Same |
| `/tailnet/{t}/dns/configuration` | GET/POST | — | Same |
| `/tailnet/{t}/dns/split-dns` | GET/PATCH/PUT | `DNS().SplitDNS()` / `UpdateSplitDNS()` | Same |

#### Keys — OAuth client & federated identity (SaaS-only key types)

| Endpoint | Method | Client method | Reason |
|---|---|---|---|
| `/tailnet/{t}/keys/{id}` | PUT | `Keys().SetOAuthClient()` / `SetFederatedIdentity()` | OAuth client and federated identity keys are SaaS concepts |

#### ACL sub-endpoints

| Endpoint | Method | Client method | Reason |
|---|---|---|---|
| `/tailnet/{t}/acl/preview` | POST | — | SaaS policy preview feature |

`/acl/validate` is implemented (see above). A body containing a list of ACL
*tests* rather than a policy document still returns `501` — headscale has no ACL
test runner.

#### Users (SaaS-only actions)

| Endpoint | Method | Client method | Reason |
|---|---|---|---|
| `/users/{id}/approve` | POST | — | SaaS user approval workflow |
| `/users/{id}/suspend` | POST | — | SaaS user suspension |
| `/users/{id}/restore` | POST | — | SaaS user restoration |
| `/users/{id}/role` | POST | — | SaaS role management |

#### Webhooks (SaaS event delivery infrastructure)

| Endpoint | Method | Client method | Reason |
|---|---|---|---|
| `/tailnet/{t}/webhooks` | GET/POST | `Webhooks().List()` / `Create()` | headscale has no event bus or webhook dispatch |
| `/webhooks/{id}` | GET/PATCH/DELETE | `Webhooks().Get()` / `Update()` / `Delete()` | Same |
| `/webhooks/{id}/rotate` | POST | `Webhooks().RotateSecret()` | Same |
| `/webhooks/{id}/test` | POST | `Webhooks().Test()` | Same |

Note that individual webhook endpoints are addressed at the API root, not under
`/tailnet/{t}`.

#### Logging (SaaS log streaming)

| Endpoint | Method | Client method | Reason |
|---|---|---|---|
| `/tailnet/{t}/logging/configuration` | GET | `Logging().*` | SaaS log streaming to third-party SIEM; headscale logs to stdout |
| `/tailnet/{t}/logging/network` | GET | `Logging().*` | Same |
| `/tailnet/{t}/logging/{type}/stream` | GET/PUT/DELETE | `Logging().LogstreamConfiguration()` etc. | Same |
| `/tailnet/{t}/logging/{type}/stream/status` | GET | — | Same |
| `/tailnet/{t}/aws-external-id` | POST | `Logging().CreateOrGetAwsExternalId()` | AWS S3 log streaming setup |
| `/tailnet/{t}/aws-external-id/{id}/validate-aws-trust-policy` | POST | `Logging().ValidateAWSTrustPolicy()` | Same |

#### Contacts (SaaS billing/security)

| Endpoint | Method | Client method | Reason |
|---|---|---|---|
| `/tailnet/{t}/contacts` | GET | `Contacts().Get()` | Billing/security contacts are a SaaS concept |
| `/tailnet/{t}/contacts/{type}` | PATCH | `Contacts().Update()` | Same |
| `/tailnet/{t}/contacts/{type}/resend-verification-email` | POST | — | Same |

#### User invites (SaaS invite flow)

| Endpoint | Method | Client method | Reason |
|---|---|---|---|
| `/tailnet/{t}/user-invites` | GET/POST | — | headscale creates users directly; no invite concept |
| `/user-invites/{id}` | GET/DELETE | — | Same |
| `/user-invites/{id}/resend` | POST | — | Same |
| `/device-invites/{id}` | GET/DELETE | — | Same |
| `/device-invites/{id}/resend` | POST | — | Same |
| `/device-invites/-/accept` | POST | — | Same |

#### Device posture integrations (SaaS third-party integrations)

| Endpoint | Method | Client method | Reason |
|---|---|---|---|
| `/tailnet/{t}/posture/integrations` | GET/POST | `DevicePosture().ListIntegrations()` / `CreateIntegration()` | No headscale concept |
| `/posture/integrations/{id}` | GET/PATCH/DELETE | `DevicePosture().GetIntegration()` etc. | Same |

#### Services (SaaS networking feature)

Renamed from "VIP services" in the v2.10.0 client. The client still calls the
legacy `/tailnet/{t}/vip-services` paths, so headtotails registers those as
aliases alongside the spec's `/tailnet/{t}/services`.

| Endpoint | Method | Client method | Reason |
|---|---|---|---|
| `/tailnet/{t}/services` | GET | `Services().List()` | Services are a Tailscale SaaS feature |
| `/tailnet/{t}/services/{name}` | GET/PUT/DELETE | `Services().Get()` / `CreateOrUpdate()` / `Delete()` | Same |
| `/tailnet/{t}/services/{name}/devices` | GET | — | Same |
| `/tailnet/{t}/services/{name}/device/{id}/approved` | GET/POST | — | Same |
| `/tailnet/{t}/vip-services`, `/tailnet/{t}/vip-services/{name}` | GET/PUT/DELETE | as above (deprecated aliases) | Same |

#### OAuth apps (SaaS credential management)

| Endpoint | Method | Client method | Reason |
|---|---|---|---|
| `/tailnet/{t}/oauth-apps` | GET/POST | — | headtotails issues its own client credentials |
| `/tailnet/{t}/oauth-apps/{appId}` | GET/PUT/DELETE | — | Same |

#### Tailnet lifecycle (SaaS multi-tenancy)

| Endpoint | Method | Client method | Reason |
|---|---|---|---|
| `/tailnet/{t}` | DELETE | — | A headscale server *is* a single tailnet |
| `/organizations/{org}/tailnets` | GET/POST | — | Same |

#### Tailnet settings (SaaS infrastructure)

| Endpoint | Method | Client method | Reason |
|---|---|---|---|
| `/tailnet/{t}/settings` | GET/PATCH | `TailnetSettings().Get()` / `Update()` | Auto-updates, billing, HTTPS certs, regional routing |

---

### Summary

| Category | Total | Implemented | 501 Stub | Reason |
|---|---|---|---|---|
| **OAuth token issuance** | 1 | 1 | 0 | headtotails-native (not in the Tailscale spec) |
| **Devices** | 11 | 9 | 2 | list/get/delete/authorize/expire/name/tags/routes implemented; `ip`/`key` are SaaS-only |
| **Auth keys** | 5 | 4 | 1 | OAuth client / federated identity keys are SaaS-only |
| **Users** | 7 | 3 | 4 | list/get/delete implemented; approve/suspend/restore/role are SaaS |
| **ACL** | 4 | 3 | 1 | get/set/validate implemented; preview has no gRPC backing |
| **DNS** | 11 | 0 | 11 | headscale uses a config file, not a runtime API |
| **Logging** | 8 | 0 | 8 | SaaS log streaming (incl. AWS external ID setup) |
| **Services** | 7 | 0 | 7 | SaaS networking feature |
| **Webhooks** | 7 | 0 | 7 | No event bus in headscale |
| **Device invites** | 6 | 0 | 6 | SaaS invite flow |
| **User invites** | 5 | 0 | 5 | SaaS invite flow |
| **Posture integrations** | 5 | 0 | 5 | SaaS third-party integrations |
| **OAuth apps** | 5 | 0 | 5 | headtotails issues its own client credentials |
| **Device posture** | 4 | 0 | 4 | SaaS-only |
| **Contacts** | 3 | 0 | 3 | SaaS billing/security |
| **Tailnet lifecycle** | 3 | 0 | 3 | A headscale server is a single tailnet |
| **Tailnet settings** | 2 | 0 | 2 | SaaS infrastructure |
| **Totals** | **94** | **20** | **74** | 93 spec endpoints + `/oauth/token` |

The router additionally registers 4 deprecated `vip-services` aliases, which the
official Go client still calls, and a catch-all so any endpoint Tailscale adds in
future returns `501` rather than `404`.

The **20 implemented endpoints cover the full Tailscale Kubernetes operator flow**
(OAuth, auth keys, device listing) plus the Terraform provider's needs (device
mutations, ACL management and validation, user management). The remaining 74 are
SaaS-only features with no headscale gRPC equivalent.
