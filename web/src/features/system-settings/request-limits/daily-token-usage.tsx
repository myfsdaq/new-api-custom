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
import type { UseQueryResult } from '@tanstack/react-query'
import { RefreshCw } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Progress } from '@/components/ui/progress'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toIntlLocale } from '@/i18n/languages'
import {
  formatNumber,
  formatTimestampRelative,
  formatTimestampToDate,
} from '@/lib/format'
import { getServerErrorMessage } from '@/lib/server-error-message'

import { SettingsControlGroup } from '../components/settings-form-layout'
import type { DailyTokenUsageSummary } from './lib/daily-token-usage'

type UsageQueryProps = {
  query: UseQueryResult<DailyTokenUsageSummary | null>
  unsaved: boolean
}

function UsageRefreshButton(props: {
  isFetching: boolean
  onRefresh: () => void
}) {
  const { t } = useTranslation()
  return (
    <Button
      type='button'
      variant='ghost'
      size='sm'
      disabled={props.isFetching}
      onClick={props.onRefresh}
    >
      <RefreshCw
        data-icon='inline-start'
        aria-hidden='true'
        className={props.isFetching ? 'animate-spin' : undefined}
      />
      {t('Refresh status')}
    </Button>
  )
}

function UsageErrorAlert(props: {
  error: unknown
  isFetching: boolean
  onRetry: () => void
}) {
  const { t } = useTranslation()
  return (
    <Alert variant='destructive'>
      <AlertDescription className='flex flex-wrap items-center justify-between gap-2'>
        <span>
          {getServerErrorMessage(
            props.error,
            t('Failed to load daily token usage')
          )}
        </span>
        <Button
          type='button'
          variant='outline'
          size='sm'
          disabled={props.isFetching}
          onClick={props.onRetry}
        >
          {t('Retry')}
        </Button>
      </AlertDescription>
    </Alert>
  )
}

export function UserDailyTokenUsage(props: UsageQueryProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [filter, setFilter] = useState('')
  const data = props.query.data
  const users = data?.users
  const userResetAt = data ? (data.user_reset_at ?? data.reset_at) : 0
  let userResetText = ''
  if (userResetAt > 0) {
    const formattedReset = formatTimestampToDate(userResetAt, 'milliseconds')
    const baseText = t('Window resets at {{time}}', { time: formattedReset })
    userResetText =
      userResetAt > Date.now()
        ? `${baseText} (${formatTimestampRelative(userResetAt, 'milliseconds', locale)})`
        : baseText
  }

  const filteredUsers = useMemo(() => {
    const keyword = filter.trim().toLowerCase()
    const list = users ?? []
    if (!keyword) return list
    return list.filter(
      (u) =>
        String(u.user_id).includes(keyword) ||
        u.username.toLowerCase().includes(keyword) ||
        u.display_name.toLowerCase().includes(keyword)
    )
  }, [users, filter])

  return (
    <SettingsControlGroup>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='flex flex-wrap items-center gap-2'>
          <span className='text-sm font-medium'>
            {t("Today's token usage by user")}
          </span>
          {data && (
            <Badge variant='secondary' className='tabular-nums'>
              {t('{{count}} users', { count: data.active_users })}
            </Badge>
          )}
          {data && data.limited_users > 0 && (
            <Badge variant='destructive' className='tabular-nums'>
              {t('{{count}} limited', { count: data.limited_users })}
            </Badge>
          )}
          {props.unsaved && <Badge variant='outline'>{t('Unsaved')}</Badge>}
        </div>
        <UsageRefreshButton
          isFetching={props.query.isFetching}
          onRefresh={() => void props.query.refetch()}
        />
      </div>

      {userResetText && (
        <p className='text-muted-foreground text-xs tabular-nums'>
          {userResetText}
        </p>
      )}

      {props.query.isError && (
        <UsageErrorAlert
          error={props.query.error}
          isFetching={props.query.isFetching}
          onRetry={() => void props.query.refetch()}
        />
      )}

      {data && data.users.length > 0 && (
        <Input
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder={t('Filter by UID or username')}
          aria-label={t('Filter by UID or username')}
          className='max-w-xs'
        />
      )}

      {data && data.users.length === 0 && (
        <p className='text-muted-foreground text-xs'>
          {t('No token usage recorded today.')}
        </p>
      )}

      {data && data.users.length > 0 && filteredUsers.length === 0 && (
        <p className='text-muted-foreground text-xs'>
          {t('No matching users.')}
        </p>
      )}

      {data && filteredUsers.length > 0 && (
        <div className='bg-background/60 max-h-72 overflow-y-auto rounded-lg border'>
          <Table withContainer={false}>
            <TableHeader>
              <TableRow>
                <TableHead>{t('User')}</TableHead>
                <TableHead className='text-right'>
                  {t('Tokens used today')}
                </TableHead>
                <TableHead className='w-28 text-right'>{t('Status')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody className='[&>tr]:h-auto [&>tr>td]:py-2'>
              {filteredUsers.map((row) => {
                const name = row.display_name || row.username
                const usedText = formatNumber(row.used_tokens, locale)
                const limitText = formatNumber(data.user_limit, locale)
                const showLimit = data.user_enabled && !row.exempt
                const percent =
                  showLimit && data.user_limit > 0
                    ? Math.min(
                        100,
                        Math.max(0, (row.used_tokens / data.user_limit) * 100)
                      )
                    : 0
                let badgeVariant: 'destructive' | 'secondary' | 'outline' =
                  'outline'
                let badgeText = t('Unlimited')
                if (row.exempt) {
                  badgeVariant = 'outline'
                  badgeText = t('Exempt')
                } else if (row.limited) {
                  badgeVariant = 'destructive'
                  badgeText = t('Limit reached')
                } else if (data.user_enabled) {
                  badgeVariant = 'secondary'
                  badgeText = t('Active')
                }
                return (
                  <TableRow key={row.user_id}>
                    <TableCell className='min-w-0'>
                      <div className='truncate font-medium'>
                        {name || `UID ${row.user_id}`}
                      </div>
                      {name && (
                        <div
                          data-table-text='secondary'
                          className='text-muted-foreground tabular-nums'
                        >
                          UID {row.user_id}
                        </div>
                      )}
                    </TableCell>
                    <TableCell className='space-y-1 text-right'>
                      <div className='tabular-nums'>
                        {showLimit ? `${usedText} / ${limitText}` : usedText}
                      </div>
                      {showLimit && (
                        <Progress
                          value={percent}
                          aria-label={t('Token usage')}
                          className={
                            row.limited
                              ? '[&_[data-slot=progress-indicator]]:bg-destructive ml-auto w-32'
                              : 'ml-auto w-32'
                          }
                        />
                      )}
                    </TableCell>
                    <TableCell className='text-right'>
                      <Badge variant={badgeVariant}>{badgeText}</Badge>
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        </div>
      )}

      {data && data.users.length < data.active_users && (
        <p className='text-muted-foreground text-xs tabular-nums'>
          {t('Showing top {{shown}} of {{total}} users.', {
            shown: data.users.length,
            total: data.active_users,
          })}
        </p>
      )}
    </SettingsControlGroup>
  )
}

export function SiteDailyTokenUsage(props: UsageQueryProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const data = props.query.data

  let badgeVariant: 'destructive' | 'secondary' | 'outline' = 'outline'
  let badgeText = t('Unlimited')
  let percent = 0
  let timeText = ''
  if (data) {
    if (data.site_limited) {
      badgeVariant = 'destructive'
      badgeText = t('Limit reached')
    } else if (data.site_enabled) {
      badgeVariant = 'secondary'
      badgeText = t('Active')
    }
    if (data.site_enabled && data.site_limit > 0) {
      percent = Math.min(
        100,
        Math.max(0, (data.site_used / data.site_limit) * 100)
      )
    }
    const formattedReset = formatTimestampToDate(data.reset_at, 'milliseconds')
    const baseText = data.site_limited
      ? t('Resets at {{time}}', { time: formattedReset })
      : t('Window resets at {{time}}', { time: formattedReset })
    timeText =
      data.reset_at > Date.now()
        ? `${baseText} (${formatTimestampRelative(data.reset_at, 'milliseconds', locale)})`
        : baseText
  }

  return (
    <SettingsControlGroup>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='flex flex-wrap items-center gap-2'>
          <span className='text-sm font-medium'>
            {t("Today's total token pool usage")}
          </span>
          {data && <Badge variant={badgeVariant}>{badgeText}</Badge>}
          {props.unsaved && <Badge variant='outline'>{t('Unsaved')}</Badge>}
        </div>
        <UsageRefreshButton
          isFetching={props.query.isFetching}
          onRefresh={() => void props.query.refetch()}
        />
      </div>

      {props.query.isError && (
        <UsageErrorAlert
          error={props.query.error}
          isFetching={props.query.isFetching}
          onRetry={() => void props.query.refetch()}
        />
      )}

      {data && (
        <div className='space-y-1.5 text-xs'>
          <div className='flex flex-wrap items-center gap-x-3 gap-y-1'>
            <span className='text-foreground font-medium tabular-nums'>
              {data.site_enabled
                ? `${formatNumber(data.site_used, locale)} / ${formatNumber(data.site_limit, locale)}`
                : formatNumber(data.site_used, locale)}
            </span>
            <span className='text-muted-foreground tabular-nums'>
              {timeText}
            </span>
          </div>
          {data.site_enabled && (
            <Progress
              value={percent}
              aria-label={t('Token usage')}
              className={
                data.site_limited
                  ? '[&_[data-slot=progress-indicator]]:bg-destructive w-full'
                  : 'w-full'
              }
            />
          )}
        </div>
      )}
    </SettingsControlGroup>
  )
}
