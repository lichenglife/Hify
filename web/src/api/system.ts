import client from './client'

export interface SystemInfo { version: string; build_time: string; commit: string }
export interface SystemMetrics {
  apps: number; datasets: number; conversations_today: number
  conversations_total: number; tokens_today: number; active_providers: number
}

export async function getSystemInfo(): Promise<SystemInfo> {
  const resp = await client.get<SystemInfo>('/system/info')
  return resp.data
}
export async function getSystemMetrics(): Promise<SystemMetrics> {
  const resp = await client.get<SystemMetrics>('/system/metrics')
  return resp.data
}
