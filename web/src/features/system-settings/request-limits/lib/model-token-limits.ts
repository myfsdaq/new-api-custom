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
import { z } from 'zod'

import { api } from '@/lib/api'

export const MAX_LIMITED_MODELS = 1000
export const MAX_MODEL_TOKENS = 1_000_000_000_000
export const MODEL_TOKEN_LIMIT_STATUS_QUERY_KEY = [
  'site-model-token-limit-statuses',
] as const

export type ModelTokenLimitStatus = {
  model: string
  limit: number
  used_tokens: number
  started_at: number
  reset_at: number
  limited: boolean
}

export async function getModelTokenLimitStatuses(): Promise<{
  success: boolean
  message?: string
  message_key?: string
  data?: ModelTokenLimitStatus[]
}> {
  const res = await api.get('/api/option/model_token_limits/status', {
    disableDuplicate: true,
  })
  return res.data
}

export async function updateModelTokenLimitUsedTokens(payload: {
  model: string
  used_tokens: number
}): Promise<{
  success: boolean
  message?: string
  message_key?: string
  data?: ModelTokenLimitStatus
}> {
  const res = await api.put(
    '/api/option/model_token_limits/used_tokens',
    payload
  )
  return res.data
}

export async function updateModelTokenLimitResetAt(payload: {
  model: string
  reset_at: number
}): Promise<{
  success: boolean
  message?: string
  message_key?: string
  data?: ModelTokenLimitStatus
}> {
  const res = await api.put('/api/option/model_token_limits/reset_at', payload)
  return res.data
}

const encoder = new TextEncoder()

export function createModelTokenLimitsSchema(t: (key: string) => string) {
  return z
    .array(
      z.object({
        model: z
          .string()
          .trim()
          .min(1, t('Model name is required'))
          .refine(
            (name) =>
              encoder.encode(name).length <= 191 &&
              !/\p{Cc}/u.test(name) &&
              !/@[a-zA-Z][a-zA-Z0-9_-]*:[^@]*$/.test(name),
            t(
              'Use a base model name of up to 191 bytes without control characters or a trailing @key:value modifier.'
            )
          ),
        // Keep duplicate-name validation active even when a limit is fractional.
        limit: z
          .number()
          .refine(
            (n) => Number.isInteger(n) && n > 0,
            t('Enter a positive integer')
          )
          .max(
            MAX_MODEL_TOKENS,
            t('The token limit cannot exceed 1,000,000,000,000.')
          ),
      })
    )
    .max(MAX_LIMITED_MODELS, t('You can set limits for up to 1,000 models.'))
    .superRefine((rows, ctx) => {
      const names = new Set<string>()
      rows.forEach((row, index) => {
        const name = row.model.toLowerCase()
        if (names.has(name)) {
          ctx.addIssue({
            code: 'custom',
            path: [index, 'model'],
            message: t('Model name already exists'),
          })
        }
        names.add(name)
      })
    })
}
