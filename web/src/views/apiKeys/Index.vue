<template>
  <PageContainer title="API Key">
    <template #actions><el-button type="primary" @click="dialogVisible = true">创建 API Key</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="keys" v-loading="loading" size="default">
        <el-table-column prop="name" label="名称" />
        <el-table-column label="Key 前缀" width="160"><template #default="{ row }"><code>{{ row.prefix }}…</code></template></el-table-column>
        <el-table-column label="状态" width="90"><template #default="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'" size="small">{{ row.enabled ? '启用' : '停用' }}</el-tag></template></el-table-column>
        <el-table-column label="过期时间" width="180"><template #default="{ row }">{{ formatDateTime(row.expires_at) }}</template></el-table-column>
        <el-table-column label="创建时间" width="180"><template #default="{ row }">{{ formatDateTime(row.created_at) }}</template></el-table-column>
        <el-table-column label="操作" width="100" fixed="right"><template #default="{ row }"><el-button size="small" type="danger" @click="onRevoke(row)">撤销</el-button></template></el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="创建 API Key" width="440px">
      <el-form :model="form" label-width="100px">
        <el-form-item label="名称"><el-input v-model="form.name" /></el-form-item>
        <el-form-item label="过期时间"><el-date-picker v-model="form.expires_at" type="datetime" style="width:100%" /></el-form-item>
      </el-form>
      <template #footer><el-button @click="dialogVisible = false">取消</el-button><el-button type="primary" :loading="saving" @click="onCreate">创建</el-button></template>
    </el-dialog>

    <el-dialog v-model="secretVisible" title="API Key 明文(仅显示一次)" width="500px">
      <el-alert type="warning" :closable="false" show-icon>请立即复制保存,关闭后无法再次查看。</el-alert>
      <el-input :model-value="secret" readonly class="secret" />
      <template #footer><el-button type="primary" @click="secretVisible = false">我已保存</el-button></template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listApiKeys, createApiKey, deleteApiKey, type ApiKey } from '@/api/apiKeys'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const loading = ref(false); const saving = ref(false)
const keys = ref<ApiKey[]>([])
const dialogVisible = ref(false); const secretVisible = ref(false)
const secret = ref('')
const form = reactive({ name: '', expires_at: null as string | null })
async function load() {
  loading.value = true
  try { keys.value = (await listApiKeys()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function onCreate() {
  saving.value = true
  try { const r = await createApiKey({ name: form.name, expires_at: form.expires_at ?? undefined }); secret.value = r.secret; dialogVisible.value = false; secretVisible.value = true; ElMessage.success('已创建'); await load() }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '创建失败') } finally { saving.value = false }
}
async function onRevoke(row: ApiKey) {
  const v = await ElMessageBox.confirm(`撤销「${row.name}」?`, '确认', { type: 'warning' }).catch(() => null)
  if (!v) return
  try { await deleteApiKey(row.id); ElMessage.success('已撤销'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.secret { margin-top: 12px; }
</style>
