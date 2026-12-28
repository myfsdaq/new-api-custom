/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { api } from '@/lib/api'

export const MODERATION_STATS_QUERY_KEY = ['moderation-stats'] as const

export type ModerationModelStats = {
  attempts: number
  successes: number
  failures: number
  total_latency_ms: number
  avg_latency_ms: number
}

export type ModerationStatsSnapshot = {
  started_at: number
  total_requests: number
  text_requests: number
  image_requests: number
  mixed_requests: number
  multi_image_requests: number
  total_images_checked: number
  deduped_images: number
  image_cache_hits: number
  image_cache_misses: number
  image_cache_entries: number
  flagged_requests: number
  failed_requests: number
  canceled_requests: number
  categories: Record<string, number>
  models: Record<string, ModerationModelStats>
}

export type ModerationStatsResponse = {
  available: boolean
  stats?: ModerationStatsSnapshot
}

export async function getModerationStats(): Promise<{
  success: boolean
  message?: string
  data?: ModerationStatsResponse
}> {
  const res = await api.get('/api/option/moderation_stats', {
    disableDuplicate: true,
  })
  return res.data
}
