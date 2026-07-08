<!-- web/src/views/workflows/Canvas.vue -->
<template>
  <PageContainer :title="wf?.name ?? '工作流'">
    <template #actions>
      <el-button @click="router.push('/workflows')">返回</el-button>
      <el-button type="primary" :loading="saving" @click="onSave">保存版本</el-button>
      <el-button type="success" :loading="publishing" @click="onPublish">发布</el-button>
    </template>

    <el-alert type="info" :closable="false" show-icon style="margin-bottom:12px">
      JSON 编辑器模式(CLAUDE.md §7 红线 7 降级预案)。编辑下方 DSL -> 保存版本 -> 发布。
      节点类型:start/end/llm/retrieval/http/if_else/variable_assigner。
    </el-alert>

    <el-card shadow="never" class="card">
      <template #header>
        <div class="dsl-header">
          <span>DSL(JSON)</span>
          <span class="dsl-meta" v-if="wf">版本 v{{ wf.latest_version }}<el-tag v-if="wf.active_version" size="small" type="success" style="margin-left:8px">已发布 v{{ wf.active_version }}</el-tag></span>
        </div>
      </template>
      <el-input v-model="dslText" type="textarea" :rows="20" placeholder='{ "nodes":[...], "edges":[...] }' style="font-family:ui-monospace,monospace" />
      <div class="dsl-actions">
        <el-button @click="onFormat">格式化</el-button>
        <el-button @click="onInsertTemplate">插入模板(开始->LLM->结束)</el-button>
      </div>
    </el-card>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { getWorkflow, saveVersion, publishWorkflowVersion, type WorkflowDetail, type WorkflowDSL } from '@/api/workflows'
import { ApiError } from '@/api/errors'

const route = useRoute(); const router = useRouter()
const id = () => Number(route.params.id)
const wf = ref<WorkflowDetail | null>(null)
const dslText = ref('')
const saving = ref(false); const publishing = ref(false)

const TEMPLATE = JSON.stringify({
  nodes: [
    { id: 'start', type: 'start', data: {} },
    { id: 'llm1', type: 'llm', data: { model_id: 0, prompt: '总结:{{start.input}}' } },
    { id: 'end', type: 'end', data: {} },
  ],
  edges: [
    { source: 'start', target: 'llm1' },
    { source: 'llm1', target: 'end' },
  ],
}, null, 2)

async function load() {
  try {
    wf.value = await getWorkflow(id())
    dslText.value = JSON.stringify(wf.value.dsl ?? { nodes: [], edges: [] }, null, 2)
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') }
}
function parseDSL(): WorkflowDSL | null {
  try { return JSON.parse(dslText.value) as WorkflowDSL }
  catch { ElMessage.error('DSL JSON 格式错误'); return null }
}
async function onSave() {
  const dsl = parseDSL(); if (!dsl) return
  saving.value = true
  try {
    const v = await saveVersion(id(), { dsl })
    ElMessage.success(`已保存 v${v.version}`)
    await load()
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '保存失败') } finally { saving.value = false }
}
async function onPublish() {
  const dsl = parseDSL(); if (!dsl) return
  // 先保存新版本,再发布(确保最新 DSL 已入库)
  saving.value = true
  let version: number
  try {
    const v = await saveVersion(id(), { dsl }); version = v.version
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '保存失败'); saving.value = false; return }
  finally { saving.value = false }
  publishing.value = true
  try {
    await publishWorkflowVersion(id(), version)
    ElMessage.success(`已发布 v${version}`); await load()
  } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '发布失败') } finally { publishing.value = false }
}
function onFormat() {
  const dsl = parseDSL(); if (!dsl) return
  dslText.value = JSON.stringify(dsl, null, 2)
}
function onInsertTemplate() { dslText.value = TEMPLATE }
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.dsl-header { display: flex; justify-content: space-between; align-items: center; }
.dsl-meta { font-size: 13px; color: var(--hf-color-text-secondary); }
.dsl-actions { margin-top: 8px; display: flex; gap: 8px; }
</style>
