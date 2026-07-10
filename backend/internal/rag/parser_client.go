package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"time"
)

// ParserClient 调 Python parser 微服务(CLAUDE.md §3.6),解析 PDF/Word/PPT/HTML。
// 不可达/超时返回 error,service 层标 document failed。
type ParserClient struct {
	url  string
	http *http.Client
}

// NewParserClient 创建 parser client。url 为 parser 服务地址(如 http://localhost:8000)。
// 超时 2 分钟(含解析大 PDF 时间)。
func NewParserClient(url string) *ParserClient {
	return &ParserClient{
		url:  url,
		http: &http.Client{Timeout: 2 * time.Minute},
	}
}

// parseResponse parser 服务响应。
type parseResponse struct {
	Text     string         `json:"text"`
	Metadata map[string]any `json:"metadata"`
}

// parseError parser 服务错误响应。
type parseError struct {
	Error struct {
		Code  string `json:"code"`
		Error string `json:"error"`
	} `json:"error"`
}

// Parse 上传文件给 parser 服务,返回解析后的纯文本。
// filename 用于类型识别(parser 按扩展名选解析器);data 为文件字节。
func (c *ParserClient) Parse(ctx context.Context, filename string, data []byte) (string, error) {
	if c.url == "" {
		return "", fmt.Errorf("parser url not configured")
	}

	// 构建 multipart:file=...
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	fw, err := w.CreateFormFile("file", filename)
	if err != nil {
		return "", fmt.Errorf("create form file: %w", err)
	}
	if _, err := fw.Write(data); err != nil {
		return "", fmt.Errorf("write form file: %w", err)
	}
	w.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+"/parse", &body)
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("parser unavailable: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		// 解析 parser 错误响应。
		var pe parseError
		if json.Unmarshal(respBody, &pe) == nil && pe.Error.Code != "" {
			return "", fmt.Errorf("parser %s: %s", pe.Error.Code, pe.Error.Error)
		}
		return "", fmt.Errorf("parser status %d: %s", resp.StatusCode, string(respBody))
	}

	var pr parseResponse
	if err := json.Unmarshal(respBody, &pr); err != nil {
		return "", fmt.Errorf("parse response json: %w", err)
	}
	if pr.Text == "" {
		return "", fmt.Errorf("parser returned empty text")
	}
	return pr.Text, nil
}
