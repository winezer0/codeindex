# 适配 TODO List — `contracts/`

## 背景说明

`contracts/` 使用大量域特定 ID 格式（`grpc::`, `http::`, `topic::`, `env::` 等）作为 `Contract.ID` 和 `Contract.SymbolID`，这些是**合同匹配键**而非标准的图节点 ID。适配策略需区分：

1. **图节点 ID**（用于 `Edge.From`/`Edge.To`）→ 必须用 NODE::/UNRS:: 格式
2. **合同键 ID**（用于 `Contract.ID`）→ 可保留域特定格式，或用新格式统一

---

## 1. `grpc.go` — gRPC 合同

**位置**: 第174, 253, 440, 485, 516, 557, 582, 621, 644行等

**当前模式**: `fmt.Sprintf("grpc::%s", svc)` 和 `fmt.Sprintf("grpc::%s::%s", serviceName, methodName)`

**需要修改（如果合同键也需统一）**:
- [ ] `"grpc::ServiceName"` → `"UNRS::[type]::[ServiceName]::[]::[0]::[0]::[Language:protobuf]::[Origin:rpc]"`
- [ ] `"grpc::Service::Method"` → `"UNRS::[method]::[Method]::[]::[0]::[0]::[Service:Service]::[Method:Method]::[Language:protobuf]::[Origin:rpc]"`
- [ ] ⚠️ **设计决策**: 合同 ID 是否必须使用新格式？若是，需更新所有 `fmt.Sprintf` 调用

**优先级**: 中（取决于设计决策）

---

## 2. `http.go` / `http_alias.go` / `http_flask.go` / `route_ast_go.go` / `wrapper.go` / `openapi.go` — HTTP 合同

**位置**: 多处

**当前模式**: `fmt.Sprintf("http::%s::%s", method, normPath)`

**需要修改（如果需要统一）**:
- [ ] `"http::GET::/users"` → `"UNRS::[function]::[GET /users]::[]::[0]::[0]::[Method:GET]::[ImportPath:/users]::[Language:http]"`
- [ ] 检查 `http_flask.go:67` 的 `classID := filePath + "::" + className`——这是旧式拼接

**优先级**: 中

---

## 3. `event_bus.go` — 事件总线

**位置**: 第181行

**当前模式**: `fmt.Sprintf("topic::%s::%s", b.Name, topic)`

**需要修改（如果需要统一）**:
- [ ] `"topic::broker::name"` → `"UNRS::[topic]::[name]::[]::[0]::[0]::[PkgName:broker]"`
- [ ] 第157行：`!strings.HasPrefix(n.ID, filePath+"::"+className+".")` — 旧式拼接 ID 的前缀检查，需改

**优先级**: 中

---

## 4. `graphql.go` — GraphQL 合同

**位置**: 第100, 155行

**当前模式**: `fmt.Sprintf("graphql::%s::%s", typeName, fieldName)`

**需要修改（如果需要统一）**:
- [ ] `"graphql::Query::users"` → `"UNRS::[function]::[users]::[]::[0]::[0]::[TypeName:Query]::[Language:graphql]"`

**优先级**: 中

---

## 5. `envvar.go` — 环境变量合同

**位置**: 第104, 128, 150, 178行

**当前模式**: `fmt.Sprintf("env::%s", varName)`

**需要修改（如果需要统一）**:
- [ ] `"env::DATABASE_HOST"` → `"UNRS::[config]::[DATABASE_HOST]::[]::[0]::[0]::[Language:env]"`

**优先级**: 中

---

## 6. `websocket.go` — WebSocket 合同

**位置**: 第75, 92行

**当前模式**: `fmt.Sprintf("ws::%s", event)`

**需要修改（如果需要统一）**:
- [ ] `"ws::event"` → `"UNRS::[event]::[event]::[]::[0]::[0]::[Language:websocket]"`

**优先级**: 中

---

## 7. `topics.go` — 消息主题合同

**位置**: 第227, 255行

**当前模式**: `fmt.Sprintf("topic::%s::%s", pat.broker, topic)`

**需要修改（如果需要统一）**:
- [ ] 同上 `event_bus.go` 类似

**优先级**: 中

---

## 8. `thrift.go` — Thrift 合同

**位置**: 第120行

**当前模式**: `fmt.Sprintf("thrift::%s::%s", serviceName, name)`

**需要修改（如果需要统一）**:
- [ ] 同上

**优先级**: 中

---

## 9. `gomod.go` — Go 模块合同

**位置**: 第100, 114行

**当前问题**:
- 第100行：`ID: basetypes.OriginExt + "::" + modulePath` — 使用 `OriginExt` 常量做前缀拼接
- 第114行：类似拼接

**需要修改**:
- [ ] 使用 `MakeToNodeMODULE("go", name, pkgName, version).EncodeToNode()` 构建 ID
- [ ] 或构造 `ToNode{KindModule, ...}.EncodeToNode()`

**优先级**: 高（此处的 ID 可能用于图匹配）

---

## 10. `bind.go` / `matcher.go`

**位置**: `matcher.go:140` 使用 `strings.Split(c.ID, "::")` 分割合同 ID

**问题**: 若合同 ID 改为新格式（使用 `::[...]` 分隔符），`strings.Split(c.ID, "::")` 将无法正确解析。

**需要修改**:
- [ ] 改为 `splitBracketAware`（类似 `basetypes.tonode_id_parse.go` 的方法）来解析
- [ ] 或保留合同 ID 为简单的域特定格式（不改为统一格式）

**优先级**: ❗️关键（若合同 ID 改用新格式，此处的分割逻辑必须更新）

---

## 11. 测试文件

**涉及 20+ 测试文件**，大量使用 `"grpc::UserService::GetUser"`, `"http::POST::/api/orders"`, `"thrift::Calculator::add"`, `"env::PORT"`, `"topic::kafka::orders"` 等旧格式 ID。

**需要修改**:
- [ ] 如果合同 ID 改为新格式：全部测试数据中的合同 ID 需对应更新
- [ ] 如果合同 ID 保留旧格式：测试数据无需修改

**优先级**: 取决于合同 ID 设计决策