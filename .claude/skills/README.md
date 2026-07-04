# OneSystem 开发规范 (Skills)

本目录包含 OneSystem 项目的开发规范文档，供 Claude Code 和开发者参考。

## 目录结构

```
skills/
├── one-system/                  # 接入 Skill（可复制到其他项目）
│   ├── overview.md              #   平台概览、资源模型、HTTP API、EventBus
│   ├── onesystem-cli.md         #   CLI 对接参考手册
│   ├── oneauth-integration.md   #   OneAuth 集成规范
│   └── rbac-permissions.md      #   RBAC 权限模型参考
├── deploy.md                    # 内部：部署与更新指南
├── extension-architecture.md    # 内部：扩展架构开发规范
├── ezagent-integration.md       # 内部：EZAgent42 迭代开发
├── skill-creator/               # 工具：Skill 创建与评估
└── README.md
```

## 分类说明

### `one-system/` — 接入 Skill（可外部复制）

面向第三方项目集成 OneSystem 的参考规范。将整个目录复制到其他项目即可使用：

```bash
cp -r .claude/skills/one-system/ <target-project>/.claude/skills/one-system/
```

| 文件 | 说明 | 适用场景 |
|------|------|----------|
| overview.md | 平台概览、资源模型、HTTP API、EventBus | 了解平台能力、直接调用 API |
| onesystem-cli.md | CLI (`one`) 完整参考 | 通过 CLI 操作 OneSystem 资源 |
| oneauth-integration.md | OneAuth OAuth2 集成 | 认证、登录登出、Token 管理 |
| rbac-permissions.md | RBAC 权限模型 | 角色权限判定、API 访问控制 |

### 内部开发 Skill

仅供 OneSystem 项目本身开发使用：

| 文件 | 说明 | 适用场景 |
|------|------|----------|
| deploy.md | 部署与更新指南 | 生产环境部署、更新、回滚 |
| extension-architecture.md | 扩展架构开发规范 | 新增服务端/客户端功能时必读 |
| ezagent-integration.md | EZAgent42 迭代开发 | ResPool v2 集成、Allocation 实现 |

### 工具

| 目录 | 说明 |
|------|------|
| skill-creator/ | Skill 创建、评估与优化工具 |
