# HTTP 连接与请求默认值

`NewClient(logger)` 创建独立的 Resty 客户端，直连、30 秒请求总超时、默认丢弃 Cookie、自动重试次数为零。调用方按服务或目标复用客户端。只有具备幂等约束的操作才开启重试。通过 WithCookieJar 显式提供各自的会话存储，按调用方单独设置跟踪。

```go
resolver := httpc.NewResolver(5*time.Minute, 0)
defer resolver.Close()
pool := httpc.NewTransport(httpc.WithDNSCache(resolver), httpc.WithMaxConnsPerHost(64))
defer pool.CloseIdleConnections()
a := httpc.NewClient(logger, httpc.WithTransport(pool), httpc.WithTimeout(3*time.Second))
b := httpc.NewClient(logger, httpc.WithTransport(pool), httpc.WithCookieJar(jar))
```

共享前完成 TLS、代理和连接限制配置。共享后不要通过客户端改写 Transport，全部借用方结束后由持有者关闭空闲连接。默认校验证书，TLS 版本至少 1.2。私有 CA 在首次使用前配置 RootCAs。用 WithProxy 显式选择代理，例如 http.ProxyFromEnvironment。

BuildTransport 返回默认配置的 http.RoundTripper。原全局 Client、Transport、跟踪开关、重复的代理和 Cookie 构造入口已删除。默认连接上限保留原每主机 5000，按实际负载设置 WithMaxConnsPerHost。

默认 DNS 缓存按需查询，TTL 为 5 分钟，不启动刷新任务。缓存和进行中的不同主机查询各限 1024 个。单个等待方取消不打断其他等待方。缓存未命中且解析失败时拨号器回退到系统解析。WithDNSCache(nil) 直接使用拨号器。显式创建的 Resolver 在 TTL 和刷新间隔均为正时启动刷新，由创建者 Close。
