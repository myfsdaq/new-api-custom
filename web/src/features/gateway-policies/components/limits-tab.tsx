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
import { Clock, KeyRound, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { TitledCard } from '@/components/ui/titled-card'
import { formatQuota } from '@/lib/format'

import type {
  GroupRollingQuotaRule,
  RollingQuotaConfig,
  TokenLimitOverride,
  TokenLimitsConfig,
} from '../types'

interface LimitsTabProps {
  rollingQuota: RollingQuotaConfig
  tokenLimits: TokenLimitsConfig
  disabled: boolean
  onRollingQuotaChange: (next: RollingQuotaConfig) => void
  onTokenLimitsChange: (next: TokenLimitsConfig) => void
}

const stableRowKeys = new WeakMap<object, string>()
let nextRowKeySeq = 1

function getRowKey(item: object): string {
  let key = stableRowKeys.get(item)
  if (!key) {
    key = `row-${nextRowKeySeq++}`
    stableRowKeys.set(item, key)
  }
  return key
}

function preserveRowKey<T extends object>(prev: T, next: T): T {
  const existing = stableRowKeys.get(prev)
  if (existing) {
    stableRowKeys.set(next, existing)
  }
  return next
}

function parseNonNegInt(raw: string, fallback: number): number {
  const n = Number.parseInt(raw, 10)
  if (Number.isNaN(n) || n < 0) return fallback
  return n
}

export function LimitsTab(props: LimitsTabProps) {
  const { t } = useTranslation()
  const rq = props.rollingQuota
  const tl = props.tokenLimits

  const updateGroupRule = (
    idx: number,
    patch: Partial<GroupRollingQuotaRule>
  ) => {
    props.onRollingQuotaChange({
      ...rq,
      group_rules: rq.group_rules.map((r, i) =>
        i === idx ? preserveRowKey(r, { ...r, ...patch }) : r
      ),
    })
  }

  const updateTokenOverride = (
    idx: number,
    patch: Partial<TokenLimitOverride>
  ) => {
    props.onTokenLimitsChange({
      ...tl,
      overrides: tl.overrides.map((ov, i) =>
        i === idx ? preserveRowKey(ov, { ...ov, ...patch }) : ov
      ),
    })
  }

  return (
    <div className='space-y-4'>
      <TitledCard
        title={t('Rolling Time Window Quota Limits')}
        description={t(
          'Enforce rolling 5-hour (configurable), 7-day weekly, and 30-day monthly spend caps in quota units (500,000 = $1). Set 0 for unlimited.'
        )}
        icon={<Clock className='size-5' aria-hidden='true' />}
        disableHoverEffect
        action={
          <Button
            size='sm'
            variant='outline'
            disabled={props.disabled}
            onClick={() =>
              props.onRollingQuotaChange({
                ...rq,
                group_rules: [
                  ...rq.group_rules,
                  {
                    group: '',
                    enabled: true,
                    short_window_quota: 0,
                    weekly_quota: 0,
                    monthly_quota: 0,
                  },
                ],
              })
            }
          >
            <Plus className='mr-1.5 size-4' aria-hidden='true' />
            {t('Add Group Rule')}
          </Button>
        }
      >
        <div className='space-y-4 p-4 sm:p-5'>
          <div className='flex items-center justify-between gap-4 rounded-lg border p-3'>
            <div className='space-y-0.5'>
              <Label htmlFor='rolling-quota-enabled'>
                {t('Enable Rolling Window Quota Limits')}
              </Label>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Tracks sliding consumption per user and hydrates historical spend from usage logs on cold start.'
                )}
              </p>
            </div>
            <Switch
              id='rolling-quota-enabled'
              checked={rq.enabled}
              disabled={props.disabled}
              onCheckedChange={(enabled) =>
                props.onRollingQuotaChange({ ...rq, enabled })
              }
            />
          </div>

          <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-5'>
            <div className='space-y-1'>
              <Label htmlFor='rolling-short-hours' className='text-xs'>
                {t('Short Window (hours)')}
              </Label>
              <Input
                id='rolling-short-hours'
                type='number'
                min={1}
                max={24}
                className='h-8 text-xs'
                disabled={props.disabled}
                value={rq.short_window_hours}
                onChange={(e) =>
                  props.onRollingQuotaChange({
                    ...rq,
                    short_window_hours: parseNonNegInt(
                      e.target.value,
                      rq.short_window_hours
                    ),
                  })
                }
              />
            </div>

            <QuotaInputField
              id='rolling-global-short'
              label={t('Global Short-Window Quota')}
              value={rq.global.short_window_quota}
              disabled={props.disabled}
              onChange={(v) =>
                props.onRollingQuotaChange({
                  ...rq,
                  global: { ...rq.global, short_window_quota: v },
                })
              }
            />

            <QuotaInputField
              id='rolling-global-weekly'
              label={t('Global Weekly Quota (7d)')}
              value={rq.global.weekly_quota}
              disabled={props.disabled}
              onChange={(v) =>
                props.onRollingQuotaChange({
                  ...rq,
                  global: { ...rq.global, weekly_quota: v },
                })
              }
            />

            <QuotaInputField
              id='rolling-global-monthly'
              label={t('Global Monthly Quota (30d)')}
              value={rq.global.monthly_quota}
              disabled={props.disabled}
              onChange={(v) =>
                props.onRollingQuotaChange({
                  ...rq,
                  global: { ...rq.global, monthly_quota: v },
                })
              }
            />

            <div className='space-y-1'>
              <Label htmlFor='rolling-exempt-uids' className='text-xs'>
                {t('Exempt User IDs')}
              </Label>
              <Input
                id='rolling-exempt-uids'
                className='h-8 text-xs'
                disabled={props.disabled}
                placeholder='1, 42'
                value={rq.exempt_user_ids}
                onChange={(e) =>
                  props.onRollingQuotaChange({
                    ...rq,
                    exempt_user_ids: e.target.value,
                  })
                }
              />
            </div>
          </div>

          {rq.group_rules.length > 0 ? (
            <div className='space-y-2'>
              <h4 className='text-xs font-semibold'>
                {t('Per-Group Overrides')}
              </h4>
              {rq.group_rules.map((rule, idx) => (
                <div
                  key={getRowKey(rule)}
                  className='grid items-end gap-2 rounded-lg border p-3 sm:grid-cols-2 lg:grid-cols-5'
                >
                  <div className='space-y-1'>
                    <Label className='text-xs'>{t('Group')}</Label>
                    <Input
                      className='h-8 text-xs'
                      disabled={props.disabled}
                      placeholder='default'
                      value={rule.group}
                      onChange={(e) =>
                        updateGroupRule(idx, { group: e.target.value })
                      }
                    />
                  </div>
                  <QuotaInputField
                    label={t('Short Window')}
                    value={rule.short_window_quota}
                    disabled={props.disabled}
                    onChange={(v) =>
                      updateGroupRule(idx, { short_window_quota: v })
                    }
                  />
                  <QuotaInputField
                    label={t('Weekly (7d)')}
                    value={rule.weekly_quota}
                    disabled={props.disabled}
                    onChange={(v) => updateGroupRule(idx, { weekly_quota: v })}
                  />
                  <QuotaInputField
                    label={t('Monthly (30d)')}
                    value={rule.monthly_quota}
                    disabled={props.disabled}
                    onChange={(v) => updateGroupRule(idx, { monthly_quota: v })}
                  />
                  <div className='flex items-center justify-end gap-2 pb-0.5'>
                    <Switch
                      aria-label={t('Enable rule')}
                      checked={rule.enabled}
                      disabled={props.disabled}
                      onCheckedChange={(enabled) =>
                        updateGroupRule(idx, { enabled })
                      }
                    />
                    <Button
                      variant='ghost'
                      size='icon-sm'
                      disabled={props.disabled}
                      aria-label={t('Delete rule')}
                      onClick={() =>
                        props.onRollingQuotaChange({
                          ...rq,
                          group_rules: rq.group_rules.filter(
                            (_, i) => i !== idx
                          ),
                        })
                      }
                    >
                      <Trash2
                        className='text-destructive size-4'
                        aria-hidden='true'
                      />
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          ) : null}
        </div>
      </TitledCard>

      <TitledCard
        title={t('Per-Token RPM / TPM / Concurrency / Daily Quota')}
        description={t(
          'Set default rate and concurrency caps for every API token, and add fine-grained overrides by Token ID. Set 0 for unlimited.'
        )}
        icon={<KeyRound className='size-5' aria-hidden='true' />}
        disableHoverEffect
        action={
          <Button
            size='sm'
            variant='outline'
            disabled={props.disabled}
            onClick={() =>
              props.onTokenLimitsChange({
                ...tl,
                overrides: [
                  ...tl.overrides,
                  {
                    token_id: 0,
                    note: '',
                    enabled: true,
                    rpm: 0,
                    tpm: 0,
                    max_concurrency: 0,
                    daily_quota: 0,
                  },
                ],
              })
            }
          >
            <Plus className='mr-1.5 size-4' aria-hidden='true' />
            {t('Add Token Override')}
          </Button>
        }
      >
        <div className='space-y-4 p-4 sm:p-5'>
          <div className='flex items-center justify-between gap-4 rounded-lg border p-3'>
            <div className='space-y-0.5'>
              <Label htmlFor='token-limits-enabled'>
                {t('Enable Per-Token Limits')}
              </Label>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Prevents any single leaked or shared API key from exhausting concurrency or account balance.'
                )}
              </p>
            </div>
            <Switch
              id='token-limits-enabled'
              checked={tl.enabled}
              disabled={props.disabled}
              onCheckedChange={(enabled) =>
                props.onTokenLimitsChange({ ...tl, enabled })
              }
            />
          </div>

          <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-4'>
            <div className='space-y-1'>
              <Label htmlFor='token-default-rpm' className='text-xs'>
                {t('Default RPM')}
              </Label>
              <Input
                id='token-default-rpm'
                type='number'
                min={0}
                className='h-8 text-xs'
                disabled={props.disabled}
                value={tl.default.rpm}
                onChange={(e) =>
                  props.onTokenLimitsChange({
                    ...tl,
                    default: {
                      ...tl.default,
                      rpm: parseNonNegInt(e.target.value, tl.default.rpm),
                    },
                  })
                }
              />
            </div>

            <div className='space-y-1'>
              <Label htmlFor='token-default-tpm' className='text-xs'>
                {t('Default TPM')}
              </Label>
              <Input
                id='token-default-tpm'
                type='number'
                min={0}
                className='h-8 text-xs'
                disabled={props.disabled}
                value={tl.default.tpm}
                onChange={(e) =>
                  props.onTokenLimitsChange({
                    ...tl,
                    default: {
                      ...tl.default,
                      tpm: parseNonNegInt(e.target.value, tl.default.tpm),
                    },
                  })
                }
              />
            </div>

            <div className='space-y-1'>
              <Label htmlFor='token-default-conc' className='text-xs'>
                {t('Default Max Concurrency')}
              </Label>
              <Input
                id='token-default-conc'
                type='number'
                min={0}
                className='h-8 text-xs'
                disabled={props.disabled}
                value={tl.default.max_concurrency}
                onChange={(e) =>
                  props.onTokenLimitsChange({
                    ...tl,
                    default: {
                      ...tl.default,
                      max_concurrency: parseNonNegInt(
                        e.target.value,
                        tl.default.max_concurrency
                      ),
                    },
                  })
                }
              />
            </div>

            <QuotaInputField
              id='token-default-daily-quota'
              label={t('Default Daily Quota')}
              value={tl.default.daily_quota}
              disabled={props.disabled}
              onChange={(v) =>
                props.onTokenLimitsChange({
                  ...tl,
                  default: { ...tl.default, daily_quota: v },
                })
              }
            />
          </div>

          {tl.overrides.length > 0 ? (
            <div className='space-y-2'>
              <h4 className='text-xs font-semibold'>
                {t('Token ID Overrides')}
              </h4>
              {tl.overrides.map((ov, idx) => (
                <div
                  key={getRowKey(ov)}
                  className='grid items-end gap-2 rounded-lg border p-3 sm:grid-cols-3 lg:grid-cols-7'
                >
                  <div className='space-y-1'>
                    <Label className='text-xs'>{t('Token ID')}</Label>
                    <Input
                      type='number'
                      min={1}
                      className='h-8 text-xs'
                      disabled={props.disabled}
                      value={ov.token_id || ''}
                      onChange={(e) =>
                        updateTokenOverride(idx, {
                          token_id: parseNonNegInt(e.target.value, 0),
                        })
                      }
                    />
                  </div>
                  <div className='space-y-1'>
                    <Label className='text-xs'>{t('Note')}</Label>
                    <Input
                      className='h-8 text-xs'
                      disabled={props.disabled}
                      placeholder={t('Optional label')}
                      value={ov.note}
                      onChange={(e) =>
                        updateTokenOverride(idx, { note: e.target.value })
                      }
                    />
                  </div>
                  <div className='space-y-1'>
                    <Label className='text-xs'>RPM</Label>
                    <Input
                      type='number'
                      min={0}
                      className='h-8 text-xs'
                      disabled={props.disabled}
                      value={ov.rpm}
                      onChange={(e) =>
                        updateTokenOverride(idx, {
                          rpm: parseNonNegInt(e.target.value, ov.rpm),
                        })
                      }
                    />
                  </div>
                  <div className='space-y-1'>
                    <Label className='text-xs'>TPM</Label>
                    <Input
                      type='number'
                      min={0}
                      className='h-8 text-xs'
                      disabled={props.disabled}
                      value={ov.tpm}
                      onChange={(e) =>
                        updateTokenOverride(idx, {
                          tpm: parseNonNegInt(e.target.value, ov.tpm),
                        })
                      }
                    />
                  </div>
                  <div className='space-y-1'>
                    <Label className='text-xs'>{t('Concurrency')}</Label>
                    <Input
                      type='number'
                      min={0}
                      className='h-8 text-xs'
                      disabled={props.disabled}
                      value={ov.max_concurrency}
                      onChange={(e) =>
                        updateTokenOverride(idx, {
                          max_concurrency: parseNonNegInt(
                            e.target.value,
                            ov.max_concurrency
                          ),
                        })
                      }
                    />
                  </div>
                  <QuotaInputField
                    label={t('Daily Quota')}
                    value={ov.daily_quota}
                    disabled={props.disabled}
                    onChange={(v) =>
                      updateTokenOverride(idx, { daily_quota: v })
                    }
                  />
                  <div className='flex items-center justify-end gap-2 pb-0.5'>
                    <Switch
                      aria-label={t('Enable rule')}
                      checked={ov.enabled}
                      disabled={props.disabled}
                      onCheckedChange={(enabled) =>
                        updateTokenOverride(idx, { enabled })
                      }
                    />
                    <Button
                      variant='ghost'
                      size='icon-sm'
                      disabled={props.disabled}
                      aria-label={t('Delete rule')}
                      onClick={() =>
                        props.onTokenLimitsChange({
                          ...tl,
                          overrides: tl.overrides.filter((_, i) => i !== idx),
                        })
                      }
                    >
                      <Trash2
                        className='text-destructive size-4'
                        aria-hidden='true'
                      />
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          ) : null}
        </div>
      </TitledCard>
    </div>
  )
}

function QuotaInputField(props: {
  id?: string
  label: string
  value: number
  disabled: boolean
  onChange: (value: number) => void
}) {
  return (
    <div className='space-y-1'>
      <div className='flex items-center justify-between gap-1'>
        <Label htmlFor={props.id} className='truncate text-xs'>
          {props.label}
        </Label>
        {props.value > 0 ? (
          <span className='text-muted-foreground shrink-0 font-mono text-[11px]'>
            {formatQuota(props.value)}
          </span>
        ) : null}
      </div>
      <Input
        id={props.id}
        type='number'
        min={0}
        className='h-8 text-xs'
        disabled={props.disabled}
        value={props.value}
        onChange={(e) =>
          props.onChange(parseNonNegInt(e.target.value, props.value))
        }
      />
    </div>
  )
}
