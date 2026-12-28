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
import { useQuery } from '@tanstack/react-query'
import { VChart } from '@visactor/react-vchart'
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  Download,
  Loader2,
  Users,
} from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { IconBadge } from '@/components/ui/icon-badge'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useTheme } from '@/context/theme-provider'
import { getUserQuotaDataByUsers } from '@/features/dashboard/api'
import {
  TIME_GRANULARITY_OPTIONS,
  TIME_RANGE_PRESETS,
} from '@/features/dashboard/constants'
import {
  getDefaultDays,
  processUserChartData,
  saveGranularity,
} from '@/features/dashboard/lib'
import type {
  ProcessedUserChartData,
  UserChartMetric,
  UserChartsFilters,
  UserConsumptionStats,
} from '@/features/dashboard/types'
import { toIntlLocale } from '@/i18n/languages'
import { downloadCsv, toCsvLine } from '@/lib/csv'
import { formatNumber, formatQuota } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'
import {
  formatChartTime,
  getRollingDateRange,
  type TimeGranularity,
} from '@/lib/time'
import { VCHART_OPTION } from '@/lib/vchart'

let themeManagerPromise: Promise<
  (typeof import('@visactor/vchart'))['ThemeManager']
> | null = null

const USER_CHARTS: {
  value: string
  labelKey: string
  specKey: keyof Pick<
    ProcessedUserChartData,
    'spec_user_rank' | 'spec_user_trend'
  >
}[] = [
  {
    value: 'rank',
    labelKey: 'User Consumption Ranking',
    specKey: 'spec_user_rank',
  },
  {
    value: 'trend',
    labelKey: 'User Consumption Trend',
    specKey: 'spec_user_trend',
  },
]

const TOP_USER_LIMIT_OPTIONS = [5, 10, 20, 50]
const TABLE_PAGE_SIZE = 20

type SortField =
  | 'username'
  | 'requests'
  | 'quota'
  | 'promptTokens'
  | 'completionTokens'
  | 'totalTokens'
type SortDir = 'asc' | 'desc'

const USER_METRIC_OPTIONS: { value: UserChartMetric; labelKey: string }[] = [
  { value: 'tokens', labelKey: 'Tokens' },
  { value: 'requests', labelKey: 'Requests' },
  { value: 'quota', labelKey: 'Quota' },
]

interface UserChartsProps {
  filters: UserChartsFilters
  onFiltersChange: (filters: UserChartsFilters) => void
}

function SortIcon(props: { active: boolean; dir: SortDir }) {
  if (!props.active) {
    return (
      <ArrowUpDown
        className='text-muted-foreground/60 size-3.5 shrink-0'
        aria-hidden='true'
      />
    )
  }
  if (props.dir === 'asc') {
    return <ArrowUp className='size-3.5 shrink-0' aria-hidden='true' />
  }
  return <ArrowDown className='size-3.5 shrink-0' aria-hidden='true' />
}

export function UserCharts(props: UserChartsProps) {
  const { t, i18n } = useTranslation()
  const { resolvedTheme } = useTheme()
  const [themeReady, setThemeReady] = useState(false)
  const [selectedMetric, setSelectedMetric] = useState<
    UserChartMetric | 'auto'
  >('auto')
  const [search, setSearch] = useState('')
  const [sortState, setSortState] = useState<{
    field: SortField
    dir: SortDir
  } | null>(null)
  const [page, setPage] = useState(1)
  const themeManagerRef = useRef<
    (typeof import('@visactor/vchart'))['ThemeManager'] | null
  >(null)

  const timeGranularity = props.filters.timeGranularity
  const selectedRange = props.filters.selectedRange
  const topUserLimit = props.filters.topUserLimit
  const onFiltersChange = props.onFiltersChange

  const timeRange = useMemo(() => {
    const { start, end } = getRollingDateRange(selectedRange)
    return {
      start_timestamp: Math.floor(start.getTime() / 1000),
      end_timestamp: Math.floor(end.getTime() / 1000),
    }
  }, [selectedRange])

  const handleRangeChange = useCallback(
    (days: number) => {
      setPage(1)
      onFiltersChange({ ...props.filters, selectedRange: days })
    },
    [onFiltersChange, props.filters]
  )

  const handleGranularityChange = useCallback(
    (g: TimeGranularity) => {
      saveGranularity(g)
      setPage(1)
      onFiltersChange({
        ...props.filters,
        timeGranularity: g,
        selectedRange: getDefaultDays(g),
      })
    },
    [onFiltersChange, props.filters]
  )

  const handleTopUserLimitChange = useCallback(
    (limit: number) => {
      onFiltersChange({ ...props.filters, topUserLimit: limit })
    },
    [onFiltersChange, props.filters]
  )

  useEffect(() => {
    const updateTheme = async () => {
      setThemeReady(false)
      if (!themeManagerPromise) {
        themeManagerPromise = import('@visactor/vchart').then(
          (m) => m.ThemeManager
        )
      }
      const ThemeManager = await themeManagerPromise
      themeManagerRef.current = ThemeManager
      ThemeManager.setCurrentTheme(resolvedTheme === 'dark' ? 'dark' : 'light')
      setThemeReady(true)
    }
    updateTheme()
  }, [resolvedTheme])

  const { data: userData, isLoading } = useQuery({
    queryKey: ['dashboard', 'user-quota', timeRange],
    queryFn: async () =>
      requireServerSuccess(await getUserQuotaDataByUsers(timeRange)),
    select: (res) => (res.success ? res.data : []),
    staleTime: 60_000,
  })

  const effectiveMetric = useMemo<UserChartMetric>(() => {
    if (selectedMetric !== 'auto') return selectedMetric
    const rows = userData ?? []
    const hasQuota = rows.some((item) => (Number(item.quota) || 0) > 0)
    const hasTokens = rows.some(
      (item) =>
        (Number(item.total_tokens) || 0) > 0 ||
        (Number(item.prompt_tokens) || 0) > 0 ||
        (Number(item.completion_tokens) || 0) > 0 ||
        (Number(item.token_used) || 0) > 0
    )
    if (!hasQuota && hasTokens) return 'tokens'
    return 'quota'
  }, [selectedMetric, userData])

  const chartData = useMemo(
    () =>
      processUserChartData(
        isLoading ? [] : (userData ?? []),
        timeGranularity,
        t,
        topUserLimit,
        effectiveMetric
      ),
    [userData, isLoading, timeGranularity, t, topUserLimit, effectiveMetric]
  )

  const activeSort = useMemo<{ field: SortField; dir: SortDir }>(() => {
    if (sortState) return sortState
    return {
      field: chartData.hasQuotaData ? 'quota' : 'totalTokens',
      dir: 'desc',
    }
  }, [chartData.hasQuotaData, sortState])

  const filteredAndSortedUsers = useMemo<UserConsumptionStats[]>(() => {
    const keyword = search.trim().toLowerCase()
    const base = keyword
      ? chartData.allUserStats.filter((u) =>
          u.username.toLowerCase().includes(keyword)
        )
      : [...chartData.allUserStats]
    const factor = activeSort.dir === 'asc' ? 1 : -1
    base.sort((a, b) => {
      if (activeSort.field === 'username') {
        return a.username.localeCompare(b.username) * factor
      }
      const diff = (a[activeSort.field] - b[activeSort.field]) * factor
      if (diff !== 0) return diff
      if (b.totalTokens !== a.totalTokens) return b.totalTokens - a.totalTokens
      return a.username.localeCompare(b.username)
    })
    return base
  }, [activeSort, chartData.allUserStats, search])

  const totalPages = Math.max(
    1,
    Math.ceil(filteredAndSortedUsers.length / TABLE_PAGE_SIZE)
  )
  const currentPage = Math.min(page, totalPages)
  const pagedUsers = useMemo(() => {
    const start = (currentPage - 1) * TABLE_PAGE_SIZE
    return filteredAndSortedUsers.slice(start, start + TABLE_PAGE_SIZE)
  }, [currentPage, filteredAndSortedUsers])

  const toggleSort = (field: SortField) => {
    setPage(1)
    setSortState((prev) => {
      const current = prev ?? activeSort
      if (current.field === field) {
        return { field, dir: current.dir === 'desc' ? 'asc' : 'desc' }
      }
      return { field, dir: field === 'username' ? 'asc' : 'desc' }
    })
  }

  const handleExportUsersCsv = () => {
    const lines = [
      toCsvLine([
        t('Username'),
        t('Requests'),
        t('Quota'),
        t('Prompt'),
        t('Completion'),
        t('Total Tokens'),
      ]),
      ...filteredAndSortedUsers.map((row) =>
        toCsvLine([
          row.username,
          String(row.requests),
          formatQuota(row.quota),
          String(row.promptTokens),
          String(row.completionTokens),
          String(row.totalTokens),
        ])
      ),
    ]
    downloadCsv(`user-token-consumption-${selectedRange}d.csv`, lines)
  }

  const handleExportTrendCsv = () => {
    const rows = userData ?? []
    const buckets = new Map<
      string,
      {
        ts: number
        time: string
        username: string
        requests: number
        prompt: number
        completion: number
        total: number
        quota: number
      }
    >()
    for (const item of rows) {
      const ts = Number(item.created_at) || 0
      const time = formatChartTime(ts, timeGranularity)
      const username = item.username || 'unknown'
      const key = `${time}\u0000${username}`
      const prompt = Number(item.prompt_tokens) || 0
      const completion = Number(item.completion_tokens) || 0
      const total =
        Number(item.total_tokens) ||
        prompt + completion ||
        Number(item.token_used) ||
        0
      const prev = buckets.get(key)
      if (prev) {
        prev.ts = Math.min(prev.ts, ts)
        prev.requests += Number(item.count) || 0
        prev.prompt += prompt
        prev.completion += completion
        prev.total += total
        prev.quota += Number(item.quota) || 0
      } else {
        buckets.set(key, {
          ts,
          time,
          username,
          requests: Number(item.count) || 0,
          prompt,
          completion,
          total,
          quota: Number(item.quota) || 0,
        })
      }
    }
    const sortedRows = [...buckets.values()].sort((a, b) => {
      if (a.ts !== b.ts) return a.ts - b.ts
      if (b.total !== a.total) return b.total - a.total
      return a.username.localeCompare(b.username)
    })
    const lines = [
      toCsvLine([
        t('Time'),
        t('Username'),
        t('Requests'),
        t('Prompt'),
        t('Completion'),
        t('Total Tokens'),
        t('Quota'),
      ]),
      ...sortedRows.map((row) =>
        toCsvLine([
          row.time,
          row.username,
          String(row.requests),
          String(row.prompt),
          String(row.completion),
          String(row.total),
          formatQuota(row.quota),
        ])
      ),
    ]
    downloadCsv(
      `user-usage-trend-${selectedRange}d-${timeGranularity}.csv`,
      lines
    )
  }

  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const columns: Array<{
    field: SortField
    label: string
    align?: 'right'
  }> = [
    { field: 'username', label: t('Username') },
    { field: 'requests', label: t('Requests'), align: 'right' },
    { field: 'quota', label: t('Quota'), align: 'right' },
    { field: 'promptTokens', label: t('Prompt'), align: 'right' },
    { field: 'completionTokens', label: t('Completion'), align: 'right' },
    { field: 'totalTokens', label: t('Total Tokens'), align: 'right' },
  ]
  const rankBarCount = Math.min(topUserLimit, chartData.userStats.length)
  const rankChartHeight = Math.max(300, Math.min(1200, rankBarCount * 32 + 90))

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center gap-1.5 pb-1 sm:gap-2'>
        <Tabs
          value={String(selectedRange)}
          onValueChange={(value) => handleRangeChange(Number(value))}
          className='shrink-0'
        >
          <TabsList>
            {TIME_RANGE_PRESETS.map((preset) => (
              <TabsTrigger
                key={preset.days}
                value={String(preset.days)}
                className='px-2.5 text-xs'
              >
                {t(preset.label)}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>

        <Tabs
          value={timeGranularity}
          onValueChange={(value) =>
            handleGranularityChange(value as TimeGranularity)
          }
          className='shrink-0'
        >
          <TabsList>
            {TIME_GRANULARITY_OPTIONS.map((opt) => (
              <TabsTrigger
                key={opt.value}
                value={opt.value}
                className='px-2.5 text-xs'
              >
                {t(opt.label)}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>

        <Tabs
          value={effectiveMetric}
          onValueChange={(value) => setSelectedMetric(value as UserChartMetric)}
          className='shrink-0'
        >
          <TabsList>
            <span className='text-muted-foreground px-2 text-xs font-medium whitespace-nowrap'>
              {t('Metric')}
            </span>
            {USER_METRIC_OPTIONS.map((opt) => (
              <TabsTrigger
                key={opt.value}
                value={opt.value}
                className='px-2.5 text-xs'
              >
                {t(opt.labelKey)}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>

        <Tabs
          value={String(topUserLimit)}
          onValueChange={(value) => handleTopUserLimitChange(Number(value))}
          className='shrink-0'
        >
          <TabsList>
            <span className='text-muted-foreground px-2 text-xs font-medium whitespace-nowrap'>
              {t('Top Users')}
            </span>
            {TOP_USER_LIMIT_OPTIONS.map((limit) => (
              <TabsTrigger
                key={limit}
                value={String(limit)}
                className='px-2.5 text-xs'
              >
                {t('Top {{count}}', { count: limit })}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>

        {isLoading && (
          <Loader2 className='text-muted-foreground size-4 animate-spin' />
        )}
      </div>

      <div className='overflow-hidden rounded-lg border'>
        <div className='flex w-full flex-wrap items-center justify-between gap-2 border-b px-3 py-2 sm:px-5 sm:py-3'>
          <div className='flex flex-wrap items-center gap-2'>
            <IconBadge tone='info' size='sm'>
              <Users />
            </IconBadge>
            <div className='text-sm font-semibold'>
              {t('User Token Consumption')}
            </div>
            <Badge variant='secondary' className='tabular-nums'>
              {t('{{shown}} / {{total}} users', {
                shown: filteredAndSortedUsers.length,
                total: chartData.allUserStats.length,
              })}
            </Badge>
          </div>
          <div className='flex flex-wrap items-center gap-2'>
            <Input
              value={search}
              onChange={(e) => {
                setSearch(e.target.value)
                setPage(1)
              }}
              placeholder={t('Filter by username')}
              aria-label={t('Filter by username')}
              className='h-8 w-44 text-xs'
            />
            <Button
              type='button'
              variant='outline'
              size='sm'
              className='h-8'
              disabled={isLoading || filteredAndSortedUsers.length === 0}
              onClick={handleExportUsersCsv}
            >
              <Download data-icon='inline-start' aria-hidden='true' />
              {t('Export Users CSV')}
            </Button>
            <Button
              type='button'
              variant='outline'
              size='sm'
              className='h-8'
              disabled={isLoading || (userData?.length ?? 0) === 0}
              onClick={handleExportTrendCsv}
            >
              <Download data-icon='inline-start' aria-hidden='true' />
              {t('Export Trend CSV')}
            </Button>
          </div>
        </div>

        <div className='overflow-x-auto'>
          <Table withContainer={false} className='min-w-[760px]'>
            <TableHeader>
              <TableRow>
                {columns.map((col) => {
                  const isActive = activeSort.field === col.field
                  let ariaSort: 'ascending' | 'descending' | 'none' = 'none'
                  if (isActive) {
                    ariaSort =
                      activeSort.dir === 'asc' ? 'ascending' : 'descending'
                  }
                  return (
                    <TableHead
                      key={col.field}
                      aria-sort={ariaSort}
                      className={
                        col.align === 'right' ? 'text-right' : undefined
                      }
                    >
                      <button
                        type='button'
                        onClick={() => toggleSort(col.field)}
                        className={`hover:text-foreground inline-flex items-center gap-1 font-medium transition-colors ${
                          col.align === 'right'
                            ? 'ml-auto flex-row-reverse'
                            : ''
                        }`}
                      >
                        <span>{col.label}</span>
                        <SortIcon active={isActive} dir={activeSort.dir} />
                      </button>
                    </TableHead>
                  )
                })}
              </TableRow>
            </TableHeader>
            <TableBody>
              {pagedUsers.length === 0 ? (
                <TableRow>
                  <TableCell
                    colSpan={columns.length}
                    className='text-muted-foreground h-24 text-center'
                  >
                    {t('No data available')}
                  </TableCell>
                </TableRow>
              ) : (
                pagedUsers.map((row) => (
                  <TableRow key={row.username}>
                    <TableCell className='font-medium'>
                      {row.username}
                    </TableCell>
                    <TableCell className='text-right tabular-nums'>
                      {formatNumber(row.requests, locale)}
                    </TableCell>
                    <TableCell className='text-right tabular-nums'>
                      {formatQuota(row.quota)}
                    </TableCell>
                    <TableCell className='text-right tabular-nums'>
                      {formatNumber(row.promptTokens, locale)}
                    </TableCell>
                    <TableCell className='text-right tabular-nums'>
                      {formatNumber(row.completionTokens, locale)}
                    </TableCell>
                    <TableCell className='text-right font-medium tabular-nums'>
                      {formatNumber(row.totalTokens, locale)}
                    </TableCell>
                  </TableRow>
                ))
              )}
            </TableBody>
          </Table>
        </div>

        {totalPages > 1 && (
          <div className='flex items-center justify-between border-t px-4 py-2 text-xs'>
            <span className='text-muted-foreground tabular-nums'>
              {t('Page {{page}} of {{total}}', {
                page: currentPage,
                total: totalPages,
              })}
            </span>
            <div className='flex items-center gap-2'>
              <Button
                type='button'
                variant='outline'
                size='sm'
                className='h-7'
                disabled={currentPage <= 1}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
              >
                {t('Previous')}
              </Button>
              <Button
                type='button'
                variant='outline'
                size='sm'
                className='h-7'
                disabled={currentPage >= totalPages}
                onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
              >
                {t('Next')}
              </Button>
            </div>
          </div>
        )}
      </div>

      <div className='grid gap-3'>
        {USER_CHARTS.map((chart) => {
          const spec = chartData[chart.specKey]
          const isRank = chart.value === 'rank'

          return (
            <div
              key={chart.value}
              className='overflow-hidden rounded-lg border'
            >
              <div className='flex w-full items-center gap-2 border-b px-3 py-2 sm:px-5 sm:py-3'>
                <IconBadge tone='info' size='sm'>
                  <Users />
                </IconBadge>
                <div className='text-sm font-semibold'>{t(chart.labelKey)}</div>
              </div>

              <div
                className={
                  isRank
                    ? 'max-h-[560px] overflow-y-auto p-1.5 sm:p-2'
                    : 'h-[300px] p-1.5 sm:h-96 sm:p-2'
                }
              >
                {isLoading ? (
                  <Skeleton className='h-[300px] w-full' />
                ) : (
                  themeReady &&
                  spec && (
                    <div
                      style={
                        isRank ? { height: `${rankChartHeight}px` } : undefined
                      }
                      className={isRank ? 'w-full' : 'h-full w-full'}
                    >
                      <VChart
                        key={`user-${chart.value}-${effectiveMetric}-${topUserLimit}-${resolvedTheme}`}
                        spec={{
                          ...spec,
                          theme: resolvedTheme === 'dark' ? 'dark' : 'light',
                          background: 'transparent',
                        }}
                        option={VCHART_OPTION}
                      />
                    </div>
                  )
                )}
              </div>
            </div>
          )
        })}
      </div>
    </div>
  )
}
