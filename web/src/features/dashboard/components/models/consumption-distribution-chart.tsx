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
import { VChart } from '@visactor/react-vchart'
import { AreaChart, BarChart3, Download, WalletCards } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { IconBadge } from '@/components/ui/icon-badge'
import { useThemeCustomization } from '@/context/theme-customization-provider'
import { useTheme } from '@/context/theme-provider'
import {
  CONSUMPTION_DISTRIBUTION_CHART_OPTIONS,
  DEFAULT_TIME_GRANULARITY,
} from '@/features/dashboard/constants'
import { processChartData } from '@/features/dashboard/lib'
import type {
  ConsumptionDistributionChartType,
  DashboardMetric,
  QuotaDataItem,
} from '@/features/dashboard/types'
import { downloadCsv, toCsvLine } from '@/lib/csv'
import { formatQuota } from '@/lib/format'
import { useThemeRadiusPx } from '@/lib/theme-radius'
import { formatChartTime, type TimeGranularity } from '@/lib/time'
import { VCHART_OPTION } from '@/lib/vchart'

let themeManagerPromise: Promise<
  (typeof import('@visactor/vchart'))['ThemeManager']
> | null = null

interface ConsumptionDistributionChartProps {
  data: QuotaDataItem[]
  loading?: boolean
  timeGranularity?: TimeGranularity
  defaultChartType?: ConsumptionDistributionChartType
}

const CHART_TYPE_ICONS: Record<
  ConsumptionDistributionChartType,
  typeof BarChart3
> = {
  bar: BarChart3,
  area: AreaChart,
}

export function ConsumptionDistributionChart(
  props: ConsumptionDistributionChartProps
) {
  const { t } = useTranslation()
  const { resolvedTheme } = useTheme()
  const { customization } = useThemeCustomization()
  const chartRadius = useThemeRadiusPx(
    '--radius-md',
    `${customization.preset}:${customization.radius}`
  )
  const [chartType, setChartType] = useState<ConsumptionDistributionChartType>(
    props.defaultChartType ?? 'bar'
  )
  const [selectedMetric, setSelectedMetric] = useState<
    DashboardMetric | 'auto'
  >('auto')
  const [themeReady, setThemeReady] = useState(false)
  const themeManagerRef = useRef<
    (typeof import('@visactor/vchart'))['ThemeManager'] | null
  >(null)
  const timeGranularity = props.timeGranularity ?? DEFAULT_TIME_GRANULARITY

  useEffect(() => {
    if (props.defaultChartType) setChartType(props.defaultChartType)
  }, [props.defaultChartType])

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

  const effectiveMetric = useMemo<DashboardMetric>(() => {
    if (selectedMetric !== 'auto') return selectedMetric
    const hasQuota = props.data.some((item) => (Number(item.quota) || 0) > 0)
    const hasTokens = props.data.some(
      (item) => (Number(item.token_used) || 0) > 0
    )
    if (!hasQuota && hasTokens) return 'tokens'
    return 'quota'
  }, [props.data, selectedMetric])

  const chartData = useMemo(
    () =>
      processChartData(
        props.loading ? [] : props.data,
        timeGranularity,
        t,
        chartRadius,
        effectiveMetric
      ),
    [
      props.data,
      props.loading,
      timeGranularity,
      t,
      chartRadius,
      effectiveMetric,
    ]
  )
  const spec = chartType === 'bar' ? chartData.spec_line : chartData.spec_area
  const specType = typeof spec?.type === 'string' ? spec.type : chartType
  const chartKey = [
    chartType,
    effectiveMetric,
    specType,
    props.loading ? 'loading' : 'ready',
    props.data.length,
    resolvedTheme,
    customization.preset,
  ].join('-')

  const handleExportCsv = () => {
    const buckets = new Map<
      string,
      {
        ts: number
        time: string
        model: string
        requests: number
        tokens: number
        quota: number
      }
    >()
    for (const item of props.data) {
      const ts = Number(item.created_at) || 0
      const time = formatChartTime(ts, timeGranularity)
      const model = item.model_name || 'Unknown'
      const key = `${time}\u0000${model}`
      const prev = buckets.get(key)
      if (prev) {
        prev.ts = Math.min(prev.ts, ts)
        prev.requests += Number(item.count) || 0
        prev.tokens += Number(item.token_used) || 0
        prev.quota += Number(item.quota) || 0
      } else {
        buckets.set(key, {
          ts,
          time,
          model,
          requests: Number(item.count) || 0,
          tokens: Number(item.token_used) || 0,
          quota: Number(item.quota) || 0,
        })
      }
    }
    const rows = [...buckets.values()].sort((a, b) => {
      if (a.ts !== b.ts) return a.ts - b.ts
      if (b.tokens !== a.tokens) return b.tokens - a.tokens
      return a.model.localeCompare(b.model)
    })
    const lines = [
      toCsvLine([
        t('Time'),
        t('Model'),
        t('Requests'),
        t('Total Tokens'),
        t('Quota'),
      ]),
      ...rows.map((row) =>
        toCsvLine([
          row.time,
          row.model,
          String(row.requests),
          String(row.tokens),
          formatQuota(row.quota),
        ])
      ),
    ]
    downloadCsv(`model-usage-trend-${timeGranularity}.csv`, lines)
  }

  return (
    <div className='overflow-hidden rounded-lg border'>
      <div className='flex w-full flex-col gap-1.5 border-b px-3 py-2 sm:gap-3 sm:px-5 sm:py-3 lg:flex-row lg:items-center lg:justify-between'>
        <div className='flex flex-wrap items-center gap-2'>
          <IconBadge tone='success' size='sm'>
            <WalletCards />
          </IconBadge>
          <div className='text-sm font-semibold'>
            {effectiveMetric === 'tokens'
              ? t('Token Distribution')
              : t('Quota Distribution')}
          </div>
          <span className='text-muted-foreground text-xs tabular-nums'>
            {t('Total:')}{' '}
            {effectiveMetric === 'tokens'
              ? chartData.totalTokensDisplay
              : chartData.totalQuotaDisplay}
          </span>
        </div>

        <div className='flex flex-wrap items-center gap-2'>
          <div className='bg-muted/60 inline-flex h-7 overflow-x-auto rounded-lg border p-0.5 sm:h-8'>
            {(['tokens', 'quota'] as const).map((metric) => (
              <button
                key={metric}
                type='button'
                onClick={() => setSelectedMetric(metric)}
                className={`inline-flex shrink-0 items-center rounded-md px-2.5 text-xs font-medium transition-colors ${
                  effectiveMetric === metric
                    ? 'bg-background text-foreground shadow-sm'
                    : 'text-muted-foreground hover:text-foreground'
                }`}
              >
                {metric === 'tokens' ? t('Tokens') : t('Quota')}
              </button>
            ))}
          </div>

          <div className='bg-muted/60 inline-flex h-7 overflow-x-auto rounded-lg border p-0.5 sm:h-8'>
            {CONSUMPTION_DISTRIBUTION_CHART_OPTIONS.map((item) => {
              const Icon = CHART_TYPE_ICONS[item.value]
              return (
                <button
                  key={item.value}
                  type='button'
                  onClick={() => setChartType(item.value)}
                  className={`inline-flex shrink-0 items-center gap-1.5 rounded-md px-3 text-xs font-medium transition-colors ${
                    chartType === item.value
                      ? 'bg-background text-foreground shadow-sm'
                      : 'text-muted-foreground hover:text-foreground'
                  }`}
                >
                  <Icon className='size-3.5' />
                  {t(item.labelKey)}
                </button>
              )
            })}
          </div>

          <Button
            type='button'
            variant='outline'
            size='sm'
            className='h-7 sm:h-8'
            disabled={props.loading || props.data.length === 0}
            onClick={handleExportCsv}
          >
            <Download data-icon='inline-start' aria-hidden='true' />
            {t('Export CSV')}
          </Button>
        </div>
      </div>

      <div className='h-[300px] p-1.5 sm:h-96 sm:p-2'>
        {themeReady && spec && (
          <VChart
            key={chartKey}
            spec={{
              ...spec,
              theme: resolvedTheme === 'dark' ? 'dark' : 'light',
              background: 'transparent',
            }}
            option={VCHART_OPTION}
          />
        )}
      </div>
    </div>
  )
}
