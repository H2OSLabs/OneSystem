# OneSystem Phase 1 实施文档

**最后更新**: 2026-01-05

---

## 📋 文档目录

### 1. [OneSystem_Phase1_Implementation_Plan.md](OneSystem_Phase1_Implementation_Plan.md) ⭐⭐⭐⭐⭐
**Phase 1 完整实施方案**

**版本**: v1.2 | **工期**: 9-11人天

**内容概览**:
- Phase 1 目标与范围定义
- 完整技术架构设计
- PostgreSQL JSONB Schema设计
- **完整代码示例** (Go):
  - Resource Manager (CRUD + OneQL)
  - Secret Manager (SOPS/Age)
  - Event Bus (接口 + 内存实现)
  - Resource Driver接口
  - Docker Driver实现
  - One CLI
- **扩展策略** (Phase 2预留):
  - 接口化设计 (EventBus, ResourceDriver)
  - 预留目录结构
  - Phase 2扩展路线图
- **2周冲刺计划** (按天分解任务)
- Demo场景设计
- 风险管理与验收标准

**适用人群**: 开发工程师、技术负责人

**关键特性**:
- ✅ 接口优先设计 (面向接口编程)
- ✅ Phase 2扩展位置预留
- ✅ EventBus: MemoryBus → NATSBus (零业务代码改动)
- ✅ Driver: DockerDriver → K8s/Cloud Drivers (插件化)
- ✅ 完整的Go代码实现示例

---

### 2. [OneSystem_OneAuth_Integration.md](OneSystem_OneAuth_Integration.md) ⭐⭐⭐⭐⭐
**OneAuth集成详细方案**

**版本**: v1.0 | **日期**: 2026-01-05

**内容概览**:
- OneAuth系统架构概览 (Kratos + Hydra)
- OneSystem认证流程设计 (完整时序图)
- **完整实现代码**:
  - CLI原生登录 (`one login -u user -p pass`)
  - 配置文件管理 (`~/.one/config`)
  - Token自动刷新机制
  - API Server Auth中间件
  - Token验证与缓存 (5分钟本地缓存)
  - RBAC权限检查
- 环境配置 (Docker Compose集成)
- 测试验证脚本
- 常见问题排查

**适用人群**: 负责Auth集成的开发人员

**关键特性**:
- ✅ 基于OneAuth **实际开放API**
  - `POST /api/auth/login-native` - CLI静默登录
  - `POST /oauth/token/verify` - Token验证
  - `POST /api/oauth/refresh` - Token刷新
- ✅ 完整的Go代码示例 (可直接使用)
- ✅ Token缓存优化 (减少OneAuth负载)
- ✅ 与实施计划 Day 4 任务对应

---

### 3. [CHANGELOG.md](CHANGELOG.md)
**文档版本更新日志**

记录了Phase 1实施文档的所有版本变更历史:
- v1.2 (2026-01-05): 架构可扩展性增强 - 预留Phase 2扩展位置
- v1.1 (2026-01-05): OneAuth集成方案 - 基于实际API更新
- v1.0 (2026-01-05): 初始版本发布

---

## 📖 阅读指南

### 首次阅读 (新手入门)

1. **了解背景**: 先阅读 [../MVP/OneSystem_MVP_V0.1.md](../MVP/OneSystem_MVP_V0.1.md) 了解OneSystem整体设计
2. **理解需求**: 阅读 [../MVP/OneSystem_User_Stories.md](../MVP/OneSystem_User_Stories.md) 了解Phase 1用户故事
3. **开始实施**: 阅读 [OneSystem_Phase1_Implementation_Plan.md](OneSystem_Phase1_Implementation_Plan.md)

### 开发人员 (快速开始)

#### Week 1 任务

**Day 1-2: 基础设施搭建**
- 参考: [OneSystem_Phase1_Implementation_Plan.md § 3.1 数据库设计](OneSystem_Phase1_Implementation_Plan.md#31-数据库设计)
- 参考: [OneSystem_Phase1_Implementation_Plan.md § 3.2.2.A 核心API框架](OneSystem_Phase1_Implementation_Plan.md#322-核心代码模块)

**Day 3: Secret管理**
- 参考: [OneSystem_Phase1_Implementation_Plan.md § 3.2.2.B Secret Manager](OneSystem_Phase1_Implementation_Plan.md#b-secret-manager-实现)

**Day 4: Auth集成** ⭐ 关键任务
- **首先阅读**: [OneSystem_OneAuth_Integration.md](OneSystem_OneAuth_Integration.md)
- 参考OneAuth文档: `D:\Work\h2os.cloud\one-auth\docs\`
  - [API_DOCUMENTATION.md](../../one-auth/docs/API_DOCUMENTATION.md)
  - [CLIENT_INTEGRATION_GUIDE.md](../../one-auth/docs/CLIENT_INTEGRATION_GUIDE.md)

**Day 5: Resource CRUD**
- 参考: [OneSystem_Phase1_Implementation_Plan.md § 3.2.2.A Resource Manager](OneSystem_Phase1_Implementation_Plan.md#a-resource-manager-实现)

#### Week 2 任务

**Day 6-7: Event Bus + Driver架构**
- 参考: [OneSystem_Phase1_Implementation_Plan.md § 3.2.2.C EventBus接口](OneSystem_Phase1_Implementation_Plan.md#c-event-bus-接口定义)
- 参考: [OneSystem_Phase1_Implementation_Plan.md § 3.2.2.D ResourceDriver接口](OneSystem_Phase1_Implementation_Plan.md#d-driver接口定义)
- 参考: [OneSystem_Phase1_Implementation_Plan.md § 3.2.2.E DockerDriver实现](OneSystem_Phase1_Implementation_Plan.md#e-docker-driver-实现)

**Day 8-9: CLI工具**
- 参考: [OneSystem_Phase1_Implementation_Plan.md § 3.3 One CLI实现](OneSystem_Phase1_Implementation_Plan.md#33-one-cli-实现)

**Day 10: OneQL查询**
- 参考: [OneSystem_Phase1_Implementation_Plan.md § 3.4 OneQL实现](OneSystem_Phase1_Implementation_Plan.md#34-oneql-实现)

### 架构师 (扩展设计)

阅读重点:
1. [OneSystem_Phase1_Implementation_Plan.md § 四、扩展策略](OneSystem_Phase1_Implementation_Plan.md#四扩展策略-phase-2预留)
   - 4.1 扩展架构设计原则
   - 4.2 关键扩展点实现对比
   - 4.3 Phase 2扩展路线图

2. 接口定义:
   - EventBus接口 (内存 → NATS)
   - ResourceDriver接口 (Docker → K8s/Cloud)

3. 预留目录结构:
   - `cmd/extensions/` - Phase 2扩展服务入口
   - `pkg/extension/` - Extension框架接口
   - `pkg/syncer/` - Git同步模块
   - `pkg/iac/` - IaC引擎

---

## 🔗 相关文档

### MVP文档 (设计阶段)
位于: [../MVP/](../MVP/)

- [OneSystem_MVP_V0.1.md](../MVP/OneSystem_MVP_V0.1.md) - MVP提案
- [OneSystem_Data_Model.md](../MVP/OneSystem_Data_Model.md) - 数据模型
- [OneSystem_API_Reference.md](../MVP/OneSystem_API_Reference.md) - API定义
- [OneSystem_CLI_Reference.md](../MVP/OneSystem_CLI_Reference.md) - CLI规范
- [OneSystem_User_Stories.md](../MVP/OneSystem_User_Stories.md) - 用户故事

### OneAuth文档 (外部依赖)
位于: `D:\Work\h2os.cloud\one-auth\docs\`

- [API_DOCUMENTATION.md](../../one-auth/docs/API_DOCUMENTATION.md) - OneAuth完整API
- [CLIENT_INTEGRATION_GUIDE.md](../../one-auth/docs/CLIENT_INTEGRATION_GUIDE.md) - 客户端集成指南

---

## ⚙️ 环境准备

### 依赖服务

1. **PostgreSQL 14+**
   - 需要JSONB支持
   - 推荐使用Docker部署

2. **OneAuth服务**
   - 位于: `D:\Work\h2os.cloud\one-auth`
   - 启动方式: 参考OneAuth文档

3. **Docker Engine**
   - Phase 1 DockerDriver依赖

### 开发环境

```bash
# 1. 克隆项目
cd d:\Work\h2os.cloud\OneSystem

# 2. 初始化Go模块
go mod init github.com/h2os/onesystem

# 3. 安装依赖
go get github.com/gin-gonic/gin
go get github.com/spf13/cobra
go get gorm.io/gorm
go get gorm.io/driver/postgres

# 4. 配置环境变量 (参考实施文档)
cp .env.example .env
# 编辑 .env 文件

# 5. 启动OneAuth (按OneAuth文档操作)
cd ../one-auth
docker-compose up -d

# 6. 初始化数据库
cd ../OneSystem
# 执行数据库迁移脚本 (参考实施文档 § 3.1)
```

---

## 🎯 Phase 1 目标

### 核心交付物

1. ✅ **API Server** - RESTful API + OneQL查询
2. ✅ **DocumentDB** - PostgreSQL JSONB存储
3. ✅ **Secret Manager** - SOPS/Age加密
4. ✅ **Auth集成** - OneAuth OAuth2认证
5. ✅ **Event Bus** - 内存Event Bus (接口化)
6. ✅ **Docker Driver** - 容器生命周期管理 + Sidecar SSH
7. ✅ **One CLI** - `login/apply/get/delete/ssh` 命令

### 验收标准

完整验收标准见: [OneSystem_Phase1_Implementation_Plan.md § 八、验收标准](OneSystem_Phase1_Implementation_Plan.md#八验收标准)

**关键用户故事**:
- US-1.1: ✅ 用户可通过CLI登录OneSystem
- US-2.1: ✅ 用户可通过YAML声明式管理资源
- US-3.1: ✅ 用户可安全存储Secret
- US-4.1: ✅ 用户可通过CLI安全SSH到容器

---

## 📊 实施进度跟踪

### Week 1 (基础设施)
- [ ] Day 1-2: 数据库 + API框架
- [ ] Day 3: Secret Manager
- [ ] Day 4: Auth集成
- [ ] Day 5: Resource CRUD

### Week 2 (扩展能力)
- [ ] Day 6-7: EventBus + Driver + Docker Driver
- [ ] Day 8-9: One CLI (apply + ssh)
- [ ] Day 10: OneQL查询

---

## 💡 常见问题

### Q1: Phase 1和Phase 2的边界在哪里?

**A**: Phase 1聚焦核心底座:
- ✅ 包含: 资源管理、Secret管理、Docker容器、基础SSH
- ❌ 不包含: Git同步、Pulumi/Terraform、K8s集成、Web Terminal

### Q2: 为什么要预留Phase 2扩展位置?

**A**: 避免后期重构成本:
- 接口化设计: EventBus/Driver接口在Phase 1定义，Phase 2只需替换实现
- 目录预留: Phase 2新增代码放在预留目录，不影响Phase 1代码
- 零业务改动: 升级Phase 2时，业务逻辑代码无需修改

### Q3: OneAuth集成复杂吗?

**A**: 不复杂，已提供完整代码:
- CLI登录: 调用 `/api/auth/login-native` (一个HTTP POST)
- Token验证: 调用 `/oauth/token/verify` + 5分钟缓存
- 完整示例: 见 [OneSystem_OneAuth_Integration.md](OneSystem_OneAuth_Integration.md)

### Q4: 如何测试Phase 1功能?

**A**: 按Demo场景测试:
1. `one login -u user -p pass`
2. `one get ecs --field status=running`
3. `one ssh my-ecs-1`
4. `one apply -f service.yaml`
5. `one ssh my-service-container`

完整Demo: [OneSystem_Phase1_Implementation_Plan.md § 六、Demo场景](OneSystem_Phase1_Implementation_Plan.md#六demo场景设计)

---

## 🔄 文档更新

**维护团队**: OneSystem Development Team

**更新历史**: 见 [CHANGELOG.md](CHANGELOG.md)

**反馈渠道**: GitHub Issues (待建立)

---

**开始实施**: 请先阅读 [OneSystem_Phase1_Implementation_Plan.md](OneSystem_Phase1_Implementation_Plan.md) 第一章了解Phase 1目标
