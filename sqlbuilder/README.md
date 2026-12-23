# SQL 构建与升级

业务服务、storageservice 和受控内部 RPC 共用 `github.com/coffeehc/commons/sqlbuilder`。`Query` 只包含 `Page`、`ReturnTotal`、`Conditions` 和 `OrderConditions`。接收端按当前身份校验条件、排序和计数权限，追加租户等必需条件。表、投影表达式、关联和计数主键由可信存储代码指定。

## 查询

`BuildQuery(columns, table, maxPageSize, query, options)` 返回明细、可选计数和错误。`options` 可省略，默认主键为 `id`。关联列支持 `g.name AS label`。两条语句共享筛选语义，参数切片独立。仅明细排序、分页，计数按关联结果行计算。需要相同快照时，在数据库层声明适当隔离级别的事务。

- `Page == nil` 表示不分页。传入 Page 时页号从零开始，负值按零处理，非正页大小默认 30，再按正上限裁剪。`AppendLimit` 返回 `(*SqlContext, error)`，偏移溢出会失败。构建过程不回写请求。
- 非法标识符、运算符、缺失的条件值和空的 IN / NOT IN 会报错。仅在确实无需筛选时省略条件。不能将无权限的空集合解释成不限范围。
- `RewritePostgres` 将公共语句的问号与反引号转为 PostgreSQL 语法。字面问号运算符写作 `??`，`?|` 和 `?&` 可直接写。原生 SQL 使用对应执行器，避免重复改写。

## 写入

从数据库实例的 `StructValues` 取得与读取一致的映射，再按业务权限选择字段。`BuildSQLSegment` 按列名稳定排序。`SegmentInsert` 生成插入，`SegmentMySQLUpsert` 限 MySQL，`SegmentUpdate` 只构造到 SET，调用方必须补齐 WHERE 及参数。`BuildDeleteByID` 按整数主键删除。

`BuildUpdate` 要求非零 ID，按白名单选择字段。省略字段表示不修改，显式空串、零、false 和 Unix 时间戳零可以写入。写入 SQL NULL 使用 `NewValueWithNull()`。不传 nil 值冒充 NULL。重复写列、无效值或没有可写字段均报错，最后一种可用 `errors.Is(err, sqlbuilder.ErrNoWritableFields)` 识别。使用 `skipEmpty` 时应先判断构造结果再决定是否添加字段。

需要整次拒绝越权列时使用 `BuildUpdateStrict`，混合包含可写和不可写字段时也不生成 SQL。原 `BuildUpdate` 保持按白名单过滤。两者均由存储层提供白名单。

## 统计

`StatisticsTimeRange` 使用 Unix 纳秒。`GetTimestamps` 生成覆盖半开区间的桶边界，包括首桶起点和末桶右边界。按 UTC+8 日历对齐，周一开始一周，`MinuteN` 允许 1 到 60 分钟，每个整点重新对齐。MySQL 用 `BuildTimeStamp`，PostgreSQL 用 `BuildPostgresTimeStamp`。查询时保证会话时区和统计口径一致，并保留实际起止时间条件。

需要显式处理错误时使用 `Boundaries(loc, limit)`。limit 取 1 至 MaxBuckets（100000），最多返回 limit + 1 个完整边界。无效范围、超过预算或纳秒溢出时返回错误。默认 GetTimestamps 在超限或溢出时返回 nil，旧版空范围或错误间隔仍返回单个起点。无时区 HTTP 日期默认与 UTC+8 分桶一致。显式修改时区时同步调整 HTTP 解析、统计与数据库会话。
