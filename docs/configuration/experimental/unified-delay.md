!!! question "sing-box Extended only"

# Unified Delay

### Structure

```json
{
  "enabled": false
}
```

### Fields

#### enabled

Send a second request over the established connection in every URL test and report its time, so that the result leaves out handshakes.

If the second request fails, the result of the first one is used.

Applies to [URLTest](/configuration/outbound/urltest/) groups and to tests started through the APIs.
