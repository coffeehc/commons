package httpc

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"time"

	"github.com/go-resty/resty/v2"
	"go.uber.org/zap"
)

var DefaultClient = NewClient(zap.NewNop())

var DefaultTransport = BuildTransport()

func BuildTransport() http.RoundTripper {
	return &http.Transport{
		DialContext:         DnsCacheDialContext(GetDialer()),
		DisableKeepAlives:   false,
		MaxIdleConnsPerHost: 5000,
		MaxConnsPerHost:     5000,
		//MaxIdleConns:          1000,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
		ForceAttemptHTTP2: true,
	}
}

var EnableTrace = false

func NewClientNoProxy(logger *zap.Logger) *resty.Client {
	httpClient := resty.New()
	ClientInitSetting(httpClient, logger)
	httpClient.SetTransport(DefaultTransport)
	httpClient.SetCloseConnection(false)
	if EnableTrace {
		httpClient.EnableTrace()
	}
	return httpClient
}

func NewClient(logger *zap.Logger) *resty.Client {
	httpClient := resty.New()
	ClientInitSetting(httpClient, logger)
	httpClient.SetTransport(BuildTransport())
	httpClient.SetCloseConnection(false)
	if EnableTrace {
		httpClient.EnableTrace()
	}
	return httpClient
}

func ClientInitSetting(httpClient *resty.Client, logger *zap.Logger) {
	if logger == nil {
		logger = zap.NewNop()
	}
	httpClient.RemoveProxy()
	httpClient.SetLogger(logger.Sugar())
	// Retrying a mutating request requires a host deduplication contract.
	// Callers may explicitly enable retries for their safe request operations.
	httpClient.SetRetryCount(0)
	httpClient.Header.Set("user-agent", "coffee's")
	httpClient.Header.Set("accept", "*/*")
	httpClient.SetTimeout(time.Second * 30)
	httpClient.SetCloseConnection(false)
	httpClient.SetDisableWarn(true)
	httpClient.SetRetryMaxWaitTime(time.Second)
	httpClient.SetAllowGetMethodPayload(true)
	if httpClient.GetClient().Jar == nil {
		httpClient.SetCookieJar(NewNullCookieJar())
	}
}

func NewClientWithCookieJar(cookieJar http.CookieJar, logger *zap.Logger) *resty.Client {
	httpClient := resty.NewWithClient(&http.Client{Jar: cookieJar})
	if EnableTrace {
		httpClient.EnableTrace()
	}
	ClientInitSetting(httpClient, logger)
	httpClient.SetTransport(BuildTransport())
	httpClient.SetCloseConnection(false)
	return httpClient
}

//var DefaultLimiter = ratelimit.New(200, ratelimit.WithSlack(50))

func BuildDNSCacheTransport() http.RoundTripper {
	roundTripper := &http.Transport{
		DisableKeepAlives:     false,
		MaxIdleConnsPerHost:   5000,
		MaxConnsPerHost:       5000,
		IdleConnTimeout:       10 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 0,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
		ForceAttemptHTTP2: true,
		//Proxy: http.ProxyFromEnvironment,
		DialContext: DnsCacheDialContext(GetDialer()),
	}
	return roundTripper
}

var defaultResolver = NewResolver(5*time.Minute, 0)

func GetDialer() *net.Dialer {
	dialer := &net.Dialer{
		Timeout:   60 * time.Second,
		KeepAlive: 30 * time.Second,
		//FallbackDelay: 10 * time.Second,
		//DualStack: true,
	}
	return dialer
}

// DnsCacheDialContext 优先使用缓存的 IP。非主机地址或缓存尝试失败时交回原拨号器。
func DnsCacheDialContext(dialer *net.Dialer) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network string, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil || host == "" || network == "unix" || network == "unixgram" || network == "unixpacket" {
			return dialer.DialContext(ctx, network, address)
		}
		ips, _ := defaultResolver.Get(ctx, host)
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
