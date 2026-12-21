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
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatTimestampToDate } from '@/lib/format'
import { cn } from '@/lib/utils'

import {
  RISK_CATEGORY_META,
  RISK_LEVEL_META,
  RISK_RULE_META,
} from '../constants'
import type { RiskTokenItem, RiskUserItem } from '../types'

export type RiskEvidenceTarget =
  | { kind: 'user'; item: RiskUserItem }
  | { kind: 'token'; item: RiskTokenItem }

interface RiskEvidenceDialogProps {
  target: RiskEvidenceTarget | null
  open: boolean
  onOpenChange: (open: boolean) => void
  onRequestAction: (
    action:
      | 'temp_block_user'
      | 'unblock_user'
      | 'temp_block_token'
      | 'unblock_token'
      | 'disable_token'
      | 'disable_user'
      | 'enable_user'
      | 'whitelist_user',
    target: RiskEvidenceTarget
  ) => void
  canEditConfig: boolean
}

export function RiskEvidenceDialog(props: RiskEvidenceDialogProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  if (!props.target) {
    return null
  }

  const target = props.target
  const item = target.item
  const levelMeta = RISK_LEVEL_META[item.level]
  const isBlocked = item.temp_blocked_until > 0
  const title =
    target.kind === 'user'
      ? `${item.username || `#${item.user_id}`} (UID ${item.user_id})`
      : `${target.item.token_name || `#${target.item.token_id}`} (#${target.item.token_id})`

  const description =
    target.kind === 'user'
      ? t('Risk Score: {{score}} · Last seen {{time}}', {
          score: formatNumber(item.score, locale),
          time: item.last_seen ? formatTimestampToDate(item.last_seen) : '-',
        })
      : t('Owner: {{user}} · Risk Score: {{score}}', {
          user: item.username || `UID ${item.user_id}`,
          score: formatNumber(item.score, locale),
        })

  const stats = item.stats

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={
        <span className='flex flex-wrap items-center gap-2'>
          <span>{title}</span>
          {levelMeta ? (
            <Badge
              variant='outline'
              className={cn('text-xs', levelMeta.badgeClassName)}
            >
              {t(levelMeta.labelKey)} ({formatNumber(item.score, locale)})
            </Badge>
          ) : null}
        </span>
      }
      description={description}
      contentClassName='sm:max-w-3xl'
      footer={
        <div className='flex flex-wrap items-center justify-end gap-2'>
          {target.kind === 'user' ? (
            <>
              <Button
                variant='outline'
                size='sm'
                onClick={() =>
                  props.onRequestAction(
                    isBlocked ? 'unblock_user' : 'temp_block_user',
                    target
                  )
                }
              >
                {isBlocked ? t('Unblock User') : t('Temporary Block User')}
              </Button>
              {props.canEditConfig ? (
                <Button
                  variant='outline'
                  size='sm'
                  onClick={() =>
                    props.onRequestAction('whitelist_user', target)
                  }
                >
                  {t('Add to Whitelist')}
                </Button>
              ) : null}
              <Button
                variant={
                  target.item.user_status === 2 ? 'outline' : 'destructive'
                }
                size='sm'
                onClick={() =>
                  props.onRequestAction(
                    target.item.user_status === 2
                      ? 'enable_user'
                      : 'disable_user',
                    target
                  )
                }
              >
                {target.item.user_status === 2
                  ? t('Enable User')
                  : t('Disable User')}
              </Button>
            </>
          ) : (
            <>
              <Button
                variant='outline'
                size='sm'
                onClick={() =>
                  props.onRequestAction(
                    isBlocked ? 'unblock_token' : 'temp_block_token',
                    target
                  )
                }
              >
                {isBlocked ? t('Unblock Token') : t('Temporary Block Token')}
              </Button>
              {target.item.token_status !== 2 ? (
                <Button
                  variant='destructive'
                  size='sm'
                  onClick={() => props.onRequestAction('disable_token', target)}
                >
                  {t('Disable Token')}
                </Button>
              ) : null}
            </>
          )}
        </div>
      }
    >
      <div className='space-y-5'>
        <div className='grid grid-cols-2 gap-2 sm:grid-cols-4'>
          <MetricBox
            label={t('Requests')}
            value={formatNumber(stats.requests, locale)}
          />
          <MetricBox
            label={t('Distinct IPs')}
            value={formatNumber(stats.distinct_ips, locale)}
          />
          <MetricBox
            label={t('Distinct UAs')}
            value={formatNumber(stats.distinct_uas, locale)}
          />
          <MetricBox
            label={t('Distinct Models')}
            value={formatNumber(stats.distinct_models, locale)}
          />
          <MetricBox
            label={t('/v1/models Probes')}
            value={formatNumber(stats.models_probe_count, locale)}
          />
          <MetricBox
            label={t('Tiny Request Ratio')}
            value={`${formatNumber(stats.tiny_ratio_percent, locale)}%`}
          />
          <MetricBox
            label={t('Error Rate')}
            value={`${formatNumber(stats.error_rate_percent, locale)}%`}
          />
          <MetricBox
            label={t('Active Hours / Violations')}
            value={`${formatNumber(stats.active_hours, locale)}h / ${formatNumber(stats.violations, locale)}`}
          />
        </div>

        <div className='space-y-2'>
          <h4 className='text-sm font-semibold'>{t('Triggered Rules')}</h4>
          {item.triggers.length === 0 ? (
            <p className='text-muted-foreground text-xs'>
              {t('No active rule triggers (retained for active block).')}
            </p>
          ) : (
            <div className='space-y-2'>
              {item.triggers.map((tr) => {
                const ruleMeta = RISK_RULE_META[tr.rule]
                const catMeta = RISK_CATEGORY_META[tr.category]
                return (
                  <div
                    key={tr.rule}
                    className='bg-muted/30 flex flex-col gap-1.5 rounded-lg border p-3 sm:flex-row sm:items-center sm:justify-between'
                  >
                    <div className='min-w-0 space-y-1'>
                      <div className='flex flex-wrap items-center gap-2'>
                        <span className='text-sm font-medium'>
                          {ruleMeta ? t(ruleMeta.labelKey) : tr.rule}
                        </span>
                        {catMeta ? (
                          <Badge
                            variant='outline'
                            className={cn('text-xs', catMeta.badgeClassName)}
                          >
                            {t(catMeta.labelKey)}
                          </Badge>
                        ) : null}
                        <Badge variant='secondary' className='text-xs'>
                          +{formatNumber(tr.weight, locale)}
                        </Badge>
                      </div>
                      {tr.detail ? (
                        <p className='text-muted-foreground text-xs'>
                          {tr.detail}
                        </p>
                      ) : null}
                    </div>
                    <div className='text-muted-foreground shrink-0 text-xs sm:text-right'>
                      <div className='text-foreground font-mono font-medium'>
                        {tr.value}
                      </div>
                      <div>
                        {t('Threshold')}: {tr.threshold}
                      </div>
                    </div>
                  </div>
                )
              })}
            </div>
          )}
        </div>

        <SampleList
          title={t('Observed Client IPs')}
          items={item.sample_ips}
          copyable
        />
        <SampleList
          title={t('Observed User-Agents')}
          items={item.sample_uas}
          copyable
        />
        <SampleList
          title={t('Observed Models')}
          items={item.sample_models}
          copyable={false}
        />
      </div>
    </Dialog>
  )
}

function MetricBox(props: { label: string; value: string }) {
  return (
    <div className='bg-muted/25 rounded-md border px-3 py-2'>
      <div className='text-muted-foreground truncate text-xs'>
        {props.label}
      </div>
      <div className='mt-0.5 font-mono text-sm font-semibold'>
        {props.value}
      </div>
    </div>
  )
}

function SampleList(props: {
  title: string
  items: string[]
  copyable: boolean
}) {
  if (!props.items || props.items.length === 0) {
    return null
  }
  return (
    <div className='space-y-1.5'>
      <h4 className='text-sm font-semibold'>{props.title}</h4>
      <div className='flex flex-wrap gap-1.5'>
        {props.items.map((value) => (
          <span
            key={value}
            className='bg-muted/40 inline-flex max-w-full items-center gap-1 rounded-md border px-2 py-0.5 font-mono text-xs'
          >
            <span className='max-w-[320px] truncate' title={value}>
              {value}
            </span>
            {props.copyable ? (
              <CopyButton
                value={value}
                className='size-5'
                iconClassName='size-3'
              />
            ) : null}
          </span>
        ))}
      </div>
    </div>
  )
}
