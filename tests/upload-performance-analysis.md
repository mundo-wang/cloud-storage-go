# 性能测试日志分析报告

## 问题描述
测试日志中出现了大量 401 未授权错误，虽然所有请求都发送了 Cookie。

## 关键发现

### 1. 所有请求都发送了 Cookie
- ✅ **0 个请求缺少 Cookie**（没有 "Cookies sent: none"）
- ✅ 所有失败的请求都正确发送了 `token` 和 `csrf_token` Cookie

### 2. 401 错误统计
- ❌ **71 个 401 错误**（占所有请求的约 5.26%）
- 错误分布：
  - `InitUpload`: 36 次失败
  - `UploadChunk`: 33 次失败  
  - `CompleteUpload`: 12 次失败

### 3. 数据库连接问题
- ⚠️ **5 个数据库连接错误**（"too many clients already"）
- 这些错误会导致 token 黑名单检查失败

## 根本原因分析

### 问题 1: 所有 VU 共享同一个 Token
**当前实现**：
- k6 的 `setup()` 函数只执行一次
- 返回的 token 被所有 VU（虚拟用户）共享
- 在高并发（1000 VU）下，同一个 token 被大量并发使用

**影响**：
- 虽然技术上可行，但在高并发下可能导致：
  1. 后端检测到异常使用模式
  2. 数据库连接池压力过大
  3. Token 验证逻辑在高并发下的竞争条件

### 问题 2: 数据库连接池耗尽
**证据**：
- 日志中出现 "too many clients already (SQLSTATE 53300)" 错误
- 这发生在 token 黑名单检查时

**影响**：
- `ValidateAccessToken()` 中的黑名单检查需要数据库连接
- 当数据库连接池耗尽时，检查失败，返回错误
- 根据代码逻辑，数据库错误会导致 token 验证失败（安全优先策略）

```go
// internal/utils/jwt.go:69-73
blacklisted, err := IsTokenBlacklisted(tokenStr)
if err != nil {
    // 如果数据库错误，记录日志但不继续验证（安全优先策略）
    return nil, fmt.Errorf("failed to check token blacklist: %w", err)
}
```

### 问题 3: Token 验证的竞争条件
在高并发下，同一个 token 的验证请求可能：
1. 同时访问数据库
2. 导致数据库连接池压力
3. 部分请求因连接失败而返回 401

## 解决方案建议

### 方案 1: 为每个 VU 单独登录（推荐）
修改测试脚本，让每个 VU 在开始测试前单独登录：

```javascript
export default function () {
  // 每个 VU 单独登录
  const tokens = login();
  if (!tokens || !tokens.accessToken) {
    console.error('Login failed for VU:', __VU);
    return;
  }
  
  // 使用自己的 token 进行上传
  uploadFile(tokens.accessToken, tokens.csrfToken, tokens.cookies, ...);
}
```

**优点**：
- 每个 VU 使用独立的 token
- 减少单个 token 的并发压力
- 更接近真实场景

**缺点**：
- 增加登录请求数量
- 测试时间可能延长

### 方案 2: 增加数据库连接池大小
如果使用共享 token，需要：
1. 增加 PostgreSQL 的 `max_connections`
2. 优化应用数据库连接池配置
3. 考虑使用连接池代理（如 PgBouncer）

### 方案 3: 优化 Token 验证逻辑
1. 添加 token 验证缓存（Redis）
2. 减少数据库查询频率
3. 优化黑名单检查逻辑

### 方案 4: 降低并发数
如果必须使用共享 token：
- 降低 VU 数量（如从 1000 降到 500）
- 增加请求间隔时间
- 分阶段增加并发

## 当前测试结果

- ✅ **登录成功率**: 100%
- ⚠️ **上传成功率**: 77.62%（低于 95% 阈值）
- ❌ **401 错误率**: 5.26%
- ⚠️ **数据库连接错误**: 5 次

## 结论

**问题不是"未登录的请求"**，而是：
1. **所有请求都正确发送了 Cookie**
2. **但在高并发下，数据库连接池耗尽导致 token 验证失败**
3. **所有 VU 共享同一个 token 加剧了这个问题**

**建议**：
- 优先采用方案 1（每个 VU 单独登录）
- 如果必须共享 token，则增加数据库连接池大小
- 监控数据库连接使用情况

