package httpc

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/go-resty/resty/v2"
	"go.uber.org/zap"
)

// TransportOption 在首次使用前配置连接池。
type TransportOption func(*http.Transport)

// WithDNSCache 指定调用方持有的解析器。传 nil 关闭缓存。
func WithDNSCache(r *Resolver) TransportOption {
	return func(t *http.Transport) {
		d := GetDialer()
		if r == nil {
			t.DialContext = d.DialContext
			return
		}
		t.DialContext = cachedDial(d, r)
	}
}

// WithProxy 显式提供代理选择函数。默认直连。
func WithProxy(proxy func(*http.Request) (*url.URL, error)) TransportOption {
	return func(t *http.Transport) { t.Proxy = proxy }
}

// WithMaxConnsPerHost 同步设置单主机连接上限与空闲连接上限。
func WithMaxConnsPerHost(n int) TransportOption {
	return func(t *http.Transport) {
		if n > 0 {
			t.MaxConnsPerHost = n
			t.MaxIdleConnsPerHost = n
		}
	}
}

// NewTransport 创建独立连接池。共享前完成配置，由所有者关闭空闲连接。
func NewTransport(opts ...TransportOption) *http.Transport {
	t := &http.Transport{
		DialContext:           DnsCacheDialContext(GetDialer()),
		MaxIdleConnsPerHost:   5000,
		MaxConnsPerHost:       5000,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2:     true,
	}
	for _, opt := range opts {
		opt(t)
	}
	return t
}

// BuildTransport 为按 http.RoundTripper 装配的调用方创建默认连接池。
func BuildTransport() http.RoundTripper { return NewTransport() }

// ClientOption 仅配置当前客户端，不修改借用的连接池。
type ClientOption func(*http.Client)

// WithTransport 借用已有的连接池，多个客户端可以共享。
func WithTransport(rt http.RoundTripper) ClientOption {
	return func(c *http.Client) { c.Transport = rt }
}

// WithTimeout 设置单次请求总时限，零值按标准库语义关闭总超时。
func WithTimeout(timeout time.Duration) ClientOption {
	return func(c *http.Client) { c.Timeout = timeout }
}

// WithCookieJar 显式指定 Cookie 存储。默认丢弃 Cookie。
func WithCookieJar(jar http.CookieJar) ClientOption {
	return func(c *http.Client) { c.Jar = jar }
}

// NewClient 创建独立的请求配置，默认直连，禁止自动重试写请求。
func NewClient(logger *zap.Logger, opts ...ClientOption) *resty.Client {
	if logger == nil {
		logger = zap.NewNop()
	}
	hc := &http.Client{Timeout: 30 * time.Second}
	for _, opt := range opts {
		opt(hc)
	}
	if hc.Transport == nil {
		hc.Transport = NewTransport()
	}
	if hc.Jar == nil {
		hc.Jar = NewNullCookieJar()
	}
	c := resty.NewWithClient(hc)
	c.SetLogger(logger.Sugar())
	c.SetRetryCount(0)
	c.Header.Set("user-agent", "coffee's")
	c.Header.Set("accept", "*/*")
	c.SetDisableWarn(true)
	c.SetRetryMaxWaitTime(time.Second)
	c.SetAllowGetMethodPayload(true)
	return c
}

var defaultResolver = NewResolver(5*time.Minute, 0)

func GetDialer() *net.Dialer {
	dialer := &net.Dialer{
		Timeout:   60 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return dialer
}

// DnsCacheDialContext 优先使用缓存的 IP。非主机地址或缓存尝试失败时交回原拨号器。
func DnsCacheDialContext(dialer *net.Dialer) func(context.Context, string, string) (net.Conn, error) {
	return cachedDial(dialer, defaultResolver)
}

func cachedDial(dialer *net.Dialer, resolver *Resolver) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network string, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil || host == "" || network == "unix" || network == "unixgram" || network == "unixpacket" {
			return dialer.DialContext(ctx, network, address)
		}
		ips, _ := resolver.Get(ctx, host)
		for _, ip := range ips {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if ip == "" {
				continue
			}
			if conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip, port)); err == nil {
				return conn, nil
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return dialer.DialContext(ctx, network, address)
	}
}
