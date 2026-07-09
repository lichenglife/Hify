<!-- web/src/views/mcpTools/Index.vue -->
<template>
  <PageContainer title="MCP 工具">
    <template #actions><el-button type="primary" @click="openCreateServer">添加 MCP Server</el-button></template>

    <el-alert type="info" :closable="false" show-icon style="margin-bottom:12px">
      MCP server 是工具来源。添加 server 后点「发现工具」拉取工具列表;调试某工具填参数调用。
      mock server 启动:后端 <code>make run-mcp-mocks</code>(order :9001 / ticket :9002)。
    </el-alert>

    <el-card shadow="never" class="card" v-for="s in servers" :key="s.id" style="margin-bottom:12px">
      <template #header>
        <div class="srv-header">
          <span><el-tag :type="s.enabled ? 'success' : 'info'" size="small">{{ s.enabled ? '启用' : '停用' }}</el-tag> {{ s.name }}</span>
          <span class="srv-meta">{{ s.transport }} · {{ s.url }}</span>
          <span class="srv-actions">
            <el-button size="small" :loading="discoveringId === s.id" @click="onDiscover(s)">发现工具</el-button>
            <el-button size="small" @click="onToggleServer(s)">{{ s.enabled ? '停用' : '启用' }}</el-button>
            <el-button size="small" type="danger" @click="onDeleteServer(s)">删除</el-button>
          </span>
        </div>
      </template>
      <el-table :data="toolsByServer[s.id] || []" size="small" empty-text="未发现工具,点上方「发现工具」">
        <el-table-column prop="name" label="工具名" width="180" />
        <el-table-column prop="description" label="描述" show-overflow-tooltip />
        <el-table-column label="状态" width="80">
          <template #default="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'" size="small">{{ row.enabled ? '启用' : '停用' }}</el-tag></template>
        </el-table-column>
        <el-table-column label="操作" width="200" fixed="right">
          <template #default="{ row }">
            <el-button size="small" type="primary" @click="openDebug(s, row)">调试</el-button>
            <el-button size="small" @click="onToggleTool(s, row)">{{ row.enabled ? '停用' : '启用' }}</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 添加 / 编辑 server -->
    <el-dialog v-model="serverDialog" title="添加 MCP Server" width="480px">
      <el-form :model="serverForm" label-width="100px">
        <el-form-item label="名称"><el-input v-model="serverForm.name" placeholder="如 order-service(全局唯一)" /></el-form-item>
        <el-form-item label="传输">
          <el-select v-model="serverForm.transport" style="width:100%">
            <el-option label="SSE" value="sse" />
            <el-option label="HTTP" value="http" />
          </el-select>
        </el-form-item>
        <el-form-item label="URL"><el-input v-model="serverForm.url" placeholder="http://localhost:9001/sse" /></el-form-item>
        <el-form-item label="启用"><el-switch v-model="serverForm.enabled" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="serverDialog = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="onCreateServer">添加</el-button>
      </template>
    </el-dialog>

    <!-- 调试抽屉:据 input_schema 动态生成参数表单 -->
    <el-drawer v-model="debugVisible" :title="`调试: ${currentTool?.name || ''}`" size="520px">
      <el-alert type="info" :closable="false" show-icon style="margin-bottom:12px" v-if="currentTool?.description">
        {{ currentTool.description }}
      </el-alert>
      <el-form :model="args" label-width="120px">
        <el-form-item v-for="f in argFields" :key="f.name" :label="f.name" :required="f.required">
          <el-input-number v-if="f.type === 'number'" v-model="args[f.name]" controls-position="right" style="width:100%" />
          <el-switch v-else-if="f.type === 'boolean'" v-model="args[f.name]" />
          <el-input v-else v-model="args[f.name]" :placeholder="f.description" />
          <div class="field-hint" v-if="f.description">{{ f.description }}</div>
        </el-form-item>
        <el-form-item v-if="!argFields.length">
          <el-input v-model="argsText" type="textarea" :rows="5" placeholder='无 schema,手填 JSON 参数,如 {"order_id":"123"}' />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="calling" @click="onCall">调用</el-button>
          <el-button @click="debugVisible = false">关闭</el-button>
        </el-form-item>
      </el-form>
      <div v-if="callResult !== null" class="result" :class="{ error: callResultIsError }">
        <div class="result-label">返回结果{{ callResultIsError ? '(错误)' : '' }}:</div>
        <pre>{{ callResult }}</pre>
      </div>
    </el-drawer>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref, computed } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import {
  listMcpServers, createMcpServer, updateMcpServer, deleteMcpServer,
  discoverTools, listMcpTools, toggleMcpTool, callMcpTool,
  type McpServer, type McpTool,
} from '@/api/mcpTools'
import { ApiError } from '@/api/errors'

const loading = ref(false); const saving = ref(false); const calling = ref(false)
const servers = ref<McpServer[]>([])
const toolsByServer = ref<Record<number, McpTool[]>>({})
const discoveringId = ref<number | null>(null)

// server 新建
const serverDialog = ref(false)
const serverForm = reactive({ name: '', transport: 'sse' as 'sse' | 'http', url: '', enabled: true })

// 调试
const debugVisible = ref(false)
const currentServer = ref<McpServer | null>(null)
const currentTool = ref<McpTool | null>(null)
const args = reactive<Record<string, any>>({})
const argsText = ref('{}')
const callResult = ref<string | null>(null)
const callResultIsError = ref(false)

interface ArgField { name: string; type: string; required: boolean; description: string }
const argFields = computed<ArgField[]>(() => {
  if (!currentTool.value?.input_schema) return []
  const schema = currentTool.value.input_schema as { properties?: Record<string, any>; required?: string[] }
  const props = schema.properties || {}
  const required = schema.required || []
  return Object.entries(props).map(([name, p]) => ({
    name,
    type: (p as any).type || 'string',
    required: required.includes(name),
    description: (p as any).description || '',
  }))
})

async function load() {
  loading.value = true
  try {
    servers.value = (await listMcpServers()).items
    // 拉每个 server 的工具
    for (const s of servers.value) {
      try { toolsByServer.value[s.id] = (await listMcpTools(s.id)).items }
      catch { toolsByServer.value[s.id] = [] }
    }
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}

function openCreateServer() {
  Object.assign(serverForm, { name: '', transport: 'sse', url: '', enabled: true })
  serverDialog.value = true
}
async function onCreateServer() {
  saving.value = true
  try {
    const s = await createMcpServer({ name: serverForm.name, transport: serverForm.transport, url: serverForm.url, enabled: serverForm.enabled })
    ElMessage.success('已添加'); serverDialog.value = false; await load()
    // 自动发现一次
    await onDiscover(s)
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '添加失败') } finally { saving.value = false }
}

async function onDiscover(s: McpServer) {
  discoveringId.value = s.id
  try {
    const r = await discoverTools(s.id)
    toolsByServer.value[s.id] = r.items
    ElMessage.success(`发现 ${r.items.length} 个工具`)
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '发现失败(确认 server 已启动)') }
  finally { discoveringId.value = null }
}

async function onToggleServer(s: McpServer) {
  try { await updateMcpServer(s.id, { enabled: !s.enabled }); ElMessage.success('已更新'); await load() }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
async function onDeleteServer(s: McpServer) {
  const v = await ElMessageBox.confirm(`删除 server「${s.name}」?连带删除其工具。`, '确认', { type: 'warning' }).catch(() => null)
  if (!v) return
  try { await deleteMcpServer(s.id); ElMessage.success('已删除'); await load() }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}

async function onToggleTool(s: McpServer, t: McpTool) {
  try { await toggleMcpTool(s.id, t.id, !t.enabled); ElMessage.success('已更新'); await load() }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}

// 调试:打开抽屉,初始化参数表单
function openDebug(s: McpServer, t: McpTool) {
  currentServer.value = s; currentTool.value = t
  // 重置 args
  Object.keys(args).forEach(k => delete args[k])
  argFields.value.forEach(f => { args[f.name] = f.type === 'boolean' ? false : (f.type === 'number' ? 0 : '') })
  argsText.value = '{}'
  callResult.value = null; callResultIsError.value = false
  debugVisible.value = true
}

async function onCall() {
  if (!currentServer.value || !currentTool.value) return
  calling.value = true
  callResult.value = null
  try {
    // 有 schema 用动态表单值,否则用 JSON 文本
    let callArgs: Record<string, unknown>
    if (argFields.value.length) {
      callArgs = {}
      for (const f of argFields.value) {
        callArgs[f.name] = args[f.name]
      }
    } else {
      callArgs = JSON.parse(argsText.value)
    }
    const r = await callMcpTool(currentServer.value.id, currentTool.value.id, callArgs)
    callResult.value = r.result
    callResultIsError.value = r.is_error
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '调用失败') }
  finally { calling.value = false }
}

onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.srv-header { display: flex; justify-content: space-between; align-items: center; gap: 8px; }
.srv-meta { color: var(--hf-color-text-secondary); font-size: 13px; flex: 1; margin-left: 12px; }
.srv-actions { display: flex; gap: 4px; }
.field-hint { font-size: 12px; color: var(--hf-color-text-secondary); margin-top: 2px; }
.result { background: var(--hf-bg-hover); border-radius: var(--hf-radius-md); padding: 12px; margin-top: 12px; }
.result.error { background: var(--el-color-danger-light-9); }
.result-label { font-weight: 600; margin-bottom: 6px; font-size: 13px; }
.result pre { white-space: pre-wrap; word-break: break-word; margin: 0; max-height: 240px; overflow: auto; }
</style>
