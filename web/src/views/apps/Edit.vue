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
              <el-select v-model="form.provider_model_id" style="width:100%" placeholder="选择模型">
                <el-option v-for="m in modelOptions" :key="m.id" :label="m.model_name" :value="m.id" />
              </el-select>
            </el-form-item>
            <el-form-item><el-button type="primary" :loading="saving" @click="onSaveBasic">保存</el-button></el-form-item>
          </el-form>
        </el-tab-pane>

        <el-tab-pane label="Prompt 调试" name="prompt">
          <el-input v-model="systemPrompt" type="textarea" :rows="6" placeholder="System Prompt" />
          <div class="row">
            <el-input v-model="userInput" placeholder="输入用户消息" @keyup.enter="onPreview" style="flex:1" />
            <el-button type="primary" :loading="streaming" @click="onPreview">调试</el-button>
          </div>
          <div class="preview">{{ previewText || '调试输出将显示在此' }}</div>
        </el-tab-pane>

        <el-tab-pane label="知识库绑定" name="datasets">
          <el-select v-model="boundDatasets" multiple filterable style="width:100%;max-width:560px" placeholder="选择知识库">
            <el-option v-for="d in datasetOptions" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
          <div class="row"><el-button type="primary" @click="ElMessage.success('已保存(mock)')">保存绑定</el-button></div>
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
import { getApp, updateApp, getAgentConfig, putAgentConfig, previewStream, type App, type AgentConfig } from '@/api/apps'
import { listProviderModels, type ProviderModel } from '@/api/providers'
import { listMcpTools, type McpTool } from '@/api/mcpTools'
import { listDatasets, type Dataset } from '@/api/datasets'
import { ApiError } from '@/api/errors'
import { useStreamChat } from '@/composables/useStreamChat'

const route = useRoute(); const router = useRouter()
const id = computed(() => Number(route.params.id))
const loading = ref(false); const saving = ref(false)
const tab = ref('basic')
const app = ref<App | null>(null)
const form = reactive({ name: '', description: '', provider_model_id: null as number | null })
const systemPrompt = ref(''); const userInput = ref(''); const previewText = ref('')
const modelOptions = ref<ProviderModel[]>([]); const toolOptions = ref<McpTool[]>([]); const datasetOptions = ref<Dataset[]>([])
const boundDatasets = ref<number[]>([])
const agentForm = reactive<AgentConfig>({ max_iterations: 6, tool_ids: [], dataset_ids: [], temperature: 0.7, top_p: 0.9 })
const { streaming } = useStreamChat()

async function load() {
  loading.value = true
  try {
    const [a, pm, tools, ds] = await Promise.all([getApp(id.value), listProviderModels(1), listMcpTools(), listDatasets()])
    app.value = a; Object.assign(form, { name: a.name, description: a.description, provider_model_id: a.provider_model_id })
    systemPrompt.value = a.system_prompt
    modelOptions.value = pm; toolOptions.value = tools.items; datasetOptions.value = ds.items
    if (a.type === 'agent') { const cfg = await getAgentConfig(id.value); Object.assign(agentForm, cfg); boundDatasets.value = cfg.dataset_ids }
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function onSaveBasic() {
  saving.value = true
  try { await updateApp(id.value, { name: form.name, description: form.description, provider_model_id: form.provider_model_id ?? undefined, system_prompt: systemPrompt.value }); ElMessage.success('已保存') }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '保存失败') } finally { saving.value = false }
}
function onPreview() {
  previewText.value = ''
  previewStream(id.value, { messages: [{ role: 'user', content: userInput.value }], system_prompt_override: systemPrompt.value }, {
    onMessage: (d) => { previewText.value += d.delta },
    onDone: () => ElMessage.success('调试完成'),
    onError: (e) => ElMessage.error(e.message),
  })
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
