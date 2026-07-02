<template>
  <PageContainer title="用户管理">
    <template #actions><el-button type="primary" @click="dialogVisible = true">新建用户</el-button></template>
    <el-card shadow="never" class="card">
      <el-table :data="users" v-loading="loading" size="default">
        <el-table-column prop="username" label="用户名" />
        <el-table-column label="角色" width="120"><template #default="{ row }"><RoleTag :role="row.role" /></template></el-table-column>
        <el-table-column label="状态" width="100"><template #default="{ row }"><el-tag :type="row.disabled ? 'danger' : 'success'" size="small">{{ row.disabled ? '禁用' : '正常' }}</el-tag></template></el-table-column>
        <el-table-column label="创建时间" width="180"><template #default="{ row }">{{ formatDateTime(row.created_at) }}</template></el-table-column>
        <el-table-column label="操作" width="260" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="onToggleRole(row)">{{ row.role === 'admin' ? '降为用户' : '升为管理员' }}</el-button>
            <el-button size="small" @click="onToggleDisable(row)">{{ row.disabled ? '启用' : '禁用' }}</el-button>
            <el-button size="small" @click="openReset(row)">重置密码</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="新建用户" width="420px">
      <el-form :model="form" label-width="80px">
        <el-form-item label="用户名"><el-input v-model="form.username" /></el-form-item>
        <el-form-item label="密码"><el-input v-model="form.password" type="password" show-password /></el-form-item>
        <el-form-item label="角色"><el-select v-model="form.role" style="width:100%"><el-option label="管理员" value="admin" /><el-option label="普通用户" value="user" /></el-select></el-form-item>
      </el-form>
      <template #footer><el-button @click="dialogVisible = false">取消</el-button><el-button type="primary" :loading="saving" @click="onCreate">创建</el-button></template>
    </el-dialog>

    <el-dialog v-model="resetVisible" title="重置密码" width="400px">
      <el-input v-model="newPassword" type="password" show-password placeholder="新密码(≥6 位)" />
      <template #footer><el-button @click="resetVisible = false">取消</el-button><el-button type="primary" @click="onReset">确认</el-button></template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import PageContainer from '@/components/PageContainer.vue'
import RoleTag from '@/components/RoleTag.vue'
import { listUsers, createUser, updateUser, resetPassword, type User } from '@/api/users'
import { ApiError } from '@/api/errors'
import { formatDateTime } from '@/utils/format'

const loading = ref(false); const saving = ref(false)
const users = ref<User[]>([])
const dialogVisible = ref(false); const resetVisible = ref(false)
const form = reactive({ username: '', password: '', role: 'user' as 'admin' | 'user' })
const resetTarget = ref<User | null>(null); const newPassword = ref('')
async function load() {
  loading.value = true
  try { users.value = (await listUsers()).items } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '加载失败') } finally { loading.value = false }
}
async function onCreate() {
  saving.value = true
  try { await createUser({ username: form.username, password: form.password, role: form.role }); ElMessage.success('已创建'); dialogVisible.value = false; await load() }
  catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '创建失败') } finally { saving.value = false }
}
async function onToggleRole(row: User) { try { await updateUser(row.id, { role: row.role === 'admin' ? 'user' : 'admin' }); ElMessage.success('已更新'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') } }
async function onToggleDisable(row: User) { try { await updateUser(row.id, { disabled: !row.disabled }); ElMessage.success('已更新'); await load() } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') } }
function openReset(row: User) { resetTarget.value = row; newPassword.value = ''; resetVisible.value = true }
async function onReset() {
  if (!resetTarget.value) return
  try { await resetPassword(resetTarget.value.id, { new_password: newPassword.value }); ElMessage.success('已重置'); resetVisible.value = false } catch (e) { ElMessage.error(e instanceof ApiError ? e.message : '失败') }
}
onMounted(load)
</script>

<style scoped>
.card { border: 1px solid var(--hf-border-default); }
</style>
