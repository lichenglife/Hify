<!-- web/src/views/mcpTools/Index.vue -->
<template>
  <PageContainer title="MCP 工具">
    <template #actions><el-button type="primary" @click="openCreate">注册工具</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="tools" v-loading="loading" size="default">
        <el-table-column prop="name" label="名称" />
        <el-table-column prop="description" label="描述" />
        <el-table-column label="类型" width="110"><template #default="{ row }"><el-tag size="small">{{ row.kind }}</el-tag></template></el-table-column>
        <el-table-column label="状态" width="90"><template #default="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'" size="small">{{ row.enabled ? '启用' : '停用' }}</el-tag></template></el-table-column>
        <el-table-column label="操作" width="220" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="openInvoke(row)">调用</el-button>
            <el-button size="small" @click="onToggle(row)">{{ row.enabled ? '停用' : '启用' }}</el-button>
            <el-button size="small" type="danger" @click="onDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-drawer v-model="formVisible" title="注册工具" size="480px">
      <el-form :model="form" label-width="100px">
        <el-form-item label="名称"><el-input v-model="form.name" /></el-form-item>
        <el-form-item label="描述"><el-input v-model="form.description" type="textarea" /></el-form-item>
        <el-form-item label="类型"><el-select v-model="form.kind" style="width:100%"><el-option label="builtin" value="builtin" /><el-option label="mcp" value="mcp" /><el-option label="openapi" value="openapi" /></el-select></el-form-item>
        <el-form-item label="参数 Schema"><el-input v-model="schemaText" type="textarea" :rows="8" placeholder='{"type":"object","properties":{}}' /></el-form-item>
      </el-form>
      <template #footer><el-button @click="formVisible = false">取消</el-button><el-button type="primary" :loading="saving" @click="onCreate">注册</el-button></template>
    </el-drawer>

    <el-dialog v-model="invokeVisible" title="调试调用" width="480px">
      <el-input v-model="argsText" type="textarea" :rows="6" placeholder='{"order_id":"123"}' />
      <pre v-if="invokeResult" class="result">{{ invokeResult }}</pre>
      <template #footer><el-button type="primary" :loading="invoking" @click="onInvoke">调用</el-button></template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listMcpTools, createMcpTool, updateMcpTool, deleteMcpTool, invokeMcpTool, type McpTool, type ToolKind } from '@/api/mcpTools'
import { ApiError } from '@/api/errors'

const loading = ref(false); const saving = ref(false); const invoking = ref(false)
const tools = ref<McpTool[]>([])
const formVisible = ref(false); const invokeVisible = ref(false)
const form = reactive({ name: '', description: '', kind: 'builtin' as ToolKind })
const schemaText = ref('{\n  "type": "object",\n  "properties": {}\n}')
const currentTool = ref<McpTool | null>(null)
const argsText = ref('{}'); const invokeResult = ref('')

async function load() {
  loading.value = true
  try { tools.value = (await listMcpTools()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
function openCreate() { Object.assign(form, { name: '', description: '', kind: 'builtin' }); schemaText.value = '{\n  "type": "object",\n  "properties": {}\n}'; formVisible.value = true }
async function onCreate() {
  saving.value = true
  try {
    const schema = JSON.parse(schemaText.value)
    await createMcpTool({ name: form.name, description: form.description, kind: form.kind, schema })
    ElMessage.success('已注册'); formVisible.value = false; await load()
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '注册失败(Schema 须合法 JSON)') } finally { saving.value = false }
}
async function onToggle(row: McpTool) { try { await updateMcpTool(row.id, { enabled: !row.enabled }); ElMessage.success('已更新'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') } }
async function onDelete(row: McpTool) {
  const v = await ElMessageBox.confirm(`删除工具「${row.name}」?`, '确认', { type: 'warning' }).catch(() => null)
  if (!v) return
  try { await deleteMcpTool(row.id); ElMessage.success('已删除'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
function openInvoke(row: McpTool) { currentTool.value = row; argsText.value = '{}'; invokeResult.value = ''; invokeVisible.value = true }
async function onInvoke() {
  if (!currentTool.value) return
  invoking.value = true
  try { const args = JSON.parse(argsText.value); const r = await invokeMcpTool(currentTool.value.id, { args }); invokeResult.value = JSON.stringify(r.result, null, 2) }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '调用失败') } finally { invoking.value = false }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.result { background: var(--hf-bg-hover); border-radius: var(--hf-radius-md); padding: 12px; margin-top: 12px; max-height: 200px; overflow: auto; }
</style>
