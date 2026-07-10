<!-- web/src/views/datasets/Detail.vue -->
<template>
  <PageContainer :title="detail?.name ?? '知识库详情'">
    <template #actions><el-button @click="router.push('/datasets')">返回</el-button></template>
    <el-descriptions :column="3" border size="small" class="card">
      <el-descriptions-item label="Embedding 模型">{{ detail?.embedding_model }}</el-descriptions-item>
      <el-descriptions-item label="维度">{{ detail?.embedding_dim }}</el-descriptions-item>
      <el-descriptions-item label="文档数">{{ detail?.document_count ?? 0 }}</el-descriptions-item>
    </el-descriptions>

    <el-card shadow="never" class="card">
      <template #header>
        <div class="doc-header">
          <span>文档</span>
          <el-upload :show-file-list="false" :before-upload="onUpload" accept=".md,.txt,.pdf,.docx,.pptx,.html">
            <el-button type="primary" :loading="uploading">上传 Markdown/TXT</el-button>
          </el-upload>
        </div>
      </template>
      <el-table :data="documents" v-loading="loading" size="default">
        <el-table-column prop="filename" label="文件名" />
        <el-table-column label="大小" width="110"><template #default="{ row }">{{ formatBytes(row.size_bytes) }}</template></el-table-column>
        <el-table-column label="状态" width="160">
          <template #default="{ row }">
            <el-tag :type="docTagType(row.status)" size="small">{{ row.status }}</el-tag>
            <span v-if="row.error_msg" class="err">{{ row.error_msg }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="chunk_count" label="分段" width="90" />
        <el-table-column label="操作" width="100" fixed="right">
          <template #default="{ row }">
            <el-button size="small" type="danger" @click="onDeleteDoc(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card shadow="never" class="card">
      <template #header><span>检索调试</span></template>
      <div class="retrieve-bar">
        <el-input v-model="retrieveQuery" placeholder="输入查询,查看命中 chunk(top 5)" @keydown.enter="onRetrieve" style="flex:1" />
        <el-button type="primary" :loading="retrieving" @click="onRetrieve">检索</el-button>
      </div>
      <el-empty v-if="!retrieving && !retrieveHits.length" description="输入查询后展示命中分段" :image-size="60" />
      <div v-for="(h, i) in retrieveHits" :key="i" class="hit">
        <div class="hit-meta">
          <el-tag size="small" type="info">{{ i + 1 }}</el-tag>
          <span class="hit-file">{{ h.filename }}</span>
          <span class="hit-score">距离 {{ h.score.toFixed(4) }}</span>
        </div>
        <div class="hit-content">{{ h.content }}</div>
      </div>
    </el-card>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, ref, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { getDataset, listDocuments, uploadDocument, deleteDocument, retrievalTest, type Dataset, type Document, type DocumentStatus, type RetrievalHit } from '@/api/datasets'
import { ApiError } from '@/api/errors'
import { formatBytes } from '@/utils/format'

const route = useRoute(); const router = useRouter()
const id = computed(() => Number(route.params.id))
const loading = ref(false); const uploading = ref(false)
const detail = ref<Dataset | null>(null)
const documents = ref<Document[]>([])
const retrieveQuery = ref(''); const retrieveHits = ref<RetrievalHit[]>([]); const retrieving = ref(false)

function docTagType(s: DocumentStatus): 'success' | 'danger' | 'info' | 'warning' {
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
async function onDeleteDoc(row: Document) {
  const v = await ElMessageBox.confirm(`删除文档「${row.filename}」?`, '确认', { type: 'warning' }).catch(() => null)
  if (!v) return
  try { await deleteDocument(id.value, row.id); ElMessage.success('已删除'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
async function onRetrieve() {
  if (!retrieveQuery.value.trim() || retrieving.value) return
  retrieving.value = true; retrieveHits.value = []
  try { retrieveHits.value = await retrievalTest(id.value, retrieveQuery.value) }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '检索失败') }
  finally { retrieving.value = false }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); margin-bottom: var(--hf-gap-section); }
.doc-header { display: flex; justify-content: space-between; align-items: center; }
.err { color: var(--hf-color-danger); margin-left: 8px; font-size: 12px; }
.retrieve-bar { display: flex; gap: 8px; margin-bottom: 12px; }
.hit { border: 1px solid var(--hf-border-default); border-radius: var(--hf-radius-sm); padding: 10px 12px; margin-bottom: 8px; }
.hit-meta { display: flex; align-items: center; gap: 8px; margin-bottom: 6px; font-size: 12px; color: var(--hf-color-text-secondary); }
.hit-file { font-weight: 600; color: var(--hf-color-text-primary); }
.hit-score { margin-left: auto; }
.hit-content { white-space: pre-wrap; word-break: break-word; font-size: 13px; line-height: 1.5; max-height: 120px; overflow: auto; }
</style>
