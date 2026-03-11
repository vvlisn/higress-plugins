# Transaction ID Plugin

Higress WASM Go 插件，为 HTTP 请求自动添加 `x-transaction-id` 请求头（如果不存在）。

## 功能

- 检查请求中是否已存在 `x-transaction-id` header
- 如果不存在，自动生成 UUID v4 格式的 transaction ID 并添加到请求头
- 支持通过配置启用/禁用插件
- 支持添加自定义请求头（可选）

## 编译

```bash
go mod tidy
GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o main.wasm ./
```

## 配置

### 插件配置参数

| 参数 | 类型 | 必填 | 默认值 | 说明 |
|------|------|------|--------|------|
| enabled | bool | 否 | true | 是否启用插件 |
| customHeaders | object | 否 | - | 自定义请求头，键值对形式 |

### 配置示例

#### 启用插件（默认）

```yaml
enabled: true
```

#### 禁用插件

```yaml
enabled: false
```

#### 添加自定义请求头

```yaml
enabled: true
customHeaders:
  x-custom-header: "custom-value"
  x-source: "higress-gateway"
  x-request-from: "wasm-plugin"
```

## 使用示例

### 场景：为所有请求添加 transaction ID

**请求前：**
```
GET /api/users HTTP/1.1
Host: example.com
```

**经过插件处理后：**
```
GET /api/users HTTP/1.1
Host: example.com
x-transaction-id: 550e8400-e29b-41d4-a716-446655440000
```

### 场景：请求已包含 transaction ID

**请求前：**
```
GET /api/users HTTP/1.1
Host: example.com
x-transaction-id: existing-id-123
```

**经过插件处理后（保持不变）：**
```
GET /api/users HTTP/1.1
Host: example.com
x-transaction-id: existing-id-123
```

### 场景：添加自定义请求头

配置：
```yaml
enabled: true
customHeaders:
  x-source: "higress-gateway"
  x-env: "production"
```

**请求前：**
```
GET /api/users HTTP/1.1
Host: example.com
```

**经过插件处理后：**
```
GET /api/users HTTP/1.1
Host: example.com
x-transaction-id: 550e8400-e29b-41d4-a716-446655440000
x-source: higress-gateway
x-env: production
```

## 部署方式

### 方式一：直接上传 WASM 文件

1. 在 Higress 控制台上传编译好的 `main.wasm` 文件
2. 创建插件配置，选择此 WASM 文件
3. 在路由或域名级别启用插件
4. 可选：配置 `enabled` 参数控制插件开关

### 方式二：使用 Docker 镜像（推荐）

#### 1. 构建 Docker 镜像

```bash
# 使用默认配置构建（docker.io/transaction-id-plugin:1.0.0）
./build-image.sh

# 或使用自定义配置
./build-image.sh my-registry.com my-plugin 1.0.0
```

#### 2. 推送镜像到仓库

```bash
docker login my-registry.com
docker push my-registry.com/transaction-id-plugin:1.0.0
```

#### 3. 在 Higress 中使用

**通过控制台：**
- 进入插件市场
- 点击"创建"按钮
- 镜像地址填写：`oci://my-registry.com/transaction-id-plugin:1.0.0`

**通过 CRD：**

```bash
# 修改 wasm-plugin.yaml 中的镜像地址
kubectl apply -f wasm-plugin.yaml
```

## 单元测试

项目包含完整的单元测试，支持 Go 模式和 WASM 模式双重验证。

### 运行测试

```bash
# 运行所有测试
go test -v

# 运行特定测试
go test -v -run TestParseConfig

# 仅运行 Go 模式测试
go test -v -run "/go"

# 仅运行 WASM 模式测试
go test -v -run "/wasm"
```

### 测试覆盖

- **TestParseConfig**: 测试配置解析（enabled: true/false/默认值）
- **TestOnHttpRequestHeadersAddNewID**: 测试自动生成 transaction ID
- **TestOnHttpRequestHeadersPreserveExistingID**: 测试保留现有 ID
- **TestOnHttpRequestHeadersDisabledPlugin**: 测试禁用插件时不添加 header
- **TestOnHttpRequestHeadersCaseInsensitive**: 测试 header 大小写不敏感
- **TestParseConfigWithCustomHeaders**: 测试自定义请求头配置解析
- **TestOnHttpRequestHeadersWithCustomHeaders**: 测试添加自定义请求头
- **TestOnHttpRequestHeadersWithEmptyCustomHeaders**: 测试空自定义请求头配置

### 测试模式说明

- **Go 模式**: 直接在 Go 运行时测试，使用 mock 的 proxywasm API
- **WASM 模式**: 编译为 WASM 后测试，验证实际 WASM 运行时行为

## 日志

插件会输出以下日志：
- `Added transaction ID: xxx` - 成功添加新的 transaction ID
- `Transaction ID already exists: xxx` - 请求中已存在 transaction ID
- `Failed to add transaction ID header: xxx` - 添加 header 失败（错误）
- `Added custom header: xxx = yyy` - 成功添加自定义请求头
- `Failed to add custom header xxx: yyy` - 添加自定义请求头失败（错误）

## 本地测试

使用 Docker Compose 在本地测试插件功能。

### 快速开始

```bash
cd local-testing

# 启动测试环境
docker compose up -d

# 运行自动化测试
./test-local.sh

# 查看日志
docker compose logs -f envoy

# 停止测试环境
docker compose down
```

### 手动测试

#### 测试 1: 请求没有 x-transaction-id（应该自动生成）
```bash
curl -v http://127.0.0.1:10000/get
```

预期结果：响应头中包含 `x-transaction-id`，值为 UUID v4 格式。

#### 测试 2: 请求已有 x-transaction-id（应该保留原值）
```bash
curl -v -H "x-transaction-id: existing-id-123" http://127.0.0.1:10000/get
```

预期结果：响应头中保留 `x-transaction-id: existing-id-123`。

#### 测试 3: 基线测试（绕过插件）
```bash
curl -v http://127.0.0.1:12345/get
```

预期结果：直接访问后端服务，没有插件介入。

### 端口说明

- `10000` - Envoy 网关入口（加载了 WASM 插件）
- `12345` - 直接访问 httpbin 后端（用于基线对比）
- `9901` - Envoy Admin 接口

### 修改插件配置

编辑 `local-testing/envoy.yaml` 中的 `configuration.value` 部分：

```yaml
configuration:
  "@type": "type.googleapis.com/google.protobuf.StringValue"
  value: |
    {
      "enabled": true,
      "customHeaders": {
        "x-custom-header": "local-test-value",
        "x-source": "higress-local-envoy"
      }
    }
```

然后重启：
```bash
docker compose restart envoy
```
