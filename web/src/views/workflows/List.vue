<!-- web/src/views/workflows/List.vue -->
<template>
  <PageContainer title="工作流">
    <template #actions><el-button type="primary" @click="openCreate">新建工作流</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="workflows" v-loading="loading" size="default">
        <el-table-column prop="name" label="名称">
          <template #default="{ row }"><el-link type="primary" @click="router.push(`/workflows/${row.id}/canvas`)">{{ row.name }}</el-link></template>
        </el-table-column>
        <el-table-column prop="description" label="描述" />
        <el-table-column prop="latest_version" label="最新版本" width="100" />
        <el-table-column label="活跃版本" width="100"><template #default="{ row }">{{ row.active_version ?? '-' }}</template></el-table-column>
        <el-table-column label="创建时间" width="180"><template #default="{ row }">{{ formatDateTime(row.created_at) }}</template></el-table-column>
        <el-table-column label="操作" width="180" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="router.push(`/workflows/${row.id}/canvas`)">编辑</el-button>
            <el-button size="small" type="danger" :disabled="!canManage(row)" @click="onDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="新建工作流" width="460px">
      <el-form :model="form" label-width="100px">
        <el-form-item label="名称"><el-input v-model="form.name" placeholder="3-64 字符" /></el-form-item>
        <el-form-item label="描述"><el-input v-model="form.description" type="textarea" /></el-form-item>
        <el-form-item label="应用">
          <el-select v-model="form.app_id" style="width:100%" :loading="loadingApps" placeholder="选 workflow 类型应用">
            <el-option v-for="a in workflowApps" :key="a.id" :label="a.name" :value="a.id" />
          </el-select>
          <div class="field-hint">工作流须挂一个 type=workflow 的应用;先在「应用」页创建。</div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" :disabled="!form.app_id" @click="onCreate">创建</el-button>
      </template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listWorkflows, createWorkflow, deleteWorkflow, type Workflow } from '@/api/workflows'
import { listApps, type App } from '@/api/apps'
import { useAuthStore } from '@/stores/auth'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const router = useRouter()
const auth = useAuthStore()
const loading = ref(false); const saving = ref(false); const dialogVisible = ref(false)
const workflows = ref<Workflow[]>([])
const workflowApps = ref<App[]>([]); const loadingApps = ref(false)
const form = reactive({ name: '', description: '', app_id: 0 as number | 0 })

function canManage(row: Workflow): boolean {
  return auth.isAdmin || (row as unknown as { owner_id?: number }).owner_id === auth.user?.id
}
async function load() {
  loading.value = true
  try { workflows.value = (await listWorkflows()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function loadWorkflowApps() {
  loadingApps.value = true
  try { workflowApps.value = (await listApps({ type: 'workflow' })).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载应用失败') } finally { loadingApps.value = false }
}
function openCreate() {
  Object.assign(form, { name: '', description: '', app_id: 0 })
  dialogVisible.value = true
  if (!workflowApps.value.length) void loadWorkflowApps()
}
async function onCreate() {
  if (!form.app_id) return
  saving.value = true
  try {
    const w = await createWorkflow({ app_id: form.app_id, name: form.name, description: form.description })
    ElMessage.success('已创建'); dialogVisible.value = false; router.push(`/workflows/${w.id}/canvas`)
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '创建失败') } finally { saving.value = false }
}
async function onDelete(row: Workflow) {
  const v = await ElMessageBox.confirm(`删除工作流「${row.name}」?`, '确认', { type: 'warning' }).catch(() => null)
  if (!v) return
  try { await deleteWorkflow(row.id); ElMessage.success('已删除'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.field-hint { font-size: 12px; color: var(--hf-color-text-secondary); margin-top: 4px; }
</style>
