// web/src/composables/usePagination.ts
import { reactive } from 'vue'

// page-based 分页(管理列表)。
export function usePagination(defaultSize = 20) {
  const pager = reactive({ page: 1, page_size: defaultSize, total: 0 })
  function setTotal(n: number) { pager.total = n }
  function reset() { pager.page = 1 }
  return { pager, setTotal, reset }
}
