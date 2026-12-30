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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, RefreshCw, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useFieldArray, useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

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
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Progress } from '@/components/ui/progress'
import { toIntlLocale } from '@/i18n/languages'
import {
  formatNumber,
  formatTimestampRelative,
  formatTimestampToDate,
} from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import {
  getServerErrorMessage,
  requireServerSuccess,
} from '@/lib/server-error-message'

import { SettingsControlGroup } from '../components/settings-form-layout'
import { DraftNumberInput } from '../models/draft-number-input'
import {
  getModelTokenLimitStatuses,
  MAX_LIMITED_MODELS,
  MAX_MODEL_TOKENS,
  MODEL_TOKEN_LIMIT_STATUS_QUERY_KEY,
  updateModelTokenLimitResetAt,
  updateModelTokenLimitUsedTokens,
  type ModelTokenLimitStatus,
} from './lib/model-token-limits'
import type { RateLimitFormValues } from './rate-limit-section'

const DAY_MS = 24 * 60 * 60 * 1000

function toLocalDateTimeInput(ms: number): string {
  const date = new Date(ms)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

function ModelTokenLimitStatusRow(props: {
  status?: ModelTokenLimitStatus
  draftModel: string
  draftLimit: number
  locale?: string
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [editMode, setEditMode] = useState<'none' | 'usage' | 'reset'>('none')
  const [draftUsed, setDraftUsed] = useState(0)
  const [draftResetInput, setDraftResetInput] = useState('')
  const [validationError, setValidationError] = useState<string | null>(null)
  const updateMutation = useMutation({
    mutationFn: async (payload: { model: string; used_tokens: number }) =>
      requireServerSuccess(await updateModelTokenLimitUsedTokens(payload)),
    onSuccess: async () => {
      toast.success(t('Model token usage updated'))
      setEditMode('none')
      setValidationError(null)
      await queryClient.invalidateQueries({
        queryKey: MODEL_TOKEN_LIMIT_STATUS_QUERY_KEY,
      })
    },
    onError: (error: Error) => {
      handleServerError(error, t('Failed to update model token usage'))
    },
  })
  const resetTimeMutation = useMutation({
    mutationFn: async (payload: { model: string; reset_at: number }) =>
      requireServerSuccess(await updateModelTokenLimitResetAt(payload)),
    onSuccess: async () => {
      toast.success(t('Model reset time updated'))
      setEditMode('none')
      setValidationError(null)
      await queryClient.invalidateQueries({
        queryKey: MODEL_TOKEN_LIMIT_STATUS_QUERY_KEY,
      })
    },
    onError: (error: Error) => {
      handleServerError(error, t('Failed to update model reset time'))
    },
  })
  const status = props.status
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
  const active = status.started_at > 0
  const usedText = formatNumber(status.used_tokens, props.locale)
  const limitText = formatNumber(status.limit, props.locale)
  const percent =
    active && status.limit > 0
      ? Math.min(100, Math.max(0, (status.used_tokens / status.limit) * 100))
      : 0

  let badgeVariant: 'destructive' | 'secondary' | 'outline' = 'outline'
  let badgeText = t('Not started')
  if (status.limited) {
    badgeVariant = 'destructive'
    badgeText = t('Limit reached')
  } else if (active) {
    badgeVariant = 'secondary'
    badgeText = t('Active')
  }

  let timeText = t('No active window. Starts on the next request.')
  if (active) {
    const formattedReset = formatTimestampToDate(
      status.reset_at,
      'milliseconds'
    )
    const baseText = status.limited
      ? t('Resets at {{time}}', { time: formattedReset })
      : t('Window resets at {{time}}', { time: formattedReset })
    timeText =
      status.reset_at > Date.now()
        ? `${baseText} (${formatTimestampRelative(status.reset_at, 'milliseconds', props.locale)})`
        : baseText
  }

  const submitUsed = (value: number) => {
    if (!Number.isInteger(value) || value < 0) {
      setValidationError(t('Enter a non-negative integer'))
      return
    }
    if (value > MAX_MODEL_TOKENS) {
      setValidationError(t('The token limit cannot exceed 1,000,000,000,000.'))
      return
    }
    setValidationError(null)
    updateMutation.mutate({ model: status.model, used_tokens: value })
  }

  const submitResetAt = () => {
    if (!draftResetInput) {
      setValidationError(t('Select a valid reset time'))
      return
    }
    const parsed = new Date(draftResetInput).getTime()
    const now = Date.now()
    if (!Number.isFinite(parsed) || parsed <= now || parsed > now + DAY_MS) {
      setValidationError(t('Reset time must be within the next 24 hours'))
      return
    }
    setValidationError(null)
    resetTimeMutation.mutate({ model: status.model, reset_at: parsed })
  }

  return (
    <div className='border-border/60 space-y-1.5 border-t pt-2 text-xs'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='flex flex-wrap items-center gap-x-3 gap-y-1'>
          <Badge variant={badgeVariant}>{badgeText}</Badge>
          {limitChanged && <Badge variant='outline'>{t('Unsaved')}</Badge>}
          <span className='text-foreground tabular-nums'>
            {usedText} / {limitText}
          </span>
          <span className='text-muted-foreground tabular-nums'>{timeText}</span>
        </div>
        {editMode === 'none' && (
          <div className='flex flex-wrap items-center gap-1'>
            <Button
              type='button'
              variant='ghost'
              size='sm'
              onClick={() => {
                const defaultMs =
                  active && status.reset_at > Date.now()
                    ? status.reset_at
                    : Date.now() + DAY_MS - 60_000
                setDraftResetInput(toLocalDateTimeInput(defaultMs))
                setValidationError(null)
                setEditMode('reset')
              }}
            >
              {t('Adjust reset time')}
            </Button>
            <Button
              type='button'
              variant='ghost'
              size='sm'
              onClick={() => {
                setDraftUsed(status.used_tokens)
                setValidationError(null)
                setEditMode('usage')
              }}
            >
              {t('Adjust usage')}
            </Button>
          </div>
        )}
      </div>
      {active && (
        <Progress
          value={percent}
          aria-label={t('Token usage')}
          className={
            status.limited
              ? '[&_[data-slot=progress-indicator]]:bg-destructive w-full'
              : 'w-full'
          }
        />
      )}
      {editMode === 'usage' && (
        <div
          role='group'
          aria-label={t('Adjust usage')}
          className='flex flex-wrap items-center gap-2 pt-1'
        >
          <DraftNumberInput
            aria-label={t('Used tokens')}
            value={draftUsed}
            onValueChange={(next) => {
              setDraftUsed(next)
              if (validationError) setValidationError(null)
            }}
            min={0}
            max={MAX_MODEL_TOKENS}
            step={1}
            disabled={updateMutation.isPending}
            className='h-8 w-44'
          />
          <Button
            type='button'
            size='sm'
            disabled={updateMutation.isPending}
            onClick={() => submitUsed(draftUsed)}
          >
            {t('Apply')}
          </Button>
          <Button
            type='button'
            variant='outline'
            size='sm'
            disabled={updateMutation.isPending}
            onClick={() => submitUsed(0)}
          >
            {t('Reset to 0')}
          </Button>
          <Button
            type='button'
            variant='ghost'
            size='sm'
            disabled={updateMutation.isPending}
            onClick={() => {
              setEditMode('none')
              setValidationError(null)
            }}
          >
            {t('Cancel')}
          </Button>
          {validationError && (
            <span role='alert' className='text-destructive w-full text-xs'>
              {validationError}
            </span>
          )}
        </div>
      )}
      {editMode === 'reset' && (
        <div
          role='group'
          aria-label={t('Adjust reset time')}
          className='flex flex-wrap items-center gap-2 pt-1'
        >
          <Input
            type='datetime-local'
            aria-label={t('Next reset time')}
            value={draftResetInput}
            onChange={(e) => {
              setDraftResetInput(e.target.value)
              if (validationError) setValidationError(null)
            }}
            disabled={resetTimeMutation.isPending}
            className='h-8 w-52'
          />
          <Button
            type='button'
            size='sm'
            disabled={resetTimeMutation.isPending}
            onClick={submitResetAt}
          >
            {t('Apply')}
          </Button>
          <Button
            type='button'
            variant='ghost'
            size='sm'
            disabled={resetTimeMutation.isPending}
            onClick={() => {
              setEditMode('none')
              setValidationError(null)
            }}
          >
            {t('Cancel')}
          </Button>
          {validationError && (
            <span role='alert' className='text-destructive w-full text-xs'>
              {validationError}
            </span>
          )}
        </div>
      )}
    </div>
  )
}

export function ModelTokenLimits() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { control, formState } = useFormContext<RateLimitFormValues>()
  const { fields, append, remove } = useFieldArray({
    control,
    name: 'SiteModelTokenLimits',
  })
  const draftRows = useWatch({ control, name: 'SiteModelTokenLimits' })
  const hasSavedRules =
    (formState.defaultValues?.SiteModelTokenLimits?.length ?? 0) > 0
  const statusQuery = useQuery({
    queryKey: MODEL_TOKEN_LIMIT_STATUS_QUERY_KEY,
    queryFn: async () =>
      requireServerSuccess(await getModelTokenLimitStatuses()).data ?? [],
    enabled: hasSavedRules,
    meta: { errorToast: false },
  })
  const statusData = statusQuery.data
  const statusByModel = useMemo(() => {
    const map = new Map<string, ModelTokenLimitStatus>()
    for (const item of statusData ?? []) {
      map.set(item.model.toLowerCase(), item)
    }
    return map
  }, [statusData])
  const limitedCount = hasSavedRules
    ? (statusData?.filter((item) => item.limited).length ?? 0)
    : 0
  const full = fields.length >= MAX_LIMITED_MODELS
  const error = formState.errors.SiteModelTokenLimits
  const statusError =
    hasSavedRules && statusQuery.isError
      ? getServerErrorMessage(
          statusQuery.error,
          t('Failed to load model token limit statuses')
        )
      : null

  return (
    <SettingsControlGroup>
      <FieldSet className='min-w-0 gap-3' disabled={formState.isSubmitting}>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <div className='flex flex-wrap items-center gap-2'>
            <FieldLegend variant='label' className='mb-0'>
              {t('Site-wide token limits by model')}
            </FieldLegend>
            {limitedCount > 0 && (
              <Badge variant='destructive' className='tabular-nums'>
                {t('{{count}} limited', { count: limitedCount })}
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
            'All users share each listed model’s limit on actual input and output tokens. Unlisted models have no per-model limit.'
          )}{' '}
          {t(
            'The first request for a model starts a fixed 24-hour window. The next request after expiry starts a new window.'
          )}{' '}
          {t(
            'At the limit, only new requests for that model are rejected until the window ends. Requests in progress continue.'
          )}
        </FieldDescription>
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
                  name={`SiteModelTokenLimits.${index}.model`}
                  rules={{
                    deps:
                      fields.length > 1 ? 'SiteModelTokenLimits' : undefined,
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
                  name={`SiteModelTokenLimits.${index}.limit`}
                  render={({ field }) => (
                    <FormItem className='col-start-1 min-w-0 sm:col-start-auto'>
                      <FormLabel>{t('Token limit per 24 hours')}</FormLabel>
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
                <ModelTokenLimitStatusRow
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
          {t('Add model')}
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
