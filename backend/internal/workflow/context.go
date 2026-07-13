package workflow

import (
	"fmt"
	"regexp"
	"sync"
)

// ExecutionContext 是节点间共享的黑板(Dify 式集中变量池,见 workflow-module-design.md §6)。
//
// 核心语义:**immutable 写入**。节点输出由引擎 Set 一次后冻结,下游只读 Get/Resolve,
// 不可改。这是并行分支不出 data race 的前提:并行节点同时读 ctx,写只在节点完成的瞬间
// 发生(有 mutex 保护),且同一 nodeID 不会被 Set 两次(DAG 每节点执行一次)。
//
// 跨节点数据**只经 ExecutionContext 流动**,节点之间不直接传参:
//
//	start   ──Set inputs──> ctx
//	llm1    ──Resolve {{start.input}} / Set text ──> ctx
//	if_else ──Resolve {{llm1.text}} 求值(不 Set 业务数据)──> ctx
//	end     ──Resolve {{llm1.text}} ──> run outputs
type ExecutionContext struct {
	mu      sync.RWMutex
	outputs map[string]map[string]any // nodeID -> field -> value
}

func newExecutionContext() *ExecutionContext {
	return &ExecutionContext{outputs: make(map[string]map[string]any)}
}

// Set 写入某节点的完整 outputs。一次写入即冻结:对同一 nodeID 再次 Set 是引擎调度 bug,
// 直接 panic(在 execOne 的 recover 内被捕获,转成节点失败,不会拖垮进程)。
// 由引擎在节点执行成功后调用,节点执行器内部不调。
func (c *ExecutionContext) Set(nodeID string, outputs map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.outputs[nodeID]; exists {
		panic(fmt.Sprintf("workflow: context outputs for node %q already set (immutable violation)", nodeID))
	}
	// 深拷贝:隔离节点后续对返回 map 的 mutate,守住 immutable。
	cp := make(map[string]any, len(outputs))
	for k, v := range outputs {
		cp[k] = v
	}
	c.outputs[nodeID] = cp
}

// Get 取某节点某字段。ok=false 表示未执行/字段不存在(引用了不存在的节点或字段)。
func (c *ExecutionContext) Get(nodeID, field string) (any, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if m, ok := c.outputs[nodeID]; ok {
		v, ok := m[field]
		return v, ok
	}
	return nil, false
}

// Outputs 取某节点全部输出(给 step 记录 / end 节点 / run outputs 用)。返回拷贝。
func (c *ExecutionContext) Outputs(nodeID string) map[string]any {
	c.mu.RLock()
	defer c.mu.RUnlock()
	m := c.outputs[nodeID]
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// ── 变量引用解析 ──────────────────────────────────────────────────

// varRefRe 匹配 {{node_id.field}};字段名允许字母数字下划线。空格容忍。
var varRefRe = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_]+)\.([a-zA-Z0-9_]+)\s*\}\}`)

// ResolveString 把 s 里的 {{node.field}} 占位替换成黑板实际值(字符串化)。
// 未解析到的占位(节点未执行/字段不存在)原样保留,由调用方决定是否当错误。
//
// **在引擎层做解析,节点执行器只拿已解析的纯字符串** -- 执行器不感知 {{}} 语法,
// 可独立单测。引擎在调用 executor 前用 ResolveMap 统一解析 node.Data。
func (c *ExecutionContext) ResolveString(s string) string {
	return varRefRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := varRefRe.FindStringSubmatch(m)
		if len(sub) != 3 {
			return m
		}
		v, ok := c.Get(sub[1], sub[2])
		if !ok {
			return m // 占位未解析,原样保留
		}
		return fmt.Sprintf("%v", v)
	})
}

// ResolveMap 递归解析 map 里所有字符串值的 {{}} 占位(节点 data 配置通常是嵌套 map)。
// 返回新 map,不改入参。
func (c *ExecutionContext) ResolveMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = c.resolveValue(v)
	}
	return out
}

func (c *ExecutionContext) resolveValue(v any) any {
	switch val := v.(type) {
	case string:
		return c.ResolveString(val)
	case map[string]any:
		return c.ResolveMap(val)
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = c.resolveValue(item)
		}
		return out
	default:
		return v // 数字/bool/nil 等原样
	}
}
