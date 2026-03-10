# cluster-mcp-tool-rate-limit WASM Plugin

用于 Higress 网关的 MCP 限流插件，按 `tools/call.params.name` 提取 tool 名，并通过 Redis 在多实例网关之间实现一致限流。

## 功能特性

- 仅对 MCP `tools/call` 请求生效
- 从请求体 JSON-RPC 中提取 `params.name`
- 支持三类规则：按 `tool`、按 `header`、按 `header + tool`
- 基于 Redis 实现 cluster 级 fixed-window 限流
- `tool` 支持精确匹配、`*` 兜底和 `regexp:` 正则匹配
- 可选返回 `X-RateLimit-Limit`、`X-RateLimit-Remaining` 和 `X-RateLimit-Reset`

## 编译

```bash
cd wasm-plugins/cluster-mcp-tool-rate-limit
go mod tidy
GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o main.wasm ./
```

## 测试

### 单元测试

运行所有单元测试：

```bash
go test ./...
```

查看测试覆盖率：

```bash
go test -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```

当前测试覆盖率：

| 包 | 覆盖率 | 说明 |
|----|-------|------|
| main | 83.9% | 核心逻辑完整覆盖 |
| config | 81.0% | 配置解析完整覆盖 |
| util | 100% | 全部覆盖 |
| **总计** | **83.4%** | 关键路径 100% 覆盖 |

### 性能测试

运行性能基准测试：

```bash
go test -bench=. -benchmem ./util ./config
```

性能测试结果（Apple M3）：

| 函数 | 性能 | 内存分配 |
|------|------|---------|
| `MatchesTool_Exact` | 2.55 ns/op | **0 allocs** |
| `MatchesTool_All` | 1.85 ns/op | **0 allocs** |
| `MatchesTool_Regexp` | 103.7 ns/op | **0 allocs** |
| `PathWithoutQuery` | 14.34 ns/op | **0 allocs** |
| `ParseRule_ByTool` | 296.5 ns/op | 1 alloc |
| `ReconvertHeaders` | 564.2 ns/op | 7 allocs |

## 本地集成测试

这个目录已经带了一套最小可运行的本地联调环境：`Envoy + Redis + httpbin`。

### 一键验证

```bash
cd wasm-plugins/cluster-mcp-tool-rate-limit
chmod +x test-local.sh
./test-local.sh
```

脚本会依次执行：

- `go test ./...`
- 编译 `main.wasm`
- 启动本地 `docker compose`
- 连续发送 3 次 `tools/call`
- 打印 Redis 里的限流 key

默认本地配置里 `x-obot-user + get_weather` 的阈值是 `2 qps`，所以预期：

- 第 1、2 次请求通过
- 第 3 次请求返回 `429`

### 手动联调

```bash
cd wasm-plugins/cluster-mcp-tool-rate-limit
go test ./...
GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o main.wasm ./
docker compose up -d
```

发起 MCP 请求：

```bash
curl -i http://127.0.0.1:10000/anything/mcp-server \
  -H 'content-type: application/json' \
  -H 'x-obot-user: demo-user' \
  -d '{
    "jsonrpc":"2.0",
    "id":1,
    "method":"tools/call",
    "params":{
      "name":"get_weather",
      "arguments":{"location":"Hangzhou"}
    }
  }'
```

本地 `envoy.yaml` 里为了让上游 `httpbin` 返回 `200`，测试路径默认写成了 `/anything/mcp-server`；插件实际匹配的也是这个前缀。

```bash
docker compose exec redis redis-cli KEYS 'higress-cluster-mcp-tool-rate-limit:*'
```

查看 Envoy 日志：

```bash
docker compose logs -f envoy
```

停止环境：

```bash
docker compose down
```

## 配置说明

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `rule_name` | string | 是 | 限流规则名称，用于拼接 Redis key |
| `match_path` | string | 否 | 仅匹配此前缀路径的请求，例如 `/mcp-server` |
| `rules` | array | 是 | 限流规则列表，按配置顺序匹配第一条命中规则 |
| `show_limit_quota_header` | bool | 否 | 是否在响应中追加限流额度响应头 |
| `rejected_code` | int | 否 | 触发限流时返回的 HTTP 状态码，默认 `429` |
| `rejected_msg` | string | 否 | 触发限流时返回的响应体 |
| `redis` | object | 是 | Redis 连接配置 |

`rules` 每项支持以下字段：

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `by` | string | 是 | 规则类型，支持 `tool`、`header`、`header_and_tool` |
| `header` | string | 条件必填 | 当 `by=header` 或 `by=header_and_tool` 时必填，请求头名 |
| `tool` | string | 条件必填 | 当 `by=tool` 时必填；当 `by=header_and_tool` 时可选，默认 `*` |
| `query_per_second` | int | 否 | 每秒允许请求数 |
| `query_per_minute` | int | 否 | 每分钟允许请求数 |
| `query_per_hour` | int | 否 | 每小时允许请求数 |
| `query_per_day` | int | 否 | 每天允许请求数 |

`redis` 字段与官方 cluster rate limit 插件风格一致：

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `service_name` | string | 是 | Redis 服务 FQDN，例如 `redis.static` |
| `service_port` | int | 否 | Redis 端口，默认 `6379`；`.static` 服务默认 `80` |
| `username` | string | 否 | Redis 用户名 |
| `password` | string | 否 | Redis 密码 |
| `timeout` | int | 否 | 超时时间，单位毫秒，默认 `1000` |
| `database` | int | 否 | Redis database id，默认 `0` |

## 配置示例

```yaml
rule_name: mcp-tool-limit
match_path: /mcp-server
show_limit_quota_header: true
rejected_code: 429
rejected_msg: Too many requests
rules:
  - by: header_and_tool
    header: x-obot-user
    tool: get_weather
    query_per_second: 5
  - by: tool
    tool: regexp:^search_.*
    query_per_minute: 50
  - by: header
    header: x-obot-user
    query_per_minute: 100
redis:
  service_name: redis.static
  service_port: 6379
```

## 请求识别规则

- 只处理 `POST` 且有请求体的请求
- 若配置了 `match_path`，仅对该路径前缀生效
- `by=tool`：按 tool 维度限流
- `by=header`：按请求头值维度限流，同一个 header 的不同值会落到不同 Redis key
- `by=header_and_tool`：按 `header值 + tool` 组合限流
- 若 `header` 规则命中但请求头缺失，则继续尝试后续规则；都不匹配时默认放行
- 仅当请求体是单个 JSON-RPC object，且 `method == "tools/call"` 时执行限流
- JSON 非法、batch request、`params.name` 缺失时默认放行

## 部署示例

```yaml
apiVersion: extensions.higress.io/v1alpha1
kind: WasmPlugin
metadata:
  name: cluster-mcp-tool-rate-limit
  namespace: higress-system
spec:
  url: oci://<your-registry>/higress-plugin-cluster-mcp-tool-rate-limit:v1
  phase: UNSPECIFIED_PHASE
  priority: 100
  defaultConfig:
    rule_name: mcp-tool-limit
    match_path: /mcp-server
    show_limit_quota_header: true
    rules:
      - by: header_and_tool
        header: x-obot-user
        tool: get_weather
        query_per_second: 5
      - by: header
        header: x-obot-user
        query_per_minute: 100
    redis:
      service_name: redis.static
      service_port: 6379
```
