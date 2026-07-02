<template>
  <PageContainer title="工作流画布">
    <template #actions><el-button @click="router.push('/workflows')">返回列表</el-button></template>
    <el-result icon="info" title="画布编辑器开发中" sub-title="按 CLAUDE.md §7 红线 7:Workflow 画布 6 周里程碑内需跑通「开始→LLM→结束」最小闭环;逾期降级为 JSON/YAML 编辑器 + 节点列表 UI。">
      <template #extra>
        <el-button type="primary" @click="showJson = !showJson">{{ showJson ? '收起' : '查看' }} DSL(JSON)</el-button>
      </template>
    </el-result>
    <el-card v-if="showJson" shadow="never" class="card">
      <pre class="dsl">{{ dslText }}</pre>
    </el-card>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, ref, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { getWorkflow, type WorkflowDetail } from '@/api/workflows'
import { ApiError } from '@/api/errors'

const route = useRoute(); const router = useRouter()
const showJson = ref(false); const wf = ref<WorkflowDetail | null>(null)
const dslText = computed(() => wf.value ? JSON.stringify(wf.value.dsl, null, 2) : '')
async function load() {
  try { wf.value = await getWorkflow(Number(route.params.id)) } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.dsl { background: var(--hf-bg-hover); border-radius: var(--hf-radius-md); padding: 12px; overflow: auto; font-family: ui-monospace, monospace; }
</style>
