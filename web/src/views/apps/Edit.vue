<!-- web/src/views/apps/Edit.vue -->
<template>
  <PageContainer :title="app?.name ?? '应用编辑'">
    <template #actions><el-button @click="router.push('/apps')">返回</el-button></template>
    <el-card shadow="never" class="card" v-loading="loading">
      <el-tabs v-model="tab">
        <el-tab-pane label="基础信息" name="basic">
          <el-form :model="form" label-width="100px" style="max-width:560px">
            <el-form-item label="名称"><el-input v-model="form.name" /></el-form-item>
            <el-form-item label="描述"><el-input v-model="form.description" type="textarea" /></el-form-item>
            <el-form-item label="模型">
              <el-select v-model="form.provider_model_id" style="width:100%" :loading="loadingModels" placeholder="选择 LLM 模型">
                <el-option v-for="m in llmModels" :key="m.id" :label="m.label" :value="m.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="System Prompt">
              <el-input v-model="systemPrompt" type="textarea" :rows="4" placeholder="系统提示词(定义助手人设/行为)" />
            </el-form-item>
            <el-form-item><el-button type="primary" :loading="saving" @click="onSaveBasic">保存</el-button></el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane label="Prompt 调试" name="prompt">
          <el-alert type="info" :closable="false" show-icon style="margin-bottom:12px">
            单轮调试:编辑下方 System Prompt → 输入用户消息 → 调试。不入会话历史。
          </el-alert>
          <el-input v-model="systemPrompt" type="textarea" :rows="6" placeholder="System Prompt(定义助手人设/行为)" />
          <div class="row">
            <el-input v-model="userInput" placeholder="输入用户消息,Ctrl+Enter 调试" @keydown.ctrl.enter="onPreview" style="flex:1" />
            <el-button type="primary" :loading="streaming" @click="onPreview">调试</el-button>
            <el-button :disabled="!streaming" @click="stop">停止</el-button>
          </div>
          <div class="preview">{{ previewText || '调试输出将显示在此' }}</div>
        </el-tab-pane>

        <el-tab-pane label="知识库绑定" name="datasets">
          <el-alert type="info" :closable="false" show-icon style="margin-bottom:12px">
            绑定后,聊天时默认检索这些知识库(请求未显式传 dataset_ids 时生效)。
          </el-alert>
          <el-select v-model="boundDatasets" multiple filterable style="width:100%;max-width:560px" placeholder="选择知识库">
            <el-option v-for="d in datasetOptions" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
          <div class="row"><el-button type="primary" :loading="savingDatasets" @click="onSaveDatasets">保存绑定</el-button></div>
        </el-tab-pane>

        <el-tab-pane v-if="app?.type === 'agent'" label="Agent 配置" name="agent">
          <el-form :model="agentForm" label-width="120px" style="max-width:560px">
            <el-form-item label="最大迭代轮数"><el-input-number v-model="agentForm.max_iterations" :min="1" :max="20" controls-position="right" /></el-form-item>
            <el-form-item label="Temperature"><el-input-number v-model="agentForm.temperature" :min="0" :max="2" :step="0.1" controls-position="right" /></el-form-item>
            <el-form-item label="绑定工具">
              <el-select v-model="agentForm.tool_ids" multiple style="width:100%">
                <el-option v-for="t in toolOptions" :key="t.id" :label="t.name" :value="t.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="绑定知识库">
              <el-select v-model="agentForm.dataset_ids" multiple style="width:100%">
                <el-option v-for="d in datasetOptions" :key="d.id" :label="d.name" :value="d.id" />
              </el-select>
            </el-form-item>
            <el-form-item><el-button type="primary" :loading="saving" @click="onSaveAgent">保存</el-button></el-form-item>
          </el-form>
        </el-tab-pane>
      </el-tabs>
    </el-card>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { getApp, updateApp, getAgentConfig, putAgentConfig, previewStream, getAppDatasets, setAppDatasets, type App, type AgentConfig } from '@/api/apps'
import { listProviders, getProvider } from '@/api/providers'
import { listMcpServers, listMcpTools, type McpTool } from '@/api/mcpTools'
import { listDatasets, type Dataset } from '@/api/datasets'
import { ApiError } from '@/api/errors'

const route = useRoute(); const router = useRouter()
const id = computed(() => Number(route.params.id))
const loading = ref(false); const saving = ref(false); const savingDatasets = ref(false); const loadingModels = ref(false)
const tab = ref('basic')
const app = ref<App | null>(null)
const form = reactive({ name: '', description: '', provider_model_id: null as number | null })
const systemPrompt = ref(''); const userInput = ref(''); const previewText = ref('')
const streaming = ref(false)
let previewCtrl: AbortController | null = null
const llmModels = ref<{ id: number; label: string }[]>([]); const toolOptions = ref<McpTool[]>([]); const datasetOptions = ref<Dataset[]>([])
const boundDatasets = ref<number[]>([])
const agentForm = reactive<AgentConfig>({ max_iterations: 6, tool_ids: [], dataset_ids: [], temperature: 0.7, top_p: 0.9 })

async function loadLLMModels() {
  loadingModels.value = true
  try {
    const providers = await listProviders()
    const opts: { id: number; label: string }[] = []
    for (const p of providers) {
      const detail = await getProvider(p.id)
      for (const m of detail.models) {
        if (m.capability === 'llm' && m.enabled) {
          opts.push({ id: m.id, label: `${p.name} / ${m.model_name}` })
        }
      }
    }
    llmModels.value = opts
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载模型失败') } finally { loadingModels.value = false }
}

async function loadMcpTools() {
  try {
    const servers = (await listMcpServers()).items
    const opts: McpTool[] = []
    for (const s of servers) {
      try {
        const r = await listMcpTools(s.id)
        opts.push(...r.items)
      } catch { /* 单 server 失败跳过 */ }
    }
    toolOptions.value = opts
  } catch { toolOptions.value = [] }
}

async function load() {
  loading.value = true
  try {
    const a = await getApp(id.value)
    app.value = a; Object.assign(form, { name: a.name, description: a.description, provider_model_id: a.provider_model_id })
    systemPrompt.value = a.system_prompt
    // LLM 模型加载独立(基础信息必需),不被其他可选数据失败阻断。
    await loadLLMModels()
    // 可选数据:datasets/MCP tools 容错,不阻断页面加载。
    try {
      const ds = await listDatasets()
      datasetOptions.value = ds.items
    } catch { /* datasets 降级为空 */ }
    await loadMcpTools()
    try { boundDatasets.value = await getAppDatasets(id.value) } catch { /* app_datasets 未绑,空 */ }
    if (a.type === 'agent') {
      try { const cfg = await getAgentConfig(id.value); Object.assign(agentForm, cfg); boundDatasets.value = cfg.dataset_ids }
      catch { /* agent-config 未配,用默认 */ }
    }
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function onSaveBasic() {
  saving.value = true
  try {
    await updateApp(id.value, { name: form.name, description: form.description, provider_model_id: form.provider_model_id ?? undefined, system_prompt: systemPrompt.value })
    ElMessage.success('已保存')
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '保存失败') } finally { saving.value = false }
}
function onPreview() {
  if (!userInput.value.trim() || streaming.value) return
  previewText.value = ''
  streaming.value = true
  previewCtrl = previewStream(id.value, {
    messages: [{ role: 'user', content: userInput.value }],
    system_prompt_override: systemPrompt.value,
  }, {
    onMessage: (d) => { if (d.delta) previewText.value += d.delta },
    onDone: (d) => { streaming.value = false; if (d.tokens) ElMessage.success(`调试完成(prompt ${d.tokens.prompt} / completion ${d.tokens.completion})`) },
    onError: (e) => { streaming.value = false; ElMessage.error(e.message) },
  })
}
function stop() { if (previewCtrl) { previewCtrl.abort(); previewCtrl = null }; streaming.value = false }
async function onSaveDatasets() {
  savingDatasets.value = true
  try { await setAppDatasets(id.value, boundDatasets.value); ElMessage.success('已保存绑定') }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '保存失败') } finally { savingDatasets.value = false }
}
async function onSaveAgent() {
  saving.value = true
  try { await putAgentConfig(id.value, agentForm); ElMessage.success('已保存') }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '保存失败') } finally { saving.value = false }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.row { display: flex; gap: 8px; margin: 12px 0; }
.preview { background: var(--hf-bg-hover); border-radius: var(--hf-radius-md); padding: 12px; min-height: 120px; white-space: pre-wrap; }
</style>
