package scrape

import (
	"net/http"
	"time"
)

// NewHTTPClient 创建刮削 HTTP 客户端。
//
// 显式关闭 HTTP/2：部分本地代理（如 Karing）在 CONNECT + HTTP/2 下会直接断流，
// Go 默认 transport 又会尝试 HTTP/2，表现为 EOF；HTTP/1.1 兼容性更好。
func NewHTTPClient(timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ForceAttemptHTTP2 = false
	return &http.Client{Timeout: timeout, Transport: transport}
}
