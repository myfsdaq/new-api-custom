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
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance, type i18n } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { UserTokenLimitsPanel } from '../user-token-limits-panel'

let testI18n: i18n

function renderPanel() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <I18nextProvider i18n={testI18n}>
      <QueryClientProvider client={client}>
        <UserTokenLimitsPanel />
      </QueryClientProvider>
    </I18nextProvider>
  )
}

beforeEach(async () => {
  testI18n = createInstance()
  await testI18n.init({
    lng: 'en',
    fallbackLng: 'en',
    resources: { en: { translation: {} } },
    interpolation: { escapeValue: false },
  })
  vi.restoreAllMocks()
})

describe('UserTokenLimitsPanel', () => {
  it('renders nothing when display is disabled', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        success: true,
        data: {
          enabled: false,
          date: '',
          reset_at: 0,
          user_daily: {
            enabled: false,
            limit: 0,
            used_tokens: 0,
            remaining_tokens: 0,
            exempt: false,
            limited: false,
            reset_at: 0,
          },
          site_daily: {
            enabled: false,
            limit: 0,
            used_tokens: 0,
            remaining_tokens: 0,
            limited: false,
            reset_at: 0,
          },
          user_models: [],
          site_models: [],
        },
      },
    })

    const { container } = renderPanel()
    await waitFor(() =>
      expect(api.get).toHaveBeenCalledWith('/api/user/token_limits', {
        disableDuplicate: true,
      })
    )
    expect(container.firstChild).toBeNull()
  })

  it('displays daily limits, model limits, remaining tokens, statuses, and supports refresh', async () => {
    const resetAt = Date.now() + 4 * 60 * 60 * 1000
    const get = vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        success: true,
        data: {
          enabled: true,
          date: '2026-12-28',
          reset_at: resetAt,
          user_daily: {
            enabled: true,
            limit: 1000,
            used_tokens: 400,
            remaining_tokens: 600,
            exempt: false,
            limited: false,
            reset_at: resetAt,
          },
          site_daily: {
            enabled: true,
            limit: 5000,
            used_tokens: 5000,
            remaining_tokens: 0,
            limited: true,
            reset_at: resetAt,
          },
          user_models: [
            {
              model: 'kimi-k3.2',
              limit: 200,
              used_tokens: 250,
              remaining_tokens: 0,
              exempt: true,
              limited: false,
              reset_at: resetAt,
            },
          ],
          site_models: [
            {
              model: 'deepseek-v4',
              limit: 10000,
              used_tokens: 0,
              remaining_tokens: 10000,
              started_at: 0,
              reset_at: 0,
              limited: false,
            },
          ],
        },
      },
    })

    const user = userEvent.setup()
    renderPanel()

    expect(await screen.findByText('Token Usage & Limits')).toBeVisible()
    expect(screen.getByText('400 / 1,000')).toBeVisible()
    expect(screen.getByText('Remaining: 600')).toBeVisible()
    expect(screen.getByText('5,000 / 5,000')).toBeVisible()
    expect(screen.getByText('Remaining: 0')).toBeVisible()
    expect(screen.getByText('Limit reached')).toBeVisible()
    expect(screen.getByText('Exempt')).toBeVisible()
    expect(screen.getByText('Not started')).toBeVisible()
    expect(screen.getByText('Remaining: 10,000')).toBeVisible()

    await user.click(screen.getByRole('button', { name: 'Refresh status' }))
    await waitFor(() => expect(get).toHaveBeenCalledTimes(2))
  })
})
