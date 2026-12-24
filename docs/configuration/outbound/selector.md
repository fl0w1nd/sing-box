### Structure

```json
{
  "type": "selector",
  "tag": "select",
  
  "outbounds": [
    "proxy-a",
    "proxy-b",
    "proxy-c"
  ],
  "providers": [],
  "use_all_providers": false,
  "include": "",
  "exclude": "",
  "default": "proxy-c",
  "interrupt_exist_connections": false
}
```

!!! quote ""

    The selector can only be controlled through the [Clash API](/configuration/experimental/clash-api/) or the [sing-box API](/configuration/service/api/).

### Fields

#### outbounds

List of outbound tags to select.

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

#### default

The default outbound tag. The first outbound will be used if empty.

It can be the full tag of a provider node.

When the nodes of a provider change, the selector uses the first one available of: the manually selected outbound, `default`,
the previously selected outbound, and the first outbound.

#### interrupt_exist_connections

Interrupt existing connections when the selected outbound has changed.

Only inbound connections are affected by this setting, internal connections will always be interrupted.
