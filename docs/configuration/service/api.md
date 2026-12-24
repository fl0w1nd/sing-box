---
icon: material/new-box
---

!!! question "Since sing-box 1.14.0"

# sing-box API

The sing-box API service is a gRPC server for observing and controlling the running sing-box instance.

It can be accessed by the [sing-box graphical clients](/clients/) for iOS, macOS, and
Android (via the Remote Control feature), or the
[sing-box dashboard](https://github.com/SagerNet/sing-box-dashboard).

The server also accepts [gRPC-Web](https://github.com/grpc/grpc/blob/master/doc/PROTOCOL-WEB.md) requests.

### Structure

```json
{
  "type": "api",
  
  ... // Listen Fields
  
  "secret": "",
  "access_control_allow_origin": [],
  "access_control_allow_private_network": false,
  "dashboard": {
    "enabled": true,
    "path": "",
    "download_url": "",
    "http_client": "", // or {}
    "update_interval": ""
  },
  "tls": {}
}
```

### Listen Fields

See [Listen Fields](/configuration/shared/listen/) for details.

### Fields

#### secret

Secret for the API.

Clients authenticate with the standard `authorization: Bearer <secret>` gRPC metadata header.

If empty, authentication is disabled.

#### access_control_allow_origin

CORS allowed origins, `*` will be used if empty.

#### access_control_allow_private_network

Allow access from private network.

#### dashboard

Web dashboard downloaded and served over the API listener at `/dashboard/`; other browser
requests are redirected to it.

!!! info ""

    The object can be replaced with a boolean value (equivalent to `{ "enabled": <bool> }`),
    or with a string path (equivalent to `{ "enabled": true, "path": "<string>" }`).

##### enabled

Enable the dashboard.

##### path

Directory the dashboard files are stored in.

`dashboard` in the working directory will be used by default.

If the directory contains files not downloaded by sing-box, they are served as-is.

##### download_url

Download URL of the dashboard archive (zip).

`https://github.com/fl0w1nd/sing-box-dashboard/archive/refs/heads/gh-pages.zip` will be used by default.

##### http_client

HTTP client used to download the dashboard.

See [HTTP Client Fields](/configuration/shared/http-client/) for details.

##### update_interval

Update interval of the dashboard.

`1d` will be used by default.

#### tls

TLS configuration, see [TLS](/configuration/shared/tls/#inbound).

### Extended Service

!!! question "sing-box Extended only"

Besides `daemon.StartedService`, the server provides the gRPC service `daemon.ExtendedService` on the same port, with the same authentication.

`GetCapabilities` returns the capabilities of the running instance and their versions. Check it before calling the other methods.

| Capability | Methods | Description |
|---|---|---|
| `outbound_provider` | `SubscribeOutboundProviders` | Status of the [outbound providers](/configuration/provider/): update time, errors, traffic, expiry, and nodes with their delays |
|  | `UpdateOutboundProvider` | Update a provider now. Returns `ABORTED` if it is already updating |
| `dns_query_log` | `GetDNSQueryLogStatus` | Whether the [DNS query log](/configuration/experimental/dns-query-log/) is enabled, its location and size |
|  | `QueryDNSQueryLog` | Query entries by filter and page, newest first. 100 entries per page by default, 1000 at most |
|  | `SubscribeDNSQueryLog` | Receive new entries |
|  | `GetDNSQueryLogStats` | Statistics by status, time, domain, client and server |
|  | `ClearDNSQueryLog` | Clear the log |
| `dns_query` | `QueryDNS` | Make a DNS query and return the answer and how it was made, without the DNS query log enabled |
| `dns_cache` | `ClearDNSCache` | Clear the DNS cache |
| `tailscale_force_relay` | `SetTailscaleForceRelay`, `SubscribeTailscaleForceRelayStatus` | Switch and observe the Tailscale force relay |

The `dns_query_log` capability means that the instance supports the log. Use `GetDNSQueryLogStatus` to tell whether it is enabled.

#### Query DNS

`QueryDNS` queries `domain` with the current DNS configuration, rules and cache, and returns an entry like those of the [DNS query log](/configuration/experimental/dns-query-log/#entries). `queryType` is a type name such as `AAAA` or `HTTPS`. `A` is used by default.

The query has no inbound, source address, user or process, so rules with these conditions may answer the queries of clients differently. Like any other query, it is cached, allocates FakeIP addresses and updates the reverse mapping.

With the DNS query log enabled, the entry is also written to the log, with the same `id`. Otherwise it is not written, and `id` is `0`.

| Case | Result |
|---|---|
| `NXDOMAIN`, `SERVFAIL`, rejected by a rule, timeout or error of a DNS server | An entry |
| Invalid domain or type | `INVALID_ARGUMENT` |
| sing-box is not running | `UNAVAILABLE` |
| Canceled by the caller, or past its deadline | `CANCELLED`, `DEADLINE_EXCEEDED` |

#### Clear DNS cache

Clears the memory and optimistic cache, the DNS cache in the cache file, the system DNS cache and the reverse mapping, like `/cache/dns/flush` of the Clash API.

Also available as a command:

```bash
sing-box api dns-cache clear
```

#### Tailscale force relay

When enabled, all [Tailscale endpoints](/configuration/endpoint/tailscale/) reach their peers only through DERP relays.

It applies to the whole process, has no configuration field, and is kept in the [cache file](/configuration/experimental/cache-file/). Without a cache file, it lasts until sing-box stops.
