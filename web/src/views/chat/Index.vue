<template>
  <div class="chat-page">
    <div class="col-left">
      <div class="col-header"><span>会话</span><el-button size="small" type="primary" @click="onNewConv">新建</el-button></div>
      <el-select v-model="selectedAppId" placeholder="选择应用" size="small" style="width:100%;margin-bottom:8px" @change="loadConvs">
        <el-option v-for="a in apps" :key="a.id" :label="a.name" :value="a.id" />
      </el-select>
      <div class="conv-list">
        <div v-for="c in conversations" :key="c.id" class="conv-item" :class="{ active: c.id === currentConvId }" @click="onSelectConv(c.id)">
          <div class="conv-title">{{ c.title || '未命名会话' }}</div>
          <div class="conv-meta">{{ formatDateTime(c.last_message_at) }}</div>
        </div>
      </div>
    </div>

    <div class="col-center">
      <div class="msg-list" ref="msgList">
        <div v-for="m in currentMessages" :key="m.id" class="msg" :class="m.role">
          <div class="msg-role">{{ m.role }}</div>
          <MarkdownView v-if="m.role === 'assistant'" :content="m.content" />
          <div v-else class="msg-text">{{ m.content }}</div>
        </div>
        <div v-if="streaming" class="msg assistant"><div class="msg-role">assistant</div><MarkdownView :content="pendingText || '…'" /></div>
      </div>
      <div class="input-bar">
        <el-input v-model="input" type="textarea" :rows="2" placeholder="输入消息,Ctrl+Enter 发送" @keydown.ctrl.enter="onSend" resize="none" />
        <el-button type="primary" :loading="streaming" @click="onSend">发送</el-button>
        <el-button :disabled="!streaming" @click="stop">停止</el-button>
      </div>
    </div>

    <div class="col-right">
      <div class="col-header"><span>知识库</span></div>
      <el-select v-model="selectedDatasetIds" multiple filterable placeholder="选择知识库(RAG)" style="width:100%">
        <el-option v-for="d in datasets" :key="d.id" :label="d.name" :value="d.id" />
      </el-select>
      <el-alert type="info" :closable="false" show-icon style="margin-top:12px">选择知识库后,消息将先检索相关片段拼入 Prompt。</el-alert>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref, nextTick } from 'vue'
import { ElMessage } from 'element-plus'
import MarkdownView from '@/components/MarkdownView.vue'
import { listApps, type App } from '@/api/apps'
import { listConversations, createConversation, listMessages, type Conversation, type Message } from '@/api/conversations'
import { listDatasets, type Dataset } from '@/api/datasets'
import { useStreamChat } from '@/composables/useStreamChat'
import { formatDateTime } from '@/utils/format'

const { streaming, send, stop } = useStreamChat()
const apps = ref<App[]>([]); const datasets = ref<Dataset[]>([])
const conversations = ref<Conversation[]>([]); const currentMessages = ref<Message[]>([])
const selectedAppId = ref<number | null>(null); const currentConvId = ref<number | null>(null)
const selectedDatasetIds = ref<number[]>([])
const input = ref(''); const pendingText = ref(''); const msgList = ref<HTMLElement | null>(null)

async function load() {
  apps.value = (await listApps({ type: 'chat' })).items
  datasets.value = (await listDatasets()).items
  if (apps.value.length) { selectedAppId.value = apps.value[0].id; await loadConvs() }
}
async function loadConvs() {
  if (!selectedAppId.value) return
  conversations.value = (await listConversations({ app_id: selectedAppId.value })).items
  if (conversations.value.length) await onSelectConv(conversations.value[0].id)
}
async function onSelectConv(id: number) {
  currentConvId.value = id
  currentMessages.value = (await listMessages(id)).items
  await scrollBottom()
}
async function onNewConv() {
  if (!selectedAppId.value) return
  const c = await createConversation(selectedAppId.value)
  conversations.value.unshift(c); await onSelectConv(c.id)
}
async function onSend() {
  if (!currentConvId.value || !input.value.trim()) return
  const content = input.value; input.value = ''
  currentMessages.value.push({ id: 'tmp_' + Date.now(), conversation_id: currentConvId.value, app_id: selectedAppId.value ?? 0, user_id: 1, role: 'user', content, created_at: new Date().toISOString() })
  pendingText.value = ''
  send(currentConvId.value, { content, dataset_ids_override: selectedDatasetIds.value.length ? selectedDatasetIds.value : undefined }, {
    onMessage: (d) => { pendingText.value += d.delta; void scrollBottom() },
    onDone: () => { currentMessages.value.push({ id: 'm_' + Date.now(), conversation_id: currentConvId.value!, app_id: selectedAppId.value ?? 0, user_id: 1, role: 'assistant', content: pendingText.value, created_at: new Date().toISOString() }); pendingText.value = '' },
    onError: (e) => ElMessage.error(e.message),
  })
}
async function scrollBottom() { await nextTick(); if (msgList.value) msgList.value.scrollTop = msgList.value.scrollHeight }
onMounted(load)
</script>

<style scoped>
.chat-page { display: flex; gap: 1px; height: calc(100vh - 56px - 32px); background: var(--hf-border-default); }
.col-left, .col-right { width: 240px; background: var(--hf-bg-surface); padding: 12px; overflow: auto; }
.col-center { flex: 1; background: var(--hf-bg-surface); display: flex; flex-direction: column; min-width: 0; }
.col-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 8px; font-weight: 600; }
.conv-item { padding: 8px; border-radius: var(--hf-radius-sm); cursor: pointer; transition: background-color 0.15s; }
.conv-item:hover { background: var(--hf-bg-hover); }
.conv-item.active { background: var(--hf-color-primary-light); }
.conv-title { font-size: 14px; color: var(--hf-color-text-primary); }
.conv-meta { font-size: 12px; color: var(--hf-color-text-secondary); margin-top: 2px; }
.msg-list { flex: 1; overflow: auto; padding: 16px; }
.msg { margin-bottom: 16px; max-width: 80%; }
.msg.user { margin-left: auto; }
.msg-role { font-size: 12px; color: var(--hf-color-text-secondary); margin-bottom: 4px; }
.msg-text { background: var(--hf-color-primary-light); padding: 10px 14px; border-radius: var(--hf-radius-md); }
.input-bar { display: flex; gap: 8px; align-items: flex-end; padding: 12px; border-top: 1px solid var(--hf-border-default); }
</style>
