<template>
  <div class="page-container">
    <div class="page-header">
      <h2 class="page-title">{{ title }}</h2>
      <div class="page-actions"><slot name="actions" /></div>
    </div>
    <div class="page-body"><slot /></div>
  </div>
</template>

<script setup lang="ts">
defineProps<{ title: string }>()
</script>

<style scoped>
.page-container { display: flex; flex-direction: column; gap: var(--hf-gap-section); }
.page-header { display: flex; align-items: center; justify-content: space-between; }
.page-title { margin: 0; font-size: 20px; color: var(--hf-color-text-primary); }
</style>
