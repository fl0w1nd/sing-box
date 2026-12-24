---
icon: material/new-box
---

!!! question "自 sing-box 1.14.0 起"

# sing-box API

sing-box API 服务是用于观察与控制正在运行的 sing-box 实例的 gRPC 服务器。

它可以由 iOS、macOS 和 Android 上的 [sing-box 图形客户端](/zh/clients/)（通过 Remote Control 功能）或 [sing-box dashboard](https://github.com/SagerNet/sing-box-dashboard) 访问。

服务器同时接受 [gRPC-Web](https://github.com/grpc/grpc/blob/master/doc/PROTOCOL-WEB.md) 请求。

### 结构

```json
{
  "type": "api",
  
  ... // 监听字段
  
  "secret": "",
  "access_control_allow_origin": [],
  "access_control_allow_private_network": false,
  "dashboard": {
    "enabled": true,
    "path": "",
    "download_url": "",
    "http_client": "", // 或 {}
    "update_interval": ""
  },
  "tls": {}
}
```

### 监听字段

参阅 [监听字段](/zh/configuration/shared/listen/)。

### 字段

#### secret

API 密钥。

客户端通过标准的 `authorization: Bearer <secret>` gRPC metadata 头认证。

默认无需认证。

#### access_control_allow_origin

允许的 CORS 来源,默认使用 `*`。

#### access_control_allow_private_network

允许从私有网络访问。

#### dashboard

下载并通过 API 监听器在 `/dashboard/` 提供的 Web 仪表板；其他浏览器请求将被重定向到该路径。

!!! info ""

    该对象可以替换为布尔值（等同于 `{ "enabled": <bool> }`），
    或字符串路径（等同于 `{ "enabled": true, "path": "<string>" }`）。

##### enabled

启用仪表板。

##### path

存放仪表板文件的目录。

默认使用工作目录下的 `dashboard`。

如果目录中包含非 sing-box 下载的文件，将按原样提供。

##### download_url

仪表板压缩包（zip）的下载 URL。

默认使用 `https://github.com/fl0w1nd/sing-box-dashboard/archive/refs/heads/gh-pages.zip`。

##### http_client

用于下载仪表板的 HTTP 客户端。

参阅 [HTTP 客户端字段](/zh/configuration/shared/http-client/)。

##### update_interval

仪表板的更新间隔。

默认使用 `1d`。

#### tls

TLS 配置,参阅 [TLS](/zh/configuration/shared/tls/#inbound)。

### 扩展服务

!!! question "仅 sing-box Extended"

除 `daemon.StartedService` 外，服务器在同一端口上提供 gRPC 服务 `daemon.ExtendedService`，认证方式相同。

`GetCapabilities` 返回运行中的实例支持的能力与版本，调用其他方法前应先据此判断。

| 能力 | 方法 | 说明 |
|---|---|---|
| `outbound_provider` | `SubscribeOutboundProviders` | [出站提供者](/zh/configuration/provider/)的状态：更新时间、错误、流量、到期时间、节点与延迟 |
|  | `UpdateOutboundProvider` | 立即更新一个提供者；已在更新时返回 `ABORTED` |
| `dns_query_log` | `GetDNSQueryLogStatus` | [DNS 查询日志](/zh/configuration/experimental/dns-query-log/)是否启用、保存位置与大小 |
|  | `QueryDNSQueryLog` | 按条件分页查询，新的在前；每页默认 100 条，最多 1000 条 |
|  | `SubscribeDNSQueryLog` | 接收新记录 |
|  | `GetDNSQueryLogStats` | 按状态、时间、域名、客户端与服务器统计 |
|  | `ClearDNSQueryLog` | 清空日志 |
| `dns_query` | `QueryDNS` | 主动查询 DNS，返回应答与查询过程，不需要启用 DNS 查询日志 |
| `dns_cache` | `ClearDNSCache` | 清除 DNS 缓存 |
| `tailscale_force_relay` | `SetTailscaleForceRelay`、`SubscribeTailscaleForceRelayStatus` | 切换与观察 Tailscale 强制中继 |

能力 `dns_query_log` 表示实例支持该日志，是否已启用以 `GetDNSQueryLogStatus` 为准。

#### 主动查询 DNS

`QueryDNS` 用当前的 DNS 配置、规则与缓存查询 `domain`，返回一条 [DNS 查询日志](/zh/configuration/experimental/dns-query-log/#记录)格式的记录。`queryType` 是 `AAAA`、`HTTPS` 等类型名，默认使用 `A`。

查询不带入站、来源地址、用户与进程，因此依赖这些条件的规则，结果可能与客户端的真实查询不同。它与真实查询一样会写入缓存、分配 FakeIP 地址并更新反向映射。

启用 DNS 查询日志时，记录同时写入日志，`id` 相同；未启用时不写入，`id` 为 `0`。

| 情况 | 结果 |
|---|---|
| `NXDOMAIN`、`SERVFAIL`、规则拒绝、DNS 服务器超时或出错 | 返回记录 |
| 域名或类型无效 | `INVALID_ARGUMENT` |
| sing-box 未运行 | `UNAVAILABLE` |
| 调用方取消或超过其期限 | `CANCELLED`、`DEADLINE_EXCEEDED` |

#### 清除 DNS 缓存

清除内存缓存与乐观缓存、缓存文件中的 DNS 缓存、系统 DNS 缓存与反向映射，与 Clash API 的 `/cache/dns/flush` 相同。

也可以使用命令：

```bash
sing-box api dns-cache clear
```

#### Tailscale 强制中继

启用后，所有 [Tailscale 端点](/zh/configuration/endpoint/tailscale/)只通过 DERP 中继连接其他节点。

它对整个进程生效，没有对应的配置字段，状态保存在[缓存文件](/zh/configuration/experimental/cache-file/)中。没有缓存文件时，有效期到 sing-box 停止为止。
