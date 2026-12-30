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
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance, type i18n } from 'i18next'
import { useState } from 'react'
import { I18nextProvider } from 'react-i18next'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import zh from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'
import { formatTimestampToDate } from '@/lib/format'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { getOptionValue } from '../../hooks/use-system-options'
import { createModelTokenLimitsSchema } from '../lib/model-token-limits'
import { RateLimitSection } from '../rate-limit-section'

const defaults = {
  ModelRequestRateLimitEnabled: false,
  ModelRequestRateLimitDurationMinutes: 1,
  ModelRequestRateLimitCount: 0,
  ModelRequestRateLimitSuccessCount: 1000,
  ModelRequestRateLimitGroup: '',
  UserConcurrencyLimitEnabled: false,
  UserConcurrencyLimitMax: 10,
  UserConcurrencyLimitExemptions: '',
  UserDailyTokenLimitEnabled: false,
  UserDailyTokenLimit: 1000000,
  UserDailyTokenLimitExemptions: '',
  UserDailyTokenResetTime: '00:00',
  SiteDailyTokenLimitEnabled: false,
  SiteDailyTokenLimit: 10000000,
  SiteDailyTokenResetTime: '00:00',
  SiteModelTokenLimits: [],
  UserModelDailyTokenLimits: [],
  UserModelDailyTokenLimitExemptions: '',
  UserModelDailyTokenResetTime: '00:00',
  UserTokenLimitsDisplayEnabled: false,
}

let testI18n: i18n

function Fixture(props: {
  limits?: string
  userModelLimits?: string
  userModelExemptions?: string
}) {
  const [container, setContainer] = useState<HTMLDivElement | null>(null)
  const [client] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: { retry: false },
          mutations: { retry: false },
        },
      })
  )
  const optionEntries: Array<{ key: string; value: string }> = []
  if (props.limits) {
    optionEntries.push({ key: 'SiteModelTokenLimits', value: props.limits })
  }
  if (props.userModelLimits) {
    optionEntries.push({
      key: 'UserModelDailyTokenLimits',
      value: props.userModelLimits,
    })
  }
  if (props.userModelExemptions) {
    optionEntries.push({
      key: 'UserModelDailyTokenLimitExemptions',
      value: props.userModelExemptions,
    })
  }
  return (
    <I18nextProvider i18n={testI18n}>
      <QueryClientProvider client={client}>
        <div ref={setContainer} />
        <SettingsPageProvider actionsContainer={container}>
          <RateLimitSection
            defaultValues={getOptionValue(optionEntries, defaults)}
          />
        </SettingsPageProvider>
      </QueryClientProvider>
    </I18nextProvider>
  )
}

async function renderSettings(
  limits?: string,
  userModelLimits?: string,
  userModelExemptions?: string
) {
  const route = createRootRoute({
    component: () => (
      <Fixture
        limits={limits}
        userModelLimits={userModelLimits}
        userModelExemptions={userModelExemptions}
      />
    ),
  })
  const router = createRouter({
    routeTree: route,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  render(<RouterProvider router={router} />)
}

beforeEach(async () => {
  testI18n = createInstance()
  await testI18n.init({
    lng: 'en',
    fallbackLng: 'en',
    resources: { en: { translation: {} }, zh },
    interpolation: { escapeValue: false },
  })
  vi.restoreAllMocks()
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/option/daily_token_usage') {
      return {
        data: {
          success: true,
          data: {
            date: '2026-12-25',
            reset_at: Date.now() + 8 * 60 * 60 * 1000,
            user_enabled: false,
            user_limit: 1000000,
            site_enabled: false,
            site_limit: 10000000,
            site_used: 0,
            site_limited: false,
            active_users: 0,
            limited_users: 0,
            users: [],
          },
        },
      }
    }
    return { data: { success: true, data: [] } }
  })
})

describe('Site-wide model token limits', () => {
  it('starts empty and saves a trimmed model and numeric limit without enabling other limits', async () => {
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = userEvent.setup()
    await renderSettings()
    expect(screen.queryByLabelText('Model name')).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Add model' }))
    const name = screen.getByLabelText('Model name')
    expect(name).toHaveFocus()
    await user.type(name, ' kimi-k3.1-pro ')
    await user.tab()
    expect(screen.getByLabelText('Token limit per 24 hours')).toHaveFocus()
    await user.keyboard('300000000')
    await user.click(screen.getByRole('button', { name: 'Save rate limits' }))
    await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
    expect(put).toHaveBeenCalledWith('/api/option/', {
      key: 'SiteModelTokenLimits',
      value: '[{"model":"kimi-k3.1-pro","limit":300000000}]',
    })
  })

  it('edits a saved limit, removes another model and sends [] after removing the last one', async () => {
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = userEvent.setup()
    await renderSettings(
      '[{"model":"@cf/test","limit":1},{"model":"imagen@001","limit":20}]'
    )
    await user.click(screen.getByRole('button', { name: 'Delete Model 1' }))
    expect(screen.getByLabelText('Model name')).toHaveValue('imagen@001')
    const amount = screen.getByLabelText('Token limit per 24 hours')
    await user.clear(amount)
    await user.type(amount, '1000000000000')
    await user.click(screen.getByRole('button', { name: 'Save rate limits' }))
    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/api/option/', {
        key: 'SiteModelTokenLimits',
        value: '[{"model":"imagen@001","limit":1000000000000}]',
      })
    )
    await user.click(screen.getByRole('button', { name: 'Delete Model 1' }))
    await user.click(screen.getByRole('button', { name: 'Save rate limits' }))
    await waitFor(() =>
      expect(put).toHaveBeenLastCalledWith('/api/option/', {
        key: 'SiteModelTokenLimits',
        value: '[]',
      })
    )
  })

  it('does not resave an unchanged list when the daily switch changes', async () => {
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = userEvent.setup()
    await renderSettings('[{"model":"@cf/test","limit":1}]')
    await user.click(
      screen.getByRole('switch', { name: 'Enable site-wide daily token limit' })
    )
    await user.click(screen.getByRole('button', { name: 'Save rate limits' }))
    await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
    expect(put).toHaveBeenCalledWith('/api/option/', {
      key: 'SiteDailyTokenLimitEnabled',
      value: true,
    })
  })

  it('flags duplicate names and fractional limits without saving any options', async () => {
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = userEvent.setup()
    await renderSettings('[{"model":"@cf/test","limit":1}]')
    await user.click(screen.getByRole('button', { name: 'Add model' }))
    const duplicate = screen.getAllByLabelText('Model name')[1]
    const amount = screen.getAllByLabelText('Token limit per 24 hours')[1]
    await user.type(duplicate, ' @CF/Test ')
    await user.type(amount, '1.5')
    await user.click(screen.getByRole('button', { name: 'Save rate limits' }))
    expect(await screen.findByText('Model name already exists')).toBeVisible()
    expect(duplicate).toHaveAttribute('aria-invalid', 'true')
    expect(amount).toHaveAttribute('aria-invalid', 'true')
    expect(put).not.toHaveBeenCalled()
    await user.type(screen.getAllByLabelText('Model name')[0], '2')
    await waitFor(() =>
      expect(duplicate).toHaveAttribute('aria-invalid', 'false')
    )
  })

  it('preserves the draft and displays the server error when saving fails', async () => {
    vi.spyOn(api, 'put').mockResolvedValue({
      data: { success: false, message_key: 'Invalid model token limits' },
    })
    const user = userEvent.setup()
    await renderSettings('[{"model":"imagen@001","limit":1}]')
    await user.type(screen.getByLabelText('Model name'), '2')
    await user.click(screen.getByRole('button', { name: 'Save rate limits' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Invalid model token limits'
    )
    expect(screen.getByLabelText('Model name')).toHaveValue('imagen@0012')
  })

  it('shows limited, active, idle, and unsaved model states with reset times', async () => {
    const futureReset = Date.now() + 2 * 60 * 60 * 1000
    const startedAt = futureReset - 24 * 60 * 60 * 1000
    const activeReset = Date.now() + 6 * 60 * 60 * 1000
    const get = vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/api/option/daily_token_usage') {
        return {
          data: {
            success: true,
            data: {
              date: '2026-12-25',
              reset_at: activeReset,
              user_enabled: false,
              user_limit: 1000000,
              site_enabled: false,
              site_limit: 10000000,
              site_used: 0,
              site_limited: false,
              active_users: 0,
              limited_users: 0,
              users: [],
            },
          },
        }
      }
      return {
        data: {
          success: true,
          data: [
            {
              model: 'kimi-k3.1-pro',
              limit: 100,
              used_tokens: 100,
              started_at: startedAt,
              reset_at: futureReset,
              limited: true,
            },
            {
              model: 'gpt-5',
              limit: 1000,
              used_tokens: 250,
              started_at: activeReset - 24 * 60 * 60 * 1000,
              reset_at: activeReset,
              limited: false,
            },
            {
              model: 'claude-4',
              limit: 500,
              used_tokens: 0,
              started_at: 0,
              reset_at: 0,
              limited: false,
            },
          ],
        },
      }
    })
    const modelStatusCalls = () =>
      get.mock.calls.filter(
        ([url]) => url === '/api/option/model_token_limits/status'
      ).length
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = userEvent.setup()
    await renderSettings(
      '[{"model":"kimi-k3.1-pro","limit":100},{"model":"gpt-5","limit":1000},{"model":"claude-4","limit":500}]'
    )

    expect(await screen.findByText('1 limited')).toBeVisible()
    expect(screen.getByText('Limit reached')).toBeVisible()
    expect(screen.getByText('100 / 100')).toBeVisible()
    expect(
      screen.getByText(
        new RegExp(
          `Resets at ${formatTimestampToDate(futureReset, 'milliseconds').replaceAll(/[.*+?^${}()|[\]\\]/g, '\\$&')}`
        )
      )
    ).toBeVisible()
    expect(screen.getByText('Active')).toBeVisible()
    expect(screen.getByText('250 / 1,000')).toBeVisible()
    expect(screen.getByText('Not started')).toBeVisible()
    expect(
      screen.getByText('No active window. Starts on the next request.')
    ).toBeVisible()

    // Editing a saved limit keeps server-enforced status until saved.
    const kimiLimit = screen.getAllByLabelText('Token limit per 24 hours')[0]
    await user.clear(kimiLimit)
    await user.type(kimiLimit, '200')
    expect(screen.getByText('Limit reached')).toBeVisible()
    expect(screen.getByText('Unsaved')).toBeVisible()
    expect(screen.getByText('100 / 100')).toBeVisible()

    // Adding an unsaved row marks it as not yet tracked.
    await user.click(screen.getByRole('button', { name: 'Add model' }))
    await user.type(screen.getAllByLabelText('Model name')[3], 'new-model')
    expect(screen.getByText('Not saved')).toBeVisible()
    expect(screen.getByText('Save to start tracking this model.')).toBeVisible()

    // Refresh calls the status endpoint again.
    await user.click(
      screen.getAllByRole('button', { name: 'Refresh status' })[2]
    )
    await waitFor(() => expect(modelStatusCalls()).toBe(2))

    // Saving model limits invalidates and refetches status.
    await user.click(
      screen.getAllByRole('button', { name: 'Delete Model 4' })[0]
    )
    await user.click(screen.getByRole('button', { name: 'Save rate limits' }))
    await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
    await waitFor(() => expect(modelStatusCalls()).toBe(3))
  })

  it('adjusts and resets used tokens inline for a saved model without saving rate limits', async () => {
    const futureReset = Date.now() + 2 * 60 * 60 * 1000
    const startedAt = futureReset - 24 * 60 * 60 * 1000
    let usedTokens = 100
    const get = vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/api/option/daily_token_usage') {
        return {
          data: {
            success: true,
            data: {
              date: '2026-12-25',
              reset_at: futureReset,
              user_enabled: false,
              user_limit: 1000000,
              site_enabled: false,
              site_limit: 10000000,
              site_used: 0,
              site_limited: false,
              active_users: 0,
              limited_users: 0,
              users: [],
            },
          },
        }
      }
      return {
        data: {
          success: true,
          data: [
            {
              model: 'kimi-k3.1-pro',
              limit: 100,
              used_tokens: usedTokens,
              started_at: startedAt,
              reset_at: futureReset,
              limited: usedTokens >= 100,
            },
          ],
        },
      }
    })
    const put = vi.spyOn(api, 'put').mockImplementation(async (_url, body) => {
      const next = (body as { used_tokens: number }).used_tokens
      usedTokens = next
      return {
        data: {
          success: true,
          data: {
            model: 'kimi-k3.1-pro',
            limit: 100,
            used_tokens: next,
            started_at: startedAt,
            reset_at: futureReset,
            limited: next >= 100,
          },
        },
      }
    })
    const user = userEvent.setup()
    await renderSettings('[{"model":"kimi-k3.1-pro","limit":100}]')

    expect(await screen.findByText('Limit reached')).toBeVisible()
    await user.click(screen.getByRole('button', { name: 'Adjust usage' }))
    const input = screen.getByLabelText('Used tokens')
    expect(input).toHaveValue(100)

    // Invalid fractional value shows inline validation and does not call API.
    await user.clear(input)
    await user.type(input, '1.5')
    await user.click(screen.getByRole('button', { name: 'Apply' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Enter a non-negative integer'
    )
    expect(put).not.toHaveBeenCalled()

    // Applying a lower integer updates used tokens and clears the limit badge.
    await user.clear(input)
    await user.type(input, '40')
    await user.click(screen.getByRole('button', { name: 'Apply' }))
    await waitFor(() =>
      expect(put).toHaveBeenCalledWith(
        '/api/option/model_token_limits/used_tokens',
        { model: 'kimi-k3.1-pro', used_tokens: 40 }
      )
    )
    expect(await screen.findByText('40 / 100')).toBeVisible()
    expect(screen.getByText('Active')).toBeVisible()

    // Reset to 0 submits 0 immediately and refreshes statuses.
    await user.click(screen.getByRole('button', { name: 'Adjust usage' }))
    await user.click(screen.getByRole('button', { name: 'Reset to 0' }))
    await waitFor(() =>
      expect(put).toHaveBeenLastCalledWith(
        '/api/option/model_token_limits/used_tokens',
        { model: 'kimi-k3.1-pro', used_tokens: 0 }
      )
    )
    expect(await screen.findByText('0 / 100')).toBeVisible()
    expect(
      get.mock.calls.filter(
        ([url]) => url === '/api/option/model_token_limits/status'
      )
    ).toHaveLength(3)
  })

  it('shows a retryable error banner without blocking editing when status loading fails', async () => {
    let modelAttempt = 0
    const get = vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/api/option/daily_token_usage') {
        return {
          data: {
            success: true,
            data: {
              date: '2026-12-25',
              reset_at: Date.now() + 8 * 60 * 60 * 1000,
              user_enabled: false,
              user_limit: 1000000,
              site_enabled: false,
              site_limit: 10000000,
              site_used: 0,
              site_limited: false,
              active_users: 0,
              limited_users: 0,
              users: [],
            },
          },
        }
      }
      modelAttempt += 1
      if (modelAttempt === 1) {
        return {
          data: {
            success: false,
            message_key: 'Failed to load model token limit statuses',
          },
        }
      }
      return {
        data: {
          success: true,
          data: [
            {
              model: 'kimi-k3.1-pro',
              limit: 100,
              used_tokens: 0,
              started_at: 0,
              reset_at: 0,
              limited: false,
            },
          ],
        },
      }
    })
    const user = userEvent.setup()
    await renderSettings('[{"model":"kimi-k3.1-pro","limit":100}]')

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Failed to load model token limit statuses'
    )
    expect(screen.getByLabelText('Model name')).toBeEnabled()
    await user.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findByText('Not started')).toBeVisible()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(
      get.mock.calls.filter(
        ([url]) => url === '/api/option/model_token_limits/status'
      )
    ).toHaveLength(2)
  })

  it('shows today token usage per user and total pool with filtering and retry', async () => {
    const resetAt = Date.now() + 6 * 60 * 60 * 1000
    let attempt = 0
    const get = vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/api/option/daily_token_usage') {
        attempt += 1
        if (attempt === 1) {
          return {
            data: {
              success: false,
              message_key: 'Failed to load daily token usage',
            },
          }
        }
        return {
          data: {
            success: true,
            data: {
              date: '2026-12-25',
              reset_at: resetAt,
              user_enabled: true,
              user_limit: 500,
              site_enabled: true,
              site_limit: 2000,
              site_used: 1500,
              site_limited: false,
              active_users: 3,
              limited_users: 1,
              users: [
                {
                  user_id: 1,
                  username: 'root',
                  display_name: 'Admin',
                  used_tokens: 800,
                  exempt: true,
                  limited: false,
                },
                {
                  user_id: 42,
                  username: 'alice',
                  display_name: 'Alice',
                  used_tokens: 600,
                  exempt: false,
                  limited: true,
                },
                {
                  user_id: 44,
                  username: '',
                  display_name: '',
                  used_tokens: 100,
                  exempt: false,
                  limited: false,
                },
              ],
            },
          },
        }
      }
      return { data: { success: true, data: [] } }
    })
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = userEvent.setup()
    await renderSettings()

    const alerts = await screen.findAllByRole('alert')
    expect(alerts[0]).toHaveTextContent('Failed to load daily token usage')
    await user.click(screen.getAllByRole('button', { name: 'Retry' })[0])

    expect(await screen.findByText('3 users')).toBeVisible()
    expect(screen.getByText('1 limited')).toBeVisible()
    expect(screen.getByText('1,500 / 2,000')).toBeVisible()
    expect(screen.getByText('Admin')).toBeVisible()
    expect(screen.getByText('Exempt')).toBeVisible()
    expect(screen.getByText('600 / 500')).toBeVisible()
    expect(screen.getByText('Limit reached')).toBeVisible()
    expect(screen.getByText('UID 44')).toBeVisible()

    // Filter narrows the user table by UID or username.
    const filter = screen.getByLabelText('Filter by UID or username')
    await user.type(filter, 'alice')
    expect(screen.getByText('Alice')).toBeVisible()
    expect(screen.queryByText('Admin')).not.toBeInTheDocument()
    await user.clear(filter)
    await user.type(filter, 'missing')
    expect(screen.getByText('No matching users.')).toBeVisible()

    // Saving a daily token option refetches daily usage.
    await user.click(
      screen.getByRole('switch', {
        name: 'Enable site-wide daily token limit',
      })
    )
    expect(screen.getByText('Unsaved')).toBeVisible()
    await user.click(screen.getByRole('button', { name: 'Save rate limits' }))
    await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
    await waitFor(() =>
      expect(
        get.mock.calls.filter(
          ([url]) => url === '/api/option/daily_token_usage'
        )
      ).toHaveLength(3)
    )
  })

  const schema = createModelTokenLimitsSchema((key) => key)
  it.each([
    ' ',
    'model@key:value',
    'model@key_1-other:',
    'a\u0001b',
    '模'.repeat(64),
  ])('rejects an invalid base name: %s', (model) => {
    expect(schema.safeParse([{ model, limit: 1 }]).success).toBe(false)
  })
  it.each([0, -1, 1.2, 1_000_000_000_001])(
    'rejects an invalid token limit: %s',
    (limit) => {
      expect(schema.safeParse([{ model: 'a', limit }]).success).toBe(false)
    }
  )
  it('allows 1,000 unique models but rejects a longer list', () => {
    const rows = Array.from({ length: 1000 }, (_, i) => ({
      model: `m${i}`,
      limit: 1,
    }))
    expect(schema.safeParse(rows).success).toBe(true)
    expect(schema.safeParse([...rows, { model: 'x', limit: 1 }]).success).toBe(
      false
    )
  })
})

describe('Per-user concurrency settings', () => {
  it('saves the unified limit and exempt UIDs when enabled', async () => {
    const put = vi.spyOn(api, 'put').mockResolvedValue({
      data: { success: true, message: '' },
    } as never)
    const user = userEvent.setup()
    await renderSettings()

    await user.click(
      screen.getByRole('switch', {
        name: 'Enable per-user concurrency limiting',
      })
    )
    fireEvent.change(
      screen.getByLabelText('Max concurrent requests per user'),
      { target: { value: '3' } }
    )
    await user.type(screen.getByLabelText('Excluded user IDs'), '7, 42')
    await user.click(screen.getByRole('button', { name: 'Save rate limits' }))

    await waitFor(() => expect(put).toHaveBeenCalledTimes(3))
    expect(
      put.mock.calls.map(([, body]) => (body as { value: unknown }).value)
    ).toEqual([true, 3, '7, 42'])
  })

  it('saves per-user and site-wide daily token limits', async () => {
    const put = vi.spyOn(api, 'put').mockResolvedValue({
      data: { success: true, message: '' },
    } as never)
    const user = userEvent.setup()
    await renderSettings()

    await user.click(
      screen.getByRole('switch', {
        name: 'Enable daily token limit per user',
      })
    )
    fireEvent.change(screen.getByLabelText('Daily token limit per user'), {
      target: { value: '100000' },
    })
    await user.type(screen.getByLabelText('Daily token exempt user IDs'), '7')
    await user.click(
      screen.getByRole('switch', {
        name: 'Enable site-wide daily token limit',
      })
    )
    fireEvent.change(screen.getByLabelText('Site-wide daily token limit'), {
      target: { value: '1000000' },
    })
    await user.click(screen.getByRole('button', { name: 'Save rate limits' }))

    expect(put).toHaveBeenCalledTimes(5)
    expect(
      put.mock.calls.map(([, body]) => (body as { value: unknown }).value)
    ).toEqual([true, 100000, '7', true, 1000000])
  })

  it('toggles and saves user-facing token limits display switch', async () => {
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = userEvent.setup()
    await renderSettings()

    await user.click(
      screen.getByRole('switch', { name: 'Show token limits to users' })
    )
    await user.click(screen.getByRole('button', { name: 'Save rate limits' }))

    await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
    expect(put).toHaveBeenCalledWith('/api/option/', {
      key: 'UserTokenLimitsDisplayEnabled',
      value: true,
    })
  })

  it('saves independent daily reset times and adjusts a site model reset time inline', async () => {
    const futureReset = Date.now() + 6 * 60 * 60 * 1000
    const startedAt = futureReset - 24 * 60 * 60 * 1000
    const pad = (n: number) => String(n).padStart(2, '0')
    const targetDate = new Date(Date.now() + 12 * 60 * 60 * 1000)
    targetDate.setSeconds(0, 0)
    const targetInput = `${targetDate.getFullYear()}-${pad(targetDate.getMonth() + 1)}-${pad(targetDate.getDate())}T${pad(targetDate.getHours())}:${pad(targetDate.getMinutes())}`

    vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/api/option/daily_token_usage') {
        return {
          data: {
            success: true,
            data: {
              date: '2026-12-30',
              reset_at: futureReset,
              user_reset_at: futureReset,
              user_reset_time: '00:00',
              site_reset_time: '00:00',
              user_enabled: false,
              user_limit: 1000000,
              site_enabled: false,
              site_limit: 10000000,
              site_used: 0,
              site_limited: false,
              active_users: 0,
              limited_users: 0,
              users: [],
            },
          },
        }
      }
      if (url === '/api/option/model_token_limits/status') {
        return {
          data: {
            success: true,
            data: [
              {
                model: 'deepseek-v4.1-flash-1214',
                limit: 500,
                used_tokens: 120,
                started_at: startedAt,
                reset_at: futureReset,
                limited: false,
              },
            ],
          },
        }
      }
      return { data: { success: true, data: [] } }
    })
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = userEvent.setup()

    await renderSettings('[{"model":"deepseek-v4.1-flash-1214","limit":500}]')

    expect(await screen.findByText('120 / 500')).toBeVisible()
    await user.click(screen.getByRole('button', { name: 'Adjust reset time' }))
    const resetInput = screen.getByLabelText('Next reset time')
    fireEvent.change(resetInput, { target: { value: '2020-01-01T08:00' } })
    await user.click(screen.getByRole('button', { name: 'Apply' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Reset time must be within the next 24 hours'
    )
    expect(put).not.toHaveBeenCalled()

    fireEvent.change(resetInput, { target: { value: targetInput } })
    await user.click(screen.getByRole('button', { name: 'Apply' }))
    await waitFor(() =>
      expect(put).toHaveBeenCalledWith(
        '/api/option/model_token_limits/reset_at',
        {
          model: 'deepseek-v4.1-flash-1214',
          reset_at: targetDate.getTime(),
        }
      )
    )

    fireEvent.change(screen.getByLabelText('Daily reset time (user)'), {
      target: { value: '08:00' },
    })
    fireEvent.change(screen.getByLabelText('Daily reset time (site pool)'), {
      target: { value: '09:30' },
    })
    fireEvent.change(
      screen.getByLabelText('Daily reset time (per-user models)'),
      { target: { value: '07:15' } }
    )
    await user.click(screen.getByRole('button', { name: 'Save rate limits' }))
    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/api/option/', {
        key: 'UserDailyTokenResetTime',
        value: '08:00',
      })
    )
    expect(put).toHaveBeenCalledWith('/api/option/', {
      key: 'SiteDailyTokenResetTime',
      value: '09:30',
    })
    expect(put).toHaveBeenCalledWith('/api/option/', {
      key: 'UserModelDailyTokenResetTime',
      value: '07:15',
    })
  })
})

describe('Per-user daily model token limits', () => {
  it('saves rules and exempt UIDs and renders per-user usage statuses', async () => {
    const resetAt = Date.now() + 6 * 60 * 60 * 1000
    const get = vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/api/option/user_model_daily_token_limits/status') {
        return {
          data: {
            success: true,
            data: [
              {
                model: 'kimi-k3.2-flash',
                limit: 500,
                date: '2026-12-28',
                reset_at: resetAt,
                active_users: 2,
                limited_users: 1,
                users: [
                  {
                    user_id: 42,
                    username: 'alice',
                    display_name: 'Alice',
                    used_tokens: 550,
                    exempt: false,
                    limited: true,
                  },
                  {
                    user_id: 1,
                    username: 'root',
                    display_name: 'Admin',
                    used_tokens: 900,
                    exempt: true,
                    limited: false,
                  },
                ],
              },
            ],
          },
        }
      }
      if (url === '/api/option/daily_token_usage') {
        return {
          data: {
            success: true,
            data: {
              date: '2026-12-28',
              reset_at: resetAt,
              user_enabled: false,
              user_limit: 1000000,
              site_enabled: false,
              site_limit: 10000000,
              site_used: 0,
              site_limited: false,
              active_users: 0,
              limited_users: 0,
              users: [],
            },
          },
        }
      }
      return { data: { success: true, data: [] } }
    })
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true } })
    const user = userEvent.setup()

    await renderSettings(
      undefined,
      '[{"model":"kimi-k3.2-flash","limit":500}]',
      '1'
    )

    expect(await screen.findByText('2 users')).toBeVisible()
    expect(screen.getAllByText('1 limited').length).toBeGreaterThanOrEqual(1)
    expect(screen.getByText('550 / 500')).toBeVisible()
    expect(screen.getByText('Exempt')).toBeVisible()
    expect(screen.getByText('Limit reached')).toBeVisible()

    // Adding a second model rule and updating exemptions saves both options and refreshes status.
    await user.click(
      screen.getByRole('button', { name: 'Add user model limit' })
    )
    const names = screen.getAllByLabelText('Model name')
    await user.type(names[1], 'deepseek-v4.1-flash-1214')
    const limits = screen.getAllByLabelText('Daily token limit per user')
    await user.type(limits[2], '1000')
    const exemptions = screen.getByLabelText(
      'Per-user model daily limit exempt user IDs'
    )
    await user.clear(exemptions)
    await user.type(exemptions, '1, 7')
    await user.click(screen.getByRole('button', { name: 'Save rate limits' }))

    await waitFor(() => expect(put).toHaveBeenCalledTimes(2))
    expect(put).toHaveBeenCalledWith('/api/option/', {
      key: 'UserModelDailyTokenLimits',
      value:
        '[{"model":"kimi-k3.2-flash","limit":500},{"model":"deepseek-v4.1-flash-1214","limit":1000}]',
    })
    expect(put).toHaveBeenCalledWith('/api/option/', {
      key: 'UserModelDailyTokenLimitExemptions',
      value: '1, 7',
    })
    await waitFor(() =>
      expect(
        get.mock.calls.filter(
          ([url]) => url === '/api/option/user_model_daily_token_limits/status'
        ).length
      ).toBeGreaterThanOrEqual(2)
    )
  })
})
