<!-- web/src/views/datasets/List.vue -->
<template>
  <PageContainer title="知识库">
    <template #actions><el-button type="primary" @click="openCreate">新建知识库</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="datasets" v-loading="loading" size="default" @row-click="(r: Dataset) => router.push(`/datasets/${r.id}`)">
        <el-table-column prop="name" label="名称" />
        <el-table-column prop="embedding_model" label="Embedding 模型" width="240" />
        <el-table-column prop="embedding_dim" label="维度" width="90" />
        <el-table-column prop="document_count" label="文档数" width="90" />
        <el-table-column label="创建时间" width="180">
          <template #default="{ row }">{{ formatDateTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="140" fixed="right">
          <template #default="{ row }">
            <el-button size="small" :disabled="!canManage(row)" @click.stop="openEdit(row)">编辑</el-button>
            <el-button size="small" type="danger" :disabled="!canManage(row)" @click.stop="onDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="新建知识库" width="460px">
      <el-form ref="formRef" :model="form" :rules="formRules" label-width="120px">
        <el-form-item label="名称" prop="name"><el-input v-model="form.name" placeholder="3-64 字符" /></el-form-item>
        <el-form-item label="描述"><el-input v-model="form.description" type="textarea" /></el-form-item>
        <el-form-item label="Embedding 模型">
          <el-select v-model="form.embedding_model_id" style="width:100%" :loading="loadingModels" placeholder="选择已配置的 embedding 模型">
            <el-option v-for="m in embeddingModels" :key="m.id" :label="m.label" :value="m.id" />
          </el-select>
        </el-form-item>
        <el-alert v-if="!embeddingModels.length && !loadingModels" type="warning" :closable="false" show-icon>
          暂无可用 embedding 模型,请先在「模型配置」页添加 capability=embedding 的模型。
        </el-alert>
        <el-alert type="warning" :closable="false" show-icon>embedding 模型与维度创建后不可修改,切换需重建知识库。</el-alert>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" :disabled="!form.embedding_model_id" @click="onCreate">创建</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="editVisible" title="编辑知识库" width="460px">
      <el-form :model="editForm" label-width="120px">
        <el-form-item label="名称"><el-input v-model="editForm.name" /></el-form-item>
        <el-form-item label="描述"><el-input v-model="editForm.description" type="textarea" /></el-form-item>
        <el-alert type="info" :closable="false" show-icon>Embedding 模型与维度不可修改(§3.5)。</el-alert>
      </el-form>
      <template #footer>
        <el-button @click="editVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="onEditSave">保存</el-button>
      </template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox, type FormInstance, type FormRules } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listDatasets, createDataset, deleteDataset, updateDataset, type Dataset } from '@/api/datasets'
import { listProviders, getProvider } from '@/api/providers'
import { ApiError } from '@/api/errors'
import { useAuthStore } from '@/stores/auth'
import { formatDateTime } from '@/utils/format'

const router = useRouter()
const auth = useAuthStore()
const loading = ref(false); const saving = ref(false); const dialogVisible = ref(false)
const datasets = ref<Dataset[]>([])
const embeddingModels = ref<{ id: number; label: string }[]>([])
const loadingModels = ref(false)
const form = reactive({ name: '', description: '', embedding_model_id: 0 as number | 0 })
const formRef = ref<FormInstance | null>(null)
const formRules: FormRules = {
  name: [
    { required: true, message: '请输入名称', trigger: 'blur' },
    { min: 3, max: 64, message: '长度 3-64 字符', trigger: 'blur' },
  ],
}
const editVisible = ref(false)
const editForm = reactive({ id: 0, name: '', description: '' })

// MVP-RAG-001:所有人可读,仅 owner 或 admin 可编辑/删除
function canManage(row: Dataset): boolean {
  return auth.isAdmin || row.owner_id === auth.user?.id
}

async function load() {
  loading.value = true
  try { datasets.value = (await listDatasets()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function loadEmbeddingModels() {
  loadingModels.value = true
  try {
    const providers = await listProviders()
    const opts: { id: number; label: string }[] = []
    for (const p of providers) {
      const detail = await getProvider(p.id)
      for (const m of detail.models) {
        if (m.capability === 'embedding' && m.enabled) {
          opts.push({ id: m.id, label: `${p.name} / ${m.model_name} (${m.embedding_dim ?? '?'})` })
        }
      }
    }
    embeddingModels.value = opts
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载模型失败') } finally { loadingModels.value = false }
}
function openCreate() {
  form.name = ''; form.description = ''; form.embedding_model_id = 0
  dialogVisible.value = true
  if (!embeddingModels.value.length) void loadEmbeddingModels()
}
async function onCreate() {
  if (!form.embedding_model_id) return
  if (!formRef.value) return
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) return
  saving.value = true
  try {
    await createDataset({ name: form.name, description: form.description, embedding_model_id: form.embedding_model_id })
    ElMessage.success('已创建'); dialogVisible.value = false; await load()
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '创建失败') } finally { saving.value = false }
}
async function onDelete(row: Dataset) {
  const v = await ElMessageBox.confirm(`删除知识库「${row.name}」?连带删除其文档与向量。`, '确认', { type: 'warning' }).catch(() => null)
  if (!v) return
  try { await deleteDataset(row.id); ElMessage.success('已删除'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '删除失败') }
}
function openEdit(row: Dataset) {
  Object.assign(editForm, { id: row.id, name: row.name, description: row.description })
  editVisible.value = true
}
async function onEditSave() {
  saving.value = true
  try { await updateDataset(editForm.id, { name: editForm.name, description: editForm.description }); ElMessage.success('已保存'); editVisible.value = false; await load() }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '保存失败') } finally { saving.value = false }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); cursor: pointer; }
</style>
