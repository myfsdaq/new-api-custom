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
import type { UpdateOptionRequest } from '../../types'
import { BasicAuthSection } from '../basic-auth-section'
import { RegistrationCodeSection } from '../registration-codes/registration-code-section'

const authDefaults = {
  PasswordLoginEnabled: true,
  PasswordRegisterEnabled: true,
  EmailVerificationEnabled: false,
  RegisterEnabled: true,
  RegistrationCodeRequired: false,
  EmailDomainRestrictionEnabled: false,
  EmailAliasRestrictionEnabled: false,
  EmailDomainWhitelist: '',
}

let testI18n: i18n

function TestProviders({ children }: { children: React.ReactNode }) {
  const [client] = useState(
    () => new QueryClient({ defaultOptions: { mutations: { retry: false } } })
  )
  return (
    <I18nextProvider i18n={testI18n}>
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    </I18nextProvider>
  )
}

function AuthFixture() {
  const [container, setContainer] = useState<HTMLDivElement | null>(null)
  return (
    <TestProviders>
      <div ref={setContainer} />
      <SettingsPageProvider actionsContainer={container}>
        <BasicAuthSection defaultValues={authDefaults} />
      </SettingsPageProvider>
    </TestProviders>
  )
}

async function renderWithRouter(component: React.ReactNode) {
  const route = createRootRoute({ component: () => component })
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

describe('Registration code settings', () => {
  it('saves RegistrationCodeRequired when the switch is enabled', async () => {
    const put = vi.spyOn(api, 'put').mockImplementation(async () => {
      return { data: { success: true, message: '' } } as never
    })
    const user = userEvent.setup()
    await renderWithRouter(<AuthFixture />)
    await user.click(
      screen.getByRole('switch', { name: 'Registration Code Required' })
    )
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
    expect(put).toHaveBeenCalledWith('/api/option/', {
      key: 'RegistrationCodeRequired',
      value: true,
    } satisfies UpdateOptionRequest)
  })

  it('lists codes and posts the generate form with the requested options', async () => {
    const existingCode = {
      id: 1,
      code: 'EXISTINGCODE1234',
      status: 1,
      max_uses: 1,
      used_count: 0,
      expires_at: 0,
      created_by: 1,
      created_at: 1700000000,
    }
    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        success: true,
        data: { page: 1, page_size: 10, total: 1, items: [existingCode] },
      },
    } as never)
    const generatedCodes = [
      { ...existingCode, id: 2, code: 'NEWCODE000001' },
      { ...existingCode, id: 3, code: 'NEWCODE000002' },
    ]
    const post = vi.spyOn(api, 'post').mockResolvedValue({
      data: { success: true, data: generatedCodes },
    } as never)
    const user = userEvent.setup()
    render(
      <TestProviders>
        <RegistrationCodeSection />
      </TestProviders>
    )

    expect(await screen.findByText('EXISTINGCODE1234')).toBeInTheDocument()
    await user.type(
      screen.getByLabelText('Quantity'),
      '{backspace}2'
    )
    await user.click(screen.getByRole('button', { name: 'Generate' }))

    await waitFor(() => expect(post).toHaveBeenCalledTimes(1))
    expect(post).toHaveBeenCalledWith('/api/registration_code/generate', {
      count: 2,
      max_uses: 1,
      expires_in_days: 0,
    })
    expect(await screen.findByText('Newly generated codes')).toBeInTheDocument()
    expect(screen.getByText(/NEWCODE000001/)).toBeInTheDocument()
    expect(screen.getByText(/NEWCODE000002/)).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Copy all newly generated codes' })
    ).toBeInTheDocument()
  })
})
