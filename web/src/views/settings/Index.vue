<template>
  <PageContainer title="个人设置">
    <el-card shadow="never" class="card" style="max-width:520px">
      <template #header>修改密码</template>
      <el-form :model="form" label-width="120px">
        <el-form-item label="当前密码"><el-input v-model="form.old_password" type="password" show-password /></el-form-item>
        <el-form-item label="新密码"><el-input v-model="form.new_password" type="password" show-password /></el-form-item>
        <el-form-item><el-button type="primary" :loading="saving" @click="onSave">修改密码</el-button></el-form-item>
      </el-form>
    </el-card>
    <el-card shadow="never" class="card" style="max-width:520px">
      <template #header>API Key</template>
      <el-button type="primary" @click="router.push('/api-keys')">管理我的 API Key</el-button>
    </el-card>
  </PageContainer>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import { changePassword } from '@/api/auth'
import { ApiError } from '@/api/errors'

const router = useRouter()
const saving = ref(false)
const form = reactive({ old_password: '', new_password: '' })
async function onSave() {
  saving.value = true
  try { await changePassword({ old_password: form.old_password, new_password: form.new_password }); ElMessage.success('已修改'); form.old_password = ''; form.new_password = '' }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '修改失败') } finally { saving.value = false }
}
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); margin-bottom: var(--hf-gap-section); }
</style>
