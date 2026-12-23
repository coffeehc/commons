# CoffeeHC Commons

Go 1.27 公共契约、算法与调用方持有的工具。根包无插件注册，依赖方向为 BaseService → Commons。按需导入下列十个包。

| 包 | 如何使用 |
| --- | --- |
| [sqlbuilder](sqlbuilder/README.md) | 四字段 Query、SQL 构造、统计边界和参数绑定。数据库由存储层选择。 |
| [webfacade](webfacade/README.md) | HTTP 响应、分页与筛选授权，端点决定字段和业务范围。 |
| [coder](coder/coder_base.go) | JSON、Protobuf、字节和整数。默认整数大端，历史小端数据用 Int64LECoder。ByteCoder.Marshal 借用输入，Unmarshal 复制数据。 |
| [sequences](sequences/layout.go) | 位布局、Unix 毫秒范围、编号解析。发号由 idservice 管理。 |
| [httpc](httpc/SECURITY.md) | 构造请求客户端、连接池和可选 DNS 缓存。 |
| [cryptos](cryptos/README.md) | 随机字节、摘要与存量格式读取。 |
| [bufpool](bufpool/impl.go) | Pool 零值可用，256 B 到 1 MiB 分级。仅归还原切片，禁止归还其他大数组的子切片，归还后停止访问。 |
| [filelock](filelock/lock.go) | Acquire 获取目录解析后的文件锁，持有者调用 Close。支持系统文件锁的平台提供跨进程互斥，其他平台仅进程内有效。 |
| [timeutil](timeutil/calendar.go) | 默认固定 UTC+8，WeekStart 按传入时区取周一。 |
| [concurrency](concurrency/limiter.go) | 用 NewLimiter 限制在途工作数，Acquire(ctx) 成功后 defer Release()，Resize 缩容不打断正在执行的任务。 |

## 版本迁移

本次删除五个旧包，未提供旧路径转发。升级前检查直接导入、测试替身、go.mod 的 replace 和间接依赖。存在旧协议或数据的服务先保留其可用版本，完成读写方核对后再升级。

| 已退出能力 | 处理办法 |
| --- | --- |
| timingwheel | 应用通过 BaseService 的 asyncservice.Schedule 和 AfterFunc 调度。 |
| utils | 旧 TaskLimiter 改用 concurrency.NewLimiter，任务完成等待用 sync.WaitGroup。Context 取值使用类型断言，Base64 用标准库匹配 RawStdEncoding 或 RawURLEncoding，整数小端用 coder.Int64LECoder，IP 地址用 net/netip。 |
| models | 新列表只用 sqlbuilder.Query。旧 commons.model.PageQuery 的字段和编号与新分页不同。核对 RPC 描述符、Any 类型和缓存封装，按原定义解码后逐字段转换，禁止直接重解释旧字节。 |
| localqueue | 原分段 FIFO 的最后修复提交为 [afe0b1f](https://github.com/coffeehc/commons/commit/afe0b1f)。该版本恢复扫描遇到异常返回错误，保留分段。用原协议核对存量、暂停写入、备份并排空或按业务键幂等转发。embeddedmqservice 独占自己的目录，无法接管旧目录。 |
| ipcreator | 地区 IP 数据和生成规则由有需求的项目管理。 |

编号范围统一使用 MinID(ms) 和 MaxID(ms)。原 BuildMinSequence 和 BuildMixSequence 接受纳秒，迁移时显式转换为 Unix 毫秒。FormatNumber 和 ParseNumber 保留历史日期与尾码，解析失败返回错误。外部 ID 的进制由协议显式约定。

独立校验可运行 `go test -race ./...`、`go vet ./...` 和 `CGO_ENABLED=0 go build ./...`。本库无需数据库。下游依赖升级后还要检查消费端的构建与行为。

## 早期服务包迁移

删除原服务包及注册入口，不提供兼容层。使用 github.com/coffeehc/baseservice 的平级 Boot 插件。

| 原包 | 目标包 |
| --- | --- |
| dbsource、logservice | dbservice、bizlogservice |
| localdbservice、keylockservice | 同名插件 |
| asyncservice、embeddedmqservice、redisservice | 同名插件 |
| memcache、refcache | cacheservice 的 Memory、References |
| sequences 的发号服务 | idservice |

业务数据库访问由项目 storageservice 统一封装。切换前先更新导入路径、配置和事务回调。
