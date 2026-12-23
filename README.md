# CoffeeHC Commons

一个基于 Go 1.27 的通用工具包，以服务方式封装了各种基础设施组件，依赖于 [boot engine](https://github.com/coffeehc/boot) 框架。

## 安全依赖更新

Fiber 已更新至 `v3.4.0`，pgx/v5 更新至 `v5.9.2`；其连带依赖包括 fasthttp `v1.72.0`、compress `v1.19.0`、gofiber/utils/v2 `v2.1.1`。另将 x/text 更新至 `v0.41.0`，覆盖 Unicode 规范化及 precis 的已知修复。模块最低 Go 版本仍为 `1.27.0`。

pgx 更新包含 [GO-2026-5004](https://pkg.go.dev/vuln/GO-2026-5004) 的 dollar-quoted SQL 参数修复；不改变默认查询协议，也不取消显式 simple protocol 支持。已复核 pgconn 的 `PG*` 环境设置项，隔离列表无需增加。`TestPostgresDollarQuotedParameterSafety` 使用专用 `DBSOURCE_TEST_POSTGRES` 验证默认及 simple protocol 的参数作为数据处理；没有该变量时会明确跳过，不能把普通单测视为真实数据库验证。

此次更新不代表所有依赖告警清零，也不改变消费者的构建工具链；发布应用仍须核对自己的模块图、构建 Go 补丁版本和使用路径。

## 核心服务模块

### logservice - 结构化错误服务（第一版）
- 内置 PostgreSQL 记录、去重聚合、持久事件与独立 handler 重试
- 直接复用 `dbsource.Service`；不要求业务实现 Store，不改变 `base/log`
- 提供分类/脱敏扩展、范围隔离查询、详情过期和非破坏性的注册升级
- [接入说明、边界与真实 PostgreSQL 验证](logservice/README.md)

### 1. asyncservice - 异步执行服务
- 基于 Go 标准库实现动态并发上限和任务生命周期管理
- 支持延迟任务、定时任务调度
- 默认并发上限 100,000，不预分配 goroutine
- 提供 `Submit`、`Schedule`、`AfterFunc`、`ChangePoolSize`、`PoolStatus` 等方法
- 内置 `timingwheel` 包统一管理 timer 注册与停止

### 2. dbsource - 数据库服务
- 支持 MySQL、PostgreSQL、SQLite3
- 对外提供统一的执行、查询、动态行、预处理语句和事务接口
- SQLite/MySQL 由无插件的 `sqlxdialect` 子包实现
- PostgreSQL 由无插件的 `pgdialect` 子包基于原生 `pgxpool` 实现
- 只有父包 `dbsource` 负责插件注册、监控和实现选择，不暴露底层连接池
- `dbsource.Open` 可创建并关闭独立实例，支持迁移时同时连接源库和目标库
- 业务 SQL 统一使用 `?` 占位符，PostgreSQL 标识符和占位符由方言改写；原生 JSON `?` 操作符写作 `??`
- PostgreSQL TLS 通过 `Config.SSLMode`、`SSLRootCert`、`SSLCert` 和 `SSLKey` 配置；空模式固定为 `prefer`，不读取 `PGSSLMODE`
- 通过独立的 [sqlbuilder](sqlbuilder/) 构建带参数的 SQL
- 支持事务、监控、分页查询
- 支持 sharding 分库分表

#### 公共列表查询

统一导入 `github.com/coffeehc/commons/sqlbuilder`。原有两个数据库服务下的同名包均已删除。`webfacade.ParseQuery`、`dbsource.Query` 和 BaseService 的 `dbservice.Query` 共用同一类型。业务层可以在请求内追加授权条件，存储层控制表、投影、分页上限和执行选项。

```go
options := &sqlbuilder.QueryOptions{PrimaryKey: "uid"}
page, count, err := sqlbuilder.BuildQuery("uid,name", "users", 100, query, options)
```

- `BuildQuery` 新增错误返回值，执行前先处理错误。最后一个参数传 `nil` 表示单表查询，计数列默认为 `id`。原先的关联参数放入 `QueryOptions.Join`。计数针对关联后的行，不自动去重。
- `Page` 为空时不分页。要求分页的入口必须拒绝缺页或补默认页。提供分页时上限须为正，页大小默认 30 并按上限截取，负页码按 0 计算，偏移溢出返回错误。构建不修改请求。`ReturnTotal` 为假时 `count` 为 nil。
- 仅使用存储层可信的表名和投影表达式。筛选和排序使用未加引号的列名，可带表前缀。非法运算符、无效排序或空的 `IN`、`NOT IN` 会返回错误。强制条件应先校验，不能依赖可选时间或状态的零值过滤。`BuildUpdate` 没有可写字段时返回 `nil, nil`，调用方跳过执行。
- 内部 RPC 引用 [sqlbuilder/builder.proto](sqlbuilder/builder.proto) 的 `commons.sqlbuilder.Query`。保留原 1 至 4 号字段，停用并保留 5 至 7 号及原名。旧 BaseService 的消息全名、依赖它的生成代码和 `Any` 类型地址需要随调用方一起迁移。服务端仍需核对身份、字段权限、可用运算符、值类型和范围。

#### PostgreSQL 配置来源

PostgreSQL 连接只使用调用方提供的配置和明确默认值，不让 `PG*` 环境变量、当前操作系统用户名、`.pgpass`、`.pg_service.conf` 或默认客户端证书覆盖配置或导致解析失败。`host`、`user`、`database` 必须明确填写；密码可以为空；端口默认 `5432`，连接超时默认 5 秒。`Config.SearchPath` 继续把一个 schema 作为完整标识符传递。

独立连接探测可使用 `pgdialect.ParsePoolConfig(dsn)`，返回原生 `*pgxpool.Config`，其 `ConnConfig` 可交给 `pgx.ConnectConfig`。支持 URL 和 keyword/value DSN、显式 TLS 证书路径及运行时/连接池参数；拒绝 `service`、`servicefile`、`passfile` 这些额外配置源。TLS 验证仍使用显式 CA 或 Go/操作系统正常的系统信任行为。

实现不修改进程环境，也不 fork/vendor pgx。pgx 内部仍会读取环境，但解析前已经覆盖所有对应设置。为隔离 pgx 的 service 选择机制，解析期间创建仅含固定空 section 的临时描述文件；不写入任何用户配置或密码，返回前删除。升级 pgx 时须复核新增的环境参数并运行 `go test -race ./dbsource/...`。

#### Shutdown cancellation 回归

调用 context 已取消或到期，且操作错误链仅包含对应 `context.Canceled` / `context.DeadlineExceeded` 时，dbsource 保留标准 `errors.Is` 身份，不记录错误日志或 DPanic。SQL、约束、连接故障、服务端超时以及混合真实错误仍走原有错误策略；不会仅凭 `ctx.Err()` 或 PostgreSQL `57014` 静默处理。

基线：commons `896d1e7`、pgx `v5.9.1`。真实 PostgreSQL 查询取消时，旧代码记录 DPanic，且 `base/errors.ConverError` 隐藏取消身份。pgx 的超时包装支持 `Unwrap`；标量扫描须优先返回延迟到 `Rows.Next` 才出现的终止错误。事务取消后若物理连接已关闭，回滚仍释放池租约，但不附加该关闭造成的重复错误；独立回滚失败仍保留。

普通回归不需要数据库。真实 PostgreSQL 回归须显式提供测试 DSN，每轮创建独立 `dbsource_cancel_*` schema 并验证删除，不读取应用配置：

```sh
# 仅指向专用测试数据库；凭据通过运行时环境提供。
export DBSOURCE_TEST_POSTGRES='host=127.0.0.1 port=5432 user=test dbname=dbsource_test sslmode=disable'
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

测试通过 `pg_stat_activity` 确认查询已执行后才取消，覆盖 query/row/rows/exec/insert/statement、显式事务、HandleTx、deadline、真实 SQL/约束/连接错误与服务端 timeout。日志断言使用现有同步日志订阅，包含连接标记以避免未接入 logger 时误判为零日志。

真实 SIGTERM 测试通过 `bootintegration` 标签启用。使用包含当前 commons 和 boot checkout 的临时 workspace（boot 启动回滚基线为 `875fb40`），避免改变 commons 的依赖版本：

```sh
# 从 commons 根目录运行，boot checkout 位于相邻目录。
validation_dir=$(mktemp -d)
go -C "$validation_dir" work init "$PWD" "$PWD/../boot"
GOWORK="$validation_dir/go.work" go test -race -tags bootintegration ./dbsource -run '^TestPostgresShutdown' -count=1 -v
# 单独检查 boot 的启动回滚、非零退出与逆序关闭。
go -C ../boot test -race ./engine ./plugin
```

SIGTERM 测试在独立子进程中调用真实 `engine.WaitServiceStop`，模拟 worker Stop 的 cancel/join，再关闭数据库；同时覆盖 active 与 idle shutdown。2026-09-20 在 PostgreSQL 18.6 验证取消错误可识别、DPanic 为零、子进程退出码为零。boot 未作修改；其全模块检查仍有既存 Fiber API、`RegisterPluginByFast`、gRPC 示例及 vet 问题，engine/plugin 生命周期回归单独验证。

### 3. httpc - HTTP 客户端封装
- 基于 resty/v2 封装
- 内置 DNS 缓存（5分钟缓存时间，4分钟刷新）
- 支持连接池（MaxIdleConnsPerHost: 5000）
- 支持重试机制（默认 3 次）
- 支持 HTTP/2

### 4. redisservice - Redis 服务
- 基于 go-redis/v9 实现
- 支持单机和集群模式
- 支持虚拟 Redis 模式（用于测试）
- 内置分布式锁支持
- 提供监控和插件扩展

### 5. sequences - 全局序列号生成器
- 类似 Snowflake 算法
- 18位 ID（3 bits DC + 5 bits Node + 10 bits Sequence + 时间戳）
- 支持反向解析序列号
- 自定义纪元时间（Epoch: 1444281954363）

### 6. memcache - 内存缓存服务
- 基于 freecache 实现
- 默认缓存大小 8MB
- 支持 JSON/Protobuf 编码
- 可配置禁用缓存

### 7. webfacade - Web 服务门面
- 基于 Fiber 框架封装
- 支持查询参数解析
- 支持分页、排序、条件过滤
- 原生统一 AjaxResponse、响应/错误发送与查询分页协议；旧 httpx 响应 Go API 已迁入本包，不保留兼容 wrapper
- 支持可选 total 与三态 next_cursor，默认不请求 COUNT
- [响应合同与迁移说明](webfacade/README.md)

### 8. keylockservice - 键锁服务
- 本地全局锁服务
- 用于防止并发重复操作

### 9. localdbservice - 本地嵌入式数据库
- 基于 cockroachdb/pebble 实现
- 提供嵌入式 KV 存储

### 10. localqueue - 本地持久化队列
- 内置纯 Go 磁盘 FIFO 实现，兼容原有 segment 和 metadata 文件格式
- 同名队列具备进程内和跨进程独占保护
- 单个文件最大 512MB
- 最大消息 4MB
- 每 100 次读写操作或 5 秒同步

### 11. embeddedmqservice - 嵌入式 MQ 服务
- 提供持久化入队、领取、确认、指数退避重试和死信能力
- 支持消息去重、稳定分片和同分片顺序消费
- 支持租约超时恢复、业务 payload 清理和死信保留策略
- 保证 at-least-once 投递，业务处理方负责幂等
- reader 与 worker 统一由 `asyncservice` 执行

### 12. refcache - 引用缓存服务
- 用于缓存引用对象

### 13. bufpool - 缓冲区池
- byte buffer 复用，减少 GC 压力

### 14. coder - 编解码服务
- 支持 JSON（json-iterator）
- 支持 Protobuf
- 自动平台适配

### 15. cryptos - 加密服务
- AES 加密（CBC 模式，支持 PKCS5/PKCS7/Zeros 填充）
- 哈希函数
- 数据脱敏
- 随机数生成

### 16. ipcreator - IP 生成器
- 内置各省 IP 段数据
- 支持按省份随机生成 IP
- 支持全国范围随机生成

### 17. utils - 工具类
- 时间处理
- 字符串处理
- 类型转换
- 文件操作
- 数据脱敏
- 上下文工具
- 任务限流

### 18. models - 基础数据模型
- 基于 Protobuf 的数据结构定义

## 设计特点

1. **统一的服务模式**：所有服务都通过 `EnablePlugin` 初始化，通过 `GetService` 获取
2. **插件化架构**：基于 boot engine 的插件系统
3. **上下文传递**：大多数操作都支持 context.Context
4. **可配置性**：通过 viper 支持配置覆盖
5. **监控支持**：支持操作监控和埋点
6. **高性能**：使用连接池、动态并发控制和缓存优化

## 技术栈

主要依赖：
- `coffeehc/boot` - 插件框架
- `coffeehc/base` - 基础库
- `go-redis/v9` - Redis 客户端
- `resty/v2` - HTTP 客户端
- `sqlx` / `pgx` - 数据库驱动
- `freecache` - 内存缓存
- `pebble/v2` - 嵌入式数据库
- `fiber/v3` - Web 框架
- `viper` - 配置管理
- `zap` - 日志
- `google.golang.org/protobuf` - Protobuf

## 使用方式

### 引入包

```go
import _ "github.com/coffeehc/commons"
```

### 获取服务

```go
// 获取数据库服务
dbService := dbsource.GetService()

// 获取 Redis 服务
redisService := redisservice.GetService()

// 获取异步服务
asyncService := asyncservice.GetService()
```

## License

MIT
