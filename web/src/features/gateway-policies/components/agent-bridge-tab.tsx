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
import { Code2, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { TitledCard } from '@/components/ui/titled-card'

import { AGENT_BRIDGE_FORMATS, GATEWAY_CLIENT_PRESETS } from '../constants'
import type {
  AgentBridgeConfig,
  AgentBridgeFormat,
  AgentRewriteRule,
} from '../types'

interface AgentBridgeTabProps {
  value: AgentBridgeConfig
  disabled: boolean
  onChange: (next: AgentBridgeConfig) => void
}

function splitLines(raw: string): string[] {
  return raw
    .split(/[\n,]+/)
    .map((s) => s.trim())
    .filter(Boolean)
}

function createEmptyRewriteRule(): AgentRewriteRule {
  return {
    id: `ab_${Date.now().toString(36)}`,
    name: '',
    enabled: true,
    client_presets: ['claude-code'],
    groups: [],
    channel_ids: [],
    models: [],
    formats: ['claude'],
    remove_fields: [],
    set_fields: {},
    default_fields: {},
    remove_headers: [],
    set_headers: {},
  }
}

export function AgentBridgeTab(props: AgentBridgeTabProps) {
  const { t } = useTranslation()
  const cfg = props.value

  const updateRule = (idx: number, patch: Partial<AgentRewriteRule>) => {
    props.onChange({
      ...cfg,
      rules: cfg.rules.map((r, i) => (i === idx ? { ...r, ...patch } : r)),
    })
  }

  return (
    <div className='space-y-4'>
      <TitledCard
        title={t('Coding Agent Protocol Bridge Presets')}
        description={t(
          'Normalize protocol quirks for Claude Code, Codex, Gemini CLI, Cursor, and Cline across heterogeneous upstream channels.'
        )}
        icon={<Code2 className='size-5' aria-hidden='true' />}
        disableHoverEffect
      >
        <div className='space-y-4 p-4 sm:p-5'>
          <div className='flex items-center justify-between gap-4 rounded-lg border p-3'>
            <div className='space-y-0.5'>
              <Label htmlFor='agent-bridge-enabled'>
                {t('Enable Coding Agent Protocol Bridge')}
              </Label>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Runs on outbound Claude, OpenAI Chat, OpenAI Responses, and Gemini JSON request bodies and headers.'
                )}
              </p>
            </div>
            <Switch
              id='agent-bridge-enabled'
              checked={cfg.enabled}
              disabled={props.disabled}
              onCheckedChange={(enabled) => props.onChange({ ...cfg, enabled })}
            />
          </div>

          <div className='grid gap-3 md:grid-cols-2'>
            <PresetSwitch
              id='bridge-strip-thinking'
              label={t('Strip Thinking Params on Non-Thinking Models')}
              desc={t(
                'Removes thinking, reasoning, and reasoning_effort when the upstream model matches the glob list below.'
              )}
              checked={cfg.strip_thinking_on_non_thinking_models}
              disabled={props.disabled}
              onChange={(v) =>
                props.onChange({
                  ...cfg,
                  strip_thinking_on_non_thinking_models: v,
                })
              }
            />
            <PresetSwitch
              id='bridge-prompt-cache'
              label={t('Ensure Anthropic Prompt Cache Breakpoint')}
              desc={t(
                'Injects cache_control ephemeral on the last Claude system block when missing to improve prompt cache hit rates.'
              )}
              checked={cfg.ensure_anthropic_prompt_cache}
              disabled={props.disabled}
              onChange={(v) =>
                props.onChange({ ...cfg, ensure_anthropic_prompt_cache: v })
              }
            />
            <PresetSwitch
              id='bridge-strip-beta'
              label={t('Strip Unsupported anthropic-beta Flags')}
              desc={t(
                'Removes specific comma-separated beta tokens from anthropic-beta headers before forwarding upstream.'
              )}
              checked={cfg.strip_anthropic_beta_headers}
              disabled={props.disabled}
              onChange={(v) =>
                props.onChange({ ...cfg, strip_anthropic_beta_headers: v })
              }
            />
            <PresetSwitch
              id='bridge-normalize-responses'
              label={t('Normalize OpenAI Responses Compatibility Fields')}
              desc={t(
                'Strips store, service_tier, prompt_cache_key, and safety_identifier on /v1/responses for third-party relays.'
              )}
              checked={cfg.normalize_openai_responses_tools}
              disabled={props.disabled}
              onChange={(v) =>
                props.onChange({
                  ...cfg,
                  normalize_openai_responses_tools: v,
                })
              }
            />
            <PresetSwitch
              id='bridge-stream-usage'
              label={t('Force stream_options.include_usage')}
              desc={t(
                'Ensures streaming OpenAI-compatible requests include usage stats for accurate token accounting.'
              )}
              checked={cfg.force_stream_include_usage}
              disabled={props.disabled}
              onChange={(v) =>
                props.onChange({ ...cfg, force_stream_include_usage: v })
              }
            />
          </div>

          <div className='grid gap-4 lg:grid-cols-2'>
            <div className='space-y-1'>
              <Label htmlFor='bridge-thinking-models' className='text-xs'>
                {t('Non-Thinking Model Patterns (glob)')}
              </Label>
              <Textarea
                id='bridge-thinking-models'
                rows={3}
                className='font-mono text-xs'
                disabled={props.disabled}
                value={cfg.strip_thinking_model_patterns.join('\n')}
                onChange={(e) =>
                  props.onChange({
                    ...cfg,
                    strip_thinking_model_patterns: splitLines(e.target.value),
                  })
                }
              />
            </div>

            <div className='space-y-1'>
              <Label htmlFor='bridge-blocked-betas' className='text-xs'>
                {t('Blocked anthropic-beta Tokens')}
              </Label>
              <Textarea
                id='bridge-blocked-betas'
                rows={3}
                className='font-mono text-xs'
                disabled={props.disabled}
                value={cfg.blocked_beta_headers.join('\n')}
                onChange={(e) =>
                  props.onChange({
                    ...cfg,
                    blocked_beta_headers: splitLines(e.target.value),
                  })
                }
              />
            </div>
          </div>
        </div>
      </TitledCard>

      <TitledCard
        title={t('Custom Request Body & Header Rewrite Rules')}
        description={t(
          'Declaratively remove, set, or default nested JSON paths and headers filtered by client preset, group, channel, model glob, and API format.'
        )}
        disableHoverEffect
        action={
          <Button
            size='sm'
            variant='outline'
            disabled={props.disabled}
            onClick={() =>
              props.onChange({
                ...cfg,
                rules: [...cfg.rules, createEmptyRewriteRule()],
              })
            }
          >
            <Plus className='mr-1.5 size-4' aria-hidden='true' />
            {t('Add Rewrite Rule')}
          </Button>
        }
      >
        <div className='space-y-4 p-4 sm:p-5'>
          {cfg.rules.length === 0 ? (
            <EmptyState
              title={t('No custom rewrite rules configured')}
              description={t(
                'Add a rewrite rule to strip nested fields (e.g. metadata.user_id, thinking), set defaults, or rewrite headers for specific coding agents.'
              )}
              className='min-h-[160px]'
              bordered
            />
          ) : (
            cfg.rules.map((rule, idx) => (
              <RewriteRuleCard
                key={rule.id || idx}
                index={idx}
                rule={rule}
                disabled={props.disabled}
                onChange={(patch) => updateRule(idx, patch)}
                onRemove={() =>
                  props.onChange({
                    ...cfg,
                    rules: cfg.rules.filter((_, i) => i !== idx),
                  })
                }
              />
            ))
          )}
        </div>
      </TitledCard>
    </div>
  )
}

function PresetSwitch(props: {
  id: string
  label: string
  desc: string
  checked: boolean
  disabled: boolean
  onChange: (v: boolean) => void
}) {
  return (
    <div className='flex items-start justify-between gap-3 rounded-lg border p-3'>
      <div className='space-y-0.5'>
        <Label htmlFor={props.id} className='text-xs font-medium'>
          {props.label}
        </Label>
        <p className='text-muted-foreground text-xs'>{props.desc}</p>
      </div>
      <Switch
        id={props.id}
        checked={props.checked}
        disabled={props.disabled}
        onCheckedChange={props.onChange}
      />
    </div>
  )
}

function RewriteRuleCard(props: {
  index: number
  rule: AgentRewriteRule
  disabled: boolean
  onChange: (patch: Partial<AgentRewriteRule>) => void
  onRemove: () => void
}) {
  const { t } = useTranslation()
  const rule = props.rule
  const [setFieldsText, setSetFieldsText] = useState<string>(
    Object.keys(rule.set_fields).length > 0
      ? JSON.stringify(rule.set_fields, null, 2)
      : ''
  )
  const [defaultFieldsText, setDefaultFieldsText] = useState<string>(
    Object.keys(rule.default_fields).length > 0
      ? JSON.stringify(rule.default_fields, null, 2)
      : ''
  )
  const [setHeadersText, setSetHeadersText] = useState<string>(
    Object.keys(rule.set_headers).length > 0
      ? JSON.stringify(rule.set_headers, null, 2)
      : ''
  )
  const [jsonError, setJsonError] = useState<string>('')

  const parseJsonObject = (
    raw: string,
    onValid: (obj: Record<string, unknown>) => void
  ) => {
    const trimmed = raw.trim()
    if (!trimmed) {
      setJsonError('')
      onValid({})
      return
    }
    try {
      const parsed = JSON.parse(trimmed) as unknown
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        setJsonError(t('Must be a valid JSON object'))
        return
      }
      setJsonError('')
      onValid(parsed as Record<string, unknown>)
    } catch {
      setJsonError(t('Must be a valid JSON object'))
    }
  }

  return (
    <div className='space-y-3 rounded-lg border p-4'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='flex items-center gap-2'>
          <Badge variant='secondary' className='text-xs'>
            #{props.index + 1}
          </Badge>
          <Input
            className='h-8 w-56 text-xs'
            disabled={props.disabled}
            placeholder={t('Rule name')}
            value={rule.name}
            onChange={(e) => props.onChange({ name: e.target.value })}
          />
        </div>
        <div className='flex items-center gap-2'>
          <Switch
            aria-label={t('Enable rule')}
            checked={rule.enabled}
            disabled={props.disabled}
            onCheckedChange={(enabled) => props.onChange({ enabled })}
          />
          <Button
            variant='ghost'
            size='icon-sm'
            disabled={props.disabled}
            aria-label={t('Delete rule')}
            onClick={props.onRemove}
          >
            <Trash2 className='text-destructive size-4' aria-hidden='true' />
          </Button>
        </div>
      </div>

      <div className='grid gap-3 sm:grid-cols-3'>
        <div className='space-y-1'>
          <Label className='text-xs'>{t('Match Models (glob)')}</Label>
          <Input
            className='h-8 font-mono text-xs'
            disabled={props.disabled}
            placeholder='claude-*, gpt-5*'
            value={rule.models.join(', ')}
            onChange={(e) =>
              props.onChange({ models: splitLines(e.target.value) })
            }
          />
        </div>
        <div className='space-y-1'>
          <Label className='text-xs'>{t('Match Groups')}</Label>
          <Input
            className='h-8 font-mono text-xs'
            disabled={props.disabled}
            placeholder='default, vip'
            value={rule.groups.join(', ')}
            onChange={(e) =>
              props.onChange({ groups: splitLines(e.target.value) })
            }
          />
        </div>
        <div className='space-y-1'>
          <Label className='text-xs'>{t('Match Channel IDs')}</Label>
          <Input
            className='h-8 font-mono text-xs'
            disabled={props.disabled}
            placeholder='1, 7'
            value={rule.channel_ids.join(', ')}
            onChange={(e) =>
              props.onChange({
                channel_ids: splitLines(e.target.value)
                  .map((s) => Number.parseInt(s, 10))
                  .filter((n) => !Number.isNaN(n) && n > 0),
              })
            }
          />
        </div>
      </div>

      <div className='grid gap-3 lg:grid-cols-2'>
        <div className='space-y-1.5'>
          <Label className='text-xs'>{t('Match Client Presets')}</Label>
          <div className='flex flex-wrap gap-2'>
            {GATEWAY_CLIENT_PRESETS.map((preset) => {
              const checked = rule.client_presets.includes(preset.id)
              return (
                <label
                  key={preset.id}
                  className='flex items-center gap-1.5 rounded-md border px-2 py-1 text-xs'
                >
                  <Checkbox
                    checked={checked}
                    disabled={props.disabled}
                    onCheckedChange={(val) => {
                      const next = val
                        ? [...new Set([...rule.client_presets, preset.id])]
                        : rule.client_presets.filter((p) => p !== preset.id)
                      props.onChange({ client_presets: next })
                    }}
                  />
                  <span>{preset.label}</span>
                </label>
              )
            })}
          </div>
        </div>

        <div className='space-y-1.5'>
          <Label className='text-xs'>{t('Match API Formats')}</Label>
          <div className='flex flex-wrap gap-2'>
            {AGENT_BRIDGE_FORMATS.map((fmt) => {
              const checked = rule.formats.includes(fmt.id)
              return (
                <label
                  key={fmt.id}
                  className='flex items-center gap-1.5 rounded-md border px-2 py-1 text-xs'
                >
                  <Checkbox
                    checked={checked}
                    disabled={props.disabled}
                    onCheckedChange={(val) => {
                      const next: AgentBridgeFormat[] = val
                        ? [...new Set([...rule.formats, fmt.id])]
                        : rule.formats.filter((f) => f !== fmt.id)
                      props.onChange({ formats: next })
                    }}
                  />
                  <span>{fmt.label}</span>
                </label>
              )
            })}
          </div>
        </div>
      </div>

      <div className='grid gap-3 lg:grid-cols-2'>
        <div className='space-y-1'>
          <Label className='text-xs'>
            {t('Remove JSON Fields (dot paths)')}
          </Label>
          <Textarea
            rows={2}
            className='font-mono text-xs'
            disabled={props.disabled}
            placeholder='thinking&#10;metadata.user_id'
            value={rule.remove_fields.join('\n')}
            onChange={(e) =>
              props.onChange({ remove_fields: splitLines(e.target.value) })
            }
          />
        </div>
        <div className='space-y-1'>
          <Label className='text-xs'>
            {t('Remove Headers (or anthropic-beta:<flag>)')}
          </Label>
          <Textarea
            rows={2}
            className='font-mono text-xs'
            disabled={props.disabled}
            placeholder='anthropic-beta:context-1m-2025-08-07&#10;x-stainless-os'
            value={rule.remove_headers.join('\n')}
            onChange={(e) =>
              props.onChange({ remove_headers: splitLines(e.target.value) })
            }
          />
        </div>
      </div>

      <div className='grid gap-3 lg:grid-cols-3'>
        <div className='space-y-1'>
          <Label className='text-xs'>{t('Set JSON Fields (JSON)')}</Label>
          <Textarea
            rows={2}
            className='font-mono text-xs'
            disabled={props.disabled}
            placeholder='{"stream_options.include_usage": true}'
            value={setFieldsText}
            onChange={(e) => {
              setSetFieldsText(e.target.value)
              parseJsonObject(e.target.value, (obj) =>
                props.onChange({ set_fields: obj })
              )
            }}
          />
        </div>
        <div className='space-y-1'>
          <Label className='text-xs'>{t('Default JSON Fields (JSON)')}</Label>
          <Textarea
            rows={2}
            className='font-mono text-xs'
            disabled={props.disabled}
            placeholder='{"temperature": 0.2}'
            value={defaultFieldsText}
            onChange={(e) => {
              setDefaultFieldsText(e.target.value)
              parseJsonObject(e.target.value, (obj) =>
                props.onChange({ default_fields: obj })
              )
            }}
          />
        </div>
        <div className='space-y-1'>
          <Label className='text-xs'>{t('Set Headers (JSON)')}</Label>
          <Textarea
            rows={2}
            className='font-mono text-xs'
            disabled={props.disabled}
            placeholder='{"X-Custom-Bridge": "1"}'
            value={setHeadersText}
            onChange={(e) => {
              setSetHeadersText(e.target.value)
              parseJsonObject(e.target.value, (obj) => {
                const stringMap: Record<string, string> = {}
                for (const [k, v] of Object.entries(obj)) {
                  stringMap[k] = String(v)
                }
                props.onChange({ set_headers: stringMap })
              })
            }}
          />
        </div>
      </div>

      {jsonError ? (
        <p className='text-destructive text-xs'>{jsonError}</p>
      ) : null}
    </div>
  )
}
