<template>
  <div class="home-page">
    <el-card>
      <template #header>
        <div class="header">
          <h1>Hify</h1>
          <div class="header-right">
            <el-tag v-if="auth.user" type="info">
              {{ auth.user.username }} ({{ auth.user.role }})
            </el-tag>
            <el-button text type="primary" @click="onLogout">退出</el-button>
          </div>
        </div>
      </template>

      <p class="api-base">API base: <code>{{ apiBase }}</code></p>

      <el-descriptions
        v-if="health"
        :column="1"
        border
        size="default"
      >
        <el-descriptions-item label="service">{{ health.service }}</el-descriptions-item>
        <el-descriptions-item label="status">{{ health.status }}</el-descriptions-item>
        <el-descriptions-item label="db">
          <el-tag :type="badge(health.db)">{{ health.db }}</el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="redis">
          <el-tag :type="badge(health.redis)">{{ health.redis }}</el-tag>
        </el-descriptions-item>
      </el-descriptions>

      <el-alert
        v-if="error"
        type="error"
        :title="error"
        show-icon
        :closable="false"
      />

      <el-button
        type="primary"
        :loading="loading"
        style="margin-top: 16px"
        @click="fetchHealth"
      >
        刷新
      </el-button>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import client from '../../api/client'
import { useAuthStore } from '../../stores/auth'

interface Health {
  service: string
  status: string
  db: string
  redis: string
}

const apiBase = import.meta.env.VITE_API_BASE_URL || '/api'
const auth = useAuthStore()
const router = useRouter()

const health = ref<Health | null>(null)
const error = ref<string | null>(null)
const loading = ref(false)

function badge(state: string): 'success' | 'danger' | 'info' {
  if (state === 'ok') return 'success'
  if (state === 'error') return 'danger'
  return 'info'
}

async function fetchHealth() {
  loading.value = true
  error.value = null
  try {
    const resp = await client.get<Health>('/health')
    health.value = resp.data
  } catch (err) {
    health.value = null
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    loading.value = false
  }
}

function onLogout() {
  auth.clear()
  router.replace({ name: 'login' })
}

onMounted(fetchHealth)
</script>

<style scoped>
.home-page {
  max-width: 720px;
  margin: 64px auto;
  padding: 0 16px;
}
.header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.header h1 { margin: 0; }
.header-right { display: flex; gap: 12px; align-items: center; }
.api-base { color: var(--hf-color-text-secondary); margin-top: 0; }
</style>