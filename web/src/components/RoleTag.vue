<template>
  <el-tag :type="role === 'admin' ? 'danger' : 'info'" size="small" effect="light">
    {{ role === 'admin' ? '管理员' : '用户' }}
  </el-tag>
</template>

<script setup lang="ts">
defineProps<{ role: 'admin' | 'user' }>()
</script>
