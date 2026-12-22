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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { RiskControl } from '../index'
import type { RiskControlConfigPayload, RiskOverviewResponse } from '../types'

const getRiskOverviewMock = vi.fn()
const getRiskConfigMock = vi.fn()
const updateRiskConfigMock = vi.fn()
const executeRiskActionMock = vi.fn()

vi.mock('../api', () => ({
  getRiskOverview: (...args: unknown[]) => getRiskOverviewMock(...args),
  getRiskConfig: (...args: unknown[]) => getRiskConfigMock(...args),
  updateRiskConfig: (...args: unknown[]) => updateRiskConfigMock(...args),
  executeRiskAction: (...args: unknown[]) => executeRiskActionMock(...args),
}))

vi.mock('@/components/layout', () => ({
  SectionPageLayout: Object.assign(
    (props: { children: React.ReactNode }) => <div>{props.children}</div>,
    {
      Title: (props: { children: React.ReactNode }) => (
        <header>{props.children}</header>
      ),
      Content: (props: { children: React.ReactNode }) => (
        <main>{props.children}</main>
      ),
    }
  ),
}))

const sampleOverview: RiskOverviewResponse = {
  summary: {
    enabled: true,
    window_minutes: 15,
    scan_hours: 24,
    high_risk_users: 1,
    medium_risk_users: 0,
    total_risk_users: 1,
    flagged_tokens: 1,
    active_temp_blocks: 0,
    same_ip_clusters: 1,
    probe_flagged_users: 1,
    dist_flagged_users: 1,
    relay_flagged_users: 0,
    violation_flagged_users: 0,
    scanned_logs: 120,
    truncated: false,
  },
  users: [
    {
      user_id: 101,
      username: 'probe-reseller',
      user_status: 1,
      user_role: 1,
      score: 75,
      level: 'high',
      categories: ['probe', 'distribution'],
      triggers: [
        {
          rule: 'models_probe',
          category: 'probe',
          weight: 30,
          action: 'alert',
          value: '22',
          threshold: '>=15',
          detail: '/v1/models probed 22 times',
        },
        {
          rule: 'multi_ip',
          category: 'distribution',
          weight: 45,
          action: 'alert',
          value: '7',
          threshold: '>=5 IPs',
          detail: 'Accessed from 7 distinct IPs',
        },
      ],
      stats: {
        requests: 40,
        error_count: 2,
        error_rate_percent: 5,
        tiny_count: 35,
        tiny_ratio_percent: 92,
        avg_tokens: 24,
        models_probe_count: 22,
        distinct_models: 10,
        distinct_ips: 7,
        distinct_uas: 5,
        active_hours: 3,
        violations: 0,
        same_ip_max_users: 1,
        total_quota: 5000,
      },
      sample_ips: ['198.51.100.1', '198.51.100.2'],
      sample_uas: ['curl/8.5.0', 'SillyTavern/1.12'],
      sample_models: ['gpt-4o', 'claude-sonnet-4'],
      temp_blocked_until: 0,
      last_seen: 1760000000,
    },
  ],
  tokens: [
    {
      token_id: 55,
      token_name: 'shared-key',
      token_status: 1,
      user_id: 101,
      username: 'probe-reseller',
      score: 70,
      level: 'high',
      categories: ['distribution'],
      triggers: [
        {
          rule: 'multi_ip',
          category: 'distribution',
          weight: 40,
          action: 'alert',
          value: '7',
          threshold: '>=5 IPs',
        },
      ],
      stats: {
        requests: 40,
        error_count: 0,
        error_rate_percent: 0,
        tiny_count: 35,
        tiny_ratio_percent: 87,
        avg_tokens: 24,
        models_probe_count: 22,
        distinct_models: 10,
        distinct_ips: 7,
        distinct_uas: 5,
        active_hours: 3,
        violations: 0,
        same_ip_max_users: 0,
        total_quota: 5000,
      },
      sample_ips: ['198.51.100.1'],
      sample_uas: ['curl/8.5.0'],
      sample_models: ['gpt-4o'],
      temp_blocked_until: 0,
      last_seen: 1760000000,
    },
  ],
  ip_clusters: [
    {
      ip: '203.0.113.77',
      distinct_users: 3,
      total_requests: 60,
      users: [
        { user_id: 201, username: 'farm-1', requests: 20 },
        { user_id: 202, username: 'farm-2', requests: 20 },
        { user_id: 203, username: 'farm-3', requests: 20 },
      ],
      last_seen: 1760000000,
    },
  ],
  active_blocks: [],
  recent_events: [],
}

const sampleConfigPayload: RiskControlConfigPayload = {
  can_edit: true,
  config: {
    enabled: true,
    window_minutes: 15,
    scan_hours: 24,
    temp_block_minutes: 30,
    auto_disable_after_blocks: 0,
    exempt_user_ids: '1',
    relay_user_agents: ['new-api', 'one-api'],
    rules: {
      models_probe: {
        enabled: true,
        action: 'alert',
        weight: 30,
        min_count: 15,
      },
      model_sweep: {
        enabled: true,
        action: 'alert',
        weight: 35,
        min_distinct_models: 8,
        max_avg_tokens: 120,
      },
      tiny_probe_ratio: {
        enabled: true,
        action: 'alert',
        weight: 25,
        min_requests: 12,
        max_tokens_per_req: 80,
        min_ratio_percent: 75,
      },
      error_burst: {
        enabled: true,
        action: 'alert',
        weight: 25,
        min_errors: 15,
        min_error_rate_percent: 60,
      },
      multi_ip: {
        enabled: true,
        action: 'alert',
        weight: 40,
        min_distinct_ips: 5,
      },
      multi_ua: {
        enabled: true,
        action: 'alert',
        weight: 30,
        min_distinct_uas: 4,
      },
      relay_proxy: {
        enabled: true,
        action: 'alert',
        weight: 40,
        min_requests: 40,
        min_distinct_models: 4,
      },
      sustained_relay: {
        enabled: true,
        action: 'alert',
        weight: 35,
        min_active_hours: 16,
        min_requests: 150,
        min_distinct_models: 5,
        min_distinct_ips: 2,
      },
      policy_violation_burst: {
        enabled: true,
        action: 'alert',
        weight: 45,
        min_violations: 5,
      },
      same_ip_multi_account: {
        enabled: true,
        action: 'alert',
        weight: 35,
        min_distinct_users: 3,
      },
    },
  },
}

function renderRiskControl() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <RiskControl />
    </QueryClientProvider>
  )
}

describe('RiskControl page', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    getRiskOverviewMock.mockResolvedValue(sampleOverview)
    getRiskConfigMock.mockResolvedValue(sampleConfigPayload)
    updateRiskConfigMock.mockResolvedValue(sampleConfigPayload.config)
    executeRiskActionMock.mockResolvedValue(undefined)
  })

  it('renders flagged user evidence and submits temporary block confirmation', async () => {
    renderRiskControl()

    expect(await screen.findByText('probe-reseller')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Inspect evidence' }))
    expect(await screen.findByText('198.51.100.1')).toBeInTheDocument()
    expect(screen.getByText('/v1/models probed 22 times')).toBeInTheDocument()

    fireEvent.click(
      screen.getByRole('button', { name: 'Temporary Block User' })
    )
    const blockBtn = await screen.findByRole('button', { name: 'Block Now' })
    fireEvent.click(blockBtn)

    await waitFor(() => {
      expect(executeRiskActionMock).toHaveBeenCalledWith(
        expect.objectContaining({
          action: 'temp_block_user',
          user_id: 101,
          duration_minutes: 30,
        })
      )
    })
  })

  it('switches to rules tab and saves updated risk control settings', async () => {
    renderRiskControl()

    const rulesTab = await screen.findByRole('tab', {
      name: 'Rules & Whitelist',
    })
    fireEvent.click(rulesTab)

    const autoDisableInput = await screen.findByLabelText(
      'Auto Disable After Temp Blocks'
    )
    fireEvent.change(autoDisableInput, { target: { value: '3' } })

    const saveBtn = await screen.findByRole('button', { name: 'Save Rules' })
    fireEvent.click(saveBtn)

    await waitFor(() => {
      expect(updateRiskConfigMock).toHaveBeenCalledWith(
        expect.objectContaining({
          enabled: true,
          window_minutes: 15,
          auto_disable_after_blocks: 3,
          relay_user_agents: ['new-api', 'one-api'],
        })
      )
    })
  })
})
