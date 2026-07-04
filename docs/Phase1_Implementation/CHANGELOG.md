# OneSystem MVP 文档更新日志

## 2026-01-05 - Phase 1实施方案优化

### v1.2 - 架构可扩展性增强

**主要更新**: 优化项目架构，预留Phase 2扩展位置

#### 🏗️ 架构设计改进

1. **项目结构扩展** ([OneSystem_Phase1_Implementation_Plan.md](OneSystem_Phase1_Implementation_Plan.md#321-项目结构-可扩展架构))
   - ✅ 预留 `cmd/extensions/` - Phase 2扩展服务入口
   - ✅ 预留 `pkg/extension/` - Extension框架接口
   - ✅ 预留 `pkg/drivers/interface.go` - Driver统一接口
   - ✅ 预留 `pkg/syncer/` - Git同步模块目录
   - ✅ 预留 `pkg/iac/` - IaC引擎目录
   - ✅ 预留 `cli/plugins/` - CLI插件机制
   - ✅ 预留 `extensions/` - 独立扩展服务目录

2. **接口定义** (面向接口编程)

   **EventBus接口** (支持Phase 2替换实现):
   ```go
   type EventBus interface {
       Publish(ctx context.Context, topic string, payload EventPayload) error
       Subscribe(ctx context.Context, topic string) (<-chan EventPayload, error)
       Close() error
   }

   // Phase 1: MemoryBus (内存实现)
   // Phase 2: NATSBus (消息队列实现)
   ```

   **ResourceDriver接口** (支持Phase 2扩展驱动):
   ```go
   type ResourceDriver interface {
       Name() string
       SupportedKinds() []string
       Start(ctx context.Context) error
       Stop(ctx context.Context) error
       Reconcile(ctx context.Context, kind, name string, spec map[string]interface{}) error
       Delete(ctx context.Context, kind, name string) error
       GetStatus(ctx context.Context, kind, name string) (map[string]interface{}, error)
   }

   // Phase 1: DockerDriver
   // Phase 2: K8sDriver, AliCloudDriver, TencentCloudDriver
   ```

3. **新增章节**: [四、扩展策略 (Phase 2预留)](OneSystem_Phase1_Implementation_Plan.md#四扩展策略-phase-2预留)
   - 4.1 扩展架构设计原则
   - 4.2 关键扩展点实现对比 (EventBus, Driver, Extension)
   - 4.3 Phase 2扩展路线图
     - Phase 2.1: GitOps扩展 (3-4周)
     - Phase 2.2: IaC自动化 (4-5周)
     - Phase 2.3: 可观测性 (2-3周)
   - 4.4 迁移检查清单

#### 📊 扩展点对比表

| 扩展点 | Phase 1实现 | Phase 2扩展 | 兼容性 | 代码改动 |
|--------|------------|------------|--------|---------|
| **Event Bus** | MemoryBus (内存) | NATSBus (MQ) | ✅ 同接口 | 仅初始化代码 |
| **Driver** | Docker Driver | K8s/Cloud Drivers | ✅ 同接口 | 零业务逻辑 |
| **Extension** | 预留目录 | Git Syncer, Pulumi | ✅ 插件化 | 独立服务 |
| **CLI插件** | 核心命令 | Runme, TUI | ✅ 插件机制 | 独立二进制 |

#### 🎯 设计原则

1. **接口优先**: 所有核心组件定义接口，实现与接口分离
2. **依赖注入**: 通过接口注入依赖，避免硬编码
3. **事件驱动**: 使用EventBus解耦，新增Driver无需修改核心代码
4. **目录预留**: 预留Phase 2目录结构，降低后期重构成本

#### 📝 文档结构变化

```
OneSystem_Phase1_Implementation_Plan.md
├── 一、Phase 1 目标与范围
├── 二、技术架构设计
├── 三、详细设计与实现
│   ├── 3.1 数据库设计
│   ├── 3.2 API Server 实现
│   │   ├── 3.2.1 项目结构 (可扩展架构) ⭐ 新增
│   │   └── 3.2.2 核心代码模块
│   │       ├── C. Event Bus (接口定义) ⭐ 新增
│   │       ├── D. Driver接口 ⭐ 新增
│   │       └── E. Docker Driver实现 ⭐ 新增
│   ├── 3.3 One CLI 实现
│   └── 3.4 OneQL 实现
├── 四、扩展策略 (Phase 2预留) ⭐ 新增章节
│   ├── 4.1 扩展架构设计原则
│   ├── 4.2 关键扩展点实现对比
│   ├── 4.3 Phase 2扩展路线图
│   └── 4.4 迁移检查清单
├── 五、实施计划 (2周冲刺)
├── 六、Demo场景设计
├── 七、风险与缓解
└── 八、验收标准
```

#### 🔄 向后兼容性

- ✅ Phase 1代码可直接运行，无需Phase 2组件
- ✅ Phase 2升级时，业务逻辑代码零改动
- ✅ API接口保持向后兼容
- ✅ CLI命令参数保持一致

---

### v1.1 - OneAuth集成方案

**主要更新**: 基于OneAuth实际API接口更新Auth集成方案

#### 新增文档

1. **[OneSystem_OneAuth_Integration.md](OneSystem_OneAuth_Integration.md)** ⭐ 核心文档
   - OneAuth系统概览 (Kratos + Hydra架构)
   - OneSystem认证流程设计 (完整时序图)
   - 详细实现方案:
     - CLI原生登录 (调用 `/api/auth/login-native`)
     - 配置文件管理 (`~/.one/config`)
     - Token自动刷新机制
     - API Server Auth中间件 (调用 `/oauth/token/verify`)
     - Token缓存优化 (5分钟本地缓存)
     - RBAC权限检查
   - 完整Go代码示例 (可直接使用)
   - 环境配置 (Docker Compose集成)
   - 测试验证脚本
   - 常见问题排查

2. **[README.md](README.md)** - 文档索引
   - 完整的MVP文档目录
   - 文档阅读建议 (新手入门、开发者、按模块)
   - 最近更新记录
   - 外部文档引用 (OneAuth)

#### 更新文档

**[OneSystem_Phase1_Implementation_Plan.md](OneSystem_Phase1_Implementation_Plan.md)** (v1.0 → v1.1)
- Day 4: Auth集成章节更新:
  - 细化任务清单 (CLI原生登录、Token验证中间件、Token缓存、配置管理)
  - 添加详细设计文档引用
  - 更新验收标准 (具体命令示例)
- 附录章节新增:
  - OneAuth集成文档引用
  - OneAuth外部文档链接

#### 关键API集成

**OneAuth API端点**:
- `POST /api/auth/login-native` - CLI静默登录
- `POST /oauth/token/verify` - Token验证
- `POST /api/oauth/refresh` - Token刷新
- `POST /api/oauth/logout` - 统一登出

**OneSystem集成点**:
- CLI登录: `one login -u user -p pass`
- API中间件: Auth + Token验证 + RBAC
- 配置管理: `~/.one/config.json`

---

### v1.0 - 初始版本

**发布日期**: 2026-01-05

#### 核心内容

1. **Phase 1目标与范围**
   - 核心目标: 实现OneSystem核心底座
   - 交付物清单: API Server, DocumentDB, Secret Manager, Auth, EventBus, Docker Driver, CLI
   - Non-Goals: Git Syncer, Pulumi, Web Terminal, K8s集成

2. **技术架构设计**
   - 系统架构图
   - 技术选型表 (Go, PostgreSQL, SOPS, Gin, Cobra)

3. **详细设计与实现**
   - PostgreSQL JSONB Schema设计
   - 完整代码示例:
     - Resource Manager (CRUD + OneQL)
     - Secret Manager (SOPS/Age)
     - Event Bus (内存实现)
     - Docker Driver (容器创建 + Sidecar SSH)
     - One CLI (login, apply, ssh)

4. **2周冲刺计划**
   - Week 1: 基础设施 (DB + API + Secret + Auth + Resource CRUD)
   - Week 2: 扩展能力 (EventBus + Docker Driver + OneQL + CLI SSH)
   - 每日任务清单与验收标准

5. **Demo场景设计**
   - AI竞赛平台选手完整工作流
   - 5步操作演示 (登录→查看资源→SSH→创建容器→调试)

6. **风险管理**
   - 技术风险识别
   - 进度风险缓解措施

7. **验收标准**
   - 功能验收 (8项用户故事)
   - 非功能验收 (性能、安全、可维护性)

---

## 文档维护

**维护团队**: OneSystem Team
**更新频率**: 重大功能变更时更新
**反馈渠道**: GitHub Issues (待建立)

---

## 快速导航

### 最新文档 (推荐阅读)

1. **[OneSystem_Phase1_Implementation_Plan.md v1.2](OneSystem_Phase1_Implementation_Plan.md)** ⭐⭐⭐⭐⭐
   - Phase 1完整实施方案
   - **新增**: 扩展策略与Phase 2预留设计

2. **[OneSystem_OneAuth_Integration.md](OneSystem_OneAuth_Integration.md)** ⭐⭐⭐⭐⭐
   - OneAuth集成详细方案
   - 完整代码示例

3. **[README.md](README.md)** ⭐⭐⭐⭐
   - 文档索引与阅读指南

### MVP核心文档

- [OneSystem_MVP_V0.1.md](OneSystem_MVP_V0.1.md) - MVP提案
- [OneSystem_Data_Model.md](OneSystem_Data_Model.md) - 数据模型
- [OneSystem_API_Reference.md](OneSystem_API_Reference.md) - API定义
- [OneSystem_User_Stories.md](OneSystem_User_Stories.md) - 用户故事

### 外部参考

- OneAuth文档: `D:\Work\h2os.cloud\one-auth\docs`
  - [API_DOCUMENTATION.md](../../one-auth/docs/API_DOCUMENTATION.md)
  - [CLIENT_INTEGRATION_GUIDE.md](../../one-auth/docs/CLIENT_INTEGRATION_GUIDE.md)
