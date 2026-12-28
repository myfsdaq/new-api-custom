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
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance, type i18n } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { downloadCsv } from '@/lib/csv'

import { UserCharts } from '../user-charts'

vi.mock('@visactor/react-vchart', () => ({
  VChart: () => <div data-testid='vchart' />,
}))

vi.mock('@visactor/vchart', () => ({
  ThemeManager: {
    setCurrentTheme: vi.fn(),
  },
}))

vi.mock('@/context/theme-provider', () => ({
  useTheme: () => ({ resolvedTheme: 'light' }),
}))

vi.mock('@/lib/csv', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/csv')>()
  return {
    ...actual,
    downloadCsv: vi.fn(),
  }
})

let testI18n: i18n

function renderUserCharts() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <I18nextProvider i18n={testI18n}>
      <QueryClientProvider client={client}>
        <UserCharts
          filters={{
            selectedRange: 7,
            timeGranularity: 'day',
            topUserLimit: 10,
          }}
          onFiltersChange={vi.fn()}
        />
      </QueryClientProvider>
    </I18nextProvider>
  )
}

function visibleUsernames() {
  const table = screen.getByRole('table')
  const rows = within(table).getAllByRole('row').slice(1)
  return rows.map((row) => within(row).getAllByRole('cell')[0].textContent)
}

beforeEach(async () => {
  testI18n = createInstance()
  await testI18n.init({
    lng: 'en',
    fallbackLng: 'en',
    resources: { en: { translation: {} } },
    interpolation: { escapeValue: false },
  })
  vi.clearAllMocks()
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: [
        {
          username: 'charlie',
          created_at: 1735689600,
          count: 5,
          quota: 0,
          prompt_tokens: 100,
          completion_tokens: 50,
          total_tokens: 150,
        },
        {
          username: 'alice',
          created_at: 1735689600,
          count: 20,
          quota: 0,
          prompt_tokens: 200,
          completion_tokens: 100,
          total_tokens: 300,
        },
        {
          username: 'bob',
          created_at: 1735689600,
          count: 2,
          quota: 0,
          prompt_tokens: 600,
          completion_tokens: 400,
          total_tokens: 1000,
        },
      ],
    },
  })
})

describe('UserCharts', () => {
  it('defaults to Total Tokens descending on zero-quota data and supports column sorting, search, and CSV export', async () => {
    const user = userEvent.setup()
    renderUserCharts()

    await waitFor(() =>
      expect(visibleUsernames()).toEqual(['bob', 'alice', 'charlie'])
    )

    const totalTokensHeader = screen
      .getByRole('button', { name: 'Total Tokens' })
      .closest('th')
    expect(totalTokensHeader).toHaveAttribute('aria-sort', 'descending')

    // Click Requests header -> descending, click again -> ascending.
    const requestsButton = screen.getByRole('button', { name: 'Requests' })
    await user.click(requestsButton)
    expect(requestsButton.closest('th')).toHaveAttribute(
      'aria-sort',
      'descending'
    )
    expect(visibleUsernames()).toEqual(['alice', 'charlie', 'bob'])

    await user.click(requestsButton)
    expect(requestsButton.closest('th')).toHaveAttribute(
      'aria-sort',
      'ascending'
    )
    expect(visibleUsernames()).toEqual(['bob', 'charlie', 'alice'])

    // Click Username header -> ascending alphabetically.
    const usernameButton = screen.getByRole('button', { name: 'Username' })
    await user.click(usernameButton)
    expect(usernameButton.closest('th')).toHaveAttribute(
      'aria-sort',
      'ascending'
    )
    expect(visibleUsernames()).toEqual(['alice', 'bob', 'charlie'])

    // Filter narrows rows and updates count badge.
    const filterInput = screen.getByLabelText('Filter by username')
    await user.type(filterInput, 'ali')
    expect(visibleUsernames()).toEqual(['alice'])
    expect(screen.getByText('1 / 3 users')).toBeVisible()

    // Export filtered users CSV and trend CSV.
    await user.click(screen.getByRole('button', { name: 'Export Users CSV' }))
    expect(downloadCsv).toHaveBeenCalledWith(
      'user-token-consumption-7d.csv',
      expect.arrayContaining([expect.stringContaining('alice')])
    )
    await user.click(screen.getByRole('button', { name: 'Export Trend CSV' }))
    expect(downloadCsv).toHaveBeenCalledWith(
      'user-usage-trend-7d-day.csv',
      expect.arrayContaining([expect.stringContaining('bob')])
    )
  })
})
