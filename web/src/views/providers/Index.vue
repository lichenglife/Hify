<template>
  <PageContainer title="模型配置">
    <template #actions>
      <el-button type="primary" @click="openCreate">新建供应商</el-button>
    </template>

    <el-card shadow="never" class="card">
      <el-table :data="providers" v-loading="loading" size="default" empty-text="暂无供应商">
        <el-table-column prop="name" label="名称" min-width="140" />
        <el-table-column label="协议" width="150">
          <template #default="{ row }"><el-tag size="small">{{ typeLabel(row.type) }}</el-tag></template>
        </el-table-column>
        <el-table-column prop="base_url" label="Base URL" min-width="220" show-overflow-tooltip />
        <el-table-column label="API Key" width="140">
          <template #default="{ row }"><code>{{ row.api_key_hint }}</code></template>
        </el-table-column>
        <el-table-column prop="model_count" label="模型数" width="90" align="center" />
        <el-table-column label="状态" width="90" align="center">
          <template #default="{ row }">
            <el-tag :type="row.enabled ? 'success' : 'info'" size="small">
              {{ row.enabled ? '启用' : '停用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="290" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="openDetail(row.id)">模型</el-button>
            <el-button size="small" :loading="testingId === row.id" @click="onTest(row.id)">测试</el-button>
            <el-button size="small" @click="openEdit(row)">编辑</el-button>
            <el-button size="small" type="danger" @click="onDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 新建 / 编辑供应商 -->
    <el-drawer v-model="formVisible" :title="form.id ? '编辑供应商' : '新建供应商'" size="440px">
      <el-form ref="formRef" :model="form" :rules="formRules" label-width="100px">
        <el-form-item label="名称" prop="name">
          <el-input v-model="form.name" :disabled="!!form.id" placeholder="3-64 字符,全局唯一" />
        </el-form-item>
        <el-form-item label="协议" prop="type">
          <el-select v-model="form.type" :disabled="!!form.id" style="width:100%">
            <el-option v-for="t in types" :key="t" :label="typeLabel(t)" :value="t" />
          </el-select>
          <div class="field-hint">Ollama / vLLM / DeepSeek / 通义 / 智谱 / Kimi 均选 openai 兼容</div>
        </el-form-item>
        <el-form-item label="Base URL" prop="base_url">
          <el-input v-model="form.base_url" placeholder="https://api.openai.com/v1" />
        </el-form-item>
        <el-form-item label="API Key" prop="api_key">
          <el-input
            v-model="form.api_key"
            type="password"
            show-password
            :placeholder="form.id ? '留空则不修改' : '输入 API Key(明文不回显)'"
          />
        </el-form-item>
        <el-form-item label="启用">
          <el-switch v-model="form.enabled" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="formVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="onSave">保存</el-button>
      </template>
    </el-drawer>

    <!-- 供应商下挂的模型 -->
    <el-drawer v-model="detailVisible" title="供应商模型" size="680px">
      <el-table :data="models" size="default" empty-text="暂无模型">
        <el-table-column prop="model_name" label="模型名" min-width="160" />
        <el-table-column label="类型" width="110">
          <template #default="{ row }">
            <el-tag size="small" :type="row.capability === 'llm' ? 'primary' : 'success'">
              {{ row.capability }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="维度" width="90" align="center">
          <template #default="{ row }">{{ row.embedding_dim ?? '-' }}</template>
        </el-table-column>
        <el-table-column label="上下文" width="100" align="center">
          <template #default="{ row }">{{ row.context_window ?? '-' }}</template>
        </el-table-column>
        <el-table-column label="默认" width="80" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.is_default" type="warning" size="small">默认</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="180" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="onToggleDefault(row)">默认</el-button>
            <el-button size="small" type="danger" @click="onDeleteModel(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="add-model">
        <el-input v-model="newModel.model_name" placeholder="模型名" style="width:170px" />
        <el-select v-model="newModel.capability" style="width:120px">
          <el-option label="llm" value="llm" />
          <el-option label="embedding" value="embedding" />
        </el-select>
        <el-input-number
          v-if="newModel.capability === 'embedding'"
          v-model="newModel.embedding_dim"
          :min="1"
          placeholder="维度"
          controls-position="right"
          style="width:140px"
        />
        <el-input-number
          v-else
          v-model="newModel.context_window"
          :min="0"
          placeholder="上下文"
          controls-position="right"
          style="width:140px"
        />
        <el-checkbox v-model="newModel.is_default">默认</el-checkbox>
        <el-button type="primary" @click="onAddModel">添加</el-button>
      </div>
    </el-drawer>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import type { FormInstance, FormRules } from 'element-plus'
import { ElMessage, ElMessageBox } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import {
  listProviders, getProvider, createProvider, updateProvider, deleteProvider,
  testProvider, createProviderModel, updateProviderModel, deleteProviderModel,
  type ProviderListItem, type ProviderType, type ProviderModel, type ModelCapability,
} from '@/api/providers'
import { ApiError } from '@/api/errors'

const types: ProviderType[] = ['openai_compat', 'anthropic', 'gemini']

function typeLabel(t: ProviderType): string {
  switch (t) {
    case 'openai_compat': return 'openai 兼容'
    case 'anthropic': return 'anthropic'
    case 'gemini': return 'gemini'
  }
}

const loading = ref(false)
const saving = ref(false)
const testingId = ref<number | null>(null)
const providers = ref<ProviderListItem[]>([])

const formVisible = ref(false)
const formRef = ref<FormInstance | null>(null)
const form = reactive({
  id: null as number | null,
  name: '',
  type: 'openai_compat' as ProviderType,
  base_url: '',
  api_key: '',
  enabled: true,
})
const formRules: FormRules = {
  name: [
    { required: true, message: '请输入名称', trigger: 'blur' },
    { min: 3, max: 64, message: '长度 3-64', trigger: 'blur' },
  ],
  type: [{ required: true, message: '请选择协议', trigger: 'change' }],
  base_url: [{ required: true, message: '请输入 Base URL', trigger: 'blur' }],
  api_key: [
    {
      // 新建必填;编辑时留空表示不修改
      validator: (_r, value: string, cb) => {
        if (!form.id && (!value || value.length < 8)) cb(new Error('至少 8 字符'))
        else if (value && value.length < 8) cb(new Error('至少 8 字符'))
        else cb()
      },
      trigger: 'blur',
    },
  ],
}

// 模型详情抽屉
const detailVisible = ref(false)
const detailProviderId = ref<number | null>(null)
const models = ref<ProviderModel[]>([])
const newModel = reactive({
  model_name: '',
  capability: 'llm' as ModelCapability,
  embedding_dim: 0,
  context_window: 0,
  is_default: false,
})

async function load() {
  loading.value = true
  try {
    providers.value = await listProviders()
  } catch (e) {
    ElMessage.error(e instanceof ApiError ? e.message : '加载失败')
  } finally {
    loading.value = false
  }
}

function openCreate() {
  Object.assign(form, { id: null, name: '', type: 'openai_compat', base_url: '', api_key: '', enabled: true })
  formVisible.value = true
}

function openEdit(row: ProviderListItem) {
  Object.assign(form, {
    id: row.id, name: row.name, type: row.type, base_url: row.base_url, api_key: '', enabled: row.enabled,
  })
  formVisible.value = true
}

async function onSave() {
  if (!formRef.value) return
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) return
  saving.value = true
  try {
    if (form.id) {
      const patch: Record<string, unknown> = { base_url: form.base_url, enabled: form.enabled }
      if (form.api_key) patch.api_key = form.api_key
      await updateProvider(form.id, patch)
    } else {
      await createProvider({
        name: form.name, type: form.type, base_url: form.base_url, api_key: form.api_key, enabled: form.enabled,
      })
    }
    ElMessage.success('已保存')
    formVisible.value = false
    await load()
  } catch (e) {
    ElMessage.error(e instanceof ApiError ? e.message : '保存失败')
  } finally {
    saving.value = false
  }
}

async function onTest(id: number) {
  testingId.value = id
  try {
    const r = await testProvider(id)
    if (r.ok) {
      ElMessage.success(`连接成功 (${r.latency_ms ?? 0}ms)`)
    } else {
      // 失败按错误码给可读提示
      const code = r.error?.code ?? ''
      const msg = r.error?.message ?? '连接失败'
      const hint = codeHint(code)
      ElMessage.error(`${hint}${msg}`)
    }
  } catch (e) {
    ElMessage.error(e instanceof ApiError ? e.message : '测试失败')
  } finally {
    testingId.value = null
  }
}

function codeHint(code: string): string {
  switch (code) {
    case 'provider_unauthorized': return 'API Key 无效: '
    case 'llm_timeout': return '连接超时: '
    case 'llm_rate_limited': return '上游限流: '
    case 'provider_unavailable': return '上游不可用: '
    default: return ''
  }
}

async function onDelete(row: ProviderListItem) {
  try {
    await ElMessageBox.confirm(`删除供应商「${row.name}」?软删除后名称仍占用。`, '确认', { type: 'warning' })
  } catch {
    return
  }
  try {
    await deleteProvider(row.id)
    ElMessage.success('已删除')
    await load()
  } catch (e) {
    // 409 provider_in_use 等具名错误由拦截器解析,这里展示 message
    ElMessage.error(e instanceof ApiError ? e.message : '删除失败')
  }
}

async function openDetail(id: number) {
  detailProviderId.value = id
  try {
    const p = await getProvider(id)
    models.value = p.models
    detailVisible.value = true
  } catch (e) {
    ElMessage.error(e instanceof ApiError ? e.message : '加载失败')
  }
}

async function refreshModels() {
  if (!detailProviderId.value) return
  const p = await getProvider(detailProviderId.value)
  models.value = p.models
}

async function onAddModel() {
  if (!detailProviderId.value) return
  if (!newModel.model_name.trim()) {
    ElMessage.warning('请输入模型名')
    return
  }
  if (newModel.capability === 'embedding' && (!newModel.embedding_dim || newModel.embedding_dim <= 0)) {
    ElMessage.warning('embedding 模型需指定维度')
    return
  }
  try {
    await createProviderModel(detailProviderId.value, {
      model_name: newModel.model_name.trim(),
      capability: newModel.capability,
      embedding_dim: newModel.capability === 'embedding' ? newModel.embedding_dim : undefined,
      context_window: newModel.capability === 'llm' ? (newModel.context_window || undefined) : undefined,
      is_default: newModel.is_default,
    })
    ElMessage.success('已添加')
    Object.assign(newModel, { model_name: '', embedding_dim: 0, context_window: 0, is_default: false })
    await refreshModels()
  } catch (e) {
    ElMessage.error(e instanceof ApiError ? e.message : '添加失败')
  }
}

async function onToggleDefault(m: ProviderModel) {
  if (!detailProviderId.value) return
  try {
    await updateProviderModel(detailProviderId.value, m.id, { is_default: !m.is_default })
    ElMessage.success(!m.is_default ? '已设为默认' : '已取消默认')
    await refreshModels()
  } catch (e) {
    ElMessage.error(e instanceof ApiError ? e.message : '操作失败')
  }
}

async function onDeleteModel(m: ProviderModel) {
  try {
    await ElMessageBox.confirm(`删除模型「${m.model_name}」?`, '确认', { type: 'warning' })
  } catch {
    return
  }
  try {
    await deleteProviderModel(m.provider_id, m.id)
    ElMessage.success('已删除')
    await refreshModels()
  } catch (e) {
    ElMessage.error(e instanceof ApiError ? e.message : '删除失败')
  }
}

onMounted(load)
</script>

<style scoped>
.card {
  border: 1px solid var(--hf-border-default);
}
.field-hint {
  font-size: 12px;
  color: var(--hf-color-text-secondary);
  margin-top: 4px;
  line-height: 1.4;
}
.add-model {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-top: 16px;
  flex-wrap: wrap;
}
</style>
