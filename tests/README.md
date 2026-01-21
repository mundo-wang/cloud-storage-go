# 性能测试

## 测试目标

单机上传能支撑1000并发用户，上传1M文件1s返回。

## 测试脚本

### upload-performance.js

并发上传性能测试脚本，使用 k6 工具。

#### 测试场景

1. **用户登录**：先登录获取 access_token 和 csrf_token
2. **并发上传**：1000并发用户同时上传1KB文件
3. **总上传量**：总共上传10MB（10240个文件）

#### 配置参数

可通过环境变量配置：

- `BASE_URL`: 服务器地址（默认: `http://localhost:80`）
- `USERNAME`: 测试用户名（默认: `testuser`）
- `PASSWORD`: 测试用户密码（默认: `testpass123`）
- `FILE_SIZE`: 单个文件大小，单位字节（默认: `1024`，即1KB）
- `TOTAL_SIZE_MB`: 总上传大小，单位MB（默认: `10`）

#### 运行方式

```bash
# 安装 k6（如果未安装）
# Ubuntu/Debian:
sudo apt-key adv --keyserver hkp://keyserver.ubuntu.com:80 --recv-keys C5AD17C747E3415A3642D57D77C6C491D6AC1D6
echo "deb https://dl.k6.io/deb stable main" | sudo tee /etc/apt/sources.list.d/k6.list
sudo apt-get update
sudo apt-get install k6

# macOS:
brew install k6

# 运行测试
k6 run tests/upload-performance.js

# 使用自定义配置
BASE_URL=http://192.168.0.104:80 \
USERNAME=myuser \
PASSWORD=mypass \
k6 run tests/upload-performance.js
```

#### 测试阶段

1. **预热阶段**：10秒内从0增加到1000并发
2. **稳定阶段**：保持1000并发30秒
3. **冷却阶段**：10秒内从1000降到0

#### 性能指标

- **成功率阈值**：上传成功率 > 95%
- **响应时间阈值**：95%的请求在2秒内完成
- **自定义指标**：
  - `upload_success`: 上传成功率
  - `upload_duration`: 上传耗时分布

#### 测试前准备

1. 确保测试用户已注册：
   ```bash
   curl -X POST http://localhost:80/api/v1/register \
     -H "Content-Type: application/json" \
     -d '{"username":"testuser","password":"testpass123"}'
   ```

2. 或者使用现有用户，通过环境变量指定：
   ```bash
   USERNAME=existing_user PASSWORD=existing_pass k6 run tests/upload-performance.js
   ```

#### 输出示例

测试完成后会显示：
- HTTP请求统计（请求数、成功率、响应时间等）
- 自定义指标统计
- 阈值检查结果
