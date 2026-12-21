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
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance, type i18n } from 'i18next'
import { useState } from 'react'
import { I18nextProvider } from 'react-i18next'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import zh from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { ClientRestrictionSection } from '../client-restriction-section'

const defaults = {
  ClientRestrictionEnabled: false,
  ClientRestrictionMode: 'block' as const,
  ClientRestrictionPresets: '',
  ClientRestrictionPatterns: '',
  ClientRestrictionExemptions: '',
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
          <ClientRestrictionSection defaultValues={defaults} />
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

describe('ClientRestrictionSection', () => {
  it('saves enabled state, presets, custom rules, and exempt UIDs', async () => {
    const put = vi.spyOn(api, 'put').mockResolvedValue({
      data: { success: true, message: '' },
    } as never)
    const user = userEvent.setup()
    await renderSettings()

    await user.click(
      screen.getByRole('switch', { name: 'Enable client restrictions' })
    )
    await user.click(screen.getByRole('checkbox', { name: 'Claude Code' }))
    await user.click(screen.getByRole('checkbox', { name: 'SillyTavern' }))
    await user.type(screen.getByLabelText('Custom matching rules'), 'my-agent')
    await user.type(
      screen.getByLabelText('Client restriction exempt user IDs'),
      '7'
    )
    await user.click(
      screen.getByRole('button', { name: 'Save client restrictions' })
    )

    await waitFor(() => expect(put).toHaveBeenCalledTimes(4))
    expect(
      put.mock.calls.map(([, body]) => [
        (body as { key: string }).key,
        (body as { value: unknown }).value,
      ])
    ).toEqual([
      ['ClientRestrictionEnabled', true],
      ['ClientRestrictionPresets', 'claude-code,sillytavern'],
      ['ClientRestrictionPatterns', 'my-agent'],
      ['ClientRestrictionExemptions', '7'],
    ])
  })
})
