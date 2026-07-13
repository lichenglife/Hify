<!-- web/src/views/logs/Index.vue -->
<template>
  <PageContainer title="会话日志">
    <template #actions><el-button :loading="loading" @click="load">刷新</el-button></template>
    <el-card shadow="never" class="card">
      <div class="filter">
        <el-select v-model="filter.app_id" placeholder="应用(全部)" clearable style="width:200px" @change="load">
          <el-option v-for="a in apps" :key="a.id" :label="a.name" :value="a.id" />
        </el-select>
        <el-button type="primary" @click="load">查询</el-button>
      </div>
      <el-table :data="logs" v-loading="loading" size="default">
        <el-table-column label="时间" width="180"><template #default="{ row }">{{ formatDateTime(row.created_at) }}</template></el-table-column>
        <el-table-column label="应用" width="160"><template #default="{ row }">{{ appName(row.app_id) }}</template></el-table-column>
        <el-table-column label="角色" width="90"><template #default="{ row }"><el-tag size="small" :type="row.role === 'user' ? 'info' : 'primary'">{{ row.role }}</el-tag></template></el-table-column>
        <el-table-column label="内容" show-overflow-tooltip><template #default="{ row }">{{ row.content || '(空)' }}</template></el-table-column>
        <el-table-column label="Token" width="110"><template #default="{ row }">{{ row.tokens ? `${row.tokens.prompt}/${row.tokens.completion}` : '-' }}</template></el-table-column>
        <el-table-column label="耗时" width="90"><template #default="{ row }">{{ row.latency_ms ? `${row.latency_ms}ms` : '-' }}</template></el-table-column>
        <el-table-column label="状态" width="120"><template #default="{ row }"><el-tag v-if="row.error_code" type="danger" size="small">{{ row.error_code }}</el-tag><el-tag v-else type="success" size="small">ok</el-tag></template></el-table-column>
        <el-table-column label="操作" width="80" fixed="right"><template #default="{ row }"><el-button size="small" @click="openDetail(row)">详情</el-button></template></el-table-column>
      </el-table>
      <div class="pagination" v-if="hasMore">
        <el-button :loading="loading" @click="loadMore">加载更多</el-button>
      </div>
    </el-card>

    <el-drawer v-model="detailVisible" title="消息详情" size="480px">
      <el-descriptions v-if="current" :column="1" border>
        <el-descriptions-item label="ID">{{ current.id }}</el-descriptions-item>
        <el-descriptions-item label="会话">{{ current.conversation_id }}</el-descriptions-item>
        <el-descriptions-item label="应用">{{ appName(current.app_id) }}</el-descriptions-item>
        <el-descriptions-item label="角色">{{ current.role }}</el-descriptions-item>
        <el-descriptions-item label="内容"><pre class="detail-content">{{ current.content }}</pre></el-descriptions-item>
        <el-descriptions-item label="Token">{{ current.tokens ? `${current.tokens.prompt} / ${current.tokens.completion}` : '-' }}</el-descriptions-item>
        <el-descriptions-item label="耗时">{{ current.latency_ms }}ms</el-descriptions-item>
        <el-descriptions-item label="错误">{{ current.error_code ?? '-' }}</el-descriptions-item>
        <el-descriptions-item label="时间">{{ formatDateTime(current.created_at) }}</el-descriptions-item>
      </el-descriptions>
    </el-drawer>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listApps, type App } from '@/api/apps'
import { listLogs, type LogEntry } from '@/api/logs'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const loading = ref(false); const detailVisible = ref(false)
const logs = ref<LogEntry[]>([]); const current = ref<LogEntry | null>(null)
const apps = ref<App[]>([])
const hasMore = ref(false); let cursor = ''
const filter = reactive({ app_id: null as number | null })

function appName(id: number) { return apps.value.find((a) => a.id === id)?.name ?? id }

async function load() {
  loading.value = true; cursor = ''; logs.value = []
  try {
    const r = await listLogs({ app_id: filter.app_id ?? undefined, limit: 50 })
    logs.value = r.items; hasMore.value = r.has_more; cursor = r.next_cursor ?? ''
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function loadMore() {
  if (!cursor) return
  loading.value = true
  try {
    const r = await listLogs({ app_id: filter.app_id ?? undefined, limit: 50, cursor })
    logs.value.push(...r.items); hasMore.value = r.has_more; cursor = r.next_cursor ?? ''
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
function openDetail(row: LogEntry) { current.value = row; detailVisible.value = true }
onMounted(async () => {
  try { apps.value = (await listApps()).items } catch { /* ignore */ }
  await load()
})
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.filter { display: flex; gap: 8px; margin-bottom: 12px; }
.pagination { margin-top: 12px; text-align: center; }
.detail-content { white-space: pre-wrap; word-break: break-word; margin: 0; max-height: 300px; overflow: auto; }
</style>
