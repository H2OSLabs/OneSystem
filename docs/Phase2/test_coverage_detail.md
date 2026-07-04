# Phase 2 测试覆盖详情

生成时间：2026-03-02
测试环境：PostgreSQL `localhost:5432/onesystem_test`，Go 1.23，CGO_ENABLED=0

---

## 总览

| 指标 | 数值 |
|------|------|
| 总测试数 | **155**（153 通过，2 跳过，0 失败） |
| 综合覆盖率 | **46.9%** |
| 覆盖包数 | 6 个包全部通过 |

### 各包覆盖率

| 包 | 覆盖率 | 较初始提升 |
|----|--------|-----------|
| `pkg/eventbus` | **100.0%** | — |
| `pkg/db` | **64.5%** | +30.3pp |
| `pkg/handlers` | **53.0%** | +16.0pp |
| `pkg/controller/teleport` | **50.0%** | — |
| `pkg/extension` | **47.4%** | — |
| `cmd/one/commands` | **40.7%** | +10.5pp |

---

## 逐包逐函数覆盖详情

### 1. `pkg/eventbus` — 100.0%

事件总线内存实现，全量覆盖。

| 函数 | 覆盖率 | 测试用例 |
|------|--------|---------|
| `NewMemoryBus` | 100% | `TestMemoryBus_Subscribe_Publish` |
| `Subscribe` | 100% | `TestMemoryBus_Subscribe_Publish`, `TestMemoryBus_MultipleSubscribers` |
| `Publish` | 100% | 全部 Bus 测试 |
| `Close` | 100% | `TestMemoryBus_Subscribe_Publish` |

**测试场景：**
- 单订阅者发布/接收消息
- 多订阅者广播
- 无订阅者时发布（无 panic）
- 并发发布（goroutine race 测试）

---

### 2. `pkg/db` — 64.5%

#### `database.go`

| 函数 | 覆盖率 | 说明 |
|------|--------|------|
| `InitDB` | 85.7% | `TestInitDB_RealPostgres`；未覆盖：DSN 拼装的 SSL 分支 |
| `AutoMigrate` | 66.7% | `TestAutoMigrate_CreatesAllTables`；未覆盖：迁移失败路径 |
| `createGINIndexes` | 80.0% | `TestAutoMigrate_GINIndexesCreated`；未覆盖：索引已存在时跳过分支 |
| `Close` | 75.0% | `TestClose_ReturnsNoError`；未覆盖：db 为 nil 时的防御分支 |

#### `namespace_repo.go`

| 函数 | 覆盖率 | 测试用例 |
|------|--------|---------|
| `NewNamespaceRepository` | 100% | `TestNewNamespaceRepository_NotNil` |
| `GetMemberRole` | 85.7% | `TestGetMemberRole_ReturnsMemberRole`, `TestGetMemberRole_ReturnsEmptyForNonMember`, `TestGetMemberRole_AllRoleVariants` |
| `IsMember` | 100% | `TestIsMember_TrueForMember`, `TestIsMember_FalseForNonMember` |
| `CanWrite` | 75.0% | `TestCanWrite_*`（admin/editor/viewer/nonmember）；未覆盖：DB 查询错误路径 |
| `CanDelete` | 75.0% | `TestCanDelete_*`（admin/editor/viewer/nonmember）；未覆盖：DB 查询错误路径 |
| `IsPersonalNamespace` | 100% | `TestIsPersonalNamespace`（4 子用例） |

#### `repository.go`

| 函数 | 覆盖率 | 说明 |
|------|--------|------|
| `NewResourceRepository` | 100% | `TestNewResourceRepository` |
| `Create` | 100% | `TestRepository_Create`, `TestRepository_Create_Duplicate` |
| `GetByKindAndName` | 80.0% | `TestRepository_GetByKindAndName`, `TestRepository_GetByKindAndName_NotFound` |
| `Update` | 100% | `TestRepository_Update` |
| `Delete` | 66.7% | `TestRepository_Delete`；未覆盖：记录不存在时的 0-rows 分支 |
| `List` | 77.8% | `TestRepository_List*`（分页、标签过滤、Owner 过滤、空结果） |
| `Search` | **0.0%** | 全文搜索接口，依赖 PostgreSQL `tsvector`，无测试 |
| `SearchWithSpecOperators` | 51.6% | 单元测试跳过（SQLite），集成测试 `TestSearchWithSpecOperators_Postgres` 覆盖 5 个运算符 |
| `GetByOwner` | 77.8% | `TestGetByOwner_Postgres`（实际 PostgreSQL） |
| `CheckExists` | 83.3% | `TestRepository_CheckExists` |

**跳过的测试（已知原因）：**

| 测试名 | 原因 |
|--------|------|
| `TestRepository_SearchWithSpecOperators` | SQLite 不支持 `::numeric` 类型转换；已通过 `TestSearchWithSpecOperators_Postgres` 替代覆盖 |
| `TestRepository_SearchWithSpecOperators_MultipleConditions` | 同上 |

---

### 3. `pkg/handlers` — 53.0%

#### `namespace.go`

| 函数 | 覆盖率 | 测试用例 |
|------|--------|---------|
| `NewNamespaceHandler` | 100% | 所有 Handler 集成测试 |
| `CreateNamespace` | 80.0% | `TestNsHandler_CreateNamespace_Postgres`（成功）、`TestNsHandler_CreateNamespace_Duplicate_Conflict`（409）、`TestNsHandler_CreateNamespace_RequiresAuth`（401）；未覆盖：DB 写入失败的 500 路径 |
| `ListNamespaces` | 100% | `TestNsHandler_ListNamespaces_UserSeesOwn`、`TestNsHandler_ListNamespaces_AdminSeesAll` |
| `GetNamespace` | 100% | `TestNsHandler_GetNamespace_Found`、`TestNsHandler_GetNamespace_NotFound` |
| `AddMember` | 80.0% | `TestNsHandler_AddMember_Success`（新增）、`TestNsHandler_AddMember_UpsertRole`（更新）、`TestNsHandler_AddMember_InvalidRole`（400）、`TestNsHandler_AddMember_NonAdminForbidden`（403）；未覆盖：DB 写入失败的 500 路径 |
| `RemoveMember` | 90.9% | `TestNsHandler_RemoveMember_Success`、`TestNsHandler_RemoveMember_CannotRemoveOwner`、`TestNsHandler_RemoveMember_NotFound`；未覆盖：Forbidden 路径（非 admin 调用时） |
| `DeleteNamespace` | 100% | `TestNsHandler_DeleteNamespace_Success`、`TestNsHandler_DeleteNamespace_NonOwnerForbidden`、`TestNsHandler_DeleteNamespace_NotFound` |

#### `resource.go`

| 函数 | 覆盖率 | 说明 |
|------|--------|------|
| `NewResourceHandler` | 100% | 所有 Resource 测试 |
| `CreateResource` | 56.9% | 已测：auth 校验、Owner 写入、事件发布、Namespace 权限（viewer 拒绝/editor 允许）；未覆盖：已存在冲突、Driver 调用失败 |
| `GetResource` | 71.4% | 已测：成功、字段过滤；未覆盖：解密路径、非 Owner 访问 |
| `UpdateResource` | 64.3% | 已测：Owner 更新、Admin 更新、他人拒绝；未覆盖：Driver 更新失败、解密路径 |
| `DeleteResource` | 66.7% | 已测：Owner 删除、Admin 删除；未覆盖：Driver 删除失败 |
| `MoveResource` | 84.8% | 已测：Owner 移动到个人 NS、移动到共享 NS（editor）、Admin 可移动任意、禁止同 NS 移动、目标 NS 无权限时 403；未覆盖：DB 更新失败 |
| `SearchResources` | **0.0%** | 依赖 `repository.Search`（同样 0%），需要 PostgreSQL `tsvector` 配置 |
| `ListResources` | 69.0% | 已测：字段过滤、Owner 过滤；未覆盖：带 Spec 运算符搜索 |
| `HealthCheck` | 100% | `TestHealthCheck` |
| `filterFields` | 100% | `TestFilterFields`（空字段返回全部、多字段过滤） |
| `ensureOwnerOrAdmin` | 78.9% | 已测：superadmin、namespace 成员读权限、非成员拒绝；未覆盖：NS 查询失败路径 |
| `applyOwnerFilter` | 50.0% | 已测：superadmin 不过滤、普通用户过滤；未覆盖：NS 查询失败、NS 成员枚举 |
| `canDecryptSecret` | 84.2% | 已测：superadmin、NS editor 可解密、NS viewer 不可；未覆盖：DB 错误 |
| `shouldDecrypt` | 0.0% | 解密触发条件判断，未测试 |
| `decryptResourceData` | 0.0% | 依赖 SOPS/age 密钥基础设施 |
| `decryptResourceList` | 0.0% | 同上 |
| `filterResourceList` | 100% | 内部列表过滤工具函数 |

#### `auth.go` — 0.0%（整体）

| 函数 | 原因 |
|------|------|
| `NativeLogin` | 需要访问 `one-auth.h2os.cloud`，集成测试不在本轮范围 |
| `RefreshToken` | 同上，需要有效 access_token |
| `GetCurrentUser` | 同上，需要有效 access_token |
| `Logout` | 同上 |

#### `secret.go` — 0.0%（整体）

| 函数 | 原因 |
|------|------|
| `Encrypt`, `Decrypt` | 依赖 SOPS/age 密钥文件（本地未配置） |
| `GeneratePassword` | 未写测试（纯计算逻辑，可补充） |
| `GenerateKeyPair` | 依赖系统 `ssh-keygen` 或 Go crypto 路径 |

#### `ssh.go` — 0.0%（整体）

| 函数 | 原因 |
|------|------|
| `GenerateCert` | 需要 Teleport CA 签名证书 |
| `HealthCheck` | 需要真实 Teleport 连接（`teleport.h2os.cloud:13443`） |
| `policy.go` | PolicyHandler 是空壳（未实现业务逻辑） |

---

### 4. `pkg/controller/teleport` — 50.0%

| 函数 | 覆盖率 | 测试用例 |
|------|--------|---------|
| `NewController` | 100% | `TestNewController_DefaultsToTctl`、`TestNewController_CustomPath` |
| `ExecTctl` | 100% | `TestExecTctl_ReturnsErrorForMissingBinary`、`TestExecTctl_ContextCancellation` |
| `ExecTctlWithStdin` | 100% | `TestExecTctlWithStdin_ReturnsErrorForMissingBinary`、`TestExecTctlWithStdin_PropagatesStdinToProcess` |
| `Reconcile` | **0.0%** | 调度主循环，需要真实 Teleport 连接和 DB 数据，本轮未实施集成测试 |

---

### 5. `pkg/extension` — 47.4%

#### `incus_adapter.go`

| 函数 | 覆盖率 | 说明 |
|------|--------|------|
| `NewIncusAdapter` | 0.0% | 需要真实 Incus 连接（`180.152.69.194`），本轮跳过 |
| `Register` | 60.0% | `TestIncusAdapter_Register`，覆盖 Bus 订阅；未覆盖：Bus 为 nil 时分支 |
| `onResourceCreated` | 20.8% | `TestIncusAdapter_RegisterAndPublishNonIncus`（非 Incus kind 过滤）；主路径需 Incus API |
| `onResourceUpdated` | 45.5% | 部分事件过滤逻辑；未覆盖：Incus API 调用 |
| `onResourceDeleted` | 45.5% | 同上 |
| `onNamespaceMemberAdded` | 100% | `TestIncusAdapter_NamespaceMemberEventIsNoOp`（无 Incus 时 no-op） |
| `isIncusKind` | 100% | `TestIsIncusKind`（VM、BareMetalServer、IncusInstance、Config 四个变体） |

#### `teleport_adapter.go`

| 函数 | 覆盖率 | 说明 |
|------|--------|------|
| `NewTeleportAdapter` | 100% | `TestNewTeleportAdapter_NotNil` |
| `Register` | 60.0% | `TestTeleportAdapter_Register` |
| `onResourceCreated` | 50.0% | `TestTeleportAdapter_IgnoresNonMachineKinds`、`TestTeleportAdapter_IgnoresResourcesWithoutTeleportLabel`；未覆盖：实际 tctl 调用 |
| `onResourceDeleted` | 87.5% | `TestTeleportAdapter_DeletedNodeFailureIsNonFatal`、`TestTeleportAdapter_IgnoresNonMachineKinds` |
| `onNamespaceMemberAdded` | 25.0% | `TestTeleportAdapter_RegisterAndPublish`（事件触发）；未覆盖：tctl 执行路径 |
| `onNamespaceMemberRemoved` | 44.4% | `TestTeleportAdapter_MemberRemovedIgnoresUnknownUser`；未覆盖：实际 role 移除 |
| `upsertNamespaceRole` | **0.0%** | 需要真实 Teleport tctl |
| `upsertRoleViaStdin` | **0.0%** | 同上 |
| `assignRoleToUser` | **0.0%** | 同上 |
| `teleportRoleName` | 100% | `TestTeleportRoleName`（7 个变体） |
| `parseUserRoles` | 100% | `TestParseUserRoles_*`（5 个变体） |
| `removeRole` | 100% | `TestRemoveRole`（首/中/末/单个元素） |

---

### 6. `cmd/one/commands` — 40.7%

#### `namespace.go` — 核心命令全量测试

| 函数 | 覆盖率 | 测试用例 |
|------|--------|---------|
| `NewNamespaceCommand` | 100% | `TestNewNamespaceCommand_Structure` |
| `newNsCreateCommand` | 85.0% | `TestNsCreate_Success`（201）、`TestNsCreate_ServerError`（409→error） |
| `newNsListCommand` | 79.3% | `TestNsList_Success`（有数据）、`TestNsList_Empty`（空列表） |
| `newNsGetCommand` | 87.5% | `TestNsGet_Success`、`TestNsGet_NotFound` |
| `newNsAddMemberCommand` | 87.0% | `TestNsAddMember_Success`（含 role 验证）、`TestNsAddMember_DefaultRole`（默认 viewer）、`TestNsAddMember_ServerError`（403） |
| `newNsRemoveMemberCommand` | 83.3% | `TestNsRemoveMember_Success`、`TestNsRemoveMember_NotFound` |
| `newNsDeleteCommand` | 83.3% | `TestNsDelete_Success`、`TestNsDelete_Forbidden` |
| `newNsUseCommand` | 81.2% | `TestNsUse_Success`（写入 config 文件并验证） |

#### `apply.go` — 61.1% / `applyFile` 79.4%

| 测试用例 | 场景 |
|---------|------|
| `TestApplyCommand_NamespaceFlagInjectsNamespace` | `-n flag` 注入到请求 |
| `TestApplyCommand_NoNamespaceFlag` | 无 `-n flag` 时走原始路径 |
| `TestApplyFile_NamespaceFlagOverridesYAML` | flag 覆盖 YAML 内嵌 namespace |
| `TestApplyFile_YAMLNamespacePreservedWhenNoFlag` | YAML 内 namespace 保留 |
| `TestApplyFile_UpdatePath_NamespaceInjected` | PUT 路径正确注入 namespace |
| `TestGetNamespaceLabel_*`（4 个） | namespace 标签提取逻辑 |

#### 其他命令覆盖情况

| 命令 | 覆盖率 | 已测场景 |
|------|--------|---------|
| `config.go` | ~59% 综合 | view/get-contexts/use-context/set-context |
| `edit.go` | ~86% | 本地编辑、Server 编辑（PATCH） |
| `label.go` | ~72% | 本地文件打标、Server 打标 |
| `move.go` | **86.0%** | 参数校验、成功移动、`--from` flag、服务器错误 |
| `patch.go` | ~75% | 本地 set、Server set |
| `get.go` | 65.5% | 基础查询 |
| `delete.go` | 45.9% | 基础删除 |
| `login.go` | **0.0%** | OAuth2 Browser flow，需要真实 OneAuth |
| `logout.go` | **0.0%** | 需要有效 token |
| `ssh.go` | **0.0%** | 需要真实 Teleport SSH session |
| `ui.go` | **0.0%** | Bubbletea TUI，无 headless 测试框架 |
| `whoami.go` | **0.0%** | 需要有效 token |

---

## 覆盖空白分析

### A. 需要外部服务（合理跳过）

| 代码区域 | 依赖服务 | 备注 |
|---------|---------|------|
| `cmd/one/commands/login.go` | OneAuth OAuth2 Browser Flow | 需要浏览器，无法 headless |
| `cmd/one/commands/ssh.go` | Teleport SSH Session | 需要建立 SSH 隧道 |
| `pkg/handlers/auth.go` | `one-auth.h2os.cloud` | 需要有效 JWT token 流程 |
| `pkg/handlers/ssh.go` | `teleport.h2os.cloud:13443` | 需要 Teleport CA |
| `pkg/extension/incus_adapter.go`（主路径） | Incus API `180.152.69.194` | 需要 Incus 实例 API |
| `pkg/extension/teleport_adapter.go`（tctl 路径） | `tctl` 二进制 | 需要 Teleport 集群 |
| `pkg/controller/teleport:Reconcile` | Teleport + DB 数据 | 主调度循环 |

### B. 依赖基础设施（可补充但本轮跳过）

| 代码区域 | 依赖 | 覆盖方案 |
|---------|------|---------|
| `pkg/handlers/secret.go` | SOPS/age 密钥文件 | 可用临时密钥 mock |
| `pkg/db/repository.go:Search` | PostgreSQL `tsvector` | 需手动配置全文搜索 |
| `pkg/handlers/resource.go:decryptResourceData` | Secret Manager + SOPS | 可 mock SecretManager 接口 |

### C. 纯逻辑可补充（未来可直接写单元测试）

| 代码区域 | 覆盖率 | 建议 |
|---------|--------|------|
| `pkg/handlers/secret.go:GeneratePassword` | 0% | 纯随机生成，可直接测 |
| `pkg/db/repository.go:Delete`（0-rows 分支） | 66.7% | 补充"删除不存在资源"用例 |
| `pkg/handlers/resource.go:shouldDecrypt` | 0% | 逻辑简单，可补充布尔判断测试 |
| `pkg/commands/patch.go:mergeMap` | 0% | 纯 map 合并函数，可直接测 |
| `cmd/one/commands/edit.go:isWindows` | 0% | 平台检测函数，可用构建标签覆盖 |

### D. 未实现的 Stub（暂不测试）

| 代码区域 | 状态 |
|---------|------|
| `pkg/drivers/ctyun/` | 整个 ctyun 驱动为空 stub |
| `pkg/handlers/policy.go` | PolicyHandler 为空壳 |

---

## 集成测试运行方式

```bash
# 需要 PostgreSQL onesystem_test 数据库可用
DB_PASSWORD=onesystem DB_NAME_TEST=onesystem_test \
  go test \
  ./cmd/one/commands/... \
  ./pkg/controller/teleport/... \
  ./pkg/db/... \
  ./pkg/extension/... \
  ./pkg/handlers/... \
  ./pkg/eventbus/... \
  -v -count=1 -timeout 120s \
  -coverprofile=reports/phase2/coverage.out

# 生成 HTML 覆盖报告
go tool cover -html=reports/phase2/coverage.out -o reports/phase2/coverage.html

# 生成函数级覆盖报告
go tool cover -func=reports/phase2/coverage.out
```

**环境变量：**

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `DB_HOST` | `localhost` | PostgreSQL 地址 |
| `DB_USER` | `onesystem` | 数据库用户 |
| `DB_PASSWORD` | `onesystem` | 密码 |
| `DB_NAME_TEST` | `onesystem_test` | 测试库名（隔离于生产） |

若数据库不可达，集成测试会自动 `t.Skip()`，不影响 CI 流程。

---

## 报告文件索引

| 文件 | 说明 |
|------|------|
| `reports/phase2/REPORT.md` | 摘要报告 |
| `reports/phase2/test_results.txt` | 完整 verbose 测试输出 |
| `reports/phase2/coverage.out` | Go coverage profile |
| `reports/phase2/coverage.html` | HTML 交互式覆盖报告（浏览器打开） |
| `reports/phase2/coverage_summary.txt` | 函数级覆盖率文本表格 |
