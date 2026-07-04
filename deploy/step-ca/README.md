# step-ca SSH CA 部署指南

## 架构

```
                    互联网
                      │
        ┌─────────────┼─────────────┐
        │             │             │
        ▼             ▼             ▼
  api.h2os.cloud   one-auth.    step-ca.h2os.cloud
      :443        h2os.cloud        :8443
        │             │             │
   ┌────┴────┐   ┌────┴────┐       │   ← step-ca 直接暴露
   │ Traefik │   │ Traefik │       │     自签 TLS，客户端用
   │  /Nginx │   │  /Nginx │       │     CA 指纹验证
   └────┬────┘   └────┬────┘       │
        │             │             │
        ▼             ▼             ▼
   API Server    OneAuth        step-ca
    :8080         :4433          :8443
        │                          │
        └──── localhost ───────────┘
              (内部通信，同一台机器)
```

**为什么 step-ca 不走 Traefik/Nginx？**
- step-ca 用自签 CA 证书做 TLS，客户端通过 CA 指纹验证身份
- 程序化访问（API Server、节点 step CLI）都支持指纹验证
- 没有浏览器直接访问 step-ca，不需要 Let's Encrypt 公共信任

## 前提条件

1. **DNS**：`step-ca.h2os.cloud` A 记录指向 API Server 同一台机器
2. **防火墙**：端口 `8443` 对外开放（节点需要访问）
3. **PostgreSQL**：宿主机已运行（复用 OneSystem 的 PG 实例）
4. **Python3**：脚本依赖（用于修改 JSON 配置）

## 快速部署

### 交互模式（推荐首次部署）

```bash
sudo bash deploy/step-ca/setup.sh
```

脚本会交互式询问：
- step-ca 域名（默认 `step-ca.h2os.cloud`）
- 监听端口（默认 `8443`）
- PostgreSQL 连接信息
- JWK 密钥输出目录

### 非交互模式

```bash
sudo STEP_CA_DB_PASSWORD=你的密码 bash deploy/step-ca/setup.sh --defaults
```

### 卸载

```bash
sudo bash deploy/step-ca/setup.sh --uninstall
```

## 部署后配置

### 1. 配置 API Server

脚本输出中会显示需要添加到 `.env` 的内容：

```bash
STEP_CA_URL=https://localhost:8443
STEP_CA_ROOT_FILE=/etc/step-ca/certs/root_ca.crt
STEP_CA_JWK_KEY_FILE=/etc/onesystem/stepca-jwk.pem
STEP_CA_PROVISIONER=onesystem-api
```

> API Server 用 `localhost:8443` 通信（同机），不走外网域名。

重启 API Server 后日志应显示：
```
step-ca SSH CA initialized (URL: https://localhost:8443)
```

### 2. 配置目标节点

在需要支持 step-ca 证书登录的节点上：

```bash
# 获取 User CA 公钥（在 step-ca 所在机器执行）
STEPPATH=/etc/step-ca step ssh config --roots
# 输出: ecdsa-sha2-nistp256 AAAA...

# 在目标节点上：
echo "ecdsa-sha2-nistp256 AAAA..." > /etc/ssh/step_user_ca.pub

cat > /etc/ssh/sshd_config.d/onesystem-stepca.conf << 'EOF'
TrustedUserCAKeys /etc/ssh/step_user_ca.pub
EOF

systemctl restart sshd
```

### 3. 验证

```bash
# step-ca 健康检查（本地）
curl -sk https://localhost:8443/health

# step-ca 健康检查（外部，DNS 生效后）
curl -sk https://step-ca.h2os.cloud:8443/health

# 通过 API Server 验证
curl -H "Authorization: Bearer $TOKEN" https://api.h2os.cloud/api/v1/sshca/health

# 测试证书签发
one ssh --cert node-01
```

## 目录结构

```
/etc/step-ca/                    ← step-ca 数据目录
├── config/
│   ├── ca.json                  # 主配置（含 PostgreSQL、Provisioners）
│   └── defaults.json            # CLI 默认值
├── certs/
│   ├── root_ca.crt              # 根 CA 证书（分发给客户端）
│   └── intermediate_ca.crt      # 中间 CA 证书
├── secrets/
│   ├── root_ca_key              # 根 CA 私钥（加密存储）
│   ├── intermediate_ca_key      # 中间 CA 私钥（加密存储）
│   ├── ssh_host_ca_key          # SSH Host CA 私钥
│   └── ssh_user_ca_key          # SSH User CA 私钥
├── password.txt                 # 密钥加密密码
└── templates/ssh/               # SSH 证书模板（可选）

/etc/onesystem/
└── stepca-jwk.pem               ← API Server 用的 JWK 私钥
```

## 故障排查

```bash
# 查看日志
journalctl -u step-ca -f

# 检查端口监听
ss -tlnp | grep 8443

# 检查 PostgreSQL 连接
psql "postgresql://stepca:password@127.0.0.1:5432/stepca" -c "SELECT 1;"

# 检查 CA 指纹
step certificate fingerprint /etc/step-ca/certs/root_ca.crt

# 检查 Provisioners
STEPPATH=/etc/step-ca step ca provisioner list

# 重启
sudo systemctl restart step-ca
```

## Host 证书自动续签

在已注册的节点上配置 systemd timer：

```bash
# 复制 service + timer 文件
sudo cp deploy/step-ca/step-ssh-renew.service /etc/systemd/system/
sudo cp deploy/step-ca/step-ssh-renew.timer /etc/systemd/system/

# 启用定时器（每周续签）
sudo systemctl enable --now step-ssh-renew.timer
```
