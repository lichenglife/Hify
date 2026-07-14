<!-- web/src/views/dashboard/Index.vue -->
<template>
  <PageContainer title="仪表盘">
    <template #actions><el-button :loading="loading" @click="load">刷新</el-button></template>
    <el-row :gutter="12">
      <el-col :span="6"><StatCard title="应用总数" :value="metrics?.apps ?? '-'" :icon="Grid" /></el-col>
      <el-col :span="6"><StatCard title="知识库" :value="metrics?.datasets ?? '-'" :icon="Files" /></el-col>
      <el-col :span="6"><StatCard title="会话总数" :value="metrics?.conversations_total ?? '-'" :icon="ChatDotRound" /></el-col>
      <el-col :span="6"><StatCard title="今日 Token" :value="metrics?.tokens_today ?? '-'" :icon="Connection" /></el-col>
    </el-row>
    <el-card shadow="never" class="card">
      <template #header>最近会话</template>
      <el-table :data="conversations" v-loading="loading" size="default">
        <el-table-column prop="id" label="ID" width="80" />
        <el-table-column prop="title" label="标题">
          <template #default="{ row }">{{ row.title || '未命名会话' }}</template>
        </el-table-column>
        <el-table-column prop="message_count" label="消息数" width="100" />
        <el-table-column label="最后消息" width="180">
          <template #default="{ row }">{{ formatDateTime(row.last_message_at) }}</template>
        </el-table-column>
        <el-table-column label="创建时间" width="180">
          <template #default="{ row }">{{ formatDateTime(row.created_at) }}</template>
        </el-table-column>
      </el-table>
    </el-card>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import PageContainer from '@/components/PageContainer.vue'
import StatCard from '@/components/StatCard.vue'
import { getSystemMetrics, type SystemMetrics } from '@/api/system'
import type { Conversation } from '@/api/conversations'
import { formatDateTime } from '@/utils/format'
import client from '@/api/client'
import { Grid, Files, ChatDotRound, Connection } from '@element-plus/icons-vue'

const loading = ref(false)
const metrics = ref<SystemMetrics | null>(null)
const conversations = ref<Conversation[]>([])

async function load() {
  loading.value = true
  try {
    const [m, c] = await Promise.all([
      getSystemMetrics(),
      client.get<{ items: Conversation[] }>('/conversations/recent'),
    ])
    metrics.value = m
    conversations.value = c.data.items
  } catch { /* 静默,仪表盘可空 */ } finally { loading.value = false }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
</style>
