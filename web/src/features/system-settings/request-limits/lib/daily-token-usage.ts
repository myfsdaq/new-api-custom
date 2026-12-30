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
import { useQuery } from '@tanstack/react-query'

import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

export const DAILY_TOKEN_USAGE_QUERY_KEY = ['daily-token-usage'] as const

export type DailyTokenUserUsage = {
  user_id: number
  username: string
  display_name: string
  used_tokens: number
  exempt: boolean
  limited: boolean
}

export type DailyTokenUsageSummary = {
  date: string
  reset_at: number
  user_reset_at?: number
  user_reset_time?: string
  site_reset_time?: string
  user_enabled: boolean
  user_limit: number
  site_enabled: boolean
  site_limit: number
  site_used: number
  site_limited: boolean
  active_users: number
  limited_users: number
  users: DailyTokenUserUsage[]
}

async function getDailyTokenUsage(): Promise<{
  success: boolean
  message?: string
  message_key?: string
  data?: DailyTokenUsageSummary
}> {
  const res = await api.get('/api/option/daily_token_usage', {
    disableDuplicate: true,
  })
  return res.data
}

export function useDailyTokenUsage() {
  return useQuery({
    queryKey: DAILY_TOKEN_USAGE_QUERY_KEY,
    queryFn: async () =>
      requireServerSuccess(await getDailyTokenUsage()).data ?? null,
    meta: { errorToast: false },
  })
}
