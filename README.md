# CoffeeHC Commons

Go 1.27 公共契约、算法和工具。按需导入子包，根包不注册或启动插件。

- `sqlbuilder` 和 `webfacade` 共用四字段 Query。SQL 构造与查询解析不依赖数据库驱动。
- `sequences` 保留 ID 位布局、时间范围和编号转换。状态发号交给 BaseService 的 `idservice`。
- `bufpool.Pool` 零值可用。按长度借还切片，归还后停止访问。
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
