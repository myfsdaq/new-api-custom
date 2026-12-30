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

export const USER_MODEL_DAILY_TOKEN_LIMIT_STATUS_QUERY_KEY = [
  'user-model-daily-token-limit-statuses',
] as const

export type UserModelDailyTokenUserUsage = {
  user_id: number
  username: string
  display_name: string
  used_tokens: number
  exempt: boolean
  limited: boolean
}

export type UserModelDailyTokenLimitStatus = {
  model: string
  limit: number
  date: string
  reset_at: number
  reset_time?: string
  active_users: number
  limited_users: number
  users: UserModelDailyTokenUserUsage[]
}

export async function getUserModelDailyTokenLimitStatuses(): Promise<{
  success: boolean
  message?: string
  message_key?: string
  data?: UserModelDailyTokenLimitStatus[]
}> {
  const res = await api.get(
    '/api/option/user_model_daily_token_limits/status',
    {
      disableDuplicate: true,
    }
  )
  return res.data
}
