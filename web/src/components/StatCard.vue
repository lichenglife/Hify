<template>
  <el-card shadow="never" class="stat-card">
    <div class="stat-inner">
      <el-icon class="stat-icon"><component :is="icon" /></el-icon>
      <div>
        <div class="stat-value">{{ value }}</div>
        <div class="stat-title">{{ title }}</div>
      </div>
    </div>
  </el-card>
</template>

<script setup lang="ts">
import type { Component } from 'vue'
defineProps<{ title: string; value: string | number; icon: Component }>()
</script>

<style scoped>
.stat-card { border: 1px solid var(--hf-border-default); }
.stat-inner { display: flex; align-items: center; gap: 16px; }
.stat-icon { font-size: 32px; color: var(--hf-color-primary); }
.stat-value { font-size: 24px; font-weight: 700; color: var(--hf-color-text-primary); }
.stat-title { font-size: 13px; color: var(--hf-color-text-secondary); }
</style>
