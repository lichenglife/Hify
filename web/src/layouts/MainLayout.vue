<template>
  <el-container class="main-layout">
    <el-aside :width="collapsed ? '64px' : '220px'" class="sidebar">
      <div class="logo">
        <span class="logo-mark">H</span>
        <span v-if="!collapsed" class="logo-text">Hify</span>
      </div>
      <el-menu
        :default-active="activeMenu"
        :collapse="collapsed"
        :collapse-transition="false"
        router
        class="side-menu"
      >
        <el-menu-item-group title="工作台">
          <el-menu-item index="/dashboard"><el-icon><Odometer /></el-icon><template #title>仪表盘</template></el-menu-item>
        </el-menu-item-group>
        <el-menu-item-group title="应用">
          <el-menu-item index="/apps"><el-icon><Grid /></el-icon><template #title>应用管理</template></el-menu-item>
          <el-menu-item index="/chat"><el-icon><ChatDotRound /></el-icon><template #title>聊天</template></el-menu-item>
          <el-menu-item index="/workflows"><el-icon><Share /></el-icon><template #title>工作流</template></el-menu-item>
        </el-menu-item-group>
        <el-menu-item-group title="知识">
          <el-menu-item index="/datasets"><el-icon><Files /></el-icon><template #title>知识库</template></el-menu-item>
        </el-menu-item-group>
        <el-menu-item-group v-if="auth.isAdmin" title="管理">
          <el-menu-item index="/providers"><el-icon><Connection /></el-icon><template #title>模型配置</template></el-menu-item>
          <el-menu-item index="/mcp-tools"><el-icon><Tools /></el-icon><template #title>MCP 工具</template></el-menu-item>
          <el-menu-item index="/logs"><el-icon><Document /></el-icon><template #title>会话日志</template></el-menu-item>
          <el-menu-item index="/users"><el-icon><User /></el-icon><template #title>用户管理</template></el-menu-item>
        </el-menu-item-group>
        <el-menu-item-group title="设置">
          <el-menu-item index="/api-keys"><el-icon><Key /></el-icon><template #title>API Key</template></el-menu-item>
          <el-menu-item index="/settings"><el-icon><Setting /></el-icon><template #title>个人设置</template></el-menu-item>
        </el-menu-item-group>
      </el-menu>
    </el-aside>

    <el-container>
      <el-header class="topbar">
        <el-icon class="collapse-btn" @click="app.toggleSidebar()"><Fold v-if="!collapsed" /><Expand v-else /></el-icon>
        <div class="spacer" />
        <el-dropdown>
          <span class="user-menu">
            <span>{{ auth.user?.username }}</span>
            <RoleTag v-if="auth.user" :role="auth.user.role" />
            <el-icon><ArrowDown /></el-icon>
          </span>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item @click="router.push('/settings')">个人设置</el-dropdown-item>
              <el-dropdown-item divided @click="onLogout">退出登录</el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </el-header>
      <el-main class="content"><router-view /></el-main>
    </el-container>
  </el-container>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { useAppStore } from '../stores/app'
import RoleTag from '../components/RoleTag.vue'
import {
  Odometer, Grid, ChatDotRound, Share, Files, Connection, Tools, Document, User,
  Key, Setting, Fold, Expand, ArrowDown,
} from '@element-plus/icons-vue'

const auth = useAuthStore()
const app = useAppStore()
const router = useRouter()
const route = useRoute()
const collapsed = computed(() => app.sidebarCollapsed)
const activeMenu = computed(() => '/' + (route.path.split('/')[1] ?? ''))

function onLogout() { auth.clear(); router.replace({ name: 'login' }) }
</script>

<style scoped>
.main-layout { height: 100vh; }
.sidebar { background: var(--hf-bg-surface); border-right: 1px solid var(--hf-border-default); transition: width 0.2s; overflow: hidden; }
.logo { height: 56px; display: flex; align-items: center; gap: 8px; padding: 0 16px; border-bottom: 1px solid var(--hf-border-light); }
.logo-mark { width: 28px; height: 28px; border-radius: var(--hf-radius-md); background: var(--hf-color-primary); color: var(--hf-color-text-inverse); display: flex; align-items: center; justify-content: center; font-weight: 700; }
.logo-text { font-weight: 600; font-size: 18px; color: var(--hf-color-text-primary); }
.side-menu { border-right: none; }
.topbar { height: 56px; display: flex; align-items: center; background: var(--hf-bg-surface); border-bottom: 1px solid var(--hf-border-default); padding: 0 16px; }
.collapse-btn { cursor: pointer; font-size: 18px; color: var(--hf-color-text-regular); }
.spacer { flex: 1; }
.user-menu { display: flex; align-items: center; gap: 8px; cursor: pointer; color: var(--hf-color-text-regular); }
.content { background: var(--hf-bg-page); padding: var(--hf-gap-page); overflow: auto; }
</style>
