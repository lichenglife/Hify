// web/src/stores/app.ts
import { defineStore } from 'pinia'
import { ref } from 'vue'

const COLLAPSE_KEY = 'hify.sidebarCollapsed'

export const useAppStore = defineStore('app', () => {
  const initialized = ref(false)
  const sidebarCollapsed = ref(localStorage.getItem(COLLAPSE_KEY) === 'true')

  function markInitialized() { initialized.value = true }
  function toggleSidebar() {
    sidebarCollapsed.value = !sidebarCollapsed.value
    localStorage.setItem(COLLAPSE_KEY, String(sidebarCollapsed.value))
  }

  return { initialized, sidebarCollapsed, markInitialized, toggleSidebar }
})
