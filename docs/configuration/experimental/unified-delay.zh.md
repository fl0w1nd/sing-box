!!! question "仅 sing-box Extended"

# 统一延迟

### 结构

```json
{
  "enabled": false
}
```

### 字段

#### enabled

每次测速在已建立的连接上再发送一次请求，以第二次的耗时为结果，不含握手时间。

第二次请求失败时，使用第一次的结果。

适用于 [URLTest](/zh/configuration/outbound/urltest/) 组与通过 API 发起的测速。
