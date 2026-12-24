!!! question "sing-box Extended only"

# DNS Query Log

Records every DNS query sing-box handles: the client (inbound, source address and process), the matched DNS rules,
each exchange with a DNS server, cache hits, FakeIP, and the final answer or error.

### Structure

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

### Fields

#### enabled

Enable the DNS query log.

#### path

Directory of the log files.

`dns_query_log` will be used if empty.

#### memory_only

Keep only the latest `memory_size` entries in memory and write no files.

#### retention

How long entries are kept.

`24h` is used by default.

#### max_size

Maximum total size of the log files. The oldest entries are removed first.

`64MB` is used by default.

#### memory_size

Number of entries kept in memory. Entries are also written to the files as soon as this many are waiting.

`1000` is used by default.

#### flush_interval

Interval for writing entries to the files.

`30s` is used by default.

### Entries

| Method       | Description                                             |
|--------------|---------------------------------------------------------|
| `exchange`   | Queries of clients, from `hijack-dns` and DNS inbounds, and of [`QueryDNS`](/configuration/service/api/#query-dns) |
| `lookup`     | Lookups sing-box makes for routing and dialing          |
| `background` | Background refreshes of the optimistic cache            |

| Status                 | Description                                                        |
|------------------------|--------------------------------------------------------------------|
| `upstream`             | Answered by a DNS server                                           |
| `cached`, `optimistic` | Answered from the cache or the optimistic cache                    |
| `fakeip`               | Answered by FakeIP                                                 |
| `rejected`             | Rejected by a `reject` rule                                        |
| `predefined`           | Answered by a `predefined` rule                                    |
| `strategy`             | Empty answer, as the domain strategy excludes the query type       |
| `local`                | Any other answer made by sing-box itself                           |
| `error`                | Failed                                                             |

### Access

The log is available through the [sing-box API](/configuration/service/api/#extended-service) and the command line:

```bash
sing-box api dns-log -n 50 --search example.com
sing-box api dns-log -f --status upstream --server remote
sing-box api dns-log status
sing-box api dns-log stats --since 24h --bucket 1h
sing-box api dns-log clear
```
