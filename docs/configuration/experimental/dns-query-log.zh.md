!!! question "仅 sing-box Extended"

# DNS 查询日志

记录 sing-box 处理的每次 DNS 查询：客户端（入站、源地址与进程）、命中的 DNS 规则、与各 DNS 服务器的交换、缓存命中、FakeIP，以及最终的应答或错误。

### 结构

```json
{
  "enabled": false,
  "path": "",
  "memory_only": false,
  "retention": "",
  "max_size": "",
  "memory_size": 0,
  "flush_interval": ""
}
```

### 字段

#### enabled

启用 DNS 查询日志。

#### path

日志文件目录。

默认使用 `dns_query_log`。

#### memory_only

只在内存中保留最近 `memory_size` 条记录，不写入文件。

#### retention

记录的保留时长。

默认使用 `24h`。

#### max_size

日志文件的总大小上限，超出时先删除最旧的记录。

默认使用 `64MB`。

#### memory_size

内存中保留的记录条数。等待写入的记录达到该数量时，会立即写入文件。

默认使用 `1000`。

#### flush_interval

写入文件的间隔。

默认使用 `30s`。

### 记录

| 方法           | 说明                               |
|--------------|----------------------------------|
| `exchange`   | 客户端的查询，来自 `hijack-dns` 与 DNS 入站，以及 [`QueryDNS`](/zh/configuration/service/api/#主动查询-dns) |
| `lookup`     | sing-box 为路由和拨号发起的解析             |
| `background` | 乐观缓存的后台刷新                        |

| 状态                     | 说明                   |
|------------------------|----------------------|
| `upstream`             | 由 DNS 服务器应答          |
| `cached`、`optimistic`  | 由缓存或乐观缓存应答           |
| `fakeip`               | 由 FakeIP 应答          |
| `rejected`             | 被 `reject` 规则拒绝      |
| `predefined`           | 由 `predefined` 规则应答  |
| `strategy`             | 域名策略排除了该查询类型，应答为空    |
| `local`                | sing-box 自行生成的其他应答   |
| `error`                | 查询失败                 |

### 访问

可以通过 [sing-box API](/zh/configuration/service/api/#扩展服务) 与命令行访问日志：

```bash
sing-box api dns-log -n 50 --search example.com
sing-box api dns-log -f --status upstream --server remote
sing-box api dns-log status
sing-box api dns-log stats --since 24h --bucket 1h
sing-box api dns-log clear
```
