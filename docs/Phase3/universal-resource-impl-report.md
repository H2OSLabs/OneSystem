# Universal Resource Management — Layer A 实施报告

> 日期：2026-03-13
> 分支：feat/phase3-ezagent-respool
> 设计文档：[universal-resource-management.md](./universal-resource-management.md)

## 1. 实施概述

完成 Layer A（元数据纳管）+ 跨命名空间查询增强：

1. 注册 5 个新 Kind（Document, Image, Dataset, Artifact, License），使非基础设施资源纳入 KRM 统一管理
2. 支持普通用户 `--all-namespaces` 跨 NS 查询（原仅 admin 可用）

**核心变更**：`kind_registry.go` 新增 5 个 Kind + `applyOwnerFilter` 支持普通用户跨 NS + DB 层 `_namespaces_in` 过滤。

## 2. 代码变更清单

### 2.1 修改文件

| 文件 | 变更类型 | 说明 |
|------|---------|------|
| `pkg/models/kind_registry.go` | 修改 | 新增 5 个 Kind 注册到 kindRegistry |
| `pkg/handlers/resource.go` | 修改 | `applyOwnerFilter` 支持普通用户 `all_namespaces` |
| `pkg/db/repository.go` | 修改 | `List` + `SearchWithSpecOperators` 支持 `_namespaces_in` 过滤 |
| `pkg/db/namespace_repo.go` | 修改 | 新增 `ListUserNamespaces` 方法 |

#### kind_registry.go 变更

```go
// Universal Resource Management (Phase 3 — Layer A)
{Kind: "Document", Resource: "documents", Aliases: []string{"doc"}},
{Kind: "Image",    Resource: "images",    Aliases: []string{"img"}},
{Kind: "Dataset",  Resource: "datasets",  Aliases: []string{"ds"}},
{Kind: "Artifact", Resource: "artifacts", Aliases: []string{"art"}},
{Kind: "License",  Resource: "licenses",  Aliases: []string{"lic"}},
```

#### applyOwnerFilter 变更（跨 NS 查询）

**变更前**：普通用户请求 `all_namespaces` 时静默忽略，退回个人 NS。

**变更后**：普通用户请求 `all_namespaces` 时，查询个人 NS + 所有已加入的共享 NS：

```go
// Regular user: query personal NS + all namespaces they are a member of.
if h.nsRepo != nil {
    memberNS, _ := h.nsRepo.ListUserNamespaces(userID)
    nsList := append(memberNS, "user-"+userID)
    filters["_namespaces_in"] = nsList
    return
}
```

DB 层通过 `COALESCE(metadata->>'namespace', 'default') IN ?` 实现多 NS 过滤。

#### 权限矩阵（变更后）

| 场景 | Admin | 普通用户 |
|------|-------|---------|
| `?all_namespaces=true` | 看到所有资源 | 看到个人 NS + 已加入的共享 NS |
| `?namespace=X`（是成员） | 正常返回 | 正常返回 |
| `?namespace=X`（非成员） | 正常返回 | 静默退回个人 NS |
| 不传 namespace | 所有资源 | 个人 NS |

### 2.2 新增文件

| 文件 | 说明 |
|------|------|
| `pkg/models/kind_registry_test.go` | Kind 注册单元测试（5 个测试函数） |
| `pkg/db/namespace_repo_test.go` | 新增 `ListUserNamespaces` 测试（2 个） |
| `examples/document.yaml` | Document Kind 示例 YAML |
| `examples/image-resource.yaml` | Image Kind 示例 YAML |
| `examples/dataset.yaml` | Dataset Kind 示例 YAML（含 ResPool pricing/capacity） |
| `examples/artifact.yaml` | Artifact Kind 示例 YAML（含 build_ref） |
| `examples/license.yaml` | License Kind 示例 YAML（含席位 capacity） |
| `docs/Phase3/universal-resource-management.md` | 全资源纳管设计文档 |
| `docs/Phase3/universal-resource-impl-report.md` | 本报告 |

### 2.3 未修改文件（自动生效）

| 文件 | 自动获得的能力 |
|------|--------------|
| `cmd/api-server/main.go` | `/:resource` 通配路由自动生效 |
| `cmd/one/commands/get.go` | `one get doc/img/ds/art/lic` 通过 ResolveAlias 自动支持 |
| `pkg/eventbus/` | `resource.created/updated/deleted` 事件自动触发 |
| `pkg/middleware/auth.go` | RBAC 命名空间隔离自动适用 |

## 3. 新增 Kind 总览

| Kind | Resource URL | CLI Alias | 用途 | ResPool 集成 |
|------|-------------|-----------|------|-------------|
| Document | `/api/v1/documents` | `doc` | 文档管理 | 可选 |
| Image | `/api/v1/images` | `img` | 图片资源 | 少见 |
| Dataset | `/api/v1/datasets` | `ds` | 数据集 | 常用（容量+计费） |
| Artifact | `/api/v1/artifacts` | `art` | 构建产物 | 可选 |
| License | `/api/v1/licenses` | `lic` | 许可证 | 常用（席位管理） |

## 4. 测试结果

### 4.1 编译验证

```
$ go build ./pkg/... ./cmd/...
# 通过，无错误
```

### 4.2 单元测试

```
$ go test ./pkg/models/... ./pkg/db/... -v -count=1

# pkg/models — PASS (7 tests, 17 subtests)
TestNewKindsRegistered/Document          PASS
TestNewKindsRegistered/Image             PASS
TestNewKindsRegistered/Dataset           PASS
TestNewKindsRegistered/Artifact          PASS
TestNewKindsRegistered/License           PASS
TestKindCaseSensitivity                  PASS
TestResolveAliasLowercaseKind            PASS
TestNoAliasCollisions                    PASS
TestAllKindsRoundTrip                    PASS

# pkg/db — PASS (新增 2 tests)
TestListUserNamespaces_ReturnsMemberNamespaces  PASS
TestListUserNamespaces_EmptyForNonMember        PASS
```

### 4.3 测试覆盖点

| 测试函数 | 验证内容 |
|----------|---------|
| `TestNewKindsRegistered` | 5 个新 Kind 注册正确，Kind↔Resource↔Alias 三向查找 |
| `TestKindCaseSensitivity` | IsValidKind 大小写敏感（"Document"=true, "document"=false） |
| `TestResolveAliasLowercaseKind` | 小写 Kind 名可正确解析（"document"→"documents"） |
| `TestNoAliasCollisions` | 全量 alias 无跨 Kind 冲突 |
| `TestAllKindsRoundTrip` | 所有 16 个 Kind 的 Kind↔Resource 双向查找一致性 |
| `TestListUserNamespaces_*` | 查询用户已加入的 NS 列表，含空结果场景 |

## 5. 使用方式

### 5.1 CLI 操作

```bash
# 创建资源
one apply -f examples/document.yaml
one apply -f examples/dataset.yaml

# 列表查询
one get doc -n team-eng
one get ds --all-namespaces     # 普通用户：显示个人 NS + 已加入共享 NS 的资源
                                 # Admin：显示全部

# OneQL 查询
one get doc -q "spec.format:pdf label.category:architecture"
one get ds -q "spec.size_bytes>=1073741824"
one get lic -q "spec.vendor:JetBrains label.product:intellij-ultimate"

# 跨 NS 查看我的所有文档
one get doc --all-namespaces

# 删除
one delete doc arch-design-v3 -n team-eng
```

### 5.2 REST API

```bash
# 创建
POST /api/v1/documents   { "kind": "Document", "metadata": {...}, "spec": {...} }

# 列表
GET /api/v1/documents?namespace=team-eng

# 获取单个
GET /api/v1/documents/arch-design-v3?namespace=team-eng

# 更新
PUT /api/v1/documents/arch-design-v3?namespace=team-eng  { ... }

# 删除
DELETE /api/v1/documents/arch-design-v3?namespace=team-eng

# 搜索（OneQL）
POST /api/v1/resources/search  { "kind": "Document", "query": "spec.format:pdf" }
```

### 5.3 ResPool 集成（Allocation 分配）

对于有 `pricing` + `capacity` 字段的资源（如 Dataset、License），可直接使用 Allocation 机制：

```bash
# 分配数据集访问权
one alloc create \
  --resource ds/imagenet-2024 \
  --amount 1 --unit access-license \
  --duration 90d \
  --consumer team-ml

# 分配 License 席位
one alloc create \
  --resource lic/jetbrains-team-2026 \
  --amount 1 --unit seat \
  --duration 365d \
  --consumer alice
```

## 6. 后续计划

| 阶段 | 内容 | 状态 |
|------|------|------|
| Layer A | 元数据纳管（Kind 注册 + CRUD） | ✅ 已完成 |
| Layer B | 存储代理层（StorageBackend 接口 + S3/OSS） | ⏳ 待实施 |
| Layer C | 生命周期管理（Allocation 联动验证） | ⏳ 待验证 |

详细规划见 [universal-resource-management.md](./universal-resource-management.md) 第 6 节。
