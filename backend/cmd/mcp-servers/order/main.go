// Package main 是 mock MCP server:订单服务(智能客服 demo)。
//
// 用 mcp-go server 端 + SSE 传输,独立进程,贴近真实"外部工具系统"。
// 工具:query_order(查订单)/ refund_order(退款)。数据内存 mock。
//
// 启动:go run ./cmd/mcp-servers/order  (默认 :9001)
// 验证:Hify mcp 域 client 连 http://localhost:9001/sse 发现工具。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// mock 订单数据(内存)。
var orders = map[string]map[string]any{
	"12345": {"status": "已发货", "amount": 199.00, "tracking": "SF1234567", "items": "云南 7 日游 x1"},
	"67890": {"status": "待发货", "amount": 599.00, "tracking": "", "items": "机票+酒店套餐 x1"},
	"ABCDE": {"status": "已完成", "amount": 88.00, "tracking": "YT9876543", "items": "景点门票 x2"},
}

func main() {
	addr := flag.String("addr", ":9001", "listen address")
	flag.Parse()

	s := server.NewMCPServer("order-service", "1.0.0",
		server.WithToolCapabilities(true),
	)

	// 工具1:查订单
	s.AddTool(mcp.NewTool("query_order",
		mcp.WithDescription("查询订单状态、金额、物流单号、商品。用于用户询问订单进度。"),
		mcp.WithString("order_id", mcp.Required(), mcp.Description("订单号")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		orderID, _ := args["order_id"].(string)
		if orderID == "" {
			return mcp.NewToolResultError("order_id 必填"), nil
		}
		order, ok := orders[orderID]
		if !ok {
			return mcp.NewToolResultError(fmt.Sprintf("订单 %s 不存在", orderID)), nil
		}
		return mcp.NewToolResultText(fmt.Sprintf(
			"订单 %s:状态=%s,金额=¥%.2f,物流单号=%s,商品=%s",
			orderID, order["status"], order["amount"], order["tracking"], order["items"])), nil
	})

	// 工具2:退款
	s.AddTool(mcp.NewTool("refund_order",
		mcp.WithDescription("发起订单退款。退款原因用于记录。"),
		mcp.WithString("order_id", mcp.Required(), mcp.Description("订单号")),
		mcp.WithString("reason", mcp.Required(), mcp.Description("退款原因")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		orderID, _ := args["order_id"].(string)
		reason, _ := args["reason"].(string)
		if orderID == "" {
			return mcp.NewToolResultError("order_id 必填"), nil
		}
		if _, ok := orders[orderID]; !ok {
			return mcp.NewToolResultError(fmt.Sprintf("订单 %s 不存在,无法退款", orderID)), nil
		}
		// mock:更新状态
		if o, ok := orders[orderID]; ok {
			o["status"] = "退款中"
		}
		return mcp.NewToolResultText(fmt.Sprintf(
			"订单 %s 退款已受理(原因:%s),预计 3 个工作日原路退回。", orderID, reason)), nil
	})

	log.Printf("order-mcp-server listening on %s (tools: query_order, refund_order)", *addr)
	if err := server.NewSSEServer(s).Start(*addr); err != nil {
		log.Fatalf("order server: %v", err)
	}
}
