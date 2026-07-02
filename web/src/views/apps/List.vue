<!-- web/src/views/apps/List.vue -->
<template>
  <PageContainer title="应用管理">
    <template #actions><el-button type="primary" @click="dialogVisible = true">新建应用</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="apps" v-loading="loading" size="default">
        <el-table-column prop="name" label="名称">
          <template #default="{ row }"><el-link type="primary" @click="router.push(`/apps/${row.id}`)">{{ row.name }}</el-link></template>
        </el-table-column>
        <el-table-column label="类型" width="110">
          <template #default="{ row }"><el-tag size="small" :type="typeTag(row.type)">{{ row.type }}</el-tag></template>
        </el-table-column>
        <el-table-column prop="provider_model_name" label="模型" width="160" />
        <el-table-column label="发布状态" width="100">
          <template #default="{ row }"><el-tag :type="row.published ? 'success' : 'info'" size="small">{{ row.published ? '已发布' : '草稿' }}</el-tag></template>
        </el-table-column>
        <el-table-column label="创建时间" width="180"><template #default="{ row }">{{ formatDateTime(row.created_at) }}</template></el-table-column>
        <el-table-column label="操作" width="200" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="router.push(`/apps/${row.id}`)">编辑</el-button>
            <el-button size="small" @click="onPublish(row)">{{ row.published ? '取消' : '发布' }}</el-button>
            <el-button size="small" type="danger" @click="onDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="新建应用" width="440px">
      <el-form :model="form" label-width="80px">
        <el-form-item label="名称"><el-input v-model="form.name" /></el-form-item>
        <el-form-item label="类型">
          <el-select v-model="form.type" style="width:100%"><el-option label="聊天助手" value="chat" /><el-option label="Agent" value="agent" /><el-option label="工作流" value="workflow" /></el-select>
        </el-form-item>
        <el-form-item label="描述"><el-input v-model="form.description" type="textarea" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="onCreate">创建</el-button>
      </template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listApps, createApp, deleteApp, publishApp, type App, type AppType } from '@/api/apps'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const router = useRouter()
const loading = ref(false); const saving = ref(false); const dialogVisible = ref(false)
const apps = ref<App[]>([])
const form = reactive({ name: '', type: 'chat' as AppType, description: '' })
function typeTag(t: AppType): 'primary' | 'success' | 'warning' { return t === 'chat' ? 'primary' : t === 'agent' ? 'success' : 'warning' }
async function load() {
  loading.value = true
  try { apps.value = (await listApps()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function onCreate() {
  saving.value = true
  try { const a = await createApp({ name: form.name, type: form.type, description: form.description }); ElMessage.success('已创建'); dialogVisible.value = false; router.push(`/apps/${a.id}`) }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '创建失败') } finally { saving.value = false }
}
async function onPublish(row: App) {
  try { await publishApp(row.id); ElMessage.success(row.published ? '已取消' : '已发布'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
async function onDelete(row: App) {
  const v = await ElMessageBox.confirm(`删除应用「${row.name}」?`, '确认', { type: 'warning' }).catch(() => null)
  if (!v) return
  try { await deleteApp(row.id); ElMessage.success('已删除'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
</style>
