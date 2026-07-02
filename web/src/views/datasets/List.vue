<!-- web/src/views/datasets/List.vue -->
<template>
  <PageContainer title="知识库">
    <template #actions><el-button type="primary" @click="dialogVisible = true">新建知识库</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="datasets" v-loading="loading" size="default" @row-click="(r: Dataset) => router.push(`/datasets/${r.id}`)">
        <el-table-column prop="name" label="名称" />
        <el-table-column prop="embedding_model" label="Embedding 模型" width="220" />
        <el-table-column prop="embedding_dim" label="维度" width="90" />
        <el-table-column prop="document_count" label="文档数" width="90" />
        <el-table-column label="创建时间" width="180">
          <template #default="{ row }">{{ formatDateTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="100" fixed="right">
          <template #default="{ row }"><el-button size="small" type="danger" @click.stop="onDelete(row)">删除</el-button></template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="新建知识库" width="460px">
      <el-form :model="form" label-width="120px">
        <el-form-item label="名称"><el-input v-model="form.name" /></el-form-item>
        <el-form-item label="描述"><el-input v-model="form.description" type="textarea" /></el-form-item>
        <el-form-item label="Embedding 模型">
          <el-select v-model="form.embedding_model" style="width:100%">
            <el-option label="text-embedding-3-small (1536)" value="text-embedding-3-small" />
            <el-option label="text-embedding-3-large (3072)" value="text-embedding-3-large" />
          </el-select>
        </el-form-item>
        <el-form-item label="维度"><el-input-number v-model="form.embedding_dim" :min="1" controls-position="right" :disabled="true" /></el-form-item>
        <el-alert type="warning" :closable="false" show-icon>embedding 模型与维度创建后不可修改,切换需重建知识库。</el-alert>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="onCreate">创建</el-button>
      </template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listDatasets, createDataset, deleteDataset, type Dataset } from '@/api/datasets'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const router = useRouter()
const loading = ref(false); const saving = ref(false); const dialogVisible = ref(false)
const datasets = ref<Dataset[]>([])
const form = reactive({ name: '', description: '', embedding_model: 'text-embedding-3-small', embedding_dim: 1536 })
const dimMap: Record<string, number> = { 'text-embedding-3-small': 1536, 'text-embedding-3-large': 3072 }
watch(() => form.embedding_model, (v) => { form.embedding_dim = dimMap[v] ?? 1536 })

async function load() {
  loading.value = true
  try { datasets.value = (await listDatasets()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function onCreate() {
  saving.value = true
  try { await createDataset({ name: form.name, description: form.description, embedding_model: form.embedding_model, embedding_dim: form.embedding_dim }); ElMessage.success('已创建'); dialogVisible.value = false; await load() }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '创建失败') } finally { saving.value = false }
}
async function onDelete(row: Dataset) {
  const v = await ElMessageBox.confirm(`删除知识库「${row.name}」?`, '确认', { type: 'warning' }).catch(() => null)
  if (!v) return
  try { await deleteDataset(row.id); ElMessage.success('已删除'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '删除失败') }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); cursor: pointer; }
</style>
