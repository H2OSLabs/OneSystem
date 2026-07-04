# Kind 归一化：API路由小写 + 严格Kind注册

> **日期**: 2026-03-04
> **状态**: ✅ 已实施，测试通过

## 问题背景

原有实现中，API路由直接使用用户输入的Kind（如`/Secret`、`/VM`），导致大小写敏感问题：
- CLI输入`one get secret`传入`kind=secret`（小写）
- DB层用`LOWER(kind)`能查到
- Handler层`kind == "Secret"`精确匹配失败，导致SOPS元数据泄露

## 设计方案（对标K8s）

| 层级 | 规则 | 示例 |
|------|------|------|
| API路由 | 全小写resource name | `GET /api/v1/secrets` |
| YAML body `kind` | PascalCase，服务端严格校验 | `kind: Secret` |
| DB存储 | PascalCase Kind | `resource.Kind = "Secret"` |
| CLI输入 | 别名表归一化 | `one get secret` → `/api/v1/secrets` |

## Kind注册表

```go
// pkg/models/kind_registry.go
{Kind: "Secret",          Resource: "secrets",          Aliases: ["secret","sec"]}
{Kind: "VM",              Resource: "vms",              Aliases: ["vm"]}
{Kind: "Container",       Resource: "containers",       Aliases: ["container"]}
{Kind: "Machine",         Resource: "machines",         Aliases: ["machine","mach"]}
{Kind: "BareMetalServer", Resource: "baremetalservers", Aliases: ["baremetalserver","bms"]}
{Kind: "Config",          Resource: "configs",          Aliases: ["config","cfg"]}
{Kind: "IncusInstance",   Resource: "incusinstances",   Aliases: ["incusinstance"]}
{Kind: "ECS",             Resource: "ecs",              Aliases: []}
{Kind: "User",            Resource: "users",            Aliases: ["user"]}
```

## 修改清单

### 新增
| 文件 | 说明 |
|------|------|
| `pkg/models/kind_registry.go` | Kind ↔ Resource ↔ Aliases 映射注册表 |
| `cmd/one/commands/helpers.go` | CLI `resolveResource()` 辅助函数 |

### Server端
| 文件 | 修改 |
|------|------|
| `cmd/api-server/main.go` | 路由参数 `/:kind` → `/:resource` |
| `pkg/handlers/resource.go` | 新增 `resolveKind()` 函数；所有handler从`:resource`参数解析Kind；`CreateResource`校验body kind合法性；Secret检查恢复精确`==`匹配 |

### CLI端
| 文件 | 修改 |
|------|------|
| `pkg/cli/client.go` | 方法签名改用resource参数 |
| `pkg/cli/interfaces.go` | 接口参数名同步更新 |
| `pkg/cli/mock_client.go` | Mock同步更新 |
| `cmd/one/commands/get.go` | `resolveResource()` 归一化 |
| `cmd/one/commands/delete.go` | 同上 |
| `cmd/one/commands/move.go` | 同上 |
| `cmd/one/commands/edit.go` | 同上 |
| `cmd/one/commands/patch.go` | 同上 |
| `cmd/one/commands/label.go` | 同上 |
| `cmd/one/commands/apply.go` | YAML `kind` → `models.KindToResource()` |

### CLI 帮助文本
| 文件 | 修改 |
|------|------|
| `cmd/one/commands/get.go` | `<kind>` → `<type>`，示例改小写 |
| `cmd/one/commands/delete.go` | 同上 |
| `cmd/one/commands/move.go` | 同上 |
| `cmd/one/commands/edit.go` | 同上 |
| `cmd/one/commands/patch.go` | 同上 |
| `cmd/one/commands/label.go` | 同上 |
| `cmd/one/commands/ssh.go` | `<kind>` → `<type>`，示例改小写，`GetResource()` 调用改小写 |

### Demo 文档
| 文件 | 修改 |
|------|------|
| `demo/phase2/README.md` | 所有 CLI 示例改小写（~30处），命令速查表改小写 |

### 测试
| 文件 | 修改 |
|------|------|
| `pkg/handlers/resource_test.go` | 路由与请求URL改小写；`ConfigMap`→`Config` |

## 测试结果

```
ok  github.com/h2os/onesystem/pkg/handlers    ✅
ok  github.com/h2os/onesystem/pkg/middleware   ✅
ok  github.com/h2os/onesystem/pkg/db           ✅
ok  github.com/h2os/onesystem/pkg/extension    ✅
ok  github.com/h2os/onesystem/pkg/models       ✅
```

## 数据流示例

```
CLI:   one get secret nvidia-node-secret
         ↓ resolveResource("secret") → "secrets"
HTTP:  GET /api/v1/secrets/nvidia-node-secret
         ↓ resolveKind("secrets") → "Secret"
Handler: kind="Secret" → 查DB、sanitize __sops__
         ↓
返回:  {"kind":"Secret", ...}  (无__sops__泄露)
```

## 添加新Kind

在 `pkg/models/kind_registry.go` 的 `kindRegistry` 切片中添加一行即可：
```go
{Kind: "NewKind", Resource: "newkinds", Aliases: []string{"newkind", "nk"}},
```
