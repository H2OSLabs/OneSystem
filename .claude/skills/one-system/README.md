# OneSystem 接入 Skill

> 本目录包含接入 OneSystem 平台所需的参考规范。供 Claude Code 在开发集成功能时自动参考。

## 包含规范

| 文件 | 说明 | 适用场景 |
|------|------|----------|
| [overview.md](overview.md) | 平台概览、资源模型 (21 Kind)、HTTP API、EventBus | 了解平台能力、直接调用 API |
| [onesystem-cli.md](onesystem-cli.md) | CLI (`one`) 完整参考手册 | 通过 CLI 操作 OneSystem 资源 |
| [oneauth-integration.md](oneauth-integration.md) | OneAuth OAuth2 集成规范 | 认证、登录登出、Token 管理 |
| [rbac-permissions.md](rbac-permissions.md) | RBAC 权限模型参考 | 角色权限判定、API 访问控制 |

## 已集成的外部服务

| 服务 | 集成方式 | 资源 Kind | 说明 |
|------|---------|----------|------|
| Aliyun ECS | Provider → GenericDriver | ECS | 阿里云 ECS 实例管理 |
| Incus | Provider → GenericDriver + EventBus Adapter | VM, Container, IncusInstance | 私有云 LXC/VM |
| Teleport | Controller + EventBus Adapter | Machine, BareMetalServer | SSH 证书+角色同步 |
| step-ca | SSH CA Client + EventBus Adapter | BareMetalServer, VM, Machine | SSH host/user 证书 |
| **OneAPI** | **Driver + EventBus Adapter** | **AIChannel, AIToken, AIQuota** | **AI 模型网关声明式管理** |
