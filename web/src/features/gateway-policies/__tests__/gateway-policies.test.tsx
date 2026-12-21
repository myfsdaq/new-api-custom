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

import { GatewayPolicies } from '../index'
import type {
  GatewayPolicyConfigPayload,
  GatewayPolicyStatusPayload,
} from '../types'

const getConfigMock = vi.fn()
const updateConfigMock = vi.fn()
const getStatusMock = vi.fn()
const resetCooldownMock = vi.fn()

vi.mock('../api', () => ({
  getGatewayPolicyConfig: (...args: unknown[]) => getConfigMock(...args),
  updateGatewayPolicyConfig: (...args: unknown[]) => updateConfigMock(...args),
  getGatewayPolicyStatus: (...args: unknown[]) => getStatusMock(...args),
  resetGatewayChannelCooldown: (...args: unknown[]) =>
    resetCooldownMock(...args),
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

const sampleConfigPayload: GatewayPolicyConfigPayload = {
  can_edit: true,
  config: {
    scoped_client_restriction: {
      enabled: true,
      rules: [
        {
          id: 'cr_1',
          name: 'VIP Claude Code Fallback',
          enabled: true,
          scope_type: 'group',
          target: 'vip',
          mode: 'allow',
          presets: ['claude-code'],
          patterns: '',
          action: 'fallback_group',
          fallback_group: 'default',
          exempt_user_ids: '',
        },
      ],
    },
    rolling_quota: {
      enabled: true,
      short_window_hours: 5,
      exempt_user_ids: '',
      global: {
        short_window_quota: 500000,
        weekly_quota: 2500000,
        monthly_quota: 10000000,
      },
      group_rules: [],
    },
    token_limits: {
      enabled: true,
      default: {
        rpm: 60,
        tpm: 100000,
        max_concurrency: 5,
        daily_quota: 1000000,
      },
      overrides: [],
    },
    channel_cooldown: {
      enabled: true,
      cooldown_status_codes: [429, 502, 503, 504, 529],
      immediate_on_429: true,
      failure_threshold: 2,
      failure_window_seconds: 60,
      base_cooldown_seconds: 30,
      max_cooldown_seconds: 600,
      prevent_permanent_disable_on_429: true,
      fallback_when_all_cooling: true,
    },
    agent_bridge: {
      enabled: true,
      strip_thinking_on_non_thinking_models: true,
      strip_thinking_model_patterns: ['*haiku*'],
      ensure_anthropic_prompt_cache: true,
      strip_anthropic_beta_headers: false,
      blocked_beta_headers: [],
      normalize_openai_responses_tools: false,
      force_stream_include_usage: true,
      rules: [],
    },
  },
}

const sampleStatus: GatewayPolicyStatusPayload = {
  active_cooldowns: [
    {
      channel_id: 9,
      channel_name: 'Anthropic-Main',
      status_code: 429,
      reason: 'rate limit exceeded',
      consecutive_failures: 1,
      trip_count: 1,
      tripped_at: 1760000000,
      cooldown_until: 1760000030,
      remaining_seconds: 25,
    },
  ],
  limits_stats: {
    tracked_rolling_users: 4,
    tracked_tokens: 6,
    active_token_in_flight: 2,
  },
}

function renderPolicies() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <GatewayPolicies />
    </QueryClientProvider>
  )
}

describe('GatewayPolicies page', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    getConfigMock.mockResolvedValue(sampleConfigPayload)
    updateConfigMock.mockResolvedValue(sampleConfigPayload.config)
    getStatusMock.mockResolvedValue(sampleStatus)
    resetCooldownMock.mockResolvedValue(1)
  })

  it('renders scoped client rules and saves policy updates', async () => {
    renderPolicies()

    expect(
      await screen.findByDisplayValue('VIP Claude Code Fallback')
    ).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Save Policies' }))

    await waitFor(() => {
      expect(updateConfigMock).toHaveBeenCalledWith(
        expect.objectContaining({
          scoped_client_restriction: expect.objectContaining({ enabled: true }),
          channel_cooldown: expect.objectContaining({ enabled: true }),
        })
      )
    })
  })

  it('displays active cooling-down channels and recovers one on click', async () => {
    renderPolicies()

    const cooldownTab = await screen.findByRole('tab', {
      name: /Channel Cooldown/,
    })
    fireEvent.click(cooldownTab)

    expect(await screen.findByText('Anthropic-Main')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Recover Now' }))

    await waitFor(() => {
      expect(resetCooldownMock).toHaveBeenCalledWith(9)
    })
  })
})
