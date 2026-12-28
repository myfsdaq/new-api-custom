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
import { RefreshCw, ShieldCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { IconBadge } from '@/components/ui/icon-badge'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'

import {
  getModerationStats,
  MODERATION_STATS_QUERY_KEY,
} from '../lib/moderation-stats'

export function ModerationStatsCard() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const query = useQuery({
    queryKey: MODERATION_STATS_QUERY_KEY,
    queryFn: async () =>
      requireServerSuccess(await getModerationStats()).data ?? {
        available: false,
      },
    staleTime: 15_000,
    meta: { errorToast: false },
  })

  if (!query.data?.available || !query.data.stats) return null

  const stats = query.data.stats
  const cacheTotal = stats.image_cache_hits + stats.image_cache_misses
  const cacheHitRate =
    cacheTotal > 0 ? Math.round((stats.image_cache_hits / cacheTotal) * 100) : 0
  const categories = Object.entries(stats.categories ?? {}).sort(
    (a, b) => b[1] - a[1]
  )
  const models = Object.entries(stats.models ?? {}).sort(
    (a, b) => b[1].attempts - a[1].attempts
  )

  const summaryItems = [
    {
      label: t('Total requests'),
      value: formatNumber(stats.total_requests, locale),
    },
    {
      label: t('Text / Image / Multi'),
      value: `${formatNumber(stats.text_requests, locale)} / ${formatNumber(stats.image_requests + stats.mixed_requests, locale)} / ${formatNumber(stats.multi_image_requests, locale)}`,
    },
    {
      label: t('Flagged requests'),
      value: formatNumber(stats.flagged_requests, locale),
    },
    {
      label: t('Image cache hit rate'),
      value: `${cacheHitRate}% (${formatNumber(stats.image_cache_entries, locale)})`,
    },
    {
      label: t('Deduped images'),
      value: formatNumber(stats.deduped_images, locale),
    },
  ]

  return (
    <div className='bg-card overflow-hidden rounded-lg border'>
      <div className='flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3'>
        <div className='flex items-center gap-2'>
          <IconBadge tone='info' size='sm'>
            <ShieldCheck />
          </IconBadge>
          <span className='text-sm font-semibold'>
            {t('Moderation Statistics')}
          </span>
        </div>
        <Button
          type='button'
          variant='ghost'
          size='sm'
          disabled={query.isFetching}
          onClick={() => void query.refetch()}
        >
          <RefreshCw
            data-icon='inline-start'
            aria-hidden='true'
            className={query.isFetching ? 'animate-spin' : undefined}
          />
          {t('Refresh status')}
        </Button>
      </div>

      <div className='space-y-4 p-4'>
        <div className='grid gap-3 sm:grid-cols-2 lg:grid-cols-5'>
          {summaryItems.map((item) => (
            <div key={item.label} className='bg-muted/30 rounded-lg border p-3'>
              <div className='text-muted-foreground text-xs'>{item.label}</div>
              <div className='mt-1 font-mono text-base font-semibold tabular-nums'>
                {item.value}
              </div>
            </div>
          ))}
        </div>

        {categories.length > 0 && (
          <div className='space-y-1.5'>
            <div className='text-muted-foreground text-xs font-medium'>
              {t('Triggered categories')}
            </div>
            <div className='flex flex-wrap gap-1.5'>
              {categories.map(([name, count]) => (
                <Badge key={name} variant='secondary' className='tabular-nums'>
                  {name}: {formatNumber(count, locale)}
                </Badge>
              ))}
            </div>
          </div>
        )}

        {models.length > 0 && (
          <div className='overflow-x-auto rounded-lg border'>
            <Table withContainer={false}>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('Model')}</TableHead>
                  <TableHead className='text-right'>{t('Attempts')}</TableHead>
                  <TableHead className='text-right'>{t('Successes')}</TableHead>
                  <TableHead className='text-right'>{t('Failures')}</TableHead>
                  <TableHead className='text-right'>
                    {t('Avg latency (ms)')}
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {models.map(([name, entry]) => (
                  <TableRow key={name}>
                    <TableCell className='font-mono text-xs'>{name}</TableCell>
                    <TableCell className='text-right tabular-nums'>
                      {formatNumber(entry.attempts, locale)}
                    </TableCell>
                    <TableCell className='text-right tabular-nums'>
                      {formatNumber(entry.successes, locale)}
                    </TableCell>
                    <TableCell className='text-right tabular-nums'>
                      {formatNumber(entry.failures, locale)}
                    </TableCell>
                    <TableCell className='text-right tabular-nums'>
                      {formatNumber(entry.avg_latency_ms, locale)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </div>
    </div>
  )
}
