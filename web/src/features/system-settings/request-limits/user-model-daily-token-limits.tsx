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
import { Plus, RefreshCw, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useFieldArray, useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  FieldDescription,
  FieldError,
  FieldLegend,
  FieldSet,
} from '@/components/ui/field'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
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
import {
  getServerErrorMessage,
  requireServerSuccess,
} from '@/lib/server-error-message'

import { SettingsControlGroup } from '../components/settings-form-layout'
import { DraftNumberInput } from '../models/draft-number-input'
import { MAX_LIMITED_MODELS, MAX_MODEL_TOKENS } from './lib/model-token-limits'
import {
  getUserModelDailyTokenLimitStatuses,
  USER_MODEL_DAILY_TOKEN_LIMIT_STATUS_QUERY_KEY,
  type UserModelDailyTokenLimitStatus,
} from './lib/user-model-daily-token-limits'
import type { RateLimitFormValues } from './rate-limit-section'

function UserModelDailyStatusRow(props: {
  status?: UserModelDailyTokenLimitStatus
  draftModel: string
  draftLimit: number
  locale?: string
}) {
  const { t } = useTranslation()
  const [filter, setFilter] = useState('')
  const status = props.status
  const users = status?.users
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

  if (!status) {
    if (!props.draftModel.trim()) return null
    return (
      <div className='border-border/60 flex flex-wrap items-center gap-2 border-t pt-2 text-xs'>
        <Badge variant='outline'>{t('Not saved')}</Badge>
        <span className='text-muted-foreground'>
          {t('Save to start tracking this model.')}
        </span>
      </div>
    )
  }

  const limitChanged =
    Number.isFinite(props.draftLimit) && props.draftLimit !== status.limit
  const formattedReset = formatTimestampToDate(status.reset_at, 'milliseconds')
  const baseReset = t('Window resets at {{time}}', { time: formattedReset })
  const timeText =
    status.reset_at > Date.now()
      ? `${baseReset} (${formatTimestampRelative(status.reset_at, 'milliseconds', props.locale)})`
      : baseReset

  return (
    <div className='border-border/60 space-y-2 border-t pt-2 text-xs'>
      <div className='flex flex-wrap items-center gap-x-3 gap-y-1'>
        <Badge variant='secondary' className='tabular-nums'>
          {t('{{count}} users', { count: status.active_users })}
        </Badge>
        {status.limited_users > 0 && (
          <Badge variant='destructive' className='tabular-nums'>
            {t('{{count}} limited', { count: status.limited_users })}
          </Badge>
        )}
        {limitChanged && <Badge variant='outline'>{t('Unsaved')}</Badge>}
        <span className='text-muted-foreground tabular-nums'>{timeText}</span>
      </div>

      {status.users.length === 0 && (
        <p className='text-muted-foreground text-xs'>
          {t('No token usage recorded today.')}
        </p>
      )}

      {status.users.length > 0 && (
        <div className='space-y-2'>
          <Input
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder={t('Filter by UID or username')}
            aria-label={t('Filter by UID or username')}
            className='h-8 max-w-xs text-xs'
          />
          {filteredUsers.length === 0 ? (
            <p className='text-muted-foreground text-xs'>
              {t('No matching users.')}
            </p>
          ) : (
            <div className='bg-background/60 max-h-60 overflow-y-auto rounded-lg border'>
              <Table withContainer={false}>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('User')}</TableHead>
                    <TableHead className='text-right'>
                      {t('Tokens used today')}
                    </TableHead>
                    <TableHead className='w-28 text-right'>
                      {t('Status')}
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody className='[&>tr]:h-auto [&>tr>td]:py-2'>
                  {filteredUsers.map((row) => {
                    const name = row.display_name || row.username
                    const usedText = formatNumber(row.used_tokens, props.locale)
                    const limitText = formatNumber(status.limit, props.locale)
                    const percent =
                      !row.exempt && status.limit > 0
                        ? Math.min(
                            100,
                            Math.max(0, (row.used_tokens / status.limit) * 100)
                          )
                        : 0
                    let badgeVariant: 'destructive' | 'secondary' | 'outline' =
                      'secondary'
                    let badgeText = t('Active')
                    if (row.exempt) {
                      badgeVariant = 'outline'
                      badgeText = t('Exempt')
                    } else if (row.limited) {
                      badgeVariant = 'destructive'
                      badgeText = t('Limit reached')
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
                            {row.exempt
                              ? usedText
                              : `${usedText} / ${limitText}`}
                          </div>
                          {!row.exempt && (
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
          {status.users.length < status.active_users && (
            <p className='text-muted-foreground text-xs tabular-nums'>
              {t('Showing top {{shown}} of {{total}} users.', {
                shown: status.users.length,
                total: status.active_users,
              })}
            </p>
          )}
        </div>
      )}
    </div>
  )
}

export function UserModelDailyTokenLimits() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { control, formState } = useFormContext<RateLimitFormValues>()
  const { fields, append, remove } = useFieldArray({
    control,
    name: 'UserModelDailyTokenLimits',
  })
  const draftRows = useWatch({ control, name: 'UserModelDailyTokenLimits' })
  const hasSavedRules =
    (formState.defaultValues?.UserModelDailyTokenLimits?.length ?? 0) > 0
  const statusQuery = useQuery({
    queryKey: USER_MODEL_DAILY_TOKEN_LIMIT_STATUS_QUERY_KEY,
    queryFn: async () =>
      requireServerSuccess(await getUserModelDailyTokenLimitStatuses()).data ??
      [],
    enabled: hasSavedRules,
    meta: { errorToast: false },
  })
  const statusData = statusQuery.data
  const statusByModel = useMemo(() => {
    const map = new Map<string, UserModelDailyTokenLimitStatus>()
    for (const item of statusData ?? []) {
      map.set(item.model.toLowerCase(), item)
    }
    return map
  }, [statusData])
  const limitedUsersTotal = hasSavedRules
    ? (statusData?.reduce((sum, item) => sum + item.limited_users, 0) ?? 0)
    : 0
  const full = fields.length >= MAX_LIMITED_MODELS
  const error = formState.errors.UserModelDailyTokenLimits
  const statusError =
    hasSavedRules && statusQuery.isError
      ? getServerErrorMessage(
          statusQuery.error,
          t('Failed to load per-user daily model token limits')
        )
      : null

  return (
    <SettingsControlGroup>
      <FieldSet className='min-w-0 gap-3' disabled={formState.isSubmitting}>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <div className='flex flex-wrap items-center gap-2'>
            <FieldLegend variant='label' className='mb-0'>
              {t('Daily token limits per user by model')}
            </FieldLegend>
            {limitedUsersTotal > 0 && (
              <Badge variant='destructive' className='tabular-nums'>
                {t('{{count}} limited', { count: limitedUsersTotal })}
              </Badge>
            )}
          </div>
          {hasSavedRules && (
            <Button
              type='button'
              variant='ghost'
              size='sm'
              disabled={statusQuery.isFetching}
              onClick={() => void statusQuery.refetch()}
            >
              <RefreshCw
                data-icon='inline-start'
                aria-hidden='true'
                className={statusQuery.isFetching ? 'animate-spin' : undefined}
              />
              {t('Refresh status')}
            </Button>
          )}
        </div>
        <FieldDescription>
          {t(
            'Each user has an independent daily limit on actual input and output tokens for each listed model. Unlisted models have no per-user model limit.'
          )}{' '}
          {t(
            "Limits reset daily at the configured local time. At the limit, only that user's new requests for that model are rejected until reset. Requests in progress continue."
          )}
        </FieldDescription>

        <div className='grid gap-4 md:grid-cols-2'>
          <FormField
            control={control}
            name='UserModelDailyTokenLimitExemptions'
            render={({ field }) => (
              <FormItem>
                <FormLabel>
                  {t('Per-user model daily limit exempt user IDs')}
                </FormLabel>
                <FormControl>
                  <Input
                    placeholder={t('Comma-separated UIDs, for example: 1, 42')}
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t('These UIDs bypass per-user daily token limits by model')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={control}
            name='UserModelDailyTokenResetTime'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Daily reset time (per-user models)')}</FormLabel>
                <FormControl>
                  <Input type='time' step={60} {...field} />
                </FormControl>
                <FormDescription>
                  {t('Local time when per-user daily model counters reset')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </div>

        {statusError && (
          <Alert variant='destructive'>
            <AlertDescription className='flex flex-wrap items-center justify-between gap-2'>
              <span>{statusError}</span>
              <Button
                type='button'
                variant='outline'
                size='sm'
                disabled={statusQuery.isFetching}
                onClick={() => void statusQuery.refetch()}
              >
                {t('Retry')}
              </Button>
            </AlertDescription>
          </Alert>
        )}

        {fields.map((row, index) => {
          const draftModel = draftRows?.[index]?.model ?? row.model
          const draftLimit = draftRows?.[index]?.limit ?? row.limit
          const status = statusByModel.get(draftModel.trim().toLowerCase())
          return (
            <div
              key={row.id}
              className='bg-background/60 min-w-0 space-y-2.5 rounded-lg border p-3'
            >
              <div className='grid min-w-0 grid-cols-[1fr_auto] items-start gap-2 sm:grid-cols-[1fr_1fr_auto]'>
                <FormField
                  control={control}
                  name={`UserModelDailyTokenLimits.${index}.model`}
                  rules={{
                    deps:
                      fields.length > 1
                        ? 'UserModelDailyTokenLimits'
                        : undefined,
                  }}
                  render={({ field }) => (
                    <FormItem className='min-w-0'>
                      <FormLabel>{t('Model name')}</FormLabel>
                      <FormControl>
                        <Input
                          {...field}
                          autoComplete='off'
                          spellCheck={false}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <FormField
                  control={control}
                  name={`UserModelDailyTokenLimits.${index}.limit`}
                  render={({ field }) => (
                    <FormItem className='col-start-1 min-w-0 sm:col-start-auto'>
                      <FormLabel>{t('Daily token limit per user')}</FormLabel>
                      <FormControl>
                        <DraftNumberInput
                          name={field.name}
                          value={field.value || ''}
                          onValueChange={field.onChange}
                          onBlur={field.onBlur}
                          min={1}
                          max={MAX_MODEL_TOKENS}
                          step={1}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
                <Button
                  type='button'
                  variant='ghost'
                  size='icon'
                  className='text-muted-foreground hover:text-destructive col-start-2 row-start-1 mt-5 sm:col-start-3'
                  aria-label={t('Delete {{name}}', {
                    name: `${t('Model')} ${index + 1}`,
                  })}
                  onClick={() => remove(index)}
                >
                  <Trash2 aria-hidden='true' />
                </Button>
              </div>
              {hasSavedRules || draftModel.trim() ? (
                <UserModelDailyStatusRow
                  status={status}
                  draftModel={draftModel}
                  draftLimit={draftLimit}
                  locale={locale}
                />
              ) : null}
            </div>
          )
        })}

        <FieldError>{error?.root?.message ?? error?.message}</FieldError>
        <Button
          type='button'
          variant='outline'
          size='sm'
          className='self-start'
          disabled={full}
          onClick={() => append({ model: '', limit: 0 })}
        >
          <Plus data-icon='inline-start' aria-hidden='true' />
          {t('Add user model limit')}
        </Button>
        {full && (
          <FieldDescription>
            {t('You can set limits for up to 1,000 models.')}
          </FieldDescription>
        )}
      </FieldSet>
    </SettingsControlGroup>
  )
}
