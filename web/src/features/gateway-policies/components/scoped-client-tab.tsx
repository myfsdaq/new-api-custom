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
import { Plus, ShieldCheck, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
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
import { TitledCard } from '@/components/ui/titled-card'

import { GATEWAY_CLIENT_PRESETS } from '../constants'
import type {
  ScopedClientAction,
  ScopedClientMode,
  ScopedClientRestrictionConfig,
  ScopedClientRule,
  ScopedClientScope,
} from '../types'

interface ScopedClientTabProps {
  value: ScopedClientRestrictionConfig
  disabled: boolean
  onChange: (next: ScopedClientRestrictionConfig) => void
}

function createEmptyRule(): ScopedClientRule {
  return {
    id: `cr_${Date.now().toString(36)}`,
    name: '',
    enabled: true,
    scope_type: 'group',
    target: '',
    mode: 'allow',
    presets: ['claude-code'],
    patterns: '',
    action: 'fallback_group',
    fallback_group: 'default',
    exempt_user_ids: '',
  }
}

export function ScopedClientTab(props: ScopedClientTabProps) {
  const { t } = useTranslation()
  const cfg = props.value

  const scopeItems: { value: ScopedClientScope; label: string }[] = [
    { value: 'group', label: t('Group') },
    { value: 'token', label: t('Token ID') },
    { value: 'channel', label: t('Channel ID') },
  ]

  const modeItems: { value: ScopedClientMode; label: string }[] = [
    { value: 'allow', label: t('Allow only matched clients') },
    { value: 'block', label: t('Block matched clients') },
  ]

  const updateRule = (idx: number, patch: Partial<ScopedClientRule>) => {
    const nextRules = cfg.rules.map((r, i) => {
      if (i !== idx) return r
      const merged = { ...r, ...patch }
      if (
        merged.scope_type === 'channel' &&
        merged.action === 'fallback_group'
      ) {
        merged.action = 'block'
      }
      return merged
    })
    props.onChange({ ...cfg, rules: nextRules })
  }

  const removeRule = (idx: number) => {
    props.onChange({
      ...cfg,
      rules: cfg.rules.filter((_, i) => i !== idx),
    })
  }

  const togglePreset = (idx: number, presetId: string, checked: boolean) => {
    const current = cfg.rules[idx]?.presets ?? []
    const nextPresets = checked
      ? [...new Set([...current, presetId])]
      : current.filter((p) => p !== presetId)
    updateRule(idx, { presets: nextPresets })
  }

  return (
    <TitledCard
      title={t('Scoped Client Restrictions & Fallback Group')}
      description={t(
        'Restrict clients per Group, Token ID, or Channel ID. Mismatched group/token traffic can be blocked or seamlessly rerouted to a fallback group.'
      )}
      icon={<ShieldCheck className='size-5' aria-hidden='true' />}
      disableHoverEffect
      action={
        <Button
          size='sm'
          variant='outline'
          disabled={props.disabled}
          onClick={() =>
            props.onChange({
              ...cfg,
              rules: [...cfg.rules, createEmptyRule()],
            })
          }
        >
          <Plus className='mr-1.5 size-4' aria-hidden='true' />
          {t('Add Client Rule')}
        </Button>
      }
    >
      <div className='space-y-4 p-4 sm:p-5'>
        <div className='flex items-center justify-between gap-4 rounded-lg border p-3'>
          <div className='space-y-0.5'>
            <Label htmlFor='scoped-client-enabled'>
              {t('Enable Scoped Client Restrictions')}
            </Label>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Applies after global client restrictions. Channel-scoped rules filter eligible channels automatically during routing.'
              )}
            </p>
          </div>
          <Switch
            id='scoped-client-enabled'
            checked={cfg.enabled}
            disabled={props.disabled}
            onCheckedChange={(enabled) => props.onChange({ ...cfg, enabled })}
          />
        </div>

        {cfg.rules.length === 0 ? (
          <EmptyState
            title={t('No scoped client rules configured')}
            description={t(
              'Add a rule to restrict a VIP group to Claude Code with automatic fallback, or pin a channel to specific coding agents.'
            )}
            className='min-h-[180px]'
            bordered
          />
        ) : (
          <div className='space-y-4'>
            {cfg.rules.map((rule, idx) => {
              const actionItems: {
                value: ScopedClientAction
                label: string
              }[] =
                rule.scope_type === 'channel'
                  ? [
                      {
                        value: 'block',
                        label: t('Skip channel during routing'),
                      },
                    ]
                  : [
                      { value: 'block', label: t('Reject with HTTP 403') },
                      {
                        value: 'fallback_group',
                        label: t('Route to fallback group'),
                      },
                    ]

              let targetPlaceholder = t('Numeric channel ID, e.g. 7')
              if (rule.scope_type === 'group') {
                targetPlaceholder = t('Group name, e.g. claude-vip')
              } else if (rule.scope_type === 'token') {
                targetPlaceholder = t('Numeric token ID, e.g. 42')
              }

              return (
                <div
                  key={rule.id || idx}
                  className='space-y-3 rounded-lg border p-4'
                >
                  <div className='flex flex-wrap items-center justify-between gap-2'>
                    <div className='flex flex-wrap items-center gap-2'>
                      <Badge variant='secondary' className='text-xs'>
                        #{idx + 1}
                      </Badge>
                      <Input
                        value={rule.name}
                        disabled={props.disabled}
                        placeholder={t('Rule name (optional)')}
                        className='h-8 w-56 text-xs'
                        onChange={(e) =>
                          updateRule(idx, { name: e.target.value })
                        }
                      />
                    </div>
                    <div className='flex items-center gap-2'>
                      <Switch
                        aria-label={t('Enable rule')}
                        checked={rule.enabled}
                        disabled={props.disabled}
                        onCheckedChange={(enabled) =>
                          updateRule(idx, { enabled })
                        }
                      />
                      <Button
                        variant='ghost'
                        size='icon-sm'
                        disabled={props.disabled}
                        aria-label={t('Delete rule')}
                        onClick={() => removeRule(idx)}
                      >
                        <Trash2
                          className='text-destructive size-4'
                          aria-hidden='true'
                        />
                      </Button>
                    </div>
                  </div>

                  <div className='grid gap-3 sm:grid-cols-2 lg:grid-cols-4'>
                    <div className='space-y-1'>
                      <Label className='text-xs'>{t('Scope')}</Label>
                      <Select
                        items={scopeItems}
                        value={rule.scope_type}
                        disabled={props.disabled}
                        onValueChange={(v) => {
                          if (v) {
                            updateRule(idx, {
                              scope_type: v as ScopedClientScope,
                            })
                          }
                        }}
                      >
                        <SelectTrigger className='h-8 text-xs'>
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectGroup>
                            {scopeItems.map((it) => (
                              <SelectItem key={it.value} value={it.value}>
                                {it.label}
                              </SelectItem>
                            ))}
                          </SelectGroup>
                        </SelectContent>
                      </Select>
                    </div>

                    <div className='space-y-1'>
                      <Label className='text-xs'>{t('Target')}</Label>
                      <Input
                        className='h-8 text-xs'
                        disabled={props.disabled}
                        placeholder={targetPlaceholder}
                        value={rule.target}
                        onChange={(e) =>
                          updateRule(idx, { target: e.target.value })
                        }
                      />
                    </div>

                    <div className='space-y-1'>
                      <Label className='text-xs'>{t('Mode')}</Label>
                      <Select
                        items={modeItems}
                        value={rule.mode}
                        disabled={props.disabled}
                        onValueChange={(v) => {
                          if (v) {
                            updateRule(idx, { mode: v as ScopedClientMode })
                          }
                        }}
                      >
                        <SelectTrigger className='h-8 text-xs'>
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectGroup>
                            {modeItems.map((it) => (
                              <SelectItem key={it.value} value={it.value}>
                                {it.label}
                              </SelectItem>
                            ))}
                          </SelectGroup>
                        </SelectContent>
                      </Select>
                    </div>

                    <div className='space-y-1'>
                      <Label className='text-xs'>{t('On Mismatch')}</Label>
                      <Select
                        items={actionItems}
                        value={rule.action}
                        disabled={props.disabled}
                        onValueChange={(v) => {
                          if (v) {
                            updateRule(idx, {
                              action: v as ScopedClientAction,
                            })
                          }
                        }}
                      >
                        <SelectTrigger className='h-8 text-xs'>
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectGroup>
                            {actionItems.map((it) => (
                              <SelectItem key={it.value} value={it.value}>
                                {it.label}
                              </SelectItem>
                            ))}
                          </SelectGroup>
                        </SelectContent>
                      </Select>
                    </div>
                  </div>

                  {rule.action === 'fallback_group' &&
                  rule.scope_type !== 'channel' ? (
                    <div className='grid gap-3 sm:grid-cols-2'>
                      <div className='space-y-1'>
                        <Label className='text-xs'>{t('Fallback Group')}</Label>
                        <Input
                          className='h-8 text-xs'
                          disabled={props.disabled}
                          placeholder={t('Target fallback group, e.g. default')}
                          value={rule.fallback_group}
                          onChange={(e) =>
                            updateRule(idx, { fallback_group: e.target.value })
                          }
                        />
                      </div>
                      <div className='space-y-1'>
                        <Label className='text-xs'>
                          {t('Exempt User IDs')}
                        </Label>
                        <Input
                          className='h-8 text-xs'
                          disabled={props.disabled}
                          placeholder={t('Optional UIDs, e.g. 1, 2')}
                          value={rule.exempt_user_ids}
                          onChange={(e) =>
                            updateRule(idx, { exempt_user_ids: e.target.value })
                          }
                        />
                      </div>
                    </div>
                  ) : (
                    <div className='space-y-1'>
                      <Label className='text-xs'>{t('Exempt User IDs')}</Label>
                      <Input
                        className='h-8 max-w-sm text-xs'
                        disabled={props.disabled}
                        placeholder={t('Optional UIDs, e.g. 1, 2')}
                        value={rule.exempt_user_ids}
                        onChange={(e) =>
                          updateRule(idx, { exempt_user_ids: e.target.value })
                        }
                      />
                    </div>
                  )}

                  <div className='space-y-1.5'>
                    <Label className='text-xs'>{t('Client Presets')}</Label>
                    <div className='grid grid-cols-2 gap-2 sm:grid-cols-5'>
                      {GATEWAY_CLIENT_PRESETS.map((preset) => {
                        const checked = rule.presets.includes(preset.id)
                        return (
                          <label
                            key={preset.id}
                            className='flex items-center gap-2 rounded-md border px-2.5 py-1.5 text-xs'
                          >
                            <Checkbox
                              checked={checked}
                              disabled={props.disabled}
                              onCheckedChange={(val) =>
                                togglePreset(idx, preset.id, Boolean(val))
                              }
                            />
                            <span className='truncate'>{preset.label}</span>
                          </label>
                        )
                      })}
                    </div>
                  </div>

                  <div className='space-y-1'>
                    <Label className='text-xs'>
                      {t('Custom UA / Header Rules')}
                    </Label>
                    <Textarea
                      rows={2}
                      className='font-mono text-xs'
                      disabled={props.disabled}
                      placeholder={t(
                        'One per line: User-Agent substring or header:Name=value'
                      )}
                      value={rule.patterns}
                      onChange={(e) =>
                        updateRule(idx, { patterns: e.target.value })
                      }
                    />
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </div>
    </TitledCard>
  )
}
