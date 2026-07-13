// Package main 是 sql-mcp-server:把 Hify Postgres 数据库以只读 MCP 工具暴露。
//
// 独立进程 + SSE 传输(同 cmd/mcp-servers/order|ticket 约定,真 MCP 协议)。
// 工具(全部只读):
//   - list_tables      列 public 模式所有表 + 估算行数
//   - describe_table   返回某表列定义(列名/类型/可空/默认值)
//   - read_table       SELECT * 整表读取,按 limit 截断
//   - query            执行只读 SQL(SELECT/WITH/VALUES),禁止写操作
//
// 安全模型(只读):query 在 BEGIN READ ONLY 事务中执行并 ROLLBACK,
// 且首 token 必须为 SELECT/WITH/VALUES;pgx 扩展协议单语句,杜绝堆叠注入。
// read_table 先校验表存在于 public,再 quoteIdentifier 拼 LIMIT。
//
// 启动:DATABASE_URL=postgres://hify:hify@127.0.0.1:5432/hify?sslmode=disable \
//
//	go run ./cmd/mcp-servers/sql                (默认 :9003)
//	验证:sql-mcp-client 连 http://localhost:9003/sse 发现并调用工具。
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	_ "github.com/jackc/pgx/v5/stdlib" // database/sql 的 pgx 驱动
)

const (
	defaultAddr    = ":9003"
	dsnEnv         = "DATABASE_URL"
	maxQueryRows   = 1000 // query 工具的行数硬上限
	defaultReadLim = 100  // read_table 默认上限
)

func main() {
	addr := flag.String("addr", defaultAddr, "监听地址")
	dsn := flag.String("dsn", "", "Postgres DSN(默认读 $"+dsnEnv+")")
	flag.Parse()

	if *dsn == "" {
		*dsn = os.Getenv(dsnEnv)
	}
	if *dsn == "" {
		log.Fatalf("DATABASE_URL 未设置(--dsn 或 $%s)", dsnEnv)
	}

	db, err := sql.Open("pgx", *dsn)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetConnMaxLifetime(30 * time.Minute)
	if err := db.Ping(); err != nil {
		log.Fatalf("ping db: %v (dsn=%s)", err, redactDSN(*dsn))
	}

	s := server.NewMCPServer("sql-service", "1.0.0",
		server.WithToolCapabilities(true),
	)

	s.AddTool(mcp.NewTool("list_tables",
		mcp.WithDescription("列出 Hify 数据库 public 模式下所有表及其估算行数。无参数。"),
	), listTablesHandler(db))

	s.AddTool(mcp.NewTool("describe_table",
		mcp.WithDescription("返回某张表的列定义:列名、数据类型、是否可空、默认值。"),
		mcp.WithString("table_name", mcp.Required(), mcp.Description("表名(public 模式)")),
	), describeTableHandler(db))

	s.AddTool(mcp.NewTool("read_table",
		mcp.WithDescription("读取整张表数据(SELECT *),按 limit 截断。表须存在于 public 模式。"),
		mcp.WithString("table_name", mcp.Required(), mcp.Description("表名(public 模式)")),
		mcp.WithNumber("limit", mcp.Description("返回行数上限,默认 100,最大 1000")),
	), readTableHandler(db))

	s.AddTool(mcp.NewTool("query",
		mcp.WithDescription("执行只读 SQL(SELECT/WITH/VALUES),返回列名与行数组(JSON)。禁止写操作;行数硬上限 1000。"),
		mcp.WithString("sql", mcp.Required(), mcp.Description("只读查询语句")),
	), queryHandler(db))

	log.Printf("sql-mcp-server listening on %s (tools: list_tables, describe_table, read_table, query)", *addr)
	if err := server.NewSSEServer(s).Start(*addr); err != nil {
		log.Fatalf("sql server: %v", err)
	}
}

// ── 数据类型 ──────────────────────────────────────────────────────

// tableInfo 是 list_tables 的单行。
type tableInfo struct {
	Name    string `json:"name"`
	EstRows int64  `json:"est_rows"` // pg_class.reltuples 估算值(ANALYZE 后更新)
}

// columnInfo 是 describe_table 的单列。
type columnInfo struct {
	Name       string  `json:"name"`
	DataType   string  `json:"data_type"`
	IsNullable string  `json:"is_nullable"` // "YES" / "NO"
	Default    *string `json:"default"`     // NULL -> omitempty? 这里显式带 null
}

// ── 工具 handler ──────────────────────────────────────────────────

func listTablesHandler(db *sql.DB) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		tables, err := listTables(ctx, db)
		if err != nil {
			return mcp.NewToolResultError("list_tables: " + err.Error()), nil
		}
		return jsonResult(map[string]any{"tables": tables, "count": len(tables)})
	}
}

func describeTableHandler(db *sql.DB) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		table, _ := req.GetArguments()["table_name"].(string)
		if table == "" {
			return mcp.NewToolResultError("table_name 必填"), nil
		}
		cols, err := describeTable(ctx, db, table)
		if err != nil {
			return mcp.NewToolResultError("describe_table: " + err.Error()), nil
		}
		return jsonResult(map[string]any{"table": table, "columns": cols, "count": len(cols)})
	}
}

func readTableHandler(db *sql.DB) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		table, _ := args["table_name"].(string)
		if table == "" {
			return mcp.NewToolResultError("table_name 必填"), nil
		}
		limit := defaultReadLim
		if v, ok := args["limit"].(float64); ok && v > 0 {
			limit = int(v)
		}
		cols, rows, more, err := readTable(ctx, db, table, limit)
		if err != nil {
			return mcp.NewToolResultError("read_table: " + err.Error()), nil
		}
		return jsonResult(map[string]any{
			"table":     table,
			"columns":   cols,
			"rows":      rows,
			"row_count": len(rows),
			"truncated": more,
		})
	}
}

func queryHandler(db *sql.DB) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		q, _ := req.GetArguments()["sql"].(string)
		if q == "" {
			return mcp.NewToolResultError("sql 必填"), nil
		}
		cols, rows, more, err := readOnlyQuery(ctx, db, q)
		if err != nil {
			return mcp.NewToolResultError("query: " + err.Error()), nil
		}
		return jsonResult(map[string]any{
			"columns":   cols,
			"rows":      rows,
			"row_count": len(rows),
			"truncated": more,
		})
	}
}

// jsonResult 把任意值 JSON 序列化为文本工具结果。
func jsonResult(v any) (*mcp.CallToolResult, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return mcp.NewToolResultError("marshal: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(b)), nil
}

// ── DB 查询 helper(同包,可被 *_test.go 覆盖)──────────────────────

// listTables 列 public 模式所有基表 + 估算行数(pg_class.reltuples)。
func listTables(ctx context.Context, db *sql.DB) ([]tableInfo, error) {
	const q = `
		SELECT c.relname, COALESCE(c.reltuples, 0)::bigint
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind = 'r'
		ORDER BY c.relname`
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []tableInfo
	for rows.Next() {
		var t tableInfo
		if err := rows.Scan(&t.Name, &t.EstRows); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// describeTable 返回某表列定义。先校验表存在(public),防任意名拼接。
func describeTable(ctx context.Context, db *sql.DB, table string) ([]columnInfo, error) {
	exists, err := tableExists(ctx, db, table)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("table %q not found in public schema", table)
	}
	const q = `
		SELECT column_name, data_type, is_nullable, column_default
		FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = $1
		ORDER BY ordinal_position`
	rows, err := db.QueryContext(ctx, q, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []columnInfo
	for rows.Next() {
		var c columnInfo
		var def sql.NullString
		if err := rows.Scan(&c.Name, &c.DataType, &c.IsNullable, &def); err != nil {
			return nil, err
		}
		if def.Valid {
			c.Default = &def.String
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// readTable 整表读取 SELECT * FROM <table> LIMIT $1。
// 表须存在(public);标识符用 quoteIdentifier 转义;limit 夹在 [1, maxQueryRows]。
// 返回 (列名, 行, more, err);more=true 表示因 maxRows 截断(可能还有更多行)。
func readTable(ctx context.Context, db *sql.DB, table string, limit int) ([]string, [][]any, bool, error) {
	exists, err := tableExists(ctx, db, table)
	if err != nil {
		return nil, nil, false, err
	}
	if !exists {
		return nil, nil, false, fmt.Errorf("table %q not found in public schema", table)
	}
	if limit <= 0 {
		limit = defaultReadLim
	}
	if limit > maxQueryRows {
		limit = maxQueryRows
	}
	q := fmt.Sprintf(`SELECT * FROM %s LIMIT $1`, quoteIdentifier(table))
	rows, err := db.QueryContext(ctx, q, limit)
	if err != nil {
		return nil, nil, false, err
	}
	defer rows.Close()
	return scanRows(rows, limit)
}

// readOnlyQuery 执行只读 SQL。三重安全:
//  1. isReadOnly:首 token 必须为 SELECT/WITH/VALUES(忽略前导注释)。
//  2. BEGIN READ ONLY 事务 + ROLLBACK:Postgres 拒绝任何写(DML/DDL/CTE 写入)。
//  3. pgx 扩展协议单语句:不支持堆叠查询("; DROP TABLE ...")。
//     行数硬截断 maxQueryRows。
func readOnlyQuery(ctx context.Context, db *sql.DB, query string) ([]string, [][]any, bool, error) {
	if !isReadOnly(query) {
		return nil, nil, false, fmt.Errorf("only SELECT/WITH/VALUES statements are allowed")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, nil, false, err
	}
	defer tx.Rollback() // 只读,始终回滚
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, nil, false, err
	}
	defer rows.Close()
	return scanRows(rows, maxQueryRows)
}

// scanRows 把 sql.Rows 扫成 (列名, 行, more)。
// 每列扫入 sql.RawBytes(任意类型均可,驱动以文本格式填充),再拷成 string;
// NULL -> nil。maxRows>0 时到达上限即停(more=true)。
func scanRows(rows *sql.Rows, maxRows int) ([]string, [][]any, bool, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, nil, false, err
	}
	buf := make([]sql.RawBytes, len(cols))
	ptrs := make([]any, len(cols))
	for i := range buf {
		ptrs[i] = &buf[i]
	}
	var out [][]any
	more := false
	for rows.Next() {
		if maxRows > 0 && len(out) >= maxRows {
			more = true
			break
		}
		for i := range buf { // RawBytes 可能复用底层 buffer,重置
			buf[i] = nil
		}
		if err := rows.Scan(ptrs...); err != nil {
			return cols, out, more, err
		}
		row := make([]any, len(cols))
		for i, b := range buf {
			if b != nil {
				row[i] = string(b) // 拷贝,避免复用
			}
		}
		out = append(out, row)
	}
	return cols, out, more, rows.Err()
}

// tableExists 校验表存在于 public 模式(information_schema,参数化无注入)。
func tableExists(ctx context.Context, db *sql.DB, table string) (bool, error) {
	const q = `SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema='public' AND table_name=$1)`
	var exists bool
	err := db.QueryRowContext(ctx, q, table).Scan(&exists)
	return exists, err
}

// quoteIdentifier 用双引号包裹标识符,内部双引号转义为两个(防注入)。
func quoteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// isReadOnly 判断 SQL 首 token 是否为 SELECT/WITH/VALUES(忽略前导注释与空白)。
func isReadOnly(q string) bool {
	s := stripLeadingComments(q)
	if s == "" {
		return false
	}
	// 首 token:到首个空白或左括号为止。
	end := len(s)
	for i, ch := range s {
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '(' {
			end = i
			break
		}
	}
	switch strings.ToUpper(s[:end]) {
	case "SELECT", "WITH", "VALUES":
		return true
	}
	return false
}

// stripLeadingComments 去掉 SQL 串前导的 -- 行注释与 /* */ 块注释及空白。
func stripLeadingComments(s string) string {
	for {
		s = strings.TrimLeft(s, " \t\r\n")
		switch {
		case strings.HasPrefix(s, "--"):
			if i := strings.IndexAny(s, "\r\n"); i >= 0 {
				s = s[i:]
			} else {
				return ""
			}
		case strings.HasPrefix(s, "/*"):
			if i := strings.Index(s, "*/"); i >= 0 {
				s = s[i+2:]
			} else {
				return ""
			}
		default:
			return s
		}
	}
}

// redactDSN 把 DSN 中的密码打码,仅用于错误日志。
func redactDSN(dsn string) string {
	i := strings.Index(dsn, "://")
	if i < 0 {
		return dsn
	}
	scheme := dsn[:i+3]
	rest := dsn[i+3:]
	if at := strings.Index(rest, "@"); at > 0 {
		if colon := strings.Index(rest[:at], ":"); colon >= 0 {
			return scheme + rest[:colon+1] + "***" + rest[at:]
		}
	}
	return dsn
}
