<template>
  <PageContainer title="用户管理">
    <template #actions><el-button type="primary" @click="openCreate">新建用户</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="users" v-loading="loading" size="default">
        <el-table-column prop="username" label="用户名" />
        <el-table-column label="角色" width="120"><template #default="{ row }"><RoleTag :role="row.role" /></template></el-table-column>
        <el-table-column label="创建时间" width="180"><template #default="{ row }">{{ formatDateTime(row.created_at) }}</template></el-table-column>
        <el-table-column label="操作" width="140" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="openReset(row)">重置密码</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="新建用户" width="420px">
      <el-form ref="formRef" :model="form" :rules="formRules" label-width="80px">
        <el-form-item label="用户名" prop="username"><el-input v-model="form.username" placeholder="3-64 字符" /></el-form-item>
        <el-form-item label="密码" prop="password"><el-input v-model="form.password" type="password" show-password placeholder="至少 8 位" /></el-form-item>
        <el-form-item label="角色"><el-select v-model="form.role" style="width:100%"><el-option label="普通用户" value="user" /><el-option label="管理员" value="admin" /></el-select></el-form-item>
      </el-form>
      <template #footer><el-button @click="dialogVisible = false">取消</el-button><el-button type="primary" :loading="saving" @click="onCreate">创建</el-button></template>
    </el-dialog>

    <el-dialog v-model="resetVisible" title="重置密码" width="400px">
      <el-input v-model="newPassword" type="password" show-password placeholder="新密码(至少 8 位)" />
      <template #footer><el-button @click="resetVisible = false">取消</el-button><el-button type="primary" @click="onReset">确认</el-button></template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import RoleTag from '@/components/RoleTag.vue'
import { listUsers, createUser, resetPassword, type User } from '@/api/users'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const loading = ref(false); const saving = ref(false)
const users = ref<User[]>([])
const dialogVisible = ref(false); const resetVisible = ref(false)
const form = reactive({ username: '', password: '', role: 'user' as 'admin' | 'user' })
const formRef = ref<FormInstance | null>(null)
const formRules: FormRules = {
  username: [{ required: true, min: 3, max: 64, message: '3-64 字符', trigger: 'blur' }],
  password: [{ required: true, min: 8, message: '至少 8 位', trigger: 'blur' }],
}
const resetTarget = ref<User | null>(null); const newPassword = ref('')

async function load() {
  loading.value = true
  try { users.value = (await listUsers()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
function openCreate() { Object.assign(form, { username: '', password: '', role: 'user' }); dialogVisible.value = true }
async function onCreate() {
  if (!formRef.value) return
  if (!await formRef.value.validate().catch(() => false)) return
  saving.value = true
  try { await createUser({ username: form.username, password: form.password, role: form.role }); ElMessage.success('已创建'); dialogVisible.value = false; await load() }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '创建失败') } finally { saving.value = false }
}
function openReset(row: User) { resetTarget.value = row; newPassword.value = ''; resetVisible.value = true }
async function onReset() {
  if (!resetTarget.value || newPassword.value.length < 8) { ElMessage.warning('密码至少 8 位'); return }
  try { await resetPassword(resetTarget.value.id, newPassword.value); ElMessage.success('已重置'); resetVisible.value = false } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
</style>
