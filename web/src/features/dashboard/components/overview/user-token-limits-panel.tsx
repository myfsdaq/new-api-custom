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
import { Gauge, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { IconBadge } from '@/components/ui/icon-badge'
import { Progress } from '@/components/ui/progress'
import { getSelfTokenLimits } from '@/features/dashboard/api'
import { toIntlLocale } from '@/i18n/languages'
import {
  formatNumber,
  formatTimestampRelative,
  formatTimestampToDate,
} from '@/lib/format'
import { requireServerSuccess } from '@/lib/server-error-message'

function formatResetText(
  resetAt: number,
  limited: boolean,
  locale: string | undefined,
  t: (key: string, opts?: Record<string, unknown>) => string
): string {
  if (resetAt <= 0) {
    return t('No active window. Starts on the next request.')
  }
  const formatted = formatTimestampToDate(resetAt, 'milliseconds')
  const base = limited
    ? t('Resets at {{time}}', { time: formatted })
    : t('Window resets at {{time}}', { time: formatted })
  if (resetAt > Date.now()) {
    return `${base} (${formatTimestampRelative(resetAt, 'milliseconds', locale)})`
  }
  return base
}

function LimitItemCard(props: {
  title: string
  subtitle?: string
  used: number
  limit: number
  remaining: number
  resetAt: number
  exempt?: boolean
  limited: boolean
  started?: boolean
  locale?: string
}) {
  const { t } = useTranslation()
  const isStarted = props.started ?? true
  const percent =
    !props.exempt && isStarted && props.limit > 0
      ? Math.min(100, Math.max(0, (props.used / props.limit) * 100))
      : 0

  let badgeVariant: 'destructive' | 'secondary' | 'outline' = 'secondary'
  let badgeText = t('Active')
  if (props.exempt) {
    badgeVariant = 'outline'
    badgeText = t('Exempt')
  } else if (props.limited) {
    badgeVariant = 'destructive'
    badgeText = t('Limit reached')
  } else if (!isStarted) {
    badgeVariant = 'outline'
    badgeText = t('Not started')
  }

  const usedText = formatNumber(props.used, props.locale)
  const limitText = formatNumber(props.limit, props.locale)
  const remainingText = formatNumber(props.remaining, props.locale)

  return (
    <div className='bg-background/60 space-y-2 rounded-xl border p-3'>
      <div className='flex flex-wrap items-start justify-between gap-2'>
        <div className='min-w-0'>
          <div className='truncate text-sm font-medium'>{props.title}</div>
          {props.subtitle && (
            <div className='text-muted-foreground text-xs'>
              {props.subtitle}
            </div>
          )}
        </div>
        <Badge variant={badgeVariant}>{badgeText}</Badge>
      </div>

      <div className='flex flex-wrap items-center justify-between gap-x-3 gap-y-1 text-xs'>
        <span className='text-foreground font-medium tabular-nums'>
          {props.exempt ? usedText : `${usedText} / ${limitText}`}
        </span>
        {!props.exempt && (
          <span className='text-muted-foreground tabular-nums'>
            {t('Remaining: {{count}}', { count: remainingText })}
          </span>
        )}
      </div>

      {!props.exempt && isStarted && (
        <Progress
          value={percent}
          aria-label={props.title}
          className={
            props.limited
              ? '[&_[data-slot=progress-indicator]]:bg-destructive w-full'
              : 'w-full'
          }
        />
      )}

      <div className='text-muted-foreground text-xs tabular-nums'>
        {formatResetText(
          isStarted ? props.resetAt : 0,
          props.limited,
          props.locale,
          t
        )}
      </div>
    </div>
  )
}

export function UserTokenLimitsPanel() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const query = useQuery({
    queryKey: ['dashboard', 'self-token-limits'],
    queryFn: async () =>
      requireServerSuccess(await getSelfTokenLimits()).data ?? null,
    staleTime: 30_000,
    meta: { errorToast: false },
  })

  const data = query.data
  if (!data?.enabled) return null

  const hasAnyLimit =
    data.user_daily.enabled ||
    data.site_daily.enabled ||
    data.user_models.length > 0 ||
    data.site_models.length > 0

  return (
    <div className='bg-card overflow-hidden rounded-2xl border shadow-xs'>
      <div className='flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3 sm:px-5'>
        <div className='flex items-center gap-2'>
          <IconBadge tone='info' size='sm'>
            <Gauge />
          </IconBadge>
          <h3 className='text-sm font-semibold'>{t('Token Usage & Limits')}</h3>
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

      <div className='space-y-4 p-4 sm:p-5'>
        {!hasAnyLimit && (
          <p className='text-muted-foreground text-sm'>
            {t('No active token limits configured.')}
          </p>
        )}

        {(data.user_daily.enabled || data.site_daily.enabled) && (
          <div className='grid gap-3 md:grid-cols-2'>
            {data.user_daily.enabled && (
              <LimitItemCard
                title={t('Your daily token limit')}
                used={data.user_daily.used_tokens}
                limit={data.user_daily.limit}
                remaining={data.user_daily.remaining_tokens}
                exempt={data.user_daily.exempt}
                limited={data.user_daily.limited}
                resetAt={data.user_daily.reset_at}
                locale={locale}
              />
            )}
            {data.site_daily.enabled && (
              <LimitItemCard
                title={t('Site-wide daily token pool')}
                used={data.site_daily.used_tokens}
                limit={data.site_daily.limit}
                remaining={data.site_daily.remaining_tokens}
                limited={data.site_daily.limited}
                resetAt={data.site_daily.reset_at}
                locale={locale}
              />
            )}
          </div>
        )}

        {data.user_models.length > 0 && (
          <div className='space-y-2'>
            <div className='text-muted-foreground text-xs font-medium tracking-wider uppercase'>
              {t('Daily token limits per user by model')}
            </div>
            <div className='grid gap-3 md:grid-cols-2 xl:grid-cols-3'>
              {data.user_models.map((item) => (
                <LimitItemCard
                  key={`user-model-${item.model}`}
                  title={item.model}
                  subtitle={t('Your daily limit')}
                  used={item.used_tokens}
                  limit={item.limit}
                  remaining={item.remaining_tokens}
                  exempt={item.exempt}
                  limited={item.limited}
                  resetAt={item.reset_at}
                  locale={locale}
                />
              ))}
            </div>
          </div>
        )}

        {data.site_models.length > 0 && (
          <div className='space-y-2'>
            <div className='text-muted-foreground text-xs font-medium tracking-wider uppercase'>
              {t('Site-wide token limits by model')}
            </div>
            <div className='grid gap-3 md:grid-cols-2 xl:grid-cols-3'>
              {data.site_models.map((item) => (
                <LimitItemCard
                  key={`site-model-${item.model}`}
                  title={item.model}
                  subtitle={t('24-hour site pool')}
                  used={item.used_tokens}
                  limit={item.limit}
                  remaining={item.remaining_tokens}
                  limited={item.limited}
                  started={item.started_at > 0}
                  resetAt={item.reset_at}
                  locale={locale}
                />
              ))}
            </div>
          </div>
        )}
      </div>
    </div>
  )
}
