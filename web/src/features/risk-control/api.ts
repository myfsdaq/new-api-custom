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
  RiskActionPayload,
  RiskControlConfig,
  RiskControlConfigPayload,
  RiskOverviewQueryParams,
  RiskOverviewResponse,
} from './types'

interface ApiEnvelope<T> {
  success: boolean
  message?: string
  data?: T
}

export async function getRiskOverview(
  params: RiskOverviewQueryParams
): Promise<RiskOverviewResponse> {
  const res = await api.get<ApiEnvelope<RiskOverviewResponse>>(
    '/api/risk-control/overview',
    {
      params: {
        hours: params.hours,
        category: params.category || undefined,
        level: params.level || undefined,
        search: params.search || undefined,
      },
    }
  )
  const payload = requireServerSuccess(res.data).data
  if (!payload) {
    throw new Error('Missing risk control overview data')
  }
  return payload
}

export async function getRiskConfig(): Promise<RiskControlConfigPayload> {
  const res = await api.get<ApiEnvelope<RiskControlConfigPayload>>(
    '/api/risk-control/config'
  )
  const payload = requireServerSuccess(res.data).data
  if (!payload) {
    throw new Error('Missing risk control config')
  }
  return payload
}

export async function updateRiskConfig(
  config: RiskControlConfig
): Promise<RiskControlConfig> {
  const res = await api.put<ApiEnvelope<{ config: RiskControlConfig }>>(
    '/api/risk-control/config',
    config
  )
  const payload = requireServerSuccess(res.data).data
  if (!payload?.config) {
    throw new Error('Missing updated risk control config')
  }
  return payload.config
}

export async function executeRiskAction(
  payload: RiskActionPayload
): Promise<void> {
  const res = await api.post<ApiEnvelope<{ ok: boolean }>>(
    '/api/risk-control/actions',
    payload
  )
  requireServerSuccess(res.data)
}
