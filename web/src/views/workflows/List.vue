<template>
  <PageContainer title="工作流">
    <template #actions><el-button type="primary" @click="ElMessage.info('画布编辑器开发中(红线7降级预案)')">新建工作流</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="workflows" v-loading="loading" size="default">
        <el-table-column prop="name" label="名称" />
        <el-table-column prop="description" label="描述" />
        <el-table-column prop="latest_version" label="最新版本" width="100" />
        <el-table-column label="活跃版本" width="100"><template #default="{ row }">{{ row.active_version ?? '-' }}</template></el-table-column>
        <el-table-column label="创建时间" width="180"><template #default="{ row }">{{ formatDateTime(row.created_at) }}</template></el-table-column>
        <el-table-column label="操作" width="140" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="router.push(`/workflows/${row.id}/canvas`)">打开画布</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { listWorkflows, type Workflow } from '@/api/workflows'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const router = useRouter()
const loading = ref(false); const workflows = ref<Workflow[]>([])
async function load() {
  loading.value = true
  try { workflows.value = (await listWorkflows()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
</style>
