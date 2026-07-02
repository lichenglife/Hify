<template>
  <PageContainer title="模型配置">
    <template #actions><el-button type="primary" @click="openCreate">新建供应商</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="providers" v-loading="loading" size="default">
        <el-table-column prop="name" label="名称" />
        <el-table-column label="协议" width="160">
          <template #default="{ row }"><el-tag size="small">{{ row.kind }}</el-tag></template>
        </el-table-column>
        <el-table-column prop="base_url" label="Base URL" show-overflow-tooltip />
        <el-table-column label="API Key" width="140">
          <template #default="{ row }"><code>{{ row.api_key_hint }}</code></template>
        </el-table-column>
        <el-table-column prop="model_count" label="模型数" width="90" />
        <el-table-column label="状态" width="90">
          <template #default="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'" size="small">{{ row.enabled ? '启用' : '停用' }}</el-tag></template>
        </el-table-column>
        <el-table-column label="操作" width="260" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="openDetail(row.id)">模型</el-button>
            <el-button size="small" :loading="testingId === row.id" @click="onTest(row.id)">测试</el-button>
            <el-button size="small" @click="openEdit(row)">编辑</el-button>
            <el-button size="small" type="danger" @click="onDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-drawer v-model="formVisible" :title="form.id ? '编辑供应商' : '新建供应商'" size="420px">
      <el-form :model="form" label-width="100px">
        <el-form-item label="名称"><el-input v-model="form.name" :disabled="!!form.id" /></el-form-item>
        <el-form-item label="协议">
          <el-select v-model="form.kind" :disabled="!!form.id" style="width:100%">
            <el-option v-for="k in kinds" :key="k" :label="k" :value="k" />
          </el-select>
        </el-form-item>
        <el-form-item label="Base URL"><el-input v-model="form.base_url" /></el-form-item>
        <el-form-item label="API Key">
          <el-input v-model="form.api_key" type="password" show-password :placeholder="form.id ? '留空则不修改' : '输入 API Key'" />
        </el-form-item>
        <el-form-item label="启用"><el-switch v-model="form.enabled" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="formVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="onSave">保存</el-button>
      </template>
    </el-drawer>

    <el-drawer v-model="detailVisible" title="供应商模型" size="640px">
      <el-table :data="models" size="default">
        <el-table-column prop="name" label="模型名" />
        <el-table-column label="类型" width="110">
          <template #default="{ row }"><el-tag size="small" :type="row.kind === 'llm' ? 'primary' : 'success'">{{ row.kind }}</el-tag></template>
        </el-table-column>
        <el-table-column prop="context_window" label="上下文" width="100" />
        <el-table-column prop="embedding_dim" label="维度" width="90" />
        <el-table-column label="默认" width="80">
          <template #default="{ row }"><el-tag v-if="row.is_default" type="warning" size="small">默认</el-tag></template>
        </el-table-column>
        <el-table-column label="操作" width="120">
          <template #default="{ row }">
            <el-button size="small" type="danger" @click="onDeleteModel(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="add-model">
        <el-input v-model="newModel.name" placeholder="模型名" style="width:160px" />
        <el-select v-model="newModel.kind" style="width:120px"><el-option label="llm" value="llm" /><el-option label="embedding" value="embedding" /></el-select>
        <el-input-number v-model="newModel.embedding_dim" :min="0" placeholder="维度" controls-position="right" style="width:130px" />
        <el-button type="primary" @click="onAddModel">添加</el-button>
      </div>
    </el-drawer>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import {
  listProviders, createProvider, updateProvider, deleteProvider, testProvider,
  getProvider, createProviderModel, deleteProviderModel,
  type ModelProvider, type ProviderModel, type ProviderKind,
} from '@/api/providers'
import { ApiError } from '@/api/errors'

const kinds: ProviderKind[] = ['openai-compatible', 'anthropic', 'gemini', 'ollama']
const loading = ref(false); const saving = ref(false); const testingId = ref<number | null>(null)
const providers = ref<ModelProvider[]>([])
const formVisible = ref(false); const detailVisible = ref(false)
const models = ref<ProviderModel[]>([])
const form = reactive({ id: null as number | null, name: '', kind: 'openai-compatible' as ProviderKind, base_url: '', api_key: '', enabled: true })
const newModel = reactive({ name: '', kind: 'llm' as 'llm' | 'embedding', embedding_dim: 0 })

async function load() {
  loading.value = true
  try { providers.value = (await listProviders()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
function openCreate() {
  Object.assign(form, { id: null, name: '', kind: 'openai-compatible', base_url: '', api_key: '', enabled: true })
  formVisible.value = true
}
function openEdit(row: ModelProvider) {
  Object.assign(form, { id: row.id, name: row.name, kind: row.kind, base_url: row.base_url, api_key: '', enabled: row.enabled })
  formVisible.value = true
}
async function onSave() {
  saving.value = true
  try {
    if (form.id) {
      const patch: Record<string, unknown> = { base_url: form.base_url, enabled: form.enabled }
      if (form.api_key) patch.api_key = form.api_key
      await updateProvider(form.id, patch)
    } else {
      await createProvider({ name: form.name, kind: form.kind, base_url: form.base_url, api_key: form.api_key })
    }
    ElMessage.success('已保存'); formVisible.value = false; await load()
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '保存失败') } finally { saving.value = false }
}
async function onTest(id: number) {
  testingId.value = id
  try { const r = await testProvider(id); r.ok ? ElMessage.success(`连接成功 ${r.latency_ms}ms`) : ElMessage.error(r.error?.message ?? '连接失败') }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '测试失败') } finally { testingId.value = null }
}
async function onDelete(row: ModelProvider) {
  await ElMessageBox.confirm(`删除供应商「${row.name}」?`, '确认', { type: 'warning' }).catch(() => null)
    .then(async (v) => { if (!v) return; try { await deleteProvider(row.id); ElMessage.success('已删除'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '删除失败') } })
}
async function openDetail(id: number) {
  const p = await getProvider(id); models.value = p.models; detailVisible.value = true
}
async function onAddModel() {
  try { await createProviderModel(1, { name: newModel.name, kind: newModel.kind, embedding_dim: newModel.embedding_dim || undefined }); ElMessage.success('已添加'); models.value = (await getProvider(1)).models; newModel.name = '' }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '添加失败') }
}
async function onDeleteModel(m: ProviderModel) {
  try { await deleteProviderModel(m.provider_id, m.id); ElMessage.success('已删除'); models.value = (await getProvider(m.provider_id)).models }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '删除失败') }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.add-model { display: flex; gap: 8px; align-items: center; margin-top: 16px; flex-wrap: wrap; }
</style>
