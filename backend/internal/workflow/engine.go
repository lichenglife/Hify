package workflow

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/lichenglife/Hify/backend/internal/llm"
)

// Engine 是 workflow 执行引擎(WF-002):自研 goroutine + channel DAG 调度(§3.4)。
// 职责:加载 DSL -> 拓扑排序 -> 建 run -> 按边调度节点 -> 每节点执行 -> 写 step -> 推 StepEvent。
type Engine struct {
	repo      *repo
	resolver  ProviderResolver
	retriever Retriever
	logger    *slog.Logger
}

// NewEngine 装配引擎。共享 Service 的 repo/resolver。
func NewEngine(repo *repo, resolver ProviderResolver, retriever Retriever, logger *slog.Logger) *Engine {
	if logger == nil {
		logger = slog.Default()
	}
	return &Engine{repo: repo, resolver: resolver, retriever: retriever, logger: logger}
}

// SetRetriever 运行时注入 Retriever(解装配循环:ragSvc 在 workflowSvc 后建)。
func (e *Engine) SetRetriever(r Retriever) { e.retriever = r }

// StepEvent 是引擎产出的流内事件(WF-006 SSE 用)。
type StepEvent struct {
	Type    string // "step_start" | "step_end" | "step_error" | "done" | "error"
	NodeID  string `json:"node_id,omitempty"`
	NodeType string `json:"node_type,omitempty"`
	Outputs map[string]any `json:"outputs,omitempty"`
	Status  string `json:"status,omitempty"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
	RunID   string `json:"run_id,omitempty"`
}

// Execute 执行工作流(同步,WF-002;WF-006 会包成 SSE 流)。
// 返回 StepEvent channel(供 SSE 推送)+ run 对象。流内事件:step_start/step_end/step_error/done/error。
func (e *Engine) Execute(ctx context.Context, run *WorkflowRun, dsl DSL) (<-chan StepEvent, error) {
	// 拓扑排序 + 检测环。
	order, err := topoSort(dsl)
	if err != nil {
		_ = e.repo.UpdateRunStatus(ctx, run.ID, RunFailed, nil, strPtr("invalid_dsl"), err.Error(), 0)
		return nil, err
	}

	ch := make(chan StepEvent, 32)
	go func() {
		defer close(ch)
		start := time.Now()

		// 变量上下文:node_id -> outputs(map)。start 节点的 inputs 直接展开作为初始变量
		// (vars["start"] = run.Inputs,这样 {{start.input}} = run.Inputs["input"])。
		vars := map[string]map[string]any{
			"start": run.Inputs,
		}

		failed := false
		for i, nodeID := range order {
			if failed {
				break
			}
			node := findNode(dsl, nodeID)
			if node == nil {
				continue
			}

			// step_start
			step := &WorkflowRunStep{
				RunID:     run.ID,
				NodeID:    nodeID,
				NodeType:  node.Type,
				StepIndex: i,
				Status:    StepRunning,
				Inputs:    map[string]any{"data": node.Data},
			}
			if err := e.repo.CreateStep(ctx, step); err != nil {
				e.logger.Warn("create step failed", "err", err)
			}
			ch <- StepEvent{Type: "step_start", NodeID: nodeID, NodeType: string(node.Type)}

			// 执行节点
			out, err := e.execNode(ctx, *node, vars)
			if err != nil {
				failed = true
				code := classifyNodeErr(err)
				_ = e.repo.UpdateStepStatus(ctx, step.ID, StepFailed, out, strPtr(code), err.Error())
				_ = e.repo.UpdateRunStatus(ctx, run.ID, RunFailed, nil, strPtr(code), err.Error(), msSince(start))
				ch <- StepEvent{Type: "step_error", NodeID: nodeID, Status: "failed", Code: code, Message: err.Error()}
				ch <- StepEvent{Type: "error", Code: code, Message: err.Error(), RunID: run.ID}
				return
			}

			vars[nodeID] = out
			_ = e.repo.UpdateStepStatus(ctx, step.ID, StepSuccess, out, nil, "")
			ch <- StepEvent{Type: "step_end", NodeID: nodeID, Status: "succeeded", Outputs: out}
		}

		if !failed {
			// 末节点(end)的 outputs 作为 run outputs。
			out := vars["end"]
			if out == nil {
				out = map[string]any{}
			}
			_ = e.repo.UpdateRunStatus(ctx, run.ID, RunSucceed, out, nil, "", msSince(start))
			ch <- StepEvent{Type: "done", Status: "succeeded", RunID: run.ID}
		}
	}()
	return ch, nil
}

// execNode 按节点类型分发执行。
func (e *Engine) execNode(ctx context.Context, node DSLNode, vars map[string]map[string]any) (map[string]any, error) {
	switch node.Type {
	case NodeStart:
		// start 输出 = run.Inputs(已展开为 vars["start"])。
		return vars["start"], nil
	case NodeEnd:
		// end 节点:收集上游输出作为最终结果。
		return collectUpstream(vars), nil
	case NodeLLM:
		return e.execLLM(ctx, node, vars)
	case NodeRetrieval:
		return e.execRetrieval(ctx, node, vars)
	case NodeIfElse:
		return e.execIfElse(ctx, node, vars)
	case NodeVariableAssigner:
		return e.execVariableAssigner(node, vars)
	case NodeHTTP:
		return e.execHTTP(ctx, node, vars)
	case NodeCode:
		return nil, fmt.Errorf("code node not implemented (WF-005, admin-only)")
	default:
		return nil, fmt.Errorf("unknown node type: %s", node.Type)
	}
}

// execLLM 执行 LLM 节点:provider.ResolveByModelID -> Chat(同步,非流式供引擎;
// WF-006 SSE 可用 StreamChat 推增量,但引擎内部用同步拿完整结果)。
func (e *Engine) execLLM(ctx context.Context, node DSLNode, vars map[string]map[string]any) (map[string]any, error) {
	if e.resolver == nil {
		return nil, fmt.Errorf("llm resolver not configured")
	}
	modelID, _ := node.Data["model_id"].(float64) // JSON 数字反序列化为 float64
	if modelID <= 0 {
		return nil, fmt.Errorf("llm node missing model_id")
	}
	prompt, _ := node.Data["prompt"].(string)
	if prompt == "" {
		return nil, fmt.Errorf("llm node missing prompt")
	}
	// 变量替换 {{node_id.field}}。
	prompt = resolveVars(prompt, vars)

	prov, modelName, err := e.resolver.ResolveByModelID(ctx, int64(modelID))
	if err != nil {
		return nil, err
	}
	resp, err := prov.Chat(ctx, llm.ChatReq{
		Model: modelName,
		Messages: []llm.Message{
			{Role: llm.RoleUser, Content: prompt},
		},
	})
	if err != nil {
		return nil, err
	}
	content := ""
	if len(resp.Choices) > 0 {
		content = resp.Choices[0].Message.Content
	}
	return map[string]any{
		"content": content,
		"tokens":  map[string]any{"prompt": resp.Usage.PromptTokens, "completion": resp.Usage.CompletionTokens},
	}, nil
}

// execRetrieval 执行知识检索节点。
func (e *Engine) execRetrieval(ctx context.Context, node DSLNode, vars map[string]map[string]any) (map[string]any, error) {
	if e.retriever == nil {
		return nil, fmt.Errorf("retriever not configured")
	}
	query, _ := node.Data["query"].(string)
	query = resolveVars(query, vars)
	if query == "" {
		return nil, fmt.Errorf("retrieval node missing query")
	}
	// dataset_ids 从 data 或变量取。
	datasetIDs := []int64{}
	if ids, ok := node.Data["dataset_ids"].([]any); ok {
		for _, id := range ids {
			if f, ok := id.(float64); ok {
				datasetIDs = append(datasetIDs, int64(f))
			}
		}
	}
	if len(datasetIDs) == 0 {
		return nil, fmt.Errorf("retrieval node missing dataset_ids")
	}
	k := 5
	if kk, ok := node.Data["top_k"].(float64); ok && kk > 0 {
		k = int(kk)
	}
	chunks, err := e.retriever.Retrieve(ctx, datasetIDs, query, k)
	if err != nil {
		return nil, err
	}
	// chunks 转可序列化结构。
	hits := make([]map[string]any, len(chunks))
	for i, c := range chunks {
		hits[i] = map[string]any{
			"document_id": c.DocumentID,
			"content":     c.Content,
			"score":       c.Score,
			"filename":    c.Filename,
		}
	}
	return map[string]any{"hits": hits, "query": query}, nil
}

// execIfElse 执行条件分支节点(求值条件,输出 branch 供边 source_handle 路由)。
// WF-002 简化:条件为字符串,非空即 true;WF-004 完善表达式。
func (e *Engine) execIfElse(ctx context.Context, node DSLNode, vars map[string]map[string]any) (map[string]any, error) {
	cond, _ := node.Data["condition"].(string)
	cond = resolveVars(cond, vars)
	branch := "false"
	if strings.TrimSpace(cond) != "" && cond != "false" && cond != "0" {
		branch = "true"
	}
	return map[string]any{"branch": branch}, nil
}

// execVariableAssigner 执行变量赋值节点。
func (e *Engine) execVariableAssigner(node DSLNode, vars map[string]map[string]any) (map[string]any, error) {
	out := map[string]any{}
	if assigns, ok := node.Data["assignments"].(map[string]any); ok {
		for k, v := range assigns {
			if s, ok := v.(string); ok {
				out[k] = resolveVars(s, vars)
			} else {
				out[k] = v
			}
		}
	}
	return out, nil
}

// execHTTP 执行 HTTP 节点(WF-004):调外部 API。
// 节点配置:method(默认 GET)/ url(必填)/ headers(map)/ body(字符串或对象)。
// 所有字符串值支持 {{node_id.field}} 变量替换。超时 30s。
// 输出:status_code / body(响应体字符串)/ headers(响应头)。
func (e *Engine) execHTTP(ctx context.Context, node DSLNode, vars map[string]map[string]any) (map[string]any, error) {
	method, _ := node.Data["method"].(string)
	if method == "" {
		method = "GET"
	}
	method = strings.ToUpper(method)
	url, _ := node.Data["url"].(string)
	url = resolveVars(url, vars)
	if url == "" {
		return nil, fmt.Errorf("http node missing url")
	}

	var bodyReader io.Reader
	if body, ok := node.Data["body"]; ok && body != nil {
		var bodyStr string
		switch v := body.(type) {
		case string:
			bodyStr = resolveVars(v, vars)
		default:
			b, err := json.Marshal(v)
			if err != nil {
				return nil, fmt.Errorf("http node invalid body: %w", err)
			}
			bodyStr = resolveVars(string(b), vars)
		}
		bodyReader = bytes.NewReader([]byte(bodyStr))
	}

	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, method, url, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("http node build request: %w", err)
	}
	// headers
	if headers, ok := node.Data["headers"].(map[string]any); ok {
		for k, v := range headers {
			if s, ok := v.(string); ok {
				req.Header.Set(k, resolveVars(s, vars))
			} else {
				req.Header.Set(k, fmt.Sprintf("%v", v))
			}
		}
	}
	// 默认 Content-Type(json body 时)
	if bodyReader != nil && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http node request failed: %w", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("http node read response: %w", err)
	}
	// 响应头(map[string]string,多值取首个)
	respHeaders := map[string]string{}
	for k := range resp.Header {
		respHeaders[k] = resp.Header.Get(k)
	}
	return map[string]any{
		"status_code": resp.StatusCode,
		"body":        string(respBody),
		"headers":     respHeaders,
	}, nil
}

// ── 辅助 ─────────────────────────────────────────────────────────

// topoSort 拓扑排序(Kahn 算法),检测环。
func topoSort(dsl DSL) ([]string, error) {
	inDeg := map[string]int{}
	adj := map[string][]string{}
	nodes := map[string]bool{}
	for _, n := range dsl.Nodes {
		nodes[n.ID] = true
		inDeg[n.ID] = 0
	}
	for _, e := range dsl.Edges {
		if !nodes[e.Source] || !nodes[e.Target] {
			return nil, fmt.Errorf("%w: edge %s->%s references unknown node", ErrInvalidDSL, e.Source, e.Target)
		}
		adj[e.Source] = append(adj[e.Source], e.Target)
		inDeg[e.Target]++
	}
	// 从 start 开始(start 入度 0)。
	var queue []string
	for id := range nodes {
		if inDeg[id] == 0 {
			queue = append(queue, id)
		}
	}
	var order []string
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		order = append(order, cur)
		for _, next := range adj[cur] {
			inDeg[next]--
			if inDeg[next] == 0 {
				queue = append(queue, next)
			}
		}
	}
	if len(order) != len(nodes) {
		return nil, fmt.Errorf("%w: cycle detected", ErrInvalidDSL)
	}
	return order, nil
}

func findNode(dsl DSL, id string) *DSLNode {
	for i := range dsl.Nodes {
		if dsl.Nodes[i].ID == id {
			return &dsl.Nodes[i]
		}
	}
	return nil
}

// collectUpstream 收集所有节点输出(end 节点用)。
func collectUpstream(vars map[string]map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range vars {
		if k == "end" {
			continue
		}
		out[k] = v
	}
	return out
}

var varPattern = regexp.MustCompile(`\{\{([^}]+)\}\}`)

// resolveVars 替换 {{node_id.field}} 变量。简化:只支持 {{node_id.field}} 一层。
func resolveVars(s string, vars map[string]map[string]any) string {
	return varPattern.ReplaceAllStringFunc(s, func(m string) string {
		inner := strings.TrimSpace(m[2 : len(m)-2])
		parts := strings.SplitN(inner, ".", 2)
		if len(parts) != 2 {
			return m
		}
		if nodeOut, ok := vars[parts[0]]; ok {
			if v, ok := nodeOut[parts[1]]; ok {
				return fmt.Sprintf("%v", v)
			}
		}
		return m
	})
}

func classifyNodeErr(err error) string {
	msg := err.Error()
	if strings.Contains(msg, "not found") || strings.Contains(msg, "missing") {
		return "validation_failed"
	}
	return "node_failed"
}

func msSince(start time.Time) int { return int(time.Since(start).Milliseconds()) }
