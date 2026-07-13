// Package main 是 sql-mcp-client:连 sql-mcp-server,经 MCP 协议查询 Hify 数据库全部数据。
//
// 独立 CLI,用 mcp-go SSE client(同 internal/mcp 域的 client 机制)。
// 流程:Initialize -> ListTools -> list_tables -> 对每张表 read_table -> 汇总输出 JSON。
//
// 启动(先起 server):
//
//	DATABASE_URL=... go run ./cmd/mcp-servers/sql
//	然后:
//	go run ./cmd/mcp-clients/sql --server-url http://localhost:9003/sse
//
// 选项:
//
//	--server-url  server SSE 端点(默认 http://localhost:9003/sse)
//	--limit       每表读取行数上限(默认 100,最大 1000)
//	--table       只导出该表(默认全部)
//	--list-tools  仅发现并打印工具名,不导出
//	--out         导出 JSON 写入文件(默认 stdout)
//	--timeout     总超时(默认 60s)
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
)

func main() {
	serverURL := flag.String("server-url", "http://localhost:9003/sse", "sql-mcp-server 的 SSE 端点")
	limit := flag.Int("limit", 100, "每表读取行数上限(<=1000)")
	oneTable := flag.String("table", "", "只导出该表(默认全部)")
	listOnly := flag.Bool("list-tools", false, "仅发现并打印工具名,不导出")
	outFile := flag.String("out", "", "导出 JSON 写入文件(默认 stdout)")
	timeout := flag.Duration("timeout", 60*time.Second, "总超时")
	flag.Parse()

	if *limit <= 0 || *limit > 1000 {
		log.Fatalf("--limit 须在 (0, 1000],当前 %d", *limit)
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	// 1) 连接 + 握手。
	c, err := client.NewSSEMCPClient(*serverURL)
	if err != nil {
		log.Fatalf("new client: %v", err)
	}
	if err := c.Start(ctx); err != nil {
		log.Fatalf("start client(连 %s): %v", *serverURL, err)
	}
	defer c.Close()

	initReq := mcp.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcp.Implementation{Name: "hify-sql-mcp-client", Version: "1.0.0"}
	if _, err := c.Initialize(ctx, initReq); err != nil {
		log.Fatalf("initialize: %v", err)
	}

	// 2) 发现工具。
	listResp, err := c.ListTools(ctx, mcp.ListToolsRequest{})
	if err != nil {
		log.Fatalf("list tools: %v", err)
	}
	if *listOnly {
		fmt.Println("discovered tools:")
		for _, t := range listResp.Tools {
			fmt.Printf("  - %s: %s\n", t.Name, oneLine(t.Description))
		}
		return
	}
	if !hasTool(listResp.Tools, "list_tables") || !hasTool(listResp.Tools, "read_table") {
		log.Fatalf("server 缺少 list_tables/read_table 工具;发现: %v", toolNames(listResp.Tools))
	}

	// 3) list_tables 拿全表清单。
	listJSON, err := callTool(ctx, c, "list_tables", nil)
	if err != nil {
		log.Fatalf("list_tables: %v", err)
	}
	var lr struct {
		Tables []struct {
			Name    string `json:"name"`
			EstRows int64  `json:"est_rows"`
		} `json:"tables"`
		Count int `json:"count"`
	}
	if err := json.Unmarshal([]byte(listJSON), &lr); err != nil {
		log.Fatalf("解析 list_tables 结果: %v\nraw: %s", err, listJSON)
	}
	log.Printf("发现 %d 张表,开始导出(limit=%d)", lr.Count, *limit)

	// 4) 逐表 read_table。
	dump := map[string]any{"_tables": lr.Tables, "_limit": *limit}
	exported := 0
	for _, t := range lr.Tables {
		if *oneTable != "" && t.Name != *oneTable {
			continue
		}
		raw, err := callTool(ctx, c, "read_table", map[string]any{
			"table_name": t.Name,
			"limit":      float64(*limit),
		})
		if err != nil {
			log.Printf("  read_table %s 失败: %v", t.Name, err)
			dump[t.Name] = map[string]any{"error": err.Error()}
			continue
		}
		var td tableDump
		if err := json.Unmarshal([]byte(raw), &td); err != nil {
			dump[t.Name] = map[string]any{"error": err.Error(), "raw": raw}
			continue
		}
		dump[t.Name] = td
		exported++
		log.Printf("  ✓ %-22s %d 行%s", t.Name, td.RowCount, truncMark(td.Truncated))
	}
	log.Printf("导出完成: %d 张表", exported)

	// 5) 输出 JSON。
	var enc *json.Encoder
	if *outFile != "" {
		f, err := os.Create(*outFile)
		if err != nil {
			log.Fatalf("创建 %s: %v", *outFile, err)
		}
		defer f.Close()
		enc = json.NewEncoder(f)
	} else {
		enc = json.NewEncoder(os.Stdout)
	}
	enc.SetIndent("", "  ")
	if err := enc.Encode(dump); err != nil {
		log.Fatalf("编码导出: %v", err)
	}
}

// tableDump 是 read_table 工具的返回结构。
type tableDump struct {
	Table     string   `json:"table"`
	Columns   []string `json:"columns"`
	Rows      [][]any  `json:"rows"`
	RowCount  int      `json:"row_count"`
	Truncated bool     `json:"truncated"`
}

// callTool 调用 MCP 工具,取文本结果;IsError 转为 Go error。
func callTool(ctx context.Context, c *client.Client, name string, args map[string]any) (string, error) {
	req := mcp.CallToolRequest{}
	req.Params.Name = name
	req.Params.Arguments = args
	resp, err := c.CallTool(ctx, req)
	if err != nil {
		return "", fmt.Errorf("call %s: %w", name, err)
	}
	if resp.IsError {
		return "", fmt.Errorf("call %s: %s", name, extractText(resp.Content))
	}
	return extractText(resp.Content), nil
}

// extractText 拼接 mcp Content 中的文本部分。
func extractText(contents []mcp.Content) string {
	var sb strings.Builder
	for _, content := range contents {
		if tc, ok := content.(mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	return sb.String()
}

func hasTool(tools []mcp.Tool, name string) bool {
	for _, t := range tools {
		if t.Name == name {
			return true
		}
	}
	return false
}

func toolNames(tools []mcp.Tool) []string {
	out := make([]string, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.Name)
	}
	return out
}

func oneLine(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), "\n", " ")
}

func truncMark(b bool) string {
	if b {
		return " (truncated)"
	}
	return ""
}
