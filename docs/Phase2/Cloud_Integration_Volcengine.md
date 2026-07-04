# 火山引擎 (Volcengine) ECS 集成指南

**状态**: 草案 (Draft)
**SDK**: `github.com/volcengine/volcengine-go-sdk/service/ecs`
**官方文档**: [火山引擎 ECS API](https://www.volcengine.com/docs/6291/65463)

---

## 1. 概述 (Overview)
OneSystem 与火山引擎 (BytePlus) ECS 集成，用于纳管公有云资源。本方案使用官方 volcano-engine Go SDK 来实现 ECS 实例的创建、监控和销毁。

## 2. 前置条件 (Prerequisites)
*   **账号**: 火山引擎账号。
*   **权限**: IAM 策略，允许 `ecs:*` 相关操作。
*   **凭证**: Access Key 和 Secret Key。

## 3. Go SDK 集成 (Go SDK Integration)

### 3.1 安装
```bash
go get github.com/volcengine/volcengine-go-sdk
```

### 3.2 初始化配置 (Driver Init)
`drivers/volcengine` 包将使用 `AccessKey`/`SecretKey` 进行初始化。

```go
import (
	"github.com/volcengine/volcengine-go-sdk/volcengine"
	"github.com/volcengine/volcengine-go-sdk/volcengine/credentials"
	"github.com/volcengine/volcengine-go-sdk/volcengine/session"
	"github.com/volcengine/volcengine-go-sdk/service/ecs"
)

func CreateClient(ak, sk, region string) (*ecs.ECS) {
	config := volcengine.NewConfig().
		WithCredentials(credentials.NewStaticCredentials(ak, sk, "")).
		WithRegion(region)

	sess, _ := session.NewSession(config)
	return ecs.New(sess)
}
```

### 3.3 核心操作 (Core Operations)

#### 创建实例 (RunInstances)
用于申请新的 ECS 虚拟机。
*   **API**: `RunInstances`
*   **结构体**: `ecs.RunInstancesInput`

```go
input := &ecs.RunInstancesInput{
    InstanceName: volcengine.String("onesystem-node-01"),
    InstanceType: volcengine.String("ecs.g1.large"),
    ImageId:      volcengine.String("image-ybx2..."),
    ZoneId:       volcengine.String("cn-beijing-a"),
    // ...
}
output, err := client.RunInstances(input)
instanceId := *output.InstanceIds[0]
```

#### 查询实例 (DescribeInstances)
用于状态同步 (Reconciliation)。
*   **API**: `DescribeInstances`
*   **结构体**: `ecs.DescribeInstancesInput`

#### 删除实例 (DeleteInstances)
*   **API**: `DeleteInstances` (支持批量删除)

## 4. OneSystem 集成策略
1.  **驱动实现**: 实现 `pkg/drivers/volcengine` 包。
2.  **资源映射**: 将火山引擎 `InstanceType` 映射为 OneSystem `Flavor`。
3.  **账单标签**: 在调用 `RunInstances` 时自动打上 `OneSystem:Owner` 等标签，便于成本追踪。
