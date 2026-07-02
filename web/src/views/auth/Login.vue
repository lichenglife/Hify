<template>
  <div class="login-page">
    <el-card class="login-card">
      <template #header>
        <h1>登录 Hify</h1>
      </template>
      <el-form
        ref="formRef"
        :model="form"
        :rules="rules"
        label-width="80px"
        @submit.prevent
      >
        <el-form-item label="用户名" prop="username">
          <el-input v-model="form.username" autocomplete="username" />
        </el-form-item>
        <el-form-item label="密码" prop="password">
          <el-input
            v-model="form.password"
            type="password"
            autocomplete="current-password"
            show-password
          />
        </el-form-item>
        <el-alert
          v-if="errorMessage"
          type="error"
          :title="errorMessage"
          show-icon
          :closable="false"
          class="login-alert"
        />
        <el-form-item>
          <el-button
            type="primary"
            :loading="submitting"
            @click="onSubmit"
          >
            登录
          </el-button>
        </el-form-item>
      </el-form>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import type { FormInstance, FormRules } from 'element-plus'
import { login, me } from '../../api/auth'
import { ApiError } from '../../api/errors'
import { useAuthStore } from '../../stores/auth'

const auth = useAuthStore()
const router = useRouter()

const formRef = ref<FormInstance | null>(null)
const submitting = ref(false)
const errorMessage = ref<string | null>(null)

const form = reactive({
  username: '',
  password: '',
})

const rules: FormRules = {
  username: [
    { required: true, message: '请输入用户名', trigger: 'blur' },
    { min: 3, max: 64, message: '长度 3-64', trigger: 'blur' },
  ],
  password: [
    { required: true, message: '请输入密码', trigger: 'blur' },
    { min: 6, max: 128, message: '长度 6-128', trigger: 'blur' },
  ],
}

async function onSubmit() {
  if (!formRef.value) return
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) return

  submitting.value = true
  errorMessage.value = null
  try {
    const resp = await login({ username: form.username, password: form.password })
    auth.setToken(resp.access_token)
    auth.setUser(resp.user)
    // 验证 token 拉一遍 me，保证后续路由守卫信息齐全
    auth.setUser(await me())
    router.replace((router.currentRoute.value.query.redirect as string) || '/')
  } catch (err) {
    if (err instanceof ApiError) {
      if (err.code === 'invalid_credentials') {
        errorMessage.value = '用户名或密码错误'
      } else if (err.code === 'validation_failed') {
        errorMessage.value = '请输入正确的用户名和密码'
      } else {
        errorMessage.value = err.message || '登录失败'
      }
    } else {
      errorMessage.value = '登录失败'
    }
  } finally {
    submitting.value = false
  }
}
</script>

<style scoped>
.login-page { min-height: 100vh; display: flex; align-items: center; justify-content: center; background: var(--hf-bg-page); }
.login-card { width: 380px; border: 1px solid var(--hf-border-default); }
.login-card h1 { margin: 0; text-align: center; color: var(--hf-color-text-primary); }
.login-alert { margin: 0 0 16px 0; }
</style>