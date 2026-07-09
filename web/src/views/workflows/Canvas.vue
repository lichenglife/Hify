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

    <el-card shadow="never" class="card">
      <template #header><span>运行调试</span></template>
      <el-alert type="warning" :closable="false" show-icon style="margin-bottom:12px" v-if="!wf?.active_version">
        未发布版本,请先保存并发布后再运行(运行用 active 版本)。
      </el-alert>
      <el-form label-width="80px" style="max-width:560px">
        <el-form-item label="输入">
          <el-input v-model="runInput" type="textarea" :rows="3" placeholder='运行 inputs,如 {"input":"我想去云南"}' />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="running" :disabled="!wf?.active_version" @click="onRun">运行</el-button>
          <el-button :disabled="!running" @click="onStopRun">停止</el-button>
        </el-form-item>
      </el-form>
      <div class="run-events">
        <div v-for="(ev, i) in runEvents" :key="i" class="run-event" :class="ev.type">
          <span class="ev-type">{{ ev.type }}</span>
          <span class="ev-detail" v-if="ev.node_id">节点 {{ ev.node_id }}</span>
          <span class="ev-detail" v-if="ev.status">状态 {{ ev.status }}</span>
          <pre v-if="ev.content" class="ev-content">{{ ev.content }}</pre>
          <span class="ev-detail" v-if="ev.message">{{ ev.message }}</span>
        </div>
        <el-empty v-if="!runEvents.length && !running" description="点击运行查看执行过程" :image-size="50" />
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
import { streamPostRaw } from '@/api/sse'
import { ApiError } from '@/api/errors'

const route = useRoute(); const router = useRouter()
const id = () => Number(route.params.id)
const wf = ref<WorkflowDetail | null>(null)
const dslText = ref('')
const saving = ref(false); const publishing = ref(false)
const runInput = ref('{\n  "input": "我想去云南,有什么推荐?"\n}')
const runEvents = ref<{ type: string; node_id?: string; status?: string; content?: string; message?: string }[]>([])
const running = ref(false)
let runCtrl: AbortController | null = null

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

// 运行调试:解析 inputs JSON -> SSE 流式看执行事件
function onRun() {
  if (running.value) return
  let inputs: Record<string, unknown> = {}
  try { inputs = runInput.value.trim() ? JSON.parse(runInput.value) : {} }
  catch { ElMessage.error('输入 JSON 格式错误'); return }
  runEvents.value = []
  running.value = true
  runCtrl = streamPostRaw(`/workflows/${id()}/runs/stream`, { inputs }, {
    onEvent: (event, data) => {
      const ev: { type: string; node_id?: string; status?: string; content?: string; message?: string } = { type: event }
      if (data.node_id) ev.node_id = data.node_id as string
      if (data.status) ev.status = data.status as string
      if (data.message) ev.message = data.message as string
      // step_end 的 outputs.content(llm 节点)展示
      if (event === 'step_end' && data.outputs) {
        const outs = data.outputs as Record<string, unknown>
        if (outs.content) ev.content = String(outs.content)
      }
      runEvents.value.push(ev)
      if (event === 'done' || event === 'error') running.value = false
    },
    onError: (err) => { running.value = false; ElMessage.error(err.message) },
  })
}
function onStopRun() {
  if (runCtrl) { runCtrl.abort(); runCtrl = null }
  running.value = false
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
.dsl-header { display: flex; justify-content: space-between; align-items: center; }
.dsl-meta { font-size: 13px; color: var(--hf-color-text-secondary); }
.dsl-actions { margin-top: 8px; display: flex; gap: 8px; }
.run-events { margin-top: 12px; max-height: 500px; overflow: auto; }
.run-event { border-left: 3px solid var(--hf-border-default); padding: 6px 10px; margin-bottom: 6px; font-size: 13px; }
.run-event.step_start { border-left-color: var(--hf-color-primary); }
.run-event.step_end { border-left-color: var(--el-color-success); }
.run-event.done { border-left-color: var(--el-color-success); background: var(--el-color-success-light-9); }
.run-event.error { border-left-color: var(--el-color-danger); background: var(--el-color-danger-light-9); }
.ev-type { font-weight: 600; margin-right: 8px; }
.ev-detail { color: var(--hf-color-text-secondary); margin-right: 8px; }
.ev-content { margin-top: 6px; white-space: pre-wrap; word-break: break-word; background: var(--hf-bg-hover); padding: 8px; border-radius: 4px; max-height: 200px; overflow: auto; }
</style>
