# 阿里云 (Aliyun) ECS SDK 集成指南

**状态**: 草案 (Draft)
**SDK**: `github.com/alibabacloud-go/ecs-20140526/v4/client`
**官方文档**: [阿里云 ECS SDK Go](https://next.api.aliyun.com/api-tools/sdk/Ecs)

---

## 1. 概述 (Overview)
OneSystem 与阿里云 ECS 集成，用于纳管公有云资源。本方案使用官方阿里云 Go SDK (V2) 来实现 ECS 实例的创建、监控和销毁。

## 2. 前置条件 (Prerequisites)
*   **账号**: 拥有 RAM 用户的阿里云账号。
*   **权限**: `AliyunECSFullAccess` (或者自定义策略，包含 `ecs:CreateInstance`, `ecs:DeleteInstance`, `ecs:DescribeInstances`)。
*   **凭证**: AccessKey ID 和 AccessKey Secret。

## 3. Go SDK 集成 (Go SDK Integration)

### 3.1 安装
```bash
go get github.com/alibabacloud-go/darabonba-openapi/v2/client
go get github.com/alibabacloud-go/ecs-20140526/v4/client
```

### 3.2 初始化配置 (Driver Init)
`drivers/aliyun` 包将使用 `AccessKey` 对进行客户端初始化。

```go
import (
	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	ecs "github.com/alibabacloud-go/ecs-20140526/v4/client"
	"github.com/alibabacloud-go/tea/tea"
)

func CreateClient(accessKeyId *string, accessKeySecret *string, regionId *string) (_result *ecs.Client, _err error) {
	config := &openapi.Config{
		AccessKeyId:     accessKeyId,
		AccessKeySecret: accessKeySecret,
	}
	// 杭州 Region 的 Endpoint
	config.Endpoint = tea.String("ecs." + *regionId + ".aliyuncs.com")
	_result = &ecs.Client{}
	_result, _err = ecs.NewClient(config)
	return _result, _err
}
```

### 3.3 核心操作 (Core Operations)

#### 创建实例 (RunInstances)
用于申请新的 ECS 虚拟机。
*   **API**: `RunInstances`
*   **关键参数**: RegionId, ImageId, InstanceType, SecurityGroupId, VSwitchId.

```go
request := &ecs.RunInstancesRequest{
    RegionId: tea.String("cn-hangzhou"),
    ImageId:  tea.String("ubuntu_22_04_x64_20G_alibase_20240926.vhd"),
    InstanceType: tea.String("ecs.g6.large"),
    InstanceName: tea.String("onesystem-node-01"),
    // ... 其他网络配置
}
response, err := client.RunInstances(request)
instanceId := response.Body.InstanceIdSets.InstanceIdSet[0]
```

#### 查询实例 (DescribeInstances)
用于状态同步 (Reconciliation)。
*   **API**: `DescribeInstances`

#### 删除实例 (DeleteInstance)
*   **API**: `DeleteInstance` (Force=true 强制释放)

## 4. OneSystem 集成策略
1.  **密钥管理**: AccessKeys 存储在 Vault 或 K8s Secret 中，由 OneSystem `CloudProvider` 资源引用。
2.  **元数据映射**:
    *   OneSystem `Machine.Name` <-> 阿里云 `InstanceName`
    *   OneSystem `Machine.Spec` <-> 阿里云 `InstanceType`
3.  **生命周期**: OneSystem Controller 调用 SDK 方法，使 ECS 实际状态与声明状态保持一致。
