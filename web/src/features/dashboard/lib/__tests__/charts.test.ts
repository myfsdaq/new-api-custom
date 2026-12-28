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
import { describe, expect, test } from 'vitest'

import type { QuotaDataItem } from '@/features/dashboard/types'
import type { TimeGranularity } from '@/lib/time'

import { processChartData, processUserChartData } from '../charts'

const cases: Array<{
  granularity: TimeGranularity
  start: string
  interval: number
  labels: string[]
}> = [
  {
    granularity: 'hour',
    start: '2025-12-31T20:00:00',
    interval: 3600,
    labels: [
      '12-31 20:00',
      '12-31 21:00',
      '12-31 22:00',
      '12-31 23:00',
      '01-01 00:00',
      '01-01 01:00',
      '01-01 02:00',
      '01-01 03:00',
    ],
  },
  {
    granularity: 'day',
    start: '2025-12-27T12:00:00',
    interval: 86400,
    labels: [
      '12-27',
      '12-28',
      '12-29',
      '12-30',
      '12-31',
      '01-01',
      '01-02',
      '01-03',
    ],
  },
  {
    granularity: 'week',
    start: '2025-11-29T12:00:00',
    interval: 604800,
    labels: [
      '11-29 - 12-05',
      '12-06 - 12-12',
      '12-13 - 12-19',
      '12-20 - 12-26',
      '12-27 - 01-02',
      '01-03 - 01-09',
      '01-10 - 01-16',
      '01-17 - 01-23',
    ],
  },
]

function unorderedUsage(start: string, interval: number): QuotaDataItem[] {
  const first = new Date(start).getTime() / 1000
  const rows = Array.from({ length: 8 }, (_, i) => ({
    created_at: first + i * interval,
    model_name: 'model-a',
    username: 'alice',
    quota: (i + 1) * 500000,
    count: i + 1,
  }))
  // Same hour, or a second hourly record within the same day/week label.
  const duplicate = {
    ...rows[0],
    created_at: first + (interval === 3600 ? 0 : 3600),
    quota: 5000000,
    count: 10,
  }
  return [
    rows[7],
    rows[2],
    duplicate,
    rows[5],
    rows[0],
    rows[6],
    rows[1],
    rows[4],
    rows[3],
  ]
}

describe.each(cases)('dashboard $granularity chart chronology', (scenario) => {
  test('orders model buckets across New Year while aggregating repeated labels', () => {
    const data = unorderedUsage(scenario.start, scenario.interval)
    const original = structuredClone(data)
    const result = processChartData(data, scenario.granularity)

    for (const key of ['spec_line', 'spec_area', 'spec_model_line'] as const) {
      const values: Array<{ Time: string; rawQuota: number; Count: number }> =
        result[key].data[0].values
      expect(values.map((row) => row.Time)).toEqual(scenario.labels)
      expect(
        values.map((row) =>
          key === 'spec_model_line' ? row.Count : row.rawQuota / 500000
        )
      ).toEqual([11, 2, 3, 4, 5, 6, 7, 8])
    }
    expect(data).toEqual(original)
  })

  test('orders user buckets across New Year while aggregating repeated labels', () => {
    const data = unorderedUsage(scenario.start, scenario.interval)
    const original = structuredClone(data)
    const result = processUserChartData(data, scenario.granularity)
    const values: Array<{ Time: string; rawQuota: number }> =
      result.spec_user_trend.data[0].values

    expect(values.map((row) => row.Time)).toEqual(scenario.labels)
    expect(values.map((row) => row.rawQuota / 500000)).toEqual([
      11, 2, 3, 4, 5, 6, 7, 8,
    ])
    expect(data).toEqual(original)
  })

  test('keeps the existing seven padded model buckets in chronological order', () => {
    const data = [unorderedUsage(scenario.start, scenario.interval)[0]]
    const result = processChartData(data, scenario.granularity)

    for (const key of ['spec_line', 'spec_area', 'spec_model_line'] as const) {
      const values: Array<{ Time: string; rawQuota: number; Count: number }> =
        result[key].data[0].values
      expect(values.map((row) => row.Time)).toEqual(scenario.labels.slice(1))
      expect(
        values.map((row) =>
          key === 'spec_model_line' ? row.Count : row.rawQuota / 500000
        )
      ).toEqual([0, 0, 0, 0, 0, 0, 8])
    }
  })
})

test('aggregates repeated user rows into prompt, completion, and total token statistics', () => {
  const result = processUserChartData([
    {
      username: 'alice',
      created_at: 3600,
      count: 2,
      quota: 50,
      prompt_tokens: 10,
      completion_tokens: 20,
      total_tokens: 30,
    },
    {
      username: 'alice',
      created_at: 7200,
      count: 1,
      quota: 25,
      prompt_tokens: 5,
      completion_tokens: 7,
      total_tokens: 12,
    },
    {
      username: 'bob',
      created_at: 3600,
      count: 4,
      quota: 100,
      prompt_tokens: 3,
      completion_tokens: 4,
      total_tokens: 7,
    },
  ])

  expect(result.userStats).toEqual([
    {
      username: 'bob',
      requests: 4,
      quota: 100,
      promptTokens: 3,
      completionTokens: 4,
      totalTokens: 7,
    },
    {
      username: 'alice',
      requests: 3,
      quota: 75,
      promptTokens: 15,
      completionTokens: 27,
      totalTokens: 42,
    },
  ])
})

test('supports token metric for zero-quota model charts', () => {
  const result = processChartData(
    [
      {
        created_at: 3600,
        model_name: 'kimi-k3.2',
        count: 3,
        quota: 0,
        token_used: 1200,
      },
      {
        created_at: 7200,
        model_name: 'deepseek-v4',
        count: 2,
        quota: 0,
        token_used: 800,
      },
    ],
    'hour',
    undefined,
    8,
    'tokens'
  )

  expect(result.hasQuotaData).toBe(false)
  expect(result.totalTokensDisplay).toBe('2,000')
  const barValues: Array<{ Model: string; Usage: number; rawTokens: number }> =
    result.spec_line.data[0].values
  const nonZero = barValues.filter((v) => v.Usage > 0)
  expect(nonZero).toEqual([
    expect.objectContaining({
      Model: 'kimi-k3.2',
      Usage: 1200,
      rawTokens: 1200,
    }),
    expect.objectContaining({
      Model: 'deepseek-v4',
      Usage: 800,
      rawTokens: 800,
    }),
  ])
})

test('ranks zero-quota users by tokens or requests and exposes full allUserStats', () => {
  const rows: QuotaDataItem[] = [
    {
      username: 'charlie',
      created_at: 3600,
      count: 2,
      quota: 0,
      token_used: 500,
    },
    {
      username: 'alice',
      created_at: 3600,
      count: 10,
      quota: 0,
      prompt_tokens: 100,
      completion_tokens: 200,
      total_tokens: 300,
    },
    {
      username: 'bob',
      created_at: 3600,
      count: 1,
      quota: 0,
      prompt_tokens: 400,
      completion_tokens: 600,
      total_tokens: 1000,
    },
  ]

  const byTokens = processUserChartData(rows, 'hour', undefined, 2, 'tokens')
  expect(byTokens.hasQuotaData).toBe(false)
  expect(byTokens.userStats.map((u) => u.username)).toEqual(['bob', 'charlie'])
  expect(byTokens.allUserStats.map((u) => u.username)).toEqual([
    'bob',
    'charlie',
    'alice',
  ])
  expect(
    byTokens.allUserStats.find((u) => u.username === 'charlie')?.totalTokens
  ).toBe(500)

  const byRequests = processUserChartData(
    rows,
    'hour',
    undefined,
    2,
    'requests'
  )
  expect(byRequests.userStats.map((u) => u.username)).toEqual([
    'alice',
    'charlie',
  ])
})
