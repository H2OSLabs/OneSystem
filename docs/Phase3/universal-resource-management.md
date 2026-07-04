# Universal Resource Management — 全资源纳管方案

> ResPool 扩展：将文档、图片、数据集等非基础设施资源纳入 OneSystem 统一管理

## 1. 背景与动机

OneSystem 当前通过 KRM（Kubernetes Resource Model）管理基础设施资源（BMS、ECS、VM、Container 等），
ResPool 提供了 Allocation + 容量 + 计费 + 租约的完整生命周期。

但组织中还有大量"非基础设施资源"需要统一管理：

| 资源类别 | 示例 |
|----------|------|
| 文档 | 架构设计文档、合同、技术报告、SOP |
| 图片 | 监控截图、设计稿、诊断图、Logo |
| 数据集 | 训练数据、日志归档、测试数据集 |
| 构建产物 | 二进制包、容器镜像、模型权重文件 |
| 许可证 | 软件 License、API Key、证书 |

这些资源目前散落在各系统中（网盘、Git、OSS、本地），缺乏统一的检索、权限、分配和审计能力。

**目标**：复用 OneSystem 已有的 KRM + ResPool 体系，以最小侵入扩展到全资源纳管。

---

## 2. 可行性分析

### 2.1 架构天然支持

OneSystem 的 KRM 模型已具备全资源纳管的核心能力：

| 能力 | 现状 | 扩展文档/图片等是否需要改动 |
|------|------|--------------------------|
| KRM 统一模型 | `{apiVersion, kind, metadata, spec, status}` + JSONB | 无需改动 |
| Kind 注册表 | `pkg/models/kind_registry.go` 动态注册 | 新增 Kind 即可 |
| 通用 CRUD API | `GET/POST/PATCH/DELETE /api/v1/{resource}` | 自动生效 |
| OneQL 查询 | 支持任意嵌套 JSONB 字段 | 自动生效 |
| Allocation 引用 | `resource_ref` 按 Kind+Name 引用 | 自动生效 |
| EventBus 事件 | `resource.created/updated/deleted` | 自动生效 |
| RBAC | 按 namespace + kind 控制 | 自动生效 |
| CLI | `one get/apply/delete` | 自动生效 |

**结论**：注册新 Kind 后，现有 API、CLI、查询、事件、权限体系全部自动适用，零侵入。

### 2.2 与专业系统的定位区分

| 系统 | 定位 | OneSystem 的角色 |
|------|------|-----------------|
| S3 / OSS / MinIO | 文件存储 | 不替代，通过 `storage_ref` 指向 |
| Git / DVC | 版本管理 | 不替代，记录版本指针 |
| Harbor / Registry | 镜像仓库 | 不替代，记录镜像元数据 |
| OneSystem | **资源目录 + 资产台账 + 分配调度** | 统一元数据、权限、分配、审计 |

---

## 3. 新增 Kind 定义

### 3.1 Kind 注册总览

| Kind | Resource (URL) | CLI Alias | 用途 |
|------|---------------|-----------|------|
| `Document` | `documents` | `doc` | 文档（设计文档、合同、报告、SOP） |
| `Image` | `images` | `img` | 图片（截图、设计稿、诊断图） |
| `Dataset` | `datasets` | `ds` | 数据集（训练数据、日志归档） |
| `Artifact` | `artifacts` | `art` | 构建产物（二进制包、模型权重） |
| `License` | `licenses` | `lic` | 许可证（软件 License、证书） |

> 注：凭证类资源复用现有 `Secret` Kind，不新增。

### 3.2 通用 storage_ref 结构

所有涉及文件存储的 Kind 共享统一的 `storage_ref` 结构：

```yaml
spec:
  storage_ref:
    backend: s3              # s3 | oss | minio | local | git | registry
    endpoint: ""             # 可选，自定义 endpoint（MinIO 等）
    bucket: "docs-prod"      # 桶/仓库名
    key: "path/to/file.pdf"  # 对象 key / 文件路径
    url: "s3://docs-prod/path/to/file.pdf"  # 完整 URL（可选，便于直接访问）
    region: "cn-beijing"     # 可选
    checksum: "sha256:abc..."  # 可选，完整性校验
```

### 3.3 各 Kind YAML 示例

#### Document

```yaml
apiVersion: v1
kind: Document
metadata:
  name: arch-design-v3
  namespace: team-eng
  labels:
    category: architecture
    format: pdf
    confidential: "true"
spec:
  title: "OneSystem 微内核架构设计"
  description: "Phase 3 架构设计文档，含 ResPool 全资源纳管方案"
  format: pdf
  size_bytes: 2048576
  author: alice
  version: "3.0"
  tags: ["architecture", "microkernel", "design"]
  storage_ref:
    backend: s3
    bucket: docs-prod
    key: "arch/design-v3.pdf"
  # 可选：参与 ResPool
  pricing:
    model: fixed
    unit_price: 0
    currency: USDT
    unit: access
status:
  phase: Active
```

#### Image

```yaml
apiVersion: v1
kind: Image
metadata:
  name: gpu-node-monitor-01
  namespace: team-ops
  labels:
    category: monitoring
    related-resource: bms/gpu-farm-01
spec:
  description: "GPU 节点监控面板截图"
  format: png
  size_bytes: 524288
  resolution: "1920x1080"
  captured_at: "2026-03-10T14:00:00Z"
  author: bob
  tags: ["monitoring", "gpu", "grafana"]
  storage_ref:
    backend: oss
    bucket: images-prod
    key: "screenshots/gpu-node-01.png"
    region: cn-beijing
status:
  phase: Active
```

#### Dataset

```yaml
apiVersion: v1
kind: Dataset
metadata:
  name: imagenet-2024
  namespace: data-lake
  labels:
    domain: cv
    quality: verified
spec:
  title: "ImageNet 2024 Training Set"
  description: "Computer vision training dataset, 14M images"
  format: tar.gz
  size_bytes: 157286400000    # ~150GB
  record_count: 14000000
  schema_version: "2.0"
  source: "https://image-net.org"
  tags: ["cv", "training", "imagenet"]
  storage_ref:
    backend: s3
    bucket: datasets
    key: "cv/imagenet-2024.tar.gz"
    checksum: "sha256:a1b2c3..."
  # ResPool 集成：数据集可被分配
  pricing:
    model: fixed
    unit_price: 500
    currency: USDT
    unit: quarter
  capacity:
    total: 5          # 最多同时 5 个团队使用
    available: 5
    unit: access-license
  availability:
    schedule: "24/7"
    lead_time: "0"
status:
  phase: Active
```

#### Artifact

```yaml
apiVersion: v1
kind: Artifact
metadata:
  name: onesystem-v2.1.0-linux-amd64
  namespace: releases
  labels:
    type: binary
    arch: amd64
    os: linux
spec:
  title: "OneSystem CLI v2.1.0"
  artifact_type: binary       # binary | container-image | model-weight | helm-chart
  version: "2.1.0"
  format: tar.gz
  size_bytes: 52428800
  build_ref:
    commit: "abc123def"
    branch: "release/v2.1.0"
    pipeline: "https://ci.example.com/builds/1234"
  tags: ["release", "cli", "stable"]
  storage_ref:
    backend: s3
    bucket: releases
    key: "onesystem/v2.1.0/onesystem-linux-amd64.tar.gz"
    checksum: "sha256:def456..."
status:
  phase: Active
```

#### License

```yaml
apiVersion: v1
kind: License
metadata:
  name: jetbrains-team-2026
  namespace: team-eng
  labels:
    vendor: jetbrains
    product: intellij-ultimate
spec:
  vendor: "JetBrains"
  product: "IntelliJ IDEA Ultimate"
  license_type: team           # individual | team | enterprise | site
  license_key_ref:
    secret: jetbrains-license-key  # 引用 Secret Kind 存储实际 key
  valid_from: "2026-01-01T00:00:00Z"
  valid_until: "2026-12-31T23:59:59Z"
  max_seats: 10
  tags: ["ide", "development"]
  # ResPool 集成：License 席位可被分配
  pricing:
    model: fixed
    unit_price: 649
    currency: USD
    unit: seat-year
  capacity:
    total: 10
    available: 10
    unit: seat
status:
  phase: Active
```

---

## 4. 分层架构设计

采用渐进式三层设计，每层独立可用，按需启用：

```
┌─────────────────────────────────────────────────────────┐
│                    Layer C: 生命周期管理                   │
│   Allocation 分配 · Lease 租约 · Invoice 计费 · Quota     │
├─────────────────────────────────────────────────────────┤
│                    Layer B: 存储代理层                     │
│   Upload/Download API · Presigned URL · 存储抽象接口       │
├─────────────────────────────────────────────────────────┤
│                    Layer A: 元数据纳管                     │
│   Kind 注册 · CRUD API · OneQL 查询 · EventBus · RBAC    │
└─────────────────────────────────────────────────────────┘
```

### Layer A：元数据纳管（核心，最小实现）

**职责**：在 OneSystem 中注册新 Kind，用 YAML 管理资源元数据，文件本体存储在外部系统。

**改动范围**：
- `pkg/models/kind_registry.go` — 注册 Document, Image, Dataset, Artifact, License
- 无需其他代码改动

**用户操作**：
```bash
# 创建文档资源
one apply -f document.yaml

# 查询所有文档
one get doc -n team-eng

# 按标签查询
one get doc -q "label.category:architecture label.format:pdf"

# 跨命名空间搜索
one get doc --all-namespaces -q "label.confidential:true"

# 删除
one delete doc arch-design-v3 -n team-eng
```

**自动获得的能力**：
- 通用 CRUD REST API
- OneQL 嵌套字段查询与排序
- EventBus 事件（resource.created/updated/deleted）
- RBAC 命名空间隔离
- CLI `one get/apply/delete` 完整支持

### Layer B：存储代理层（可选进阶）

**职责**：OneSystem API 提供统一的文件上传/下载入口，后端对接 S3/OSS/MinIO。

**新增接口**：
```
POST   /api/v1/{kind}/{name}/upload     → 上传文件 + 自动创建/更新元数据
GET    /api/v1/{kind}/{name}/content    → 代理下载 或 返回 Presigned URL
DELETE /api/v1/{kind}/{name}            → 删除元数据 + 清理存储文件
```

**新增目录结构**：
```
pkg/
  storage/                  # 存储抽象层
    interface.go            # StorageBackend interface
    s3.go                   # S3 / MinIO 实现
    oss.go                  # 阿里云 OSS 实现
    local.go                # 本地文件系统（开发/测试用）
  handlers/
    upload.go               # 上传/下载 handler
```

**StorageBackend 接口定义**：
```go
type StorageBackend interface {
    Name() string
    Put(ctx context.Context, bucket, key string, reader io.Reader, meta map[string]string) error
    Get(ctx context.Context, bucket, key string) (io.ReadCloser, error)
    Delete(ctx context.Context, bucket, key string) error
    Presign(ctx context.Context, bucket, key string, expiry time.Duration) (string, error)
    Exists(ctx context.Context, bucket, key string) (bool, error)
}
```

**CLI 扩展**：
```bash
# 上传文件（自动创建 Document 元数据）
one upload doc ./design-v3.pdf \
  --name arch-design-v3 \
  --namespace team-eng \
  --labels category=architecture,format=pdf

# 下载文件
one download doc arch-design-v3 -n team-eng -o ./design-v3.pdf

# 获取 Presigned URL（临时直接访问链接）
one presign doc arch-design-v3 -n team-eng --expiry 1h
```

### Layer C：生命周期管理（按需）

**职责**：通过现有 Allocation 机制管理非基础设施资源的使用权。

**无需代码改动**——现有 Allocation 体系已完全支持：

```bash
# 将数据集分配给团队
one alloc create \
  --resource ds/imagenet-2024 \
  --amount 1 --unit access-license \
  --duration 90d \
  --consumer team-ml \
  --purpose "Q2 模型训练"

# 分配 License 席位
one alloc create \
  --resource lic/jetbrains-team-2026 \
  --amount 1 --unit seat \
  --duration 365d \
  --consumer alice

# 到期自动回收（LeaseExpiryChecker 已实现）
# 容量自动扣减/恢复（已实现）
# 配额限制（已实现）
```

---

## 5. 代码变更清单

### Layer A（最小实现）

| 文件 | 变更 | 说明 |
|------|------|------|
| `pkg/models/kind_registry.go` | 新增 5 个 Kind 注册 | Document, Image, Dataset, Artifact, License |
| `examples/document.yaml` | 新增 | Document 示例 YAML |
| `examples/image-resource.yaml` | 新增 | Image 示例 YAML |
| `examples/dataset.yaml` | 新增 | Dataset 示例 YAML |
| `examples/artifact.yaml` | 新增 | Artifact 示例 YAML |
| `examples/license.yaml` | 新增 | License 示例 YAML |

### Layer B（存储代理）

| 文件 | 变更 | 说明 |
|------|------|------|
| `pkg/storage/interface.go` | 新增 | StorageBackend 接口定义 |
| `pkg/storage/s3.go` | 新增 | S3/MinIO 实现 |
| `pkg/storage/oss.go` | 新增 | 阿里云 OSS 实现 |
| `pkg/storage/local.go` | 新增 | 本地文件存储（开发用） |
| `pkg/handlers/upload.go` | 新增 | 上传/下载 HTTP handler |
| `cmd/one/commands/upload.go` | 新增 | `one upload/download/presign` CLI 命令 |
| `cmd/api-server/main.go` | 修改 | 注册上传/下载路由 |

### Layer C（生命周期管理）

无代码改动，复用现有 Allocation 体系。

---

## 6. 实施路径

| 阶段 | 内容 | 依赖 | 预估工作量 |
|------|------|------|-----------|
| **A-1** | Kind 注册 + 示例 YAML | 无 | 小 |
| **A-2** | 端到端验证（apply/get/query/delete） | A-1 | 小 |
| **B-1** | StorageBackend 接口 + Local 实现 | A-1 | 小 |
| **B-2** | S3/MinIO 实现 | B-1 | 中 |
| **B-3** | Upload/Download API + CLI | B-1 | 中 |
| **B-4** | OSS 实现 | B-1 | 中 |
| **C-1** | Allocation 联动验证 | A-1 | 小（仅验证） |
| **C-2** | RBAC 按 Kind 精细控制 | A-1 | 中 |
| **C-3** | 审计日志扩展 | A-1 | 中 |

**推荐启动顺序**：A-1 → A-2 → C-1 → B-1 → B-3 → B-2

---

## 7. 关键设计决策

### 7.1 元数据 vs 文件本体

| 方案 | 优点 | 缺点 | 推荐场景 |
|------|------|------|----------|
| **仅元数据**（Layer A） | 零侵入、立即可用、不增加存储压力 | 文件管理仍分散 | 资产台账、资源目录 |
| **元数据 + 存储代理**（Layer A+B） | 统一入口、权限控制文件访问 | 需部署对象存储、增加运维复杂度 | 需要统一权限控制文件访问 |

**推荐**：从 Layer A 开始，按需启用 Layer B。

### 7.2 版本管理策略

| 方案 | 实现方式 | 适用场景 |
|------|----------|----------|
| **spec.version 字段** | 手动维护版本号 | 简单版本标记 |
| **同名多版本** | `arch-design-v1`, `arch-design-v2` | 需要保留所有版本 |
| **外部版本管理** | `storage_ref` 指向 Git/DVC | 深度版本管理（代码/数据集） |

**推荐**：`spec.version` 字段 + 按需对接外部版本管理，不在 OneSystem 中重新发明版本控制。

### 7.3 大文件处理

- 元数据存 PostgreSQL JSONB（KB 级别）
- 文件本体存对象存储（S3/OSS/MinIO）
- API 层通过 Presigned URL 实现客户端直传，避免服务端中转大文件
- 建议单文件上限：5GB（S3 multipart upload）

### 7.4 搜索与发现

现有 OneQL 已支持，无需额外开发：

```bash
# 按格式查找
one get doc -q "spec.format:pdf"

# 按作者查找
one get doc -q "spec.author:alice"

# 按大小范围
one get ds -q "spec.size_bytes>=1073741824"   # > 1GB

# 按标签组合
one get art -q "label.type:binary label.arch:amd64 label.os:linux"

# 跨类型搜索（通过 label 约定）
one get doc,img,ds -q "label.project:onesystem"
```

---

## 8. 与现有 ResPool 功能的集成矩阵

| ResPool 功能 | Document | Image | Dataset | Artifact | License |
|-------------|----------|-------|---------|----------|---------|
| 元数据 CRUD | ✅ | ✅ | ✅ | ✅ | ✅ |
| OneQL 查询 | ✅ | ✅ | ✅ | ✅ | ✅ |
| EventBus 事件 | ✅ | ✅ | ✅ | ✅ | ✅ |
| RBAC 权限 | ✅ | ✅ | ✅ | ✅ | ✅ |
| Allocation 分配 | 可选 | 少见 | ✅ 常用 | 可选 | ✅ 常用 |
| 容量管理 | 少见 | 少见 | ✅ | 少见 | ✅ |
| 计费 | 少见 | 少见 | ✅ | 可选 | ✅ |
| 租约/自动回收 | 少见 | 少见 | ✅ | 可选 | ✅ |
| 配额策略 | 可选 | 可选 | ✅ | 可选 | ✅ |

---

## 9. 风险与缓解

| 风险 | 影响 | 缓解措施 |
|------|------|----------|
| Kind 数量膨胀 | API 路由增多、注册表复杂度增加 | 控制新增 Kind 节奏，通用类型用 label 区分而非新增 Kind |
| 存储后端故障 | 文件无法访问（Layer B） | Layer A 元数据独立于存储后端，降级为元数据目录 |
| 大文件上传超时 | 用户体验差 | Presigned URL 客户端直传，绕过 API Server |
| 元数据与实际文件不一致 | 元数据指向不存在的文件 | 定期一致性检查（reconcile controller） |

---

## 10. 未来扩展

- **全文搜索**：对 Document 内容建立搜索索引（集成 Elasticsearch/Meilisearch）
- **自动标签**：利用 AI Agent 自动为上传资源打标签、生成描述
- **跨系统同步**：Discovery Controller 扩展为文件系统/OSS 扫描，自动发现并注册资源
- **数据血缘**：通过 `spec.source_ref` 和 `spec.derived_from` 追踪资源间关系
- **MCP Server 集成**：Phase 4 的 MCP Server 可同时暴露基础设施和非基础设施资源
