# My Project

一个基于 Go 的企业级 Web 应用脚手架，集成了 HTTP API、gRPC 服务、命令行脚本等多种运行模式。

## 技术栈

- **Web 框架**: Gin
- **ORM**: GORM
- **缓存**: Redis
- **消息队列**: Kafka
- **RPC**: gRPC
- **依赖注入**: Wire
- **配置管理**: Viper
- **日志**: Zap
- **API 文档**: Swagger
- **CLI**: Cobra

## 项目结构

```
.
├── api/                    # API 定义
│   └── proto/              # Protobuf 定义文件
├── cmd/                    # 应用入口
│   ├── server/             # HTTP 服务入口
│   ├── rpc/                # gRPC 服务入口
│   └── scripts/            # 命令行脚本入口
│       └── commands/       # 脚本命令实现
├── configs/                # 配置文件
├── docs/                   # Swagger 文档
├── internal/               # 内部代码（不对外暴露）
│   ├── app/                # 应用初始化、Wire 依赖注入
│   ├── cache/              # 缓存层（SmartCache、布隆过滤器等）
│   ├── config/             # 配置加载
│   ├── database/           # 数据库连接
│   ├── handler/            # HTTP 处理器
│   ├── idempotent/         # 幂等性处理
│   ├── lock/               # 分布式锁
│   ├── logger/             # 日志
│   ├── middleware/         # 中间件（JWT、CORS、限流等）
│   ├── model/              # 数据模型
│   ├── mq/                 # 消息队列
│   ├── provider/           # Wire Provider
│   ├── ratelimit/          # 限流器
│   ├── repository/         # 数据访问层
│   ├── router/             # 路由
│   ├── rpc/                # gRPC 服务实现
│   └── service/            # 业务逻辑层
├── pkg/                    # 公共包（可对外暴露）
│   ├── errors/             # 错误定义
│   ├── response/           # 统一响应
│   └── utils/              # 工具函数
├── scripts/                # 数据库脚本
├── Dockerfile              # Docker 构建文件
├── docker-compose.yaml     # Docker Compose 编排
├── docker-entrypoint.sh    # Docker 入口脚本
├── Makefile                # 构建脚本
└── README.md
```

## 快速开始

### 环境要求

- Go 1.21+
- Docker & Docker Compose
- MySQL 8.0
- Redis 7.0

### 本地开发

```bash
# 1. 启动基础设施
docker-compose up -d mysql redis kafka

# 2. 复制配置文件
cp configs/config.yaml configs/config.local.yaml
# 根据需要修改配置

# 3. 运行数据库迁移
make scripts CMD='migrate up'

# 4. 填充测试数据（可选）
make scripts CMD='seed all'

# 5. 启动 HTTP 服务
make run

# 6. 启动 RPC 服务（另开终端）
make run-rpc
```

### 访问服务

- HTTP API: http://localhost:8080
- Swagger 文档: http://localhost:8080/swagger/index.html
- gRPC: localhost:9080
- Kafka UI: http://localhost:8081

## 构建

```bash
# 构建 HTTP 服务
make build

# 构建 RPC 服务
make build-rpc

# 构建脚本工具
make build-scripts

# 构建所有
make build-all
```

构建产物在 `build/` 目录：
- `my-project` - HTTP 服务
- `my-project-rpc` - gRPC 服务
- `my-project-scripts` - 命令行脚本

## 部署

### Docker 部署（推荐）

#### 1. 构建镜像

```bash
docker build -t my-project:latest .
```

#### 2. 启动服务

```bash
# 启动 HTTP 服务（常驻后台）
docker run -d --name my-project-server \
  -p 8080:8080 \
  -v /path/to/config.yaml:/app/configs/config.yaml \
  my-project:latest server

# 启动 RPC 服务（常驻后台）
docker run -d --name my-project-rpc \
  -p 9080:9080 \
  -v /path/to/config.yaml:/app/configs/config.yaml \
  my-project:latest rpc
```

#### 3. 运行脚本

```bash
# 数据库迁移
docker run --rm \
  -v /path/to/config.yaml:/app/configs/config.yaml \
  my-project:latest scripts migrate up

# 填充数据
docker run --rm \
  -v /path/to/config.yaml:/app/configs/config.yaml \
  my-project:latest scripts seed all

# 其他脚本
docker run --rm \
  -v /path/to/config.yaml:/app/configs/config.yaml \
  my-project:latest scripts user reset-password --username admin
```

#### 4. Docker Compose 一键部署

```bash
# 启动所有服务
docker-compose up -d

# 查看日志
docker-compose logs -f

# 运行脚本
docker-compose run --rm server scripts migrate up

# 停止服务
docker-compose down
```

### 二进制部署

```bash
# 1. 构建
make build-all

# 2. 上传到服务器
scp build/* user@server:/app/
scp configs/config.yaml user@server:/app/

# 3. 运行
# HTTP 服务
./my-project -config config.yaml

# RPC 服务
./my-project-rpc -config config.yaml

# 脚本
./my-project-scripts --config config.yaml migrate up
```

## 脚本命令

项目包含丰富的命令行脚本，用于数据库迁移、数据管理、缓存操作、报表生成等。

### 数据库迁移

```bash
# 执行迁移
./my-project-scripts --config config.yaml migrate up

# 查看迁移状态
./my-project-scripts --config config.yaml migrate status

# 回滚迁移（危险操作）
./my-project-scripts --config config.yaml migrate down --force
```

### 数据填充

```bash
# 填充所有测试数据
./my-project-scripts --config config.yaml seed all

# 只填充用户
./my-project-scripts --config config.yaml seed users

# 只填充产品
./my-project-scripts --config config.yaml seed products
```

### 用户管理

```bash
# 重置密码
./my-project-scripts --config config.yaml user reset-password --username admin --password 123456

# 禁用用户
./my-project-scripts --config config.yaml user disable --username user1

# 启用用户
./my-project-scripts --config config.yaml user disable --username user1 --enable

# 导出用户
./my-project-scripts --config config.yaml user export --output users.csv
```

### 清理任务

```bash
# 清理过期订单（预览）
./my-project-scripts --config config.yaml cleanup expired-orders --days 7 --dry-run

# 清理过期订单（执行）
./my-project-scripts --config config.yaml cleanup expired-orders --days 7

# 清理缓存
./my-project-scripts --config config.yaml cleanup cache --pattern "user:*"
```

### 缓存管理

```bash
# 缓存预热
./my-project-scripts --config config.yaml cache warmup

# 查看缓存统计
./my-project-scripts --config config.yaml cache stats

# 清空缓存（危险操作）
./my-project-scripts --config config.yaml cache flush --force
```

### 报表生成

```bash
# 日报
./my-project-scripts --config config.yaml report daily
./my-project-scripts --config config.yaml report daily --date 2024-01-01

# 订单报表
./my-project-scripts --config config.yaml report orders --start 2024-01-01 --end 2024-01-31

# 用户报表
./my-project-scripts --config config.yaml report users
```

## API 接口

### 认证接口

| 方法 | 路径 | 说明 | 认证 |
|------|------|------|------|
| POST | /api/v1/auth/register | 用户注册 | 否 |
| POST | /api/v1/auth/login | 用户登录 | 否 |
| POST | /api/v1/auth/refresh | 刷新 Token | 是 |
| GET | /api/v1/auth/profile | 获取个人信息 | 是 |
| PUT | /api/v1/auth/profile | 更新个人信息 | 是 |

### 用户接口

| 方法 | 路径 | 说明 | 认证 |
|------|------|------|------|
| GET | /api/v1/users | 用户列表（分页） | 是 |
| GET | /api/v1/users/search | 用户条件查询 | 是 |
| GET | /api/v1/users/:id | 获取用户详情 | 是 |
| POST | /api/v1/users | 创建用户 | 是 |
| PUT | /api/v1/users/:id | 更新用户 | 是 |
| DELETE | /api/v1/users/:id | 删除用户 | 是 |

### 产品接口

| 方法 | 路径 | 说明 | 认证 |
|------|------|------|------|
| GET | /api/v1/products | 产品列表（分页） | 否 |
| GET | /api/v1/products/search | 产品条件查询 | 否 |
| GET | /api/v1/products/active | 获取所有上架产品 | 否 |
| GET | /api/v1/products/:id | 获取产品详情 | 否 |
| POST | /api/v1/products | 创建产品 | 是 |
| PUT | /api/v1/products/:id | 更新产品 | 是 |
| DELETE | /api/v1/products/:id | 删除产品 | 是 |

### 订单接口

| 方法 | 路径 | 说明 | 认证 |
|------|------|------|------|
| GET | /api/v1/orders | 订单列表（分页） | 是 |
| GET | /api/v1/orders/search | 订单条件查询 | 是 |
| GET | /api/v1/orders/my | 我的订单 | 是 |
| GET | /api/v1/orders/:id | 订单详情 | 是 |
| POST | /api/v1/orders | 创建订单 | 是 |
| POST | /api/v1/orders/:id/pay | 支付订单 | 是 |
| POST | /api/v1/orders/:id/cancel | 取消订单 | 是 |

## 配置说明

```yaml
app:
  name: my-project
  env: development      # development, staging, production
  port: 8080
  debug: true

server:
  read_timeout: 10s
  write_timeout: 10s

database:
  host: localhost
  port: 3306
  username: root
  password: 123456
  dbname: my_project

redis:
  host: localhost
  port: 6379
  password: ""
  db: 0

kafka:
  brokers:
    - localhost:9092
  group_id: my-project-group

jwt:
  secret: "your-secret-key"   # 生产环境请更换
  expiry: 24h

log:
  level: debug               # debug, info, warn, error
  format: json               # json, console
```

## 环境变量

配置也可以通过环境变量覆盖：

```bash
APP_PORT=8080
APP_DEBUG=true
DB_HOST=localhost
DB_PORT=3306
DB_USER=root
DB_PASSWORD=123456
DB_NAME=my_project
REDIS_HOST=localhost
REDIS_PORT=6379
JWT_SECRET=your-secret-key
LOG_LEVEL=info
```

## 开发命令

```bash
make help           # 查看所有命令

# 构建
make build          # 构建 HTTP 服务
make build-rpc      # 构建 RPC 服务
make build-scripts  # 构建脚本工具
make build-all      # 构建所有

# 运行
make run            # 运行 HTTP 服务
make run-rpc        # 运行 RPC 服务
make dev            # 热重载运行（需要 air）

# 代码生成
make swagger        # 生成 Swagger 文档
make wire           # 生成 Wire 依赖注入代码
make proto          # 生成 Protobuf 代码
make generate       # 生成所有

# 测试
make test           # 运行测试
make test-coverage  # 测试覆盖率

# 代码质量
make lint           # 代码检查
make fmt            # 格式化代码
make tidy           # 整理依赖

# Docker
make docker-build   # 构建镜像
make docker-up      # 启动服务
make docker-down    # 停止服务
make docker-logs    # 查看日志
make docker-migrate # Docker 中运行迁移
make docker-seed    # Docker 中运行数据填充
```

## 项目特性

### 缓存保护

- **缓存穿透**: 布隆过滤器 + 空值缓存
- **缓存击穿**: SingleFlight 合并请求
- **缓存雪崩**: TTL 随机抖动

### 并发控制

- **分布式锁**: 基于 Redis 的分布式锁
- **幂等性**: 请求幂等性保证
- **限流**: 基于 Redis 的滑动窗口限流

### 安全特性

- **JWT 认证**: 支持 Token 刷新
- **CORS**: 跨域配置
- **请求 ID**: 全链路追踪

## License

MIT License
