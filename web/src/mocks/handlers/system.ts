import { http } from 'msw'
import { systemInfo, systemMetrics } from '../fixtures/system'
import { ok } from './_util'

export const systemHandlers = [
  http.get('/api/system/info', () => ok(systemInfo)),
  http.get('/api/system/metrics', () => ok(systemMetrics)),
]
