# OneSystem OneQL 与 DocumentDB 设计

## 1. OneQL 语法

OneQL 采用 "基于标签的过滤器 (Tag-based Filter)" 语法，旨在兼顾 CLI 操作的效率与表达力。

### 1.1 核心语法
- **精确匹配 (`:`)**: `key:value` (例如: `env:prod`, `status:active`)
- **模糊匹配 (`~`)**: `key~value` (例如: `name~web`, `config~proxy`)
- **比较查询 (`>`, `>=`, `<`, `<=`)**: `key>value` (例如: `cpu>4`, `memory>=16G`, `created_at>2025-01-01`)
- **逻辑运算符**:
  - `AND`: 空格 (隐式)。 `env:prod status:active`
  - `OR`: `OR` 标签。 `(region:cn-bj OR region:cn-hz)`
  - `NOT`: `!` 前缀 (建议)。 `!env:dev`

## 2. DocumentDB 设计 (PostgreSQL JSONB)

为了支持 OneQL 的动态特性并确保性能，我们将使用 PostgreSQL 混合架构：核心元数据列 + JSONB 负载。

### 2.1 模式设计 (Schema Design)

表名: `resources`

| 列名 | 类型 | 索引 | 说明 |
| :--- | :--- | :--- | :--- |
| `id` | UUID | PK | 唯一资源 ID |
| `api_version` | VARCHAR | B-Tree | 例如: `v1` |
| `kind` | VARCHAR | B-Tree | 例如: `ECS`, `Service` |
| `metadata` | JSONB | GIN | 存储 `name`, `labels`, `owner`, `created_at` |
| `spec` | JSONB | GIN (path) | 主要资源规格说明 (Specification) |
| `status` | JSONB | - | 运行时状态 (查询频率较低) |
| `content_hash` | VARCHAR | - | Git Blob SHA 用于同步检查 |
| `updated_at` | TIMESTAMP | B-Tree | 最后同步时间 |

### 2.2 查询类型的索引策略

#### A. 精确匹配 (Precise Matching `key:value`)
*   **目标**: 高选择性字段 (例如: `metadata.env`, `metadata.owner`)。
*   **实现**: 在 `metadata` 和 `spec` 上建立 `GIN` 索引。
*   **SQL**:
    ```sql
    -- 查询: env:prod
    SELECT * FROM resources WHERE metadata @> '{"labels": {"env": "prod"}}';
    ```

#### B. 模糊匹配 (Fuzzy Matching `key~value`)
*   **目标**: 名称、描述、字符串内容。
*   **实现**: 使用 `pg_trgm` (Trigram) 索引针对特定文本路径，或建立专用的全文检索生成列。
*   **SQL (简单版)**:
    ```sql
    -- 查询: name~web
    SELECT * FROM resources WHERE metadata->>'name' ILIKE '%web%';
    ```
*   **SQL (优化版)**:
    ```sql
    -- 启用扩展
    CREATE EXTENSION IF NOT EXISTS pg_trgm;
    -- 建立索引
    CREATE INDEX idx_metadata_name_trgm ON resources USING gin ((metadata->>'name') gin_trgm_ops);
    -- 查询
    SELECT * FROM resources WHERE metadata->>'name' ILIKE '%web%';
    ```

#### C. 比较查询 (Comparison `key>value`)
*   **目标**: 数值字段 (cpu, memory) 或日期。
*   **挑战**: JSONB 将数字存储为文本/json-number，相比原生列，索引对范围查询的支持有限。
*   **实现**:
    1.  **基于表达式的 B-Tree 索引**: 针对特定的特定常用字段。
        ```sql
        CREATE INDEX idx_cpu ON resources (((spec->'configuration'->>'cpu')::int));
        ```
    2.  **SQL**:
        ```sql
        -- 查询: cpu>4
        SELECT * FROM resources WHERE (spec->'configuration'->>'cpu')::int > 4;
        ```

### 2.3 OneQL 转换层

解析器 (Parser) 将把 OneQL AST (抽象语法树) 转换为 SQL。

| OneQL | 中间层 JSON Filter | PostgreSQL 子句 |
| :--- | :--- | :--- |
| `owner:me` | `{"field": "metadata.owner", "op": "eq", "value": "me"}` | `metadata @> '{"owner": "me"}'` |
| `cpu>4` | `{"field": "spec.configuration.cpu", "op": "gt", "value": 4}` | `(spec->'config'->>'cpu')::int > 4` |
| `name~web` | `{"field": "metadata.name", "op": "contains", "value": "web"}` | `metadata->>'name' ILIKE '%web%'` |

## 3. 实施步骤

1.  **数据库初始化**: 创建 `resources` 表和基础 GIN 索引。
2.  **OneQL 解析器**: 实现一个简单的递归下降解析器，将 OneQL 字符串转换为 Filter 对象。
3.  **SQL 构建器**: 将 Filter 对象转换为 SQL `WHERE` 子句。
4.  **同步逻辑**: 从 Git 同步 YAML 文件到 DB 的逻辑 (如有需要，将特定 YAML 字段扁平化到顶级 JSONB)。
