# 脚本说明

本目录包含项目的各种部署和运维脚本。

## 脚本列表

### upload_k8s.sh

上传 k8s 配置文件到远程服务器的脚本。

#### 使用方法

**方式 1: 直接传参（适合临时使用）**

```bash
./script/upload_k8s.sh [用户名] [服务器地址] [目标路径] [端口]
```

示例：
```bash
# 使用默认端口 22
./script/upload_k8s.sh root 192.168.1.100 /home/deploy/k8s

# 指定自定义端口
./script/upload_k8s.sh ubuntu 192.168.1.100 /opt/k8s 2222
```

**方式 2: 使用环境变量（推荐生产环境）**

1. 复制示例配置文件：
```bash
cp script/upload_k8s.env.example script/upload_k8s.env
```

2. 编辑配置文件，填写实际值：
```bash
vim script/upload_k8s.env
```

3. 加载环境变量并执行：
```bash
source script/upload_k8s.env && ./script/upload_k8s.sh
```

#### 参数说明

| 参数 | 说明 | 示例 | 是否必需 |
|------|------|------|----------|
| 用户名 | 远程服务器的用户名 | root, ubuntu | 是 |
| 服务器地址 | 远程服务器的 IP 或域名 | 192.168.1.100 | 是 |
| 目标路径 | k8s 配置的目标路径 | /home/deploy/k8s | 是 |
| 端口 | SSH 端口 | 22, 2222 | 否（默认 22） |

#### 环境变量

| 变量名 | 说明 |
|--------|------|
| REMOTE_USER | 远程用户名 |
| REMOTE_HOST | 远程服务器地址 |
| REMOTE_PATH | 目标路径 |
| SSH_PORT | SSH 端口 |

#### 前置要求

1. 本地已创建 `k8s/` 目录并包含配置文件
2. 已配置 SSH 密钥认证（推荐）或知道密码
3. 远程服务器已安装 kubectl

#### 上传后的步骤

1. SSH 登录到远程服务器
2. 应用配置：`kubectl apply -f /path/to/k8s/`
3. 查看状态：`kubectl get pods -n go-pan`

## SSH 密钥配置（推荐）

为避免每次输入密码，建议配置 SSH 密钥认证：

```bash
# 1. 生成 SSH 密钥（如果还没有）
ssh-keygen -t rsa -b 4096 -C "your_email@example.com"

# 2. 复制公钥到远程服务器
ssh-copy-id -p 22 user@remote-host

# 3. 测试连接
ssh -p 22 user@remote-host
```

## 注意事项

1. 首次上传前，请确保 k8s 目录已创建且包含有效配置
2. 脚本会在上传前要求确认
3. 建议先在测试环境验证配置的正确性
4. 生产环境请使用环境变量方式，不要在命令行中暴露敏感信息
5. 确保 `.gitignore` 已包含 `*.env` 文件，避免提交敏感信息

## 故障排除

### 连接超时
- 检查服务器地址和端口是否正确
- 检查防火墙设置
- 确认 SSH 服务正在运行

### 权限拒绝
- 检查用户名是否正确
- 检查 SSH 密钥是否已配置
- 确认远程路径的写入权限

### 目录不存在
- 脚本会自动创建远程目录
- 如果失败，检查用户是否有创建目录的权限

