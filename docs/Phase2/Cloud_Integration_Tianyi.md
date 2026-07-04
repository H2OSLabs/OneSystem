# 天翼云 (CTYun) ECS 集成指南

**状态**: 草案 (Draft)
**SDK**: `github.com/ctyun-it/ctyun-sdk-go/ctyun-sdk-endpoint/ctecs/common`
**官方文档**: [天翼云开发者中心](https://www.ctyun.cn/document/10026730/10027663)

---

## 1. 概述 (Overview)
OneSystem 与天翼云 (CTYun 4.0/OCP) 集成，用于资源纳管。天翼云通常提供 OpenStack 兼容 API 或自研 API 网关。本指南仅针对 CTYun 原生 Go SDK 集成方式。

## 2. 前置条件 (Prerequisites)
*   **账号**: 天翼云 4.0 账号。
*   **权限**: 拥有 ECS 操作权限的 IAM 用户。
*   **凭证**: AK (AccessKey) 和 SK (SecretKey)。

## 3. Go SDK 集成 (Go SDK Integration)

### 3.1 安装
```bash
go get github.com/ctyun-it/ctyun-sdk-go
```

### 3.2 初始化配置 (Driver Init)

```go
import (
	"github.com/ctyun-it/ctyun-sdk-go/ctyun-sdk-core/ctyun"
	"github.com/ctyun-it/ctyun-sdk-go/ctyun-sdk-endpoint/ctecs/common"
)

func CreateClient(ak, sk, region string) *ctyun.Client {
    // 注意: 天翼云不同资源池(Pool)的 API Endpoint 可能不同
    client := ctyun.NewClient(ctyun.Credential{
        AccessKey: ak,
        SecretKey: sk,
    })
    return client
}
```

### 3.3 核心操作 (Core Operations)

**注意**: 天翼云的 API 结构在不同“资源池”之间差异较大 (OpenStack 底座 vs 自研底座)。OneSystem 应聚焦于 **通用 ECS API (V4)**。

#### 创建实例 (InstanceCreate)
*   **API**: `/v4/ecs/instance_create`
*   **关键参数**: `regionID`, `azName`, `flavorID`, `imageID`。

```go
req := common.InstanceCreateRequest{
    RegionID: "bb9fdb42056f11eda1610242ac110002",
    FlavorID: "c6.large.2",
    ImageID:  "8c68a4a8-4386-4f4c-9f88-828551403266",
    Name:     "onesystem-node-01",
}
// 客户端执行逻辑 (需要简单的 Wrapper 封装)
resp, err := client.Execute(req)
```

#### 删除实例 (InstanceDelete)
*   **API**: `/v4/ecs/instance_delete`
*   **参数**: `instanceID`。

## 4. OneSystem 集成策略
1.  **驱动实现**: 实现 `pkg/drivers/ctyun`。
2.  **Endpoint 挑战**: 天翼云存在大量独立的 Endpoint (例如：北京资源池1 vs 资源池2)。仅特定资源池支持标准的 V4 API。
3.  **推荐建议**: 优先支持 **CTYun 4.0** 标准 Region。对于私有化资源池，建议回退使用 OpenStack Driver (Generic)。
