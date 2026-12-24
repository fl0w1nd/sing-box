### 结构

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

    选择器目前只能通过 [Clash API](/zh/configuration/experimental/clash-api/) 或 [sing-box API](/zh/configuration/service/api/) 来控制。

### 字段

#### outbounds

用于选择的出站标签列表。

除非设置了 `providers` 或 `use_all_providers`，否则必填。

#### providers

!!! question "仅 sing-box Extended"

[出站提供者](/zh/configuration/provider/)标签列表，其节点会加入该组。

节点排在 `outbounds` 之后，并在运行时随提供者更新。

#### use_all_providers

!!! question "仅 sing-box Extended"

使用全部出站提供者的节点。启用时忽略 `providers`。

#### include

!!! question "仅 sing-box Extended"

正则表达式。只使用完整标签匹配的提供者节点。

提供者节点的完整标签默认为 `<提供者标签>/<节点名>`。不过滤 `outbounds`。

#### exclude

!!! question "仅 sing-box Extended"

正则表达式。排除完整标签匹配的提供者节点，优先于 `include`。

#### default

默认的出站标签。默认使用第一个出站。

可以是提供者节点的完整标签。

提供者的节点变化后，依次使用第一个可用的：手动选择的出站、`default`、之前选中的出站、第一个出站。

#### interrupt_exist_connections

当选定的出站发生更改时，中断现有连接。

仅入站连接受此设置影响，内部连接将始终被中断。