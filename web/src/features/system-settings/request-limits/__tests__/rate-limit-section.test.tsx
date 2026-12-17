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

import { SettingsPageProvider } from '../../components/settings-page-context'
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
  SiteDailyTokenLimitEnabled: false,
  SiteDailyTokenLimit: 10000000,
}

let testI18n: i18n

function Fixture() {
  const [container, setContainer] = useState<HTMLDivElement | null>(null)
  const [client] = useState(
    () => new QueryClient({ defaultOptions: { mutations: { retry: false } } })
  )
  return (
    <I18nextProvider i18n={testI18n}>
      <QueryClientProvider client={client}>
        <div ref={setContainer} />
        <SettingsPageProvider actionsContainer={container}>
          <RateLimitSection defaultValues={defaults} />
        </SettingsPageProvider>
      </QueryClientProvider>
    </I18nextProvider>
  )
}

async function renderSettings() {
  const route = createRootRoute({ component: Fixture })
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

    await waitFor(() => expect(put).toHaveBeenCalledTimes(5))
    expect(
      put.mock.calls.map(([, body]) => (body as { value: unknown }).value)
    ).toEqual([true, 100000, '7', true, 1000000])
  })
})
