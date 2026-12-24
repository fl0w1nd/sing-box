### Structure

```json
{
  "type": "urltest",
  "tag": "auto",
  
  "outbounds": [
    "proxy-a",
    "proxy-b",
    "proxy-c"
  ],
  "providers": [],
  "use_all_providers": false,
  "include": "",
  "exclude": "",
  "url": "",
  "interval": "",
  "tolerance": 0,
  "idle_timeout": "",
  "interrupt_exist_connections": false
}
```

### Fields

#### outbounds

List of outbound tags to test.

Required unless `providers` or `use_all_providers` is set.

#### providers

!!! question "sing-box Extended only"

List of [outbound provider](/configuration/provider/) tags whose nodes are added to the group.

The nodes follow `outbounds`, and are updated at runtime with the provider.

#### use_all_providers

!!! question "sing-box Extended only"

Use the nodes of every outbound provider. `providers` is ignored if enabled.

#### include

!!! question "sing-box Extended only"

Regular expression. Only provider nodes whose full tag matches are used.

The full tag of a provider node is `<provider tag>/<node name>` by default. `outbounds` is not filtered.

#### exclude

!!! question "sing-box Extended only"

Regular expression. Provider nodes whose full tag matches are left out. Takes precedence over `include`.

#### url

The URL to test. `https://www.gstatic.com/generate_204` will be used if empty.

#### interval

The test interval. `3m` will be used if empty.

#### tolerance

The test tolerance in milliseconds. `50` will be used if empty.

#### idle_timeout

The idle timeout. `30m` will be used if empty.

#### interrupt_exist_connections

Interrupt existing connections when the selected outbound has changed.

Only inbound connections are affected by this setting, internal connections will always be interrupted.
