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
import { Plus, Trash2 } from 'lucide-react'
import { useFieldArray, useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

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

import { SettingsControlGroup } from '../components/settings-form-layout'
import { DraftNumberInput } from '../models/draft-number-input'
import { MAX_LIMITED_MODELS, MAX_MODEL_TOKENS } from './lib/model-token-limits'
import type { RateLimitFormValues } from './rate-limit-section'

export function ModelTokenLimits() {
  const { t } = useTranslation()
  const { control, formState } = useFormContext<RateLimitFormValues>()
  const { fields, append, remove } = useFieldArray({
    control,
    name: 'SiteModelTokenLimits',
  })
  const full = fields.length >= MAX_LIMITED_MODELS
  const error = formState.errors.SiteModelTokenLimits

  return (
    <SettingsControlGroup>
      <FieldSet className='min-w-0 gap-3' disabled={formState.isSubmitting}>
        <FieldLegend variant='label'>
          {t('Site-wide token limits by model')}
        </FieldLegend>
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
        {fields.map((row, index) => (
          <div
            key={row.id}
            className='grid min-w-0 grid-cols-[1fr_auto] items-start gap-2 sm:grid-cols-[1fr_1fr_auto]'
          >
            <FormField
              control={control}
              name={`SiteModelTokenLimits.${index}.model`}
              rules={{
                deps: fields.length > 1 ? 'SiteModelTokenLimits' : undefined,
              }}
              render={({ field }) => (
                <FormItem className='min-w-0'>
                  <FormLabel>{t('Model name')}</FormLabel>
                  <FormControl>
                    <Input {...field} autoComplete='off' spellCheck={false} />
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
        ))}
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
