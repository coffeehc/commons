package httpc

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func TestBorrowTransport(t *testing.T) {
	proxy := func(*http.Request) (*url.URL, error) { return nil, nil }
	tr := NewTransport(WithDNSCache(nil), WithProxy(proxy), WithMaxConnsPerHost(7))
	defer tr.CloseIdleConnections()
	a := NewClient(nil, WithTransport(tr), WithTimeout(time.Second))
	b := NewClient(nil, WithTransport(tr))
	a.SetHeader("X-Private", "a")
	if tr.Proxy == nil || tr.MaxConnsPerHost != 7 || tr.MaxIdleConnsPerHost != 7 || a.GetClient().Transport != tr || b.GetClient().Transport != tr || b.Header.Get("X-Private") != "" || b.GetClient().Timeout != 30*time.Second || a.GetClient().Timeout != time.Second {
		t.Fatal("共享连接池影响了客户端设置")
	}
	var requests atomic.Int32
	var first atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			first.Store(r.RemoteAddr)
		} else if r.RemoteAddr != first.Load() {
			t.Error("未复用连接")
		}
	}))
	defer server.Close()
	for _, client := range []*http.Client{a.GetClient(), b.GetClient()} {
		resp, err := client.Get(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
}
func TestPendingBound(t *testing.T) {
	r := NewResolver(time.Minute, 0)
	defer r.Close()
	for i := range maxHosts {
		r.pending[string(rune(i))] = &lookup{}
	}
	if _, err := r.Get(t.Context(), "blocked.test"); err == nil {
		t.Fatal("没有限制并发解析")
	}
}
