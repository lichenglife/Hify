<!-- web/src/views/datasets/Detail.vue -->
<template>
  <PageContainer :title="detail?.name ?? '知识库详情'">
    <template #actions><el-button @click="router.push('/datasets')">返回</el-button></template>
    <el-descriptions :column="3" border size="small" class="card">
      <el-descriptions-item label="Embedding 模型">{{ detail?.embedding_model }}</el-descriptions-item>
      <el-descriptions-item label="维度">{{ detail?.embedding_dim }}</el-descriptions-item>
      <el-descriptions-item label="文档数">{{ detail?.document_count }}</el-descriptions-item>
      <el-descriptions-item label="分段数">{{ detail?.chunk_count }}</el-descriptions-item>
      <el-descriptions-item label="总大小">{{ formatBytes(detail?.size_bytes) }}</el-descriptions-item>
    </el-descriptions>

    <el-card shadow="never" class="card">
      <template #header>
        <div class="doc-header">
          <span>文档</span>
          <el-upload :show-file-list="false" :before-upload="onUpload" accept=".md,.txt">
            <el-button type="primary" :loading="uploading">上传 Markdown/TXT</el-button>
          </el-upload>
        </div>
      </template>
      <el-table :data="documents" v-loading="loading" size="default">
        <el-table-column prop="filename" label="文件名" />
        <el-table-column label="大小" width="110"><template #default="{ row }">{{ formatBytes(row.size_bytes) }}</template></el-table-column>
        <el-table-column label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="docTagType(row.status)" size="small">{{ row.status }}</el-tag>
            <span v-if="row.error_message" class="err">{{ row.error_message }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="chunk_count" label="分段" width="90" />
        <el-table-column label="操作" width="160" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="onReindex(row)">重建</el-button>
            <el-button size="small" type="danger" @click="onDeleteDoc(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card shadow="never" class="card">
      <template #header>检索调试</template>
      <div class="retrieval">
        <el-input v-model="query" placeholder="输入查询" @keyup.enter="onRetrieve" style="width:360px" />
        <el-button type="primary" :loading="retrieving" @click="onRetrieve">检索</el-button>
      </div>
      <el-table :data="hits" size="default" v-if="hits.length">
        <el-table-column prop="content" label="内容" show-overflow-tooltip />
        <el-table-column prop="score" label="分数" width="120" />
        <el-table-column prop="document_id" label="文档 ID" width="100" />
      </el-table>
    </el-card>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, ref, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { getDataset, listDocuments, uploadDocument, deleteDocument, reindexDocument, retrievalTest, type DatasetDetail, type Document, type RetrievalHit } from '@/api/datasets'
import { ApiError } from '@/api/errors'
import { formatBytes } from '@/utils/format'

const route = useRoute(); const router = useRouter()
const id = computed(() => Number(route.params.id))
const loading = ref(false); const uploading = ref(false); const retrieving = ref(false)
const detail = ref<DatasetDetail | null>(null)
const documents = ref<Document[]>([])
const query = ref(''); const hits = ref<RetrievalHit[]>([])

function docTagType(s: string): 'success' | 'danger' | 'info' | 'warning' {
  if (s === 'indexed') return 'success'; if (s === 'failed') return 'danger'; if (s === 'pending') return 'info'; return 'warning'
}
async function load() {
  loading.value = true
  try { detail.value = await getDataset(id.value); documents.value = (await listDocuments(id.value)).items }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function onUpload(file: File) {
  uploading.value = true
  try { await uploadDocument(id.value, file); ElMessage.success('已上传'); await load() }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '上传失败') } finally { uploading.value = false }
  return false
}
async function onReindex(row: Document) {
  try { await reindexDocument(id.value, row.id); ElMessage.success('已触发重建'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
async function onDeleteDoc(row: Document) {
  const v = await ElMessageBox.confirm(`删除文档「${row.filename}」?`, '确认', { type: 'warning' }).catch(() => null)
  if (!v) return
  try { await deleteDocument(id.value, row.id); ElMessage.success('已删除'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
async function onRetrieve() {
  retrieving.value = true
  try { hits.value = (await retrievalTest(id.value, { query: query.value, top_k: 5 })).hits }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '检索失败') } finally { retrieving.value = false }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); margin-bottom: var(--hf-gap-section); }
.doc-header { display: flex; justify-content: space-between; align-items: center; }
.retrieval { display: flex; gap: 8px; margin-bottom: 12px; }
.err { color: var(--hf-color-danger); margin-left: 8px; font-size: 12px; }
</style>
