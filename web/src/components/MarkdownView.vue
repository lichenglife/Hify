<template>
  <div class="markdown-view" v-html="html" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import MarkdownIt from 'markdown-it'
import hljs from 'highlight.js'
import 'highlight.js/styles/github.css'

const props = defineProps<{ content: string }>()

const md: MarkdownIt = new MarkdownIt({
  html: false, linkify: true, breaks: true,
  highlight: (str: string, lang: string): string => {
    if (lang && hljs.getLanguage(lang)) {
      try { return `<pre><code class="hljs">${hljs.highlight(str, { language: lang }).value}</code></pre>` } catch { /* fallthrough */ }
    }
    return `<pre><code class="hljs">${md.utils.escapeHtml(str)}</code></pre>`
  },
})

const html = computed(() => md.render(props.content || ''))
</script>

<style scoped>
.markdown-view :deep(p) { margin: 8px 0; line-height: 1.7; }
.markdown-view :deep(pre) { background: var(--hf-bg-hover); border-radius: var(--hf-radius-sm); padding: 12px; overflow: auto; }
.markdown-view :deep(code) { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
</style>
