# EasyGo

EasyGo 是一个基于 **Go + Solidity (Hardhat)** 构建的轻量级以太坊链上键值存储服务。项目包含 `SimpleStorage` 智能合约与模块化 Go HTTP API 服务，支持通过标准 RESTful 接口读写、删除链上 `uint256 -> string` 键值对，以及通过交易哈希反查交易内容与最新链上状态。

---

## 核心特性

- **智能合约 (`SimpleStorage.sol`)**
  - 支持 `set`、`get`、`exists`、`remove` 完整生命周期操作
  - 写入与删除均触发链上事件（`ValueSet` / `ValueRemoved`）
  - 附带 Hardhat 自动化合约单元测试与部署脚本
- **Go 后端服务**
  - 清晰的分层架构：`cmd/server`（入口） / `internal/config`（配置） / `internal/ethereum`（合约交互） / `internal/server`（HTTP 路由与中间件）
  - **自动加载部署地址与内置 ABI**：部署脚本自动生成 `deployment.json` 并同步 ABI，Go 服务通过 `go:embed` 内置 ABI 并自动读取合约地址，无需手动修改源码
  - **配置安全与灵活**：支持 `config.json` 与环境变量覆盖，自动兼容带或不带 `0x` 前缀的私钥，敏感文件默认列入 `.gitignore`
  - **完整 `uint256` 支持与并发写保护**：使用 `math/big` 校验完整 `uint256` 范围，交易发送内置互斥锁与 Pending Nonce 管理，避免并发写入 Nonce 冲突
  - **健壮的 HTTP 服务**：统一 JSON 响应结构、规范 HTTP 状态码、请求日志、Panic 恢复、CORS、超时控制与优雅停机（`SIGINT` / `SIGTERM`）

---

## 目录结构

```text
EasyGo/
├── cmd/
│   └── server/
│       └── main.go                  # HTTP 服务入口与优雅停机
├── contracts/
│   ├── SimpleStorage.sol            # Solidity 键值存储智能合约
│   ├── SimpleStorage.abi.json       # 合约 ABI（由部署脚本自动同步）
│   └── embed.go                     # Go go:embed 嵌入默认 ABI
├── internal/
│   ├── config/
│   │   ├── config.go                # 配置加载（默认值 -> JSON -> 环境变量 -> deployment.json）
│   │   └── config_test.go
│   ├── ethereum/
│   │   ├── abi.go                   # ABI 加载（支持纯 ABI 与 Hardhat Artifact）、uint256 与 calldata 解析
│   │   ├── abi_test.go
│   │   └── client.go                # 以太坊 RPC 客户端与 StorageService 实现
│   └── server/
│       ├── handler.go               # REST API 处理器与路由注册
│       ├── middleware.go            # 日志、Panic 恢复与 CORS 中间件
│       ├── response.go              # 统一 JSON 响应格式
│       └── server_test.go
├── scripts/
│   └── deploy.js                    # 合约部署脚本（生成 deployment.json 并同步 ABI）
├── test/
│   └── SimpleStorage.test.js        # Hardhat 智能合约单元测试
├── config.example.json              # 配置文件模板
├── .env.example                     # 环境变量模板
├── hardhat.config.js                # Hardhat 配置（支持 localhost 与 ganache）
├── Makefile                         # 常用构建/测试/部署快捷命令
├── go.mod / go.sum
└── package.json
```

---

## 环境要求

- **Go**: `1.24` 或更高版本（检查：`go version`）
- **Node.js**: `16.x` 或更高版本（检查：`node -v`、`npm -v`）
- **本地以太坊节点**（二选一）：
  - **Ganache**（默认端口 `7545`）
  - **Hardhat Local Node**（`npm run node`，默认端口 `8545`）

---

## 快速开始

### 1. 安装依赖

```bash
# 安装合约编译与部署工具依赖
npm install

# 下载 Go 模块依赖
go mod download
```

### 2. 启动本地以太坊节点

- **方式 A：使用 Ganache**
  1. 启动 Ganache 并选择 **Quickstart**（默认监听 `http://127.0.0.1:7545`）。
  2. 点击任意测试账户右侧的钥匙图标，复制其私钥。

- **方式 B：使用 Hardhat 内置节点**
  ```bash
  npm run node
  ```
  终端会打印 `http://127.0.0.1:8545` 及 20 个预充值测试账户私钥。

### 3. 配置私钥与节点地址

复制配置文件模板并填入上一步获取的测试账户私钥（带或不带 `0x` 前缀均可）：

```bash
cp config.example.json config.json
```

编辑 `config.json`（以 Ganache 为例；若使用 Hardhat 节点请将 `rpcURL` 改为 `http://127.0.0.1:8545`）：

```json
{
  "listenAddr": ":8080",
  "rpcURL": "http://127.0.0.1:7545",
  "privateKey": "你的测试账户私钥",
  "contractAddress": "",
  "deploymentFile": "deployment.json",
  "abiPath": "",
  "txTimeoutSeconds": 30
}
```

> 提示：`hardhat.config.js` 会自动读取环境变量、`.env` 或 `config.json` 中的 `rpcURL` 和 `privateKey`，只需配置一次即可。

### 4. 编译并部署智能合约

```bash
# 编译合约
npm run compile

# 运行合约单元测试
npm test

# 部署到 Ganache（127.0.0.1:7545）
npm run deploy:ganache

# 若使用 Hardhat 本地节点（127.0.0.1:8545），改为执行：
# npm run deploy:local
```

部署成功后，脚本会自动完成两件事：
1. 在项目根目录生成 `deployment.json`（记录合约地址、网络、Chain ID 等信息）
2. 将最新 ABI 同步至 `contracts/SimpleStorage.abi.json`

### 5. 启动 Go HTTP 服务

```bash
# 直接运行
go run ./cmd/server

# 或指定自定义配置文件
go run ./cmd/server -config ./config.json

# 或编译为二进制运行
go build -o bin/easygo ./cmd/server
./bin/easygo
```

服务启动后默认监听 `http://localhost:8080`。

---

## 配置说明

配置按以下优先级加载（后者覆盖前者）：

1. 内置默认值
2. JSON 配置文件（默认 `config.json`，若未显式传入 `-config` 且文件不存在则跳过）
3. 环境变量
4. 当 `contractAddress` 为空时，自动从 `deploymentFile`（默认 `deployment.json`）读取合约地址

| JSON 字段 | 环境变量 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `listenAddr` | `EASYGO_LISTEN_ADDR` | `:8080` | HTTP 服务监听地址 |
| `rpcURL` | `EASYGO_RPC_URL` / `RPC_URL` | `http://127.0.0.1:7545` | 以太坊 JSON-RPC 节点地址 |
| `privateKey` | `EASYGO_PRIVATE_KEY` / `PRIVATE_KEY` | *(必填)* | 签名账户私钥（自动兼容 `0x` 前缀） |
| `contractAddress` | `EASYGO_CONTRACT_ADDRESS` | *(自动读取)* | 已部署合约地址；留空时读取 `deploymentFile` |
| `deploymentFile` | `EASYGO_DEPLOYMENT_FILE` | `deployment.json` | 部署元数据文件路径 |
| `abiPath` | `EASYGO_ABI_PATH` | `""` | 自定义 ABI 或 Hardhat Artifact 路径；留空使用内置 ABI |
| `txTimeoutSeconds` | `EASYGO_TX_TIMEOUT_SECONDS` | `30` | RPC 调用与等待交易确认超时时间（秒） |

---

## API 文档

所有接口均返回统一的 JSON 结构：

- **成功响应**：`{ "ok": true, "data": ... }`
- **错误响应**：`{ "ok": false, "error": { "code": "...", "message": "..." } }`

### 1. 健康检查

- **Endpoint**: `GET /health`
- **说明**: 检查 RPC 节点连通性并返回当前链 ID、最新区块高度、合约地址与签名账户。

```bash
curl http://localhost:8080/health
```

```json
{
  "ok": true,
  "data": {
    "status": "ok",
    "chainId": "1337",
    "blockNumber": 4,
    "contractAddress": "0x5FbDB2315678afecb367f032d93F642f64180aa3",
    "account": "0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266"
  }
}
```

### 2. 写入键值对

- **Endpoint**: `POST /api/v1/kv`
- **请求体**:
  - `key`: 非负整数（支持 JSON 数字或十进制字符串，支持完整 `uint256` 范围）
  - `value`: 字符串（必填，允许空字符串）
  - `wait`: 布尔值（可选，默认 `false`；设为 `true` 时等待交易上链确认并返回 `200 OK`，否则立即返回 `202 Accepted`）

```bash
curl -X POST http://localhost:8080/api/v1/kv \
  -H "Content-Type: application/json" \
  -d '{"key": 1, "value": "HelloWorld", "wait": true}'
```

```json
{
  "ok": true,
  "data": {
    "txHash": "0x8a5f...c31b",
    "key": "1",
    "value": "HelloWorld",
    "confirmed": true,
    "blockNumber": 5,
    "status": "confirmed"
  }
}
```

### 3. 读取键值对

- **Endpoint**: `GET /api/v1/kv/{key}`

```bash
curl http://localhost:8080/api/v1/kv/1
```

```json
{
  "ok": true,
  "data": {
    "key": "1",
    "value": "HelloWorld",
    "exists": true
  }
}
```

### 4. 删除键值对

- **Endpoint**: `DELETE /api/v1/kv/{key}`
- **查询参数**: `wait=true`（可选，等待上链确认）

```bash
curl -X DELETE "http://localhost:8080/api/v1/kv/1?wait=true"
```

```json
{
  "ok": true,
  "data": {
    "txHash": "0x9c21...a40e",
    "key": "1",
    "confirmed": true,
    "blockNumber": 6,
    "status": "confirmed"
  }
}
```

### 5. 通过交易哈希反查

- **Endpoint**: `GET /api/v1/tx/{hash}`
- **说明**: 校验交易目标合约并解析交易 calldata，同时返回交易执行状态、该笔交易写入的值（`txValue`）以及该键当前的最新链上值（`currentValue`）。

```bash
curl http://localhost:8080/api/v1/tx/0x8a5f...c31b
```

```json
{
  "ok": true,
  "data": {
    "txHash": "0x8a5f...c31b",
    "method": "set",
    "contract": "0x5FbDB2315678afecb367f032d93F642f64180aa3",
    "status": "confirmed",
    "blockNumber": 5,
    "key": "1",
    "txValue": "HelloWorld",
    "currentValue": "HelloWorld",
    "exists": true
  }
}
```

### 常见错误码

| HTTP 状态码 | 错误码 | 说明 |
| --- | --- | --- |
| `400` | `INVALID_JSON` / `INVALID_KEY` / `MISSING_VALUE` / `INVALID_TX_HASH` | 请求参数格式不合法 |
| `400` | `CONTRACT_MISMATCH` / `UNSUPPORTED_METHOD` | 交易目标地址不是当前合约，或调用方法不支持 |
| `404` | `TX_NOT_FOUND` | 链上未找到对应交易哈希 |
| `502` | `TX_FAILED` / `CONTRACT_CALL_FAILED` / `TX_LOOKUP_FAILED` | 链上交互或交易发送失败 |
| `503` | `NODE_UNAVAILABLE` | 以太坊 RPC 节点不可用 |

---

## 测试与开发命令

```bash
# 运行 Go 全部单元测试
go test -v ./...

# 静态检查
go vet ./...

# 运行 Hardhat 智能合约测试
npm test
```

如果系统已安装 `make`，也可直接使用 `Makefile` 快捷命令（`make help` 查看全部目标）。

---

## 安全提示

- 切勿将包含真实私钥的 `config.json` 或 `.env` 提交到代码仓库（已默认加入 `.gitignore`）。
- 本地开发请仅使用 Ganache 或 Hardhat 提供的测试账户私钥。
