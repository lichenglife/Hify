<!-- web/src/views/apps/List.vue -->
<template>
  <PageContainer title="应用管理">
    <template #actions><el-button type="primary" @click="openCreate">新建应用</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="apps" v-loading="loading" size="default">
        <el-table-column prop="name" label="名称">
          <template #default="{ row }"><el-link type="primary" @click="router.push(`/apps/${row.id}`)">{{ row.name }}</el-link></template>
        </el-table-column>
        <el-table-column label="类型" width="110">
          <template #default="{ row }"><el-tag size="small" :type="typeTag(row.type)">{{ typeLabel(row.type) }}</el-tag></template>
        </el-table-column>
        <el-table-column prop="provider_model_name" label="模型" width="180" />
        <el-table-column label="状态" width="100">
          <template #default="{ row }"><el-tag :type="row.published ? 'success' : 'info'" size="small">{{ row.published ? '已发布' : '草稿' }}</el-tag></template>
        </el-table-column>
        <el-table-column label="创建时间" width="180"><template #default="{ row }">{{ formatDateTime(row.created_at) }}</template></el-table-column>
        <el-table-column label="操作" width="220" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="router.push(`/apps/${row.id}`)">编辑</el-button>
            <el-button size="small" @click="onTogglePublish(row)">{{ row.published ? '取消发布' : '发布' }}</el-button>
            <el-button size="small" type="danger" @click="onDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="新建应用" width="460px">
      <el-form :model="form" label-width="100px">
        <el-form-item label="名称"><el-input v-model="form.name" placeholder="3-64 字符" /></el-form-item>
        <el-form-item label="类型">
          <el-select v-model="form.type" style="width:100%">
            <el-option label="聊天助手 (chat)" value="chat" />
            <el-option label="工作流 (workflow)" value="workflow" />
            <el-option label="Agent (agent)" value="agent" />
          </el-select>
          <div class="field-hint">
            chat:对话(支持 RAG);workflow:节点编排(建后去「工作流」页画流程);
            agent:LLM 自主调工具(建后去「应用编辑」配工具)。
          </div>
        </el-form-item>
        <el-form-item label="描述"><el-input v-model="form.description" type="textarea" /></el-form-item>
        <el-form-item label="模型">
          <el-select v-model="form.provider_model_id" style="width:100%" :loading="loadingModels" placeholder="选择 LLM 模型">
            <el-option v-for="m in llmModels" :key="m.id" :label="m.label" :value="m.id" />
          </el-select>
        </el-form-item>
        <el-alert v-if="!llmModels.length && !loadingModels" type="warning" :closable="false" show-icon>
          暂无可用 LLM 模型,请先在「模型配置」添加 capability=llm 的模型。
        </el-alert>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" :disabled="!form.provider_model_id" @click="onCreate">创建</el-button>
      </template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listApps, createApp, deleteApp, updateApp, type App, type AppType } from '@/api/apps'
import { listProviders, getProvider } from '@/api/providers'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const router = useRouter()
const loading = ref(false); const saving = ref(false); const dialogVisible = ref(false)
const apps = ref<App[]>([])
const llmModels = ref<{ id: number; label: string }[]>([])
const loadingModels = ref(false)
const form = reactive({ name: '', type: 'chat' as AppType, description: '', provider_model_id: 0 as number | 0 })

function typeTag(t: AppType): 'primary' | 'success' | 'warning' { return t === 'chat' ? 'primary' : t === 'agent' ? 'success' : 'warning' }
function typeLabel(t: AppType): string { return t === 'chat' ? '聊天助手' : t === 'agent' ? 'Agent' : '工作流' }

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

async function load() {
  loading.value = true
  try { apps.value = (await listApps()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
function openCreate() {
  Object.assign(form, { name: '', type: 'chat', description: '', provider_model_id: 0 })
  dialogVisible.value = true
  if (!llmModels.value.length) void loadLLMModels()
}
async function onCreate() {
  if (!form.provider_model_id) return
  saving.value = true
  try {
    const a = await createApp({ name: form.name, type: form.type, description: form.description, provider_model_id: form.provider_model_id })
    ElMessage.success('已创建'); dialogVisible.value = false; router.push(`/apps/${a.id}`)
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '创建失败') } finally { saving.value = false }
}
async function onTogglePublish(row: App) {
  try {
    await updateApp(row.id, { published: !row.published })
    ElMessage.success(row.published ? '已取消发布' : '已发布'); await load()
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
async function onDelete(row: App) {
  const v = await ElMessageBox.confirm(`删除应用「${row.name}」?软删除,历史会话保留。`, '确认', { type: 'warning' }).catch(() => null)
  if (!v) return
  try { await deleteApp(row.id); ElMessage.success('已删除'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.field-hint { font-size: 12px; color: var(--hf-color-text-secondary); margin-top: 4px; }
</style>
