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
import { useEffect } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'

import { Checkbox } from '@/components/ui/checkbox'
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
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'

import {
  SettingsControlGroup,
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

const CLIENT_PRESETS = [
  { id: 'claude-code', label: 'Claude Code' },
  { id: 'codex', label: 'Codex' },
  { id: 'cursor', label: 'Cursor' },
  { id: 'cline', label: 'Cline' },
  { id: 'roo-code', label: 'Roo Code' },
  { id: 'windsurf', label: 'Windsurf' },
  { id: 'aider', label: 'Aider' },
  { id: 'opencode', label: 'OpenCode' },
  { id: 'sillytavern', label: 'SillyTavern' },
] as const

const clientRestrictionSchema = z.object({
  ClientRestrictionEnabled: z.boolean(),
  ClientRestrictionMode: z.enum(['block', 'allow']),
  ClientRestrictionPresets: z.string(),
  ClientRestrictionPatterns: z.string(),
  ClientRestrictionExemptions: z.string(),
})

type ClientRestrictionFormValues = z.infer<typeof clientRestrictionSchema>

type ClientRestrictionSectionProps = {
  defaultValues: ClientRestrictionFormValues
}

function parsePresets(raw: string): string[] {
  return raw
    .split(/[,\s;]+/)
    .map((item) => item.trim().toLowerCase())
    .filter(Boolean)
}

export function ClientRestrictionSection(props: ClientRestrictionSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()

  const form = useForm<ClientRestrictionFormValues>({
    resolver: zodResolver(clientRestrictionSchema),
    mode: 'onChange',
    defaultValues: props.defaultValues,
  })

  useEffect(() => {
    form.reset(props.defaultValues)
  }, [props.defaultValues, form])

  const onSubmit = async (values: ClientRestrictionFormValues) => {
    const updates = Object.entries(values).filter(
      ([key, value]) =>
        value !== props.defaultValues[key as keyof ClientRestrictionFormValues]
    )

    for (const [key, value] of updates) {
      await updateOption.mutateAsync({ key, value })
    }
  }

  return (
    <SettingsSection title={t('Client Restrictions')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)}>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
            saveLabel='Save client restrictions'
          />

          <FormField
            control={form.control}
            name='ClientRestrictionEnabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Enable client restrictions')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Block or allow API requests based on User-Agent and client request headers'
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
            name='ClientRestrictionMode'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Restriction mode')}</FormLabel>
                <FormControl>
                  <Select
                    items={[
                      {
                        value: 'block',
                        label: t('Block matched clients'),
                      },
                      {
                        value: 'allow',
                        label: t('Allow only matched clients'),
                      },
                    ]}
                    value={field.value}
                    onValueChange={(value) => {
                      if (value === 'block' || value === 'allow') {
                        field.onChange(value)
                      }
                    }}
                  >
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent alignItemWithTrigger={false}>
                      <SelectGroup>
                        <SelectItem value='block'>
                          {t('Block matched clients')}
                        </SelectItem>
                        <SelectItem value='allow'>
                          {t('Allow only matched clients')}
                        </SelectItem>
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                </FormControl>
                <FormDescription>
                  {t(
                    'When no presets or custom rules are set, requests are allowed to prevent lockouts'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='ClientRestrictionExemptions'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Client restriction exempt user IDs')}</FormLabel>
                <FormControl>
                  <Input
                    placeholder={t('Comma-separated UIDs, for example: 1, 42')}
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t('These UIDs bypass client restrictions')}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='ClientRestrictionPresets'
            render={({ field }) => {
              const selected = parsePresets(field.value)
              const togglePreset = (presetId: string, checked: boolean) => {
                const next = checked
                  ? [...new Set([...selected, presetId])]
                  : selected.filter((item) => item !== presetId)
                field.onChange(next.join(','))
              }
              return (
                <FormItem data-settings-form-span='full'>
                  <FormLabel>{t('Client presets')}</FormLabel>
                  <SettingsControlGroup className='grid grid-cols-2 gap-3 space-y-0 sm:grid-cols-3'>
                    {CLIENT_PRESETS.map((preset) => {
                      const controlId = `client-preset-${preset.id}`
                      return (
                        <div
                          key={preset.id}
                          className='flex items-center gap-2'
                        >
                          <Checkbox
                            id={controlId}
                            checked={selected.includes(preset.id)}
                            onCheckedChange={(checked) =>
                              togglePreset(preset.id, checked === true)
                            }
                          />
                          <Label
                            htmlFor={controlId}
                            className='cursor-pointer text-sm font-normal'
                          >
                            {preset.label}
                          </Label>
                        </div>
                      )
                    })}
                  </SettingsControlGroup>
                  <FormDescription>
                    {t(
                      'Matches known User-Agent strings and client headers such as x-claude-code-session-id'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )
            }}
          />

          <FormField
            control={form.control}
            name='ClientRestrictionPatterns'
            render={({ field }) => (
              <FormItem data-settings-form-span='full'>
                <FormLabel>{t('Custom matching rules')}</FormLabel>
                <FormControl>
                  <Textarea
                    rows={5}
                    placeholder={
                      'my-agent\nheader:X-Client-Type=bot\nheader:X-Bot-Token'
                    }
                    {...field}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'One rule per line (case-insensitive): User-Agent substring, header:Name, or header:Name=value'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
