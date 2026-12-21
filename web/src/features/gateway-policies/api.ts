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
import { requireServerSuccess } from '@/lib/server-error-message'

import type {
  GatewayPolicyConfig,
  GatewayPolicyConfigPayload,
  GatewayPolicyStatusPayload,
} from './types'

interface ApiEnvelope<T> {
  success: boolean
  message?: string
  data?: T
}

export async function getGatewayPolicyConfig(): Promise<GatewayPolicyConfigPayload> {
  const res = await api.get<ApiEnvelope<GatewayPolicyConfigPayload>>(
    '/api/gateway-policy/config'
  )
  const payload = requireServerSuccess(res.data).data
  if (!payload) {
    throw new Error('Missing gateway policy config')
  }
  return payload
}

export async function updateGatewayPolicyConfig(
  config: GatewayPolicyConfig
): Promise<GatewayPolicyConfig> {
  const res = await api.put<ApiEnvelope<{ config: GatewayPolicyConfig }>>(
    '/api/gateway-policy/config',
    config
  )
  const payload = requireServerSuccess(res.data).data
  if (!payload?.config) {
    throw new Error('Missing updated gateway policy config')
  }
  return payload.config
}

export async function getGatewayPolicyStatus(): Promise<GatewayPolicyStatusPayload> {
  const res = await api.get<ApiEnvelope<GatewayPolicyStatusPayload>>(
    '/api/gateway-policy/status'
  )
  const payload = requireServerSuccess(res.data).data
  if (!payload) {
    throw new Error('Missing gateway policy status')
  }
  return payload
}

export async function resetGatewayChannelCooldown(
  channelId: number
): Promise<number> {
  const res = await api.post<ApiEnvelope<{ cleared: number }>>(
    '/api/gateway-policy/cooldowns/reset',
    { channel_id: channelId }
  )
  return requireServerSuccess(res.data).data?.cleared ?? 0
}
