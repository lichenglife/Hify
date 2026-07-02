<!-- web/src/views/logs/Index.vue -->
<template>
  <PageContainer title="会话日志">
    <template #actions><el-button :loading="loading" @click="load">刷新</el-button></template>
    <el-card shadow="never" class="card">
      <div class="filter">
        <el-select v-model="filter.app_id" placeholder="应用" clearable style="width:180px"><el-option v-for="a in apps" :key="a.id" :label="a.name" :value="a.id" /></el-select>
        <el-select v-model="filter.user_id" placeholder="用户" clearable style="width:160px"><el-option v-for="u in users" :key="u.id" :label="u.username" :value="u.id" /></el-select>
        <el-date-picker v-model="filter.range" type="datetimerange" range-separator="至" start-placeholder="开始" end-placeholder="结束" />
        <el-button type="primary" @click="load">查询</el-button>
      </div>
      <el-table :data="logs" v-loading="loading" size="default">
        <el-table-column label="时间" width="180"><template #default="{ row }">{{ formatDateTime(row.created_at) }}</template></el-table-column>
        <el-table-column label="应用" width="140"><template #default="{ row }">{{ appName(row.app_id) }}</template></el-table-column>
        <el-table-column label="用户" width="120"><template #default="{ row }">{{ userName(row.user_id) }}</template></el-table-column>
        <el-table-column label="角色" width="90"><template #default="{ row }">{{ row.role }}</template></el-table-column>
        <el-table-column label="内容" show-overflow-tooltip><template #default="{ row }">{{ row.content || '(空)' }}</template></el-table-column>
        <el-table-column label="Token" width="100"><template #default="{ row }">{{ row.tokens ? `${row.tokens.prompt}/${row.tokens.completion}` : '-' }}</template></el-table-column>
        <el-table-column label="耗时" width="90"><template #default="{ row }">{{ row.latency_ms ? `${row.latency_ms}ms` : '-' }}</template></el-table-column>
        <el-table-column label="状态" width="110"><template #default="{ row }"><el-tag v-if="row.error_code" type="danger" size="small">{{ row.error_code }}</el-tag><el-tag v-else type="success" size="small">ok</el-tag></template></el-table-column>
        <el-table-column label="操作" width="80" fixed="right"><template #default="{ row }"><el-button size="small" @click="openDetail(row)">详情</el-button></template></el-table-column>
      </el-table>
    </el-card>

    <el-drawer v-model="detailVisible" title="消息详情" size="480px">
      <el-descriptions v-if="current" :column="1" border>
        <el-descriptions-item label="ID">{{ current.id }}</el-descriptions-item>
        <el-descriptions-item label="角色">{{ current.role }}</el-descriptions-item>
        <el-descriptions-item label="内容">{{ current.content }}</el-descriptions-item>
        <el-descriptions-item label="Token">{{ current.tokens ? JSON.stringify(current.tokens) : '-' }}</el-descriptions-item>
        <el-descriptions-item label="耗时">{{ current.latency_ms }}ms</el-descriptions-item>
        <el-descriptions-item label="成本">{{ current.cost ?? '-' }}</el-descriptions-item>
        <el-descriptions-item label="错误">{{ current.error_code ?? '-' }}</el-descriptions-item>
      </el-descriptions>
    </el-drawer>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listApps, type App } from '@/api/apps'
import { listUsers, type User } from '@/api/users'
import client from '@/api/client'
import type { KeysetResp, Message } from '@/api/conversations'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const loading = ref(false); const detailVisible = ref(false)
const logs = ref<Message[]>([]); const current = ref<Message | null>(null)
const apps = ref<App[]>([]); const users = ref<User[]>([])
const filter = reactive({ app_id: null as number | null, user_id: null as number | null, range: null as [Date, Date] | null })
function appName(id: number) { return apps.value.find((a) => a.id === id)?.name ?? id }
function userName(id: number) { return users.value.find((u) => u.id === id)?.username ?? id }
async function load() {
  loading.value = true
  try {
    const resp = await client.get<KeysetResp<Message>>('/messages', { params: { limit: 50 } })
    logs.value = resp.data.items
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
function openDetail(row: Message) { current.value = row; detailVisible.value = true }
onMounted(async () => { apps.value = (await listApps()).items; users.value = (await listUsers()).items; await load() })
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.filter { display: flex; gap: 8px; margin-bottom: 12px; flex-wrap: wrap; }
</style>
