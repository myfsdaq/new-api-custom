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
import { Save, Shield } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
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
import { cn } from '@/lib/utils'

import {
  RISK_ACTION_MODE_META,
  RISK_CATEGORY_META,
  RISK_RULE_META,
} from '../constants'
import type { RiskActionMode, RiskControlConfig, RiskRuleKey } from '../types'

interface RiskRulesPanelProps {
  config: RiskControlConfig
  canEdit: boolean
  isSaving: boolean
  onSave: (next: RiskControlConfig) => void
}

function parseIntInput(raw: string, fallback: number): number {
  const n = Number.parseInt(raw, 10)
  return Number.isNaN(n) ? fallback : n
}

export function RiskRulesPanel(props: RiskRulesPanelProps) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState<RiskControlConfig>(props.config)
  const [relayUAText, setRelayUAText] = useState<string>(
    props.config.relay_user_agents.join('\n')
  )

  useEffect(() => {
    setDraft(props.config)
    setRelayUAText(props.config.relay_user_agents.join('\n'))
  }, [props.config])

  const disabled = !props.canEdit || props.isSaving

  const allActionItems: { value: RiskActionMode; label: string }[] = [
    { value: 'alert', label: t(RISK_ACTION_MODE_META.alert.labelKey) },
    {
      value: 'temp_block',
      label: t(RISK_ACTION_MODE_META.temp_block.labelKey),
    },
    {
      value: 'disable_token',
      label: t(RISK_ACTION_MODE_META.disable_token.labelKey),
    },
    {
      value: 'disable_user',
      label: t(RISK_ACTION_MODE_META.disable_user.labelKey),
    },
  ]

  const clusterActionItems = allActionItems.filter(
    (item) => item.value !== 'disable_token'
  )

  const handleSave = () => {
    const signatures = relayUAText
      .split(/[\n,]+/)
      .map((s) => s.trim())
      .filter(Boolean)
    props.onSave({
      ...draft,
      relay_user_agents: signatures,
    })
  }

  return (
    <div className='space-y-4'>
      <TitledCard
        title={t('Global Risk Control Policy')}
        description={t(
          'Detection defaults to alert-only. High-confidence rules can be switched to auto temp block or auto disable.'
        )}
        icon={<Shield className='size-5' aria-hidden='true' />}
        disableHoverEffect
        action={
          <div className='flex items-center gap-2'>
            {!props.canEdit ? (
              <Badge variant='outline'>{t('Read-only (Root required)')}</Badge>
            ) : null}
            <Button size='sm' onClick={handleSave} disabled={disabled}>
              <Save className='mr-1.5 size-4' aria-hidden='true' />
              {props.isSaving ? t('Saving...') : t('Save Rules')}
            </Button>
          </div>
        }
      >
        <div className='space-y-4 p-4 sm:p-5'>
          <div className='flex items-center justify-between gap-4 rounded-lg border p-3'>
            <div className='space-y-0.5'>
              <Label htmlFor='risk-enabled-switch'>
                {t('Enable Risk Control Engine')}
              </Label>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Collect live request signals (IP, User-Agent, /v1/models, violations) and evaluate abuse rules.'
                )}
              </p>
            </div>
            <Switch
              id='risk-enabled-switch'
              checked={draft.enabled}
              disabled={disabled}
              onCheckedChange={(checked) =>
                setDraft((prev) => ({ ...prev, enabled: checked }))
              }
            />
          </div>

          <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-4'>
            <div className='space-y-1.5'>
              <Label htmlFor='risk-window-minutes'>
                {t('Live Window (minutes)')}
              </Label>
              <Input
                id='risk-window-minutes'
                type='number'
                min={1}
                max={1440}
                disabled={disabled}
                value={draft.window_minutes}
                onChange={(e) =>
                  setDraft((prev) => ({
                    ...prev,
                    window_minutes: parseIntInput(
                      e.target.value,
                      prev.window_minutes
                    ),
                  }))
                }
              />
            </div>
            <div className='space-y-1.5'>
              <Label htmlFor='risk-scan-hours'>
                {t('Default Log Scan Range (hours)')}
              </Label>
              <Input
                id='risk-scan-hours'
                type='number'
                min={1}
                max={168}
                disabled={disabled}
                value={draft.scan_hours}
                onChange={(e) =>
                  setDraft((prev) => ({
                    ...prev,
                    scan_hours: parseIntInput(e.target.value, prev.scan_hours),
                  }))
                }
              />
            </div>
            <div className='space-y-1.5'>
              <Label htmlFor='risk-temp-block-minutes'>
                {t('Temp Block Duration (minutes)')}
              </Label>
              <Input
                id='risk-temp-block-minutes'
                type='number'
                min={1}
                max={10080}
                disabled={disabled}
                value={draft.temp_block_minutes}
                onChange={(e) =>
                  setDraft((prev) => ({
                    ...prev,
                    temp_block_minutes: parseIntInput(
                      e.target.value,
                      prev.temp_block_minutes
                    ),
                  }))
                }
              />
            </div>
            <div className='space-y-1.5'>
              <Label htmlFor='risk-auto-disable-after-blocks'>
                {t('Auto Disable After Temp Blocks')}
              </Label>
              <Input
                id='risk-auto-disable-after-blocks'
                type='number'
                min={0}
                max={1000}
                disabled={disabled}
                value={draft.auto_disable_after_blocks}
                onChange={(e) =>
                  setDraft((prev) => ({
                    ...prev,
                    auto_disable_after_blocks: Math.min(
                      1000,
                      Math.max(
                        0,
                        parseIntInput(
                          e.target.value,
                          prev.auto_disable_after_blocks
                        )
                      )
                    ),
                  }))
                }
              />
              <p className='text-muted-foreground text-xs'>
                {t(
                  '0 disables escalation. Counts auto temp blocks within the scan range.'
                )}
              </p>
            </div>
          </div>

          <div className='grid gap-4 lg:grid-cols-2'>
            <div className='space-y-1.5'>
              <Label htmlFor='risk-exempt-uids'>
                {t('Exempt User IDs (Whitelist)')}
              </Label>
              <Textarea
                id='risk-exempt-uids'
                rows={3}
                disabled={disabled}
                placeholder={t(
                  'Comma or space separated UIDs, e.g. 1, 42, 108'
                )}
                value={draft.exempt_user_ids}
                onChange={(e) =>
                  setDraft((prev) => ({
                    ...prev,
                    exempt_user_ids: e.target.value,
                  }))
                }
              />
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Whitelisted users are excluded from alerts and auto-enforcement. Admins are never auto-blocked.'
                )}
              </p>
            </div>
            <div className='space-y-1.5'>
              <Label htmlFor='risk-relay-uas'>
                {t('Relay / Script User-Agent Signatures')}
              </Label>
              <Textarea
                id='risk-relay-uas'
                rows={3}
                disabled={disabled}
                placeholder='new-api&#10;one-api&#10;litellm'
                value={relayUAText}
                onChange={(e) => setRelayUAText(e.target.value)}
              />
              <p className='text-muted-foreground text-xs'>
                {t(
                  'One substring per line (case-insensitive). Combined with volume and model diversity to detect single-IP resellers.'
                )}
              </p>
            </div>
          </div>
        </div>
      </TitledCard>

      <TitledCard
        title={t('Detection Rules')}
        description={t(
          'Tune thresholds, score weights, and automatic actions for each abuse detector.'
        )}
        disableHoverEffect
      >
        <div className='divide-y'>
          <RuleRow
            ruleKey='models_probe'
            enabled={draft.rules.models_probe.enabled}
            action={draft.rules.models_probe.action}
            weight={draft.rules.models_probe.weight}
            actionItems={allActionItems}
            disabled={disabled}
            onEnabledChange={(enabled) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  models_probe: { ...prev.rules.models_probe, enabled },
                },
              }))
            }
            onActionChange={(action) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  models_probe: { ...prev.rules.models_probe, action },
                },
              }))
            }
            onWeightChange={(weight) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  models_probe: { ...prev.rules.models_probe, weight },
                },
              }))
            }
          >
            <NumberField
              label={t('Min /v1/models hits')}
              value={draft.rules.models_probe.min_count}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    models_probe: { ...prev.rules.models_probe, min_count: v },
                  },
                }))
              }
            />
          </RuleRow>

          <RuleRow
            ruleKey='model_sweep'
            enabled={draft.rules.model_sweep.enabled}
            action={draft.rules.model_sweep.action}
            weight={draft.rules.model_sweep.weight}
            actionItems={allActionItems}
            disabled={disabled}
            onEnabledChange={(enabled) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  model_sweep: { ...prev.rules.model_sweep, enabled },
                },
              }))
            }
            onActionChange={(action) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  model_sweep: { ...prev.rules.model_sweep, action },
                },
              }))
            }
            onWeightChange={(weight) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  model_sweep: { ...prev.rules.model_sweep, weight },
                },
              }))
            }
          >
            <NumberField
              label={t('Min distinct models')}
              value={draft.rules.model_sweep.min_distinct_models}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    model_sweep: {
                      ...prev.rules.model_sweep,
                      min_distinct_models: v,
                    },
                  },
                }))
              }
            />
            <NumberField
              label={t('Max avg tokens')}
              value={draft.rules.model_sweep.max_avg_tokens}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    model_sweep: {
                      ...prev.rules.model_sweep,
                      max_avg_tokens: v,
                    },
                  },
                }))
              }
            />
          </RuleRow>

          <RuleRow
            ruleKey='tiny_probe_ratio'
            enabled={draft.rules.tiny_probe_ratio.enabled}
            action={draft.rules.tiny_probe_ratio.action}
            weight={draft.rules.tiny_probe_ratio.weight}
            actionItems={allActionItems}
            disabled={disabled}
            onEnabledChange={(enabled) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  tiny_probe_ratio: { ...prev.rules.tiny_probe_ratio, enabled },
                },
              }))
            }
            onActionChange={(action) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  tiny_probe_ratio: { ...prev.rules.tiny_probe_ratio, action },
                },
              }))
            }
            onWeightChange={(weight) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  tiny_probe_ratio: { ...prev.rules.tiny_probe_ratio, weight },
                },
              }))
            }
          >
            <NumberField
              label={t('Min requests')}
              value={draft.rules.tiny_probe_ratio.min_requests}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    tiny_probe_ratio: {
                      ...prev.rules.tiny_probe_ratio,
                      min_requests: v,
                    },
                  },
                }))
              }
            />
            <NumberField
              label={t('Max tokens/req')}
              value={draft.rules.tiny_probe_ratio.max_tokens_per_req}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    tiny_probe_ratio: {
                      ...prev.rules.tiny_probe_ratio,
                      max_tokens_per_req: v,
                    },
                  },
                }))
              }
            />
            <NumberField
              label={t('Min ratio (%)')}
              value={draft.rules.tiny_probe_ratio.min_ratio_percent}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    tiny_probe_ratio: {
                      ...prev.rules.tiny_probe_ratio,
                      min_ratio_percent: v,
                    },
                  },
                }))
              }
            />
          </RuleRow>

          <RuleRow
            ruleKey='error_burst'
            enabled={draft.rules.error_burst.enabled}
            action={draft.rules.error_burst.action}
            weight={draft.rules.error_burst.weight}
            actionItems={allActionItems}
            disabled={disabled}
            onEnabledChange={(enabled) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  error_burst: { ...prev.rules.error_burst, enabled },
                },
              }))
            }
            onActionChange={(action) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  error_burst: { ...prev.rules.error_burst, action },
                },
              }))
            }
            onWeightChange={(weight) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  error_burst: { ...prev.rules.error_burst, weight },
                },
              }))
            }
          >
            <NumberField
              label={t('Min errors')}
              value={draft.rules.error_burst.min_errors}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    error_burst: { ...prev.rules.error_burst, min_errors: v },
                  },
                }))
              }
            />
            <NumberField
              label={t('Min error rate (%)')}
              value={draft.rules.error_burst.min_error_rate_percent}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    error_burst: {
                      ...prev.rules.error_burst,
                      min_error_rate_percent: v,
                    },
                  },
                }))
              }
            />
          </RuleRow>

          <RuleRow
            ruleKey='multi_ip'
            enabled={draft.rules.multi_ip.enabled}
            action={draft.rules.multi_ip.action}
            weight={draft.rules.multi_ip.weight}
            actionItems={allActionItems}
            disabled={disabled}
            onEnabledChange={(enabled) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  multi_ip: { ...prev.rules.multi_ip, enabled },
                },
              }))
            }
            onActionChange={(action) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  multi_ip: { ...prev.rules.multi_ip, action },
                },
              }))
            }
            onWeightChange={(weight) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  multi_ip: { ...prev.rules.multi_ip, weight },
                },
              }))
            }
          >
            <NumberField
              label={t('Min distinct IPs')}
              value={draft.rules.multi_ip.min_distinct_ips}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    multi_ip: { ...prev.rules.multi_ip, min_distinct_ips: v },
                  },
                }))
              }
            />
          </RuleRow>

          <RuleRow
            ruleKey='multi_ua'
            enabled={draft.rules.multi_ua.enabled}
            action={draft.rules.multi_ua.action}
            weight={draft.rules.multi_ua.weight}
            actionItems={allActionItems}
            disabled={disabled}
            onEnabledChange={(enabled) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  multi_ua: { ...prev.rules.multi_ua, enabled },
                },
              }))
            }
            onActionChange={(action) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  multi_ua: { ...prev.rules.multi_ua, action },
                },
              }))
            }
            onWeightChange={(weight) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  multi_ua: { ...prev.rules.multi_ua, weight },
                },
              }))
            }
          >
            <NumberField
              label={t('Min distinct UAs')}
              value={draft.rules.multi_ua.min_distinct_uas}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    multi_ua: { ...prev.rules.multi_ua, min_distinct_uas: v },
                  },
                }))
              }
            />
          </RuleRow>

          <RuleRow
            ruleKey='relay_proxy'
            enabled={draft.rules.relay_proxy.enabled}
            action={draft.rules.relay_proxy.action}
            weight={draft.rules.relay_proxy.weight}
            actionItems={allActionItems}
            disabled={disabled}
            onEnabledChange={(enabled) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  relay_proxy: { ...prev.rules.relay_proxy, enabled },
                },
              }))
            }
            onActionChange={(action) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  relay_proxy: { ...prev.rules.relay_proxy, action },
                },
              }))
            }
            onWeightChange={(weight) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  relay_proxy: { ...prev.rules.relay_proxy, weight },
                },
              }))
            }
          >
            <NumberField
              label={t('Min requests')}
              value={draft.rules.relay_proxy.min_requests}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    relay_proxy: { ...prev.rules.relay_proxy, min_requests: v },
                  },
                }))
              }
            />
            <NumberField
              label={t('Min distinct models')}
              value={draft.rules.relay_proxy.min_distinct_models}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    relay_proxy: {
                      ...prev.rules.relay_proxy,
                      min_distinct_models: v,
                    },
                  },
                }))
              }
            />
          </RuleRow>

          <RuleRow
            ruleKey='sustained_relay'
            enabled={draft.rules.sustained_relay.enabled}
            action={draft.rules.sustained_relay.action}
            weight={draft.rules.sustained_relay.weight}
            actionItems={allActionItems}
            disabled={disabled}
            onEnabledChange={(enabled) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  sustained_relay: { ...prev.rules.sustained_relay, enabled },
                },
              }))
            }
            onActionChange={(action) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  sustained_relay: { ...prev.rules.sustained_relay, action },
                },
              }))
            }
            onWeightChange={(weight) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  sustained_relay: { ...prev.rules.sustained_relay, weight },
                },
              }))
            }
          >
            <NumberField
              label={t('Min active hours')}
              value={draft.rules.sustained_relay.min_active_hours}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    sustained_relay: {
                      ...prev.rules.sustained_relay,
                      min_active_hours: v,
                    },
                  },
                }))
              }
            />
            <NumberField
              label={t('Min requests')}
              value={draft.rules.sustained_relay.min_requests}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    sustained_relay: {
                      ...prev.rules.sustained_relay,
                      min_requests: v,
                    },
                  },
                }))
              }
            />
            <NumberField
              label={t('Min distinct models')}
              value={draft.rules.sustained_relay.min_distinct_models}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    sustained_relay: {
                      ...prev.rules.sustained_relay,
                      min_distinct_models: v,
                    },
                  },
                }))
              }
            />
            <NumberField
              label={t('Min distinct IPs')}
              value={draft.rules.sustained_relay.min_distinct_ips}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    sustained_relay: {
                      ...prev.rules.sustained_relay,
                      min_distinct_ips: v,
                    },
                  },
                }))
              }
            />
          </RuleRow>

          <RuleRow
            ruleKey='policy_violation_burst'
            enabled={draft.rules.policy_violation_burst.enabled}
            action={draft.rules.policy_violation_burst.action}
            weight={draft.rules.policy_violation_burst.weight}
            actionItems={allActionItems}
            disabled={disabled}
            onEnabledChange={(enabled) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  policy_violation_burst: {
                    ...prev.rules.policy_violation_burst,
                    enabled,
                  },
                },
              }))
            }
            onActionChange={(action) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  policy_violation_burst: {
                    ...prev.rules.policy_violation_burst,
                    action,
                  },
                },
              }))
            }
            onWeightChange={(weight) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  policy_violation_burst: {
                    ...prev.rules.policy_violation_burst,
                    weight,
                  },
                },
              }))
            }
          >
            <NumberField
              label={t('Min policy blocks')}
              value={draft.rules.policy_violation_burst.min_violations}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    policy_violation_burst: {
                      ...prev.rules.policy_violation_burst,
                      min_violations: v,
                    },
                  },
                }))
              }
            />
          </RuleRow>

          <RuleRow
            ruleKey='same_ip_multi_account'
            enabled={draft.rules.same_ip_multi_account.enabled}
            action={draft.rules.same_ip_multi_account.action}
            weight={draft.rules.same_ip_multi_account.weight}
            actionItems={clusterActionItems}
            disabled={disabled}
            onEnabledChange={(enabled) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  same_ip_multi_account: {
                    ...prev.rules.same_ip_multi_account,
                    enabled,
                  },
                },
              }))
            }
            onActionChange={(action) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  same_ip_multi_account: {
                    ...prev.rules.same_ip_multi_account,
                    action: action as Exclude<RiskActionMode, 'disable_token'>,
                  },
                },
              }))
            }
            onWeightChange={(weight) =>
              setDraft((prev) => ({
                ...prev,
                rules: {
                  ...prev.rules,
                  same_ip_multi_account: {
                    ...prev.rules.same_ip_multi_account,
                    weight,
                  },
                },
              }))
            }
          >
            <NumberField
              label={t('Min accounts per IP')}
              value={draft.rules.same_ip_multi_account.min_distinct_users}
              disabled={disabled}
              onChange={(v) =>
                setDraft((prev) => ({
                  ...prev,
                  rules: {
                    ...prev.rules,
                    same_ip_multi_account: {
                      ...prev.rules.same_ip_multi_account,
                      min_distinct_users: v,
                    },
                  },
                }))
              }
            />
          </RuleRow>
        </div>
      </TitledCard>
    </div>
  )
}

interface RuleRowProps {
  ruleKey: RiskRuleKey
  enabled: boolean
  action: RiskActionMode
  weight: number
  actionItems: { value: RiskActionMode; label: string }[]
  disabled: boolean
  onEnabledChange: (enabled: boolean) => void
  onActionChange: (action: RiskActionMode) => void
  onWeightChange: (weight: number) => void
  children: React.ReactNode
}

function RuleRow(props: RuleRowProps) {
  const { t } = useTranslation()
  const meta = RISK_RULE_META[props.ruleKey]
  const catMeta = RISK_CATEGORY_META[meta.category]

  return (
    <div className='space-y-3 p-4 sm:p-5'>
      <div className='flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between'>
        <div className='min-w-0 space-y-1'>
          <div className='flex flex-wrap items-center gap-2'>
            <span className='text-sm font-medium'>{t(meta.labelKey)}</span>
            <Badge
              variant='outline'
              className={cn('text-xs', catMeta.badgeClassName)}
            >
              {t(catMeta.labelKey)}
            </Badge>
          </div>
          <p className='text-muted-foreground text-xs'>{t(meta.descKey)}</p>
        </div>
        <div className='flex shrink-0 items-center gap-3'>
          <Select
            items={props.actionItems}
            value={props.action}
            disabled={props.disabled}
            onValueChange={(value) => {
              if (value) {
                props.onActionChange(value as RiskActionMode)
              }
            }}
          >
            <SelectTrigger className='h-8 w-[180px] text-xs'>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                {props.actionItems.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {item.label}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
          <Switch
            aria-label={t(meta.labelKey)}
            checked={props.enabled}
            disabled={props.disabled}
            onCheckedChange={props.onEnabledChange}
          />
        </div>
      </div>

      <div className='flex flex-wrap items-end gap-3'>
        <NumberField
          label={t('Score weight')}
          value={props.weight}
          disabled={props.disabled}
          onChange={props.onWeightChange}
        />
        {props.children}
      </div>
    </div>
  )
}

function NumberField(props: {
  label: string
  value: number
  disabled: boolean
  onChange: (value: number) => void
}) {
  return (
    <div className='w-36 space-y-1'>
      <Label className='text-muted-foreground text-xs'>{props.label}</Label>
      <Input
        type='number'
        className='h-8 text-xs'
        disabled={props.disabled}
        value={props.value}
        onChange={(e) =>
          props.onChange(parseIntInput(e.target.value, props.value))
        }
      />
    </div>
  )
}
