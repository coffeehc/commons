# CoffeeHC Commons

Go 1.27 公共契约、算法和工具。按需导入子包，根包不注册或启动插件。

- [sqlbuilder](sqlbuilder/README.md) 和 [webfacade](webfacade/README.md) 共用四字段 Query。SQL 构造与查询解析不依赖数据库驱动。
- `sequences` 保留 ID 位布局、时间范围和编号转换。状态发号交给 BaseService 的 `idservice`。
- `bufpool.Pool` 零值可用。按长度借还切片，256 字节至 1 MiB 按二次幂分级，超大切片不缓存。内容可能保留，归还后停止访问。
- `httpc` 默认 DNS 缓存按需解析，最多保留 1024 个主机。`NewResolver(ttl, refreshRate)` 仅在两者均为正时启动刷新，调用方负责 `Close()`。同名查询合并，单个等待方取消不影响其他调用。
- `filelock.Acquire(path)` 共享进程内登记，在支持的平台同时获取系统文件锁，持有者负责 `Close()`。队列仍各自管理数据格式、目录和生命周期。
- `timingwheel`、`localqueue` 保持独立，按需创建和释放。其余工具包括编解码、HTTP、IP 数据、模型和通用函数。

## 升级

删除原服务包及注册入口，不提供兼容层。使用 github.com/coffeehc/baseservice 的平级 Boot 插件。

| 原包 | 目标包 |
| --- | --- |
| dbsource、logservice | dbservice、bizlogservice |
| localdbservice、keylockservice | 同名插件 |
| asyncservice、embeddedmqservice、redisservice | 同名插件 |
| memcache、refcache | cacheservice 的 Memory、References |
| sequences 的发号服务 | idservice |

业务数据库访问由项目 storageservice 统一封装。切换前先更新导入路径、配置和事务回调。
