package llm

import (
	"net"
	"net/http"
	"time"
)

// HTTPClientCfg 控制 LLM 调用专用的 http.Client 行为。
//
// 注意:本 Client *不* 设置 Client.Timeout，因为 SSE 流式会被无差别掐流。
// 整体超时一律通过 context.WithTimeout 在调用方注入。
//
// 三层超时定义详见 .claude/llm-reliability.md §2.2:
//   - DialTimeout       连接建立超时(默认 5s)
//   - TLSHandshakeTimeout TLS 握手超时(默认 5s)
//   - ResponseHeaderTimeout 首字节超时(默认 30s)
//
// 流式响应在 ResponseHeader 收到之后，再次进入 "chunk 之间空闲超时" 的
// 治理范围，由 idletimeout.go 中的 idleReader 负责。
type HTTPClientCfg struct {
	DialTimeout           time.Duration
	TLSHandshakeTimeout   time.Duration
	ResponseHeaderTimeout time.Duration
	IdleConnTimeout       time.Duration
	KeepAlive             time.Duration
	MaxIdleConnsPerHost   int
	MaxConnsPerHost       int
}

// DefaultHTTPClientCfg 是 LLM HTTP Client 的默认配置。
//
// 各厂商可以基于 model_providers.config JSONB 覆盖个别字段。
func DefaultHTTPClientCfg() HTTPClientCfg {
	return HTTPClientCfg{
		DialTimeout:           5 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       90 * time.Second,
		KeepAlive:             30 * time.Second,
		MaxIdleConnsPerHost:   20,
		MaxConnsPerHost:       50,
	}
}

// NewLLMHTTPClient 构造 LLM 调用专用的 http.Client。
//
// 用法:
//
//	cfg := llm.DefaultHTTPClientCfg()
//	client := llm.NewLLMHTTPClient(cfg)
//	sdkCfg := openai.DefaultConfig(apiKey)
//	sdkCfg.HTTPClient = client      // ⭐ 把 client 注入 SDK
//	sdkCfg.BaseURL = baseURL
//
// 强约束(.claude/llm-reliability.md §5):
//   - SDK 自带的 retry / backoff 必须显式关闭，由 RetryProvider 装饰器负责。
//   - SDK 自带的 timeout 必须显式关闭，由 ctx + TimeoutProvider 负责。
func NewLLMHTTPClient(cfg HTTPClientCfg) *http.Client {
	cfg = applyHTTPClientDefaults(cfg)
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   cfg.DialTimeout,
			KeepAlive: cfg.KeepAlive,
		}).DialContext,
		TLSHandshakeTimeout:   cfg.TLSHandshakeTimeout,
		ResponseHeaderTimeout: cfg.ResponseHeaderTimeout,
		IdleConnTimeout:       cfg.IdleConnTimeout,
		MaxIdleConnsPerHost:   cfg.MaxIdleConnsPerHost,
		MaxConnsPerHost:       cfg.MaxConnsPerHost,
		// 走系统代理(HTTPS_PROXY)；不强行 Direct，方便在内网经代理调外网。
		Proxy: http.ProxyFromEnvironment,
		// 不开启自动 GZIP 解压:SSE 流式响应不需要，且 SDK 自己会按 content-type 解。
		DisableCompression: false,
	}
	return &http.Client{
		Transport: transport,
		// 故意不设 Timeout —— 见包文档注释。
	}
}

// applyHTTPClientDefaults 把零值字段填回默认值，避免外部传入半残的 cfg。
func applyHTTPClientDefaults(cfg HTTPClientCfg) HTTPClientCfg {
	def := DefaultHTTPClientCfg()
	if cfg.DialTimeout <= 0 {
		cfg.DialTimeout = def.DialTimeout
	}
	if cfg.TLSHandshakeTimeout <= 0 {
		cfg.TLSHandshakeTimeout = def.TLSHandshakeTimeout
	}
	if cfg.ResponseHeaderTimeout <= 0 {
		cfg.ResponseHeaderTimeout = def.ResponseHeaderTimeout
	}
	if cfg.IdleConnTimeout <= 0 {
		cfg.IdleConnTimeout = def.IdleConnTimeout
	}
	if cfg.KeepAlive <= 0 {
		cfg.KeepAlive = def.KeepAlive
	}
	if cfg.MaxIdleConnsPerHost <= 0 {
		cfg.MaxIdleConnsPerHost = def.MaxIdleConnsPerHost
	}
	if cfg.MaxConnsPerHost <= 0 {
		cfg.MaxConnsPerHost = def.MaxConnsPerHost
	}
	return cfg
}
