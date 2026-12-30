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
import { zodResolver } from '@hookform/resolvers/zod'
import { useQueryClient } from '@tanstack/react-query'
import { Code2, Palette } from 'lucide-react'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'

import { JsonCodeEditor } from '@/components/json-code-editor'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { getServerErrorMessage } from '@/lib/server-error-message'

import {
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'
import { SiteDailyTokenUsage, UserDailyTokenUsage } from './daily-token-usage'
import {
  DAILY_TOKEN_USAGE_QUERY_KEY,
  useDailyTokenUsage,
} from './lib/daily-token-usage'
import {
  createModelTokenLimitsSchema,
  MODEL_TOKEN_LIMIT_STATUS_QUERY_KEY,
} from './lib/model-token-limits'
import { USER_MODEL_DAILY_TOKEN_LIMIT_STATUS_QUERY_KEY } from './lib/user-model-daily-token-limits'
import { ModelTokenLimits } from './model-token-limits'
import { RateLimitVisualEditor } from './rate-limit-visual-editor'
import { UserModelDailyTokenLimits } from './user-model-daily-token-limits'

const isValidJSON = (value: string | undefined) => {
  if (!value || value.trim() === '') return true
  try {
    const parsed = JSON.parse(value)
    if (typeof parsed !== 'object' || Array.isArray(parsed)) {
      return false
    }
    for (const [, val] of Object.entries(parsed)) {
      if (!Array.isArray(val) || val.length !== 2) return false
      if (typeof val[0] !== 'number' || typeof val[1] !== 'number') return false
      if (val[0] < 0 || val[1] < 1) return false
      if (val[0] > 2147483647 || val[1] > 2147483647) return false
    }
    return true
  } catch {
    return false
  }
}

const RESET_TIME_REGEX = /^([01]\d|2[0-3]):[0-5]\d$/

const createRateLimitSchema = (t: (key: string) => string) =>
  z.object({
    ModelRequestRateLimitEnabled: z.boolean(),
    ModelRequestRateLimitDurationMinutes: z.number().min(0),
    ModelRequestRateLimitCount: z.number().min(0).max(100000000),
    ModelRequestRateLimitSuccessCount: z.number().min(1).max(100000000),
    ModelRequestRateLimitGroup: z
      .string()
      .optional()
      .refine(isValidJSON, {
        message: t('Invalid JSON format or values out of allowed range'),
      }),
    UserConcurrencyLimitEnabled: z.boolean(),
    UserConcurrencyLimitMax: z.number().min(1).max(1000),
    UserConcurrencyLimitExemptions: z.string().optional(),
    UserDailyTokenLimitEnabled: z.boolean(),
    UserDailyTokenLimit: z.number().min(1).max(1000000000000),
    UserDailyTokenLimitExemptions: z.string().optional(),
    UserDailyTokenResetTime: z
      .string()
      .regex(
        RESET_TIME_REGEX,
        t('Reset time must use HH:MM format (00:00 to 23:59)')
      ),
    SiteDailyTokenLimitEnabled: z.boolean(),
    SiteDailyTokenLimit: z.number().min(1).max(1000000000000),
    SiteDailyTokenResetTime: z
      .string()
      .regex(
        RESET_TIME_REGEX,
        t('Reset time must use HH:MM format (00:00 to 23:59)')
      ),
    SiteModelTokenLimits: createModelTokenLimitsSchema(t),
    UserModelDailyTokenLimits: createModelTokenLimitsSchema(t),
    UserModelDailyTokenLimitExemptions: z.string().optional(),
    UserModelDailyTokenResetTime: z
      .string()
      .regex(
        RESET_TIME_REGEX,
        t('Reset time must use HH:MM format (00:00 to 23:59)')
      ),
    UserTokenLimitsDisplayEnabled: z.boolean(),
  })

export type RateLimitFormValues = z.infer<
  ReturnType<typeof createRateLimitSchema>
>

type RateLimitSectionProps = {
  defaultValues: RateLimitFormValues
}

const DAILY_TOKEN_OPTION_KEYS = new Set([
  'UserDailyTokenLimitEnabled',
  'UserDailyTokenLimit',
  'UserDailyTokenLimitExemptions',
  'UserDailyTokenResetTime',
  'SiteDailyTokenLimitEnabled',
  'SiteDailyTokenLimit',
  'SiteDailyTokenResetTime',
])

export function RateLimitSection({ defaultValues }: RateLimitSectionProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const updateOption = useUpdateOption()
  const dailyUsageQuery = useDailyTokenUsage()
  const [useVisualEditor, setUseVisualEditor] = useState(true)

  const rateLimitSchema = createRateLimitSchema(t)

  const form = useForm<RateLimitFormValues>({
    resolver: zodResolver(rateLimitSchema),
    mode: 'onChange', // Enable real-time validation
    values: defaultValues,
  })
  const dirtyFields = form.formState.dirtyFields
  const userDailyUnsaved = Boolean(
    dirtyFields.UserDailyTokenLimitEnabled ||
    dirtyFields.UserDailyTokenLimit ||
    dirtyFields.UserDailyTokenLimitExemptions ||
    dirtyFields.UserDailyTokenResetTime
  )
  const siteDailyUnsaved = Boolean(
    dirtyFields.SiteDailyTokenLimitEnabled ||
    dirtyFields.SiteDailyTokenLimit ||
    dirtyFields.SiteDailyTokenResetTime
  )

  const onSubmit = async (values: RateLimitFormValues) => {
    const saved = form.formState.defaultValues
    let dailyOptionUpdated = false
    for (const [key, value] of Object.entries(values)) {
      const previous = saved?.[key as keyof RateLimitFormValues]
      const next = Array.isArray(value) ? JSON.stringify(value) : value
      if (
        next === (Array.isArray(previous) ? JSON.stringify(previous) : previous)
      ) {
        continue
      }
      try {
        await updateOption.mutateAsync({ key, value: next ?? '' })
      } catch (error) {
        // useUpdateOption reports the failure. Keep the draft for a retry.
        if (
          key === 'SiteModelTokenLimits' ||
          key === 'UserModelDailyTokenLimits'
        ) {
          form.setError(key, {
            type: 'server',
            message: getServerErrorMessage(
              error,
              t('Invalid model token limits')
            ),
          })
        }
        if (dailyOptionUpdated) {
          await queryClient.invalidateQueries({
            queryKey: DAILY_TOKEN_USAGE_QUERY_KEY,
          })
        }
        return
      }
      if (key === 'SiteModelTokenLimits') {
        await queryClient.invalidateQueries({
          queryKey: MODEL_TOKEN_LIMIT_STATUS_QUERY_KEY,
        })
      }
      if (
        key === 'UserModelDailyTokenLimits' ||
        key === 'UserModelDailyTokenLimitExemptions' ||
        key === 'UserModelDailyTokenResetTime'
      ) {
        await queryClient.invalidateQueries({
          queryKey: USER_MODEL_DAILY_TOKEN_LIMIT_STATUS_QUERY_KEY,
        })
      }
      if (DAILY_TOKEN_OPTION_KEYS.has(key)) {
        dailyOptionUpdated = true
      }
    }
    if (dailyOptionUpdated) {
      await queryClient.invalidateQueries({
        queryKey: DAILY_TOKEN_USAGE_QUERY_KEY,
      })
    }
    form.reset(values)
  }

  return (
    <SettingsSection title={t('Rate Limiting')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)}>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={form.formState.isSubmitting}
            saveLabel='Save rate limits'
          />
          <FormField
            control={form.control}
            name='ModelRequestRateLimitEnabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Enable rate limiting')}</FormLabel>
                  <FormDescription>
                    {t(
                      'This controls model request rate limiting. Web/API route throttling is configured by environment variables and may still return 429.'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />

          <FormField
            control={form.control}
            name='UserConcurrencyLimitEnabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>
                    {t('Enable per-user concurrency limiting')}
                  </FormLabel>
                  <FormDescription>
                    {t('Limit simultaneous in-flight requests for each UID')}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />

          <div className='grid gap-4 md:grid-cols-2'>
            <FormField
              control={form.control}
              name='UserConcurrencyLimitMax'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Max concurrent requests per user')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={1}
                      max={1000}
                      step={1}
                      {...field}
                      onChange={(e) =>
                        field.onChange(Number.parseInt(e.target.value) || 1)
                      }
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Maximum in-flight requests allowed for each UID')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='UserConcurrencyLimitExemptions'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Excluded user IDs')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder={t(
                        'Comma-separated UIDs, for example: 1, 42'
                      )}
                      {...field}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('These UIDs bypass the concurrency limit')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

          <FormField
            control={form.control}
            name='UserDailyTokenLimitEnabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>
                    {t('Enable daily token limit per user')}
                  </FormLabel>
                  <FormDescription>
                    {t("Limit each user's total tokens per day")}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />

          <div className='grid gap-4 md:grid-cols-3'>
            <FormField
              control={form.control}
              name='UserDailyTokenLimit'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Daily token limit per user')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={1}
                      max={1000000000000}
                      step={1}
                      {...field}
                      onChange={(e) =>
                        field.onChange(Number.parseInt(e.target.value) || 1)
                      }
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Maximum prompt and completion tokens per UID each day')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='UserDailyTokenLimitExemptions'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Daily token exempt user IDs')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder={t(
                        'Comma-separated UIDs, for example: 1, 42'
                      )}
                      {...field}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('These UIDs bypass the daily token limit')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='UserDailyTokenResetTime'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Daily reset time (user)')}</FormLabel>
                  <FormControl>
                    <Input type='time' step={60} {...field} />
                  </FormControl>
                  <FormDescription>
                    {t('Local time when user daily counters reset')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

          <UserDailyTokenUsage
            query={dailyUsageQuery}
            unsaved={userDailyUnsaved}
          />

          <FormField
            control={form.control}
            name='SiteDailyTokenLimitEnabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>
                    {t('Enable site-wide daily token limit')}
                  </FormLabel>
                  <FormDescription>
                    {t('Limit total tokens used across the site each day')}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />

          <div className='grid gap-4 md:grid-cols-2'>
            <FormField
              control={form.control}
              name='SiteDailyTokenLimit'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Site-wide daily token limit')}</FormLabel>
                  <FormControl>
                    <Input
                      type='number'
                      min={1}
                      max={1000000000000}
                      step={1}
                      {...field}
                      onChange={(e) =>
                        field.onChange(Number.parseInt(e.target.value) || 1)
                      }
                    />
                  </FormControl>
                  <FormDescription>
                    {t('Maximum tokens used by all users each day')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='SiteDailyTokenResetTime'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Daily reset time (site pool)')}</FormLabel>
                  <FormControl>
                    <Input type='time' step={60} {...field} />
                  </FormControl>
                  <FormDescription>
                    {t('Local time when the site token pool resets')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

          <SiteDailyTokenUsage
            query={dailyUsageQuery}
            unsaved={siteDailyUnsaved}
          />

          <ModelTokenLimits />

          <UserModelDailyTokenLimits />

          <FormField
            control={form.control}
            name='UserTokenLimitsDisplayEnabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Show token limits to users')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Allow users to view their daily token limits, model limits, current usage, and remaining quota on the overview page'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />

          <div className='grid gap-4 md:grid-cols-3'>
            <FormField
              control={form.control}
              name='ModelRequestRateLimitDurationMinutes'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Limit period')}</FormLabel>
                  <FormControl>
                    <div className='flex items-center gap-2'>
                      <Input
                        type='number'
                        min={0}
                        step={1}
                        {...field}
                        onChange={(e) =>
                          field.onChange(Number.parseInt(e.target.value) || 0)
                        }
                      />
                      <span className='text-muted-foreground text-sm'>
                        {t('minutes')}
                      </span>
                    </div>
                  </FormControl>
                  <FormDescription>
                    {t('Time window for rate limiting')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='ModelRequestRateLimitCount'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Max requests per period')}</FormLabel>
                  <FormControl>
                    <div className='flex items-center gap-2'>
                      <Input
                        type='number'
                        min={0}
                        max={100000000}
                        step={1}
                        {...field}
                        onChange={(e) =>
                          field.onChange(Number.parseInt(e.target.value) || 0)
                        }
                      />
                      <span className='text-muted-foreground text-sm'>
                        {t('times')}
                      </span>
                    </div>
                  </FormControl>
                  <FormDescription>
                    {t('Including failed requests, 0 = unlimited')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            <FormField
              control={form.control}
              name='ModelRequestRateLimitSuccessCount'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Max successful requests')}</FormLabel>
                  <FormControl>
                    <div className='flex items-center gap-2'>
                      <Input
                        type='number'
                        min={1}
                        max={100000000}
                        step={1}
                        {...field}
                        onChange={(e) =>
                          field.onChange(Number.parseInt(e.target.value) || 1)
                        }
                      />
                      <span className='text-muted-foreground text-sm'>
                        {t('times')}
                      </span>
                    </div>
                  </FormControl>
                  <FormDescription>
                    {t('Only successful requests')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

          <FormField
            control={form.control}
            name='ModelRequestRateLimitGroup'
            render={({ field }) => (
              <FormItem>
                <div className='flex items-center justify-between'>
                  <FormLabel>{t('Group-based rate limits')}</FormLabel>
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    onClick={() => setUseVisualEditor(!useVisualEditor)}
                  >
                    {useVisualEditor ? (
                      <>
                        <Code2 className='mr-2 h-4 w-4' />
                        {t('JSON Mode')}
                      </>
                    ) : (
                      <>
                        <Palette className='mr-2 h-4 w-4' />
                        {t('Visual Mode')}
                      </>
                    )}
                  </Button>
                </div>
                <FormControl>
                  {useVisualEditor ? (
                    <RateLimitVisualEditor
                      value={field.value || ''}
                      onChange={field.onChange}
                    />
                  ) : (
                    <JsonCodeEditor
                      value={field.value || ''}
                      onChange={field.onChange}
                      name={field.name}
                      onBlur={field.onBlur}
                      textareaRef={field.ref}
                      placeholder={`{\n  "default": [200, 100],\n  "vip": [0, 1000]\n}`}
                      aria-invalid={Boolean(
                        form.formState.errors.ModelRequestRateLimitGroup
                      )}
                    />
                  )}
                </FormControl>
                {!useVisualEditor && (
                  <FormDescription>
                    <div className='space-y-1 text-xs'>
                      <p className='font-semibold'>{t('Format:')}</p>
                      <ul className='list-inside list-disc space-y-0.5 pl-2'>
                        <li>
                          {t('JSON object:')}{' '}
                          {`{"groupName": [maxRequests, maxSuccess]}`}
                        </li>
                        <li>
                          {t('Example:')}{' '}
                          {`{"default": [200, 100], "vip": [0, 1000]}`}
                        </li>
                        <li>
                          {t(
                            'maxRequests ≥ 0, maxSuccess ≥ 1, both ≤ 2,147,483,647'
                          )}
                        </li>
                        <li>
                          {t(
                            'Group config overrides global limits, shares the same period'
                          )}
                        </li>
                      </ul>
                    </div>
                  </FormDescription>
                )}
                <FormMessage />
              </FormItem>
            )}
          />
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
