// Package main 是 mock MCP server:工单服务(智能客服 demo)。
//
// 用 mcp-go server 端 + SSE 传输,独立进程。
// 工具:create_ticket(建工单)/ query_ticket(查工单)。数据内存 mock + map 存储。
//
// 启动:go run ./cmd/mcp-servers/ticket  (默认 :9002)
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"sync"
	"sync/atomic"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// mock 工单存储(内存 sync.Map)。
var tickets sync.Map
var ticketSeq int64

type ticket struct {
	ID, Title, Description, Priority, Status, Handler string
}

func main() {
	addr := flag.String("addr", ":9002", "listen address")
	flag.Parse()

	s := server.NewMCPServer("ticket-service", "1.0.0",
		server.WithToolCapabilities(true),
	)

	// 工具1:建工单
	s.AddTool(mcp.NewTool("create_ticket",
		mcp.WithDescription("创建客服工单,用于升级人工处理或记录复杂问题。"),
		mcp.WithString("title", mcp.Required(), mcp.Description("工单标题")),
		mcp.WithString("description", mcp.Required(), mcp.Description("问题描述")),
		mcp.WithString("priority", mcp.Required(), mcp.Description("优先级:low/medium/high")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		title, _ := args["title"].(string)
		desc, _ := args["description"].(string)
		priority, _ := args["priority"].(string)
		if title == "" || desc == "" {
			return mcp.NewToolResultError("title 和 description 必填"), nil
		}
		id := atomic.AddInt64(&ticketSeq, 1)
		t := ticket{
			ID:          fmt.Sprintf("T%04d", id),
			Title:       title, Description: desc, Priority: priority,
			Status: "待处理", Handler: "",
		}
		tickets.Store(t.ID, t)
		return mcp.NewToolResultText(fmt.Sprintf(
			"工单已创建:工单号 %s,标题「%s」,优先级 %s,状态=待处理。客服将尽快跟进。",
			t.ID, t.Title, t.Priority)), nil
	})

	// 工具2:查工单
	s.AddTool(mcp.NewTool("query_ticket",
		mcp.WithDescription("查询工单状态和处理人。"),
		mcp.WithString("ticket_id", mcp.Required(), mcp.Description("工单号")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		ticketID, _ := args["ticket_id"].(string)
		if ticketID == "" {
			return mcp.NewToolResultError("ticket_id 必填"), nil
		}
		v, ok := tickets.Load(ticketID)
		if !ok {
			return mcp.NewToolResultError(fmt.Sprintf("工单 %s 不存在", ticketID)), nil
		}
		t := v.(ticket)
		handler := t.Handler
		if handler == "" {
			handler = "未分配"
		}
		return mcp.NewToolResultText(fmt.Sprintf(
			"工单 %s:标题「%s」,状态=%s,处理人=%s,优先级=%s",
			t.ID, t.Title, t.Status, handler, t.Priority)), nil
	})

	// 预置一个工单便于查询演示。
	tickets.Store("T0001", ticket{ID: "T0001", Title: "云南游投诉", Description: "行程问题", Priority: "high", Status: "处理中", Handler: "客服小王"})

	log.Printf("ticket-mcp-server listening on %s (tools: create_ticket, query_ticket)", *addr)
	if err := server.NewSSEServer(s).Start(*addr); err != nil {
		log.Fatalf("ticket server: %v", err)
	}
}
