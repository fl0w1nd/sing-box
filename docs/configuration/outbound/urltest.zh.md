### 结构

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
  "tolerance": 50,
  "idle_timeout": "",
  "interrupt_exist_connections": false
}
```

### 字段

#### outbounds

用于测试的出站标签列表。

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

#### url

用于测试的链接。默认使用 `https://www.gstatic.com/generate_204`。

#### interval

测试间隔。 默认使用 `3m`。

#### tolerance

以毫秒为单位的测试容差。 默认使用 `50`。

#### idle_timeout

空闲超时。默认使用 `30m`。

#### interrupt_exist_connections

当选定的出站发生更改时，中断现有连接。

仅入站连接受此设置影响，内部连接将始终被中断。