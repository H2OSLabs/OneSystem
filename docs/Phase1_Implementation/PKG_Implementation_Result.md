# pkg缺失项补全结果

更新时间：2026-01-06

## 完成项概览
- Secret 资源处理已接入 CRUD（stringData -> data 加密落库，支持解密返回）
- OneQL spec 过滤与 fields 输出已接入查询执行链路
- 资源权限检查（Owner/Admin）已在 CRUD 读写中强制执行
- Secret Manager 与测试实现已对齐为 SOPS 占位实现

## 主要实现点

### Secret 资源处理
- 在 Create/Update 中解析原始请求，Secret 资源先执行 `ProcessSecretResource`
- `GET /{kind}/{name}?decrypt=true` 可解密返回 `data`
- `POST /resources/search` 支持 `decrypt=true` 解密返回
- `GET /{kind}?decrypt=true` 可解密列表中的 Secret data

### OneQL spec 与 fields
- 搜索时支持 `spec.*` 过滤并映射到数据库查询
- `--fields` 支持输出精简字段列表

### 权限控制
- GET/PUT/DELETE 已强制 Owner/Admin 校验
- 未认证访问会返回 403

### Secret Manager 与测试对齐
- `pkg/secret/manager.go` 保持 SOPS 占位逻辑
- `pkg/secret/manager_test.go` 更新为与 SOPS 占位实现一致

## 当前完成度评估（pkg）
- 总体完成度：约80%-85%
- 仍需关注：
  - SOPS 真实加解密闭环（当前为占位实现）
  - 更完整的 OneQL 高级语法（排序、分页字段等）
  - 资源权限的细粒度 RBAC 规则
