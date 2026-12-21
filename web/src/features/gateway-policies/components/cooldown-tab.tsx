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
import { Activity, RotateCcw } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { StaticDataTable } from '@/components/data-table'
import { EmptyState } from '@/components/empty-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import {
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { TitledCard } from '@/components/ui/titled-card'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatTimestampToDate } from '@/lib/format'

import type { ChannelCooldownConfig, ChannelCooldownSnapshot } from '../types'

interface CooldownTabProps {
  value: ChannelCooldownConfig
  activeCooldowns: ChannelCooldownSnapshot[]
  disabled: boolean
  isResetting: boolean
  onChange: (next: ChannelCooldownConfig) => void
  onResetChannel: (channelId: number) => void
}

function parseIntOr(raw: string, fallback: number): number {
  const n = Number.parseInt(raw, 10)
  return Number.isNaN(n) ? fallback : n
}

export function CooldownTab(props: CooldownTabProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const cfg = props.value
  const [codesInput, setCodesInput] = useState<string>(
    cfg.cooldown_status_codes.join(', ')
  )

  useEffect(() => {
    setCodesInput(cfg.cooldown_status_codes.join(', '))
  }, [cfg.cooldown_status_codes])

  const commitStatusCodes = (raw: string) => {
    setCodesInput(raw)
    const parsed = raw
      .split(/[,\s]+/)
      .map((s) => Number.parseInt(s.trim(), 10))
      .filter((n) => !Number.isNaN(n) && n >= 400 && n <= 599)
    if (parsed.length > 0) {
      props.onChange({
        ...cfg,
        cooldown_status_codes: [...new Set(parsed)],
      })
    }
  }

  return (
    <div className='space-y-4'>
      <TitledCard
        title={t('Active Cooling-Down Channels')}
        description={t(
          'Channels temporarily isolated by circuit-breaker cooldown will automatically enter half-open recovery when their timer expires.'
        )}
        icon={<Activity className='size-5' aria-hidden='true' />}
        disableHoverEffect
        action={
          props.activeCooldowns.length > 0 ? (
            <Button
              size='sm'
              variant='outline'
              disabled={props.isResetting}
              onClick={() => props.onResetChannel(0)}
            >
              <RotateCcw className='mr-1.5 size-3.5' aria-hidden='true' />
              {t('Recover All Channels')}
            </Button>
          ) : null
        }
      >
        <div className='p-4 sm:p-5'>
          {props.activeCooldowns.length === 0 ? (
            <EmptyState
              title={t('All channels are healthy')}
              description={t(
                'No channels are currently in temporary circuit-breaker cooldown.'
              )}
              className='min-h-[160px]'
              bordered
            />
          ) : (
            <StaticDataTable tableClassName='min-w-[820px]'>
              <TableHeader>
                <TableRow className='bg-muted/40 hover:bg-muted/40'>
                  <TableHead className='h-9 w-[180px] px-4 text-xs'>
                    {t('Channel')}
                  </TableHead>
                  <TableHead className='h-9 w-[95px] text-xs'>HTTP</TableHead>
                  <TableHead className='h-9 w-[95px] text-xs'>
                    {t('Trips')}
                  </TableHead>
                  <TableHead className='h-9 w-[140px] text-xs'>
                    {t('Remaining')}
                  </TableHead>
                  <TableHead className='h-9 min-w-[200px] text-xs'>
                    {t('Last Error')}
                  </TableHead>
                  <TableHead className='h-9 w-[120px] px-4 text-right text-xs'>
                    {t('Actions')}
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {props.activeCooldowns.map((item) => (
                  <TableRow key={item.channel_id}>
                    <TableCell className='px-4 align-middle text-xs'>
                      <div className='font-medium'>
                        {item.channel_name || `#${item.channel_id}`}
                      </div>
                      <div className='text-muted-foreground font-mono'>
                        #{item.channel_id}
                      </div>
                    </TableCell>
                    <TableCell className='align-middle'>
                      <Badge
                        variant='destructive'
                        className='font-mono text-xs'
                      >
                        {item.status_code}
                      </Badge>
                    </TableCell>
                    <TableCell className='align-middle font-mono text-xs'>
                      {formatNumber(item.trip_count, locale)}
                    </TableCell>
                    <TableCell
                      className='align-middle font-mono text-xs'
                      title={formatTimestampToDate(item.cooldown_until)}
                    >
                      {formatNumber(item.remaining_seconds, locale)}s
                    </TableCell>
                    <TableCell className='text-muted-foreground max-w-[300px] truncate align-middle text-xs'>
                      {item.reason}
                    </TableCell>
                    <TableCell className='px-4 text-right align-middle'>
                      <Button
                        size='sm'
                        variant='outline'
                        disabled={props.isResetting}
                        onClick={() => props.onResetChannel(item.channel_id)}
                      >
                        {t('Recover Now')}
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </StaticDataTable>
          )}
        </div>
      </TitledCard>

      <TitledCard
        title={t('Circuit Breaker & 429 Auto-Recovery Policy')}
        description={t(
          'Temporarily cool down rate-limited or degraded upstream channels with exponential backoff, honor Retry-After hints, and auto-recover once a probe succeeds.'
        )}
        disableHoverEffect
      >
        <div className='space-y-4 p-4 sm:p-5'>
          <div className='grid gap-3 md:grid-cols-2'>
            <ToggleCard
              id='cooldown-enabled'
              label={t('Enable Channel Temporary Cooldown')}
              desc={t(
                'Temporarily skip failing channels during selection instead of hammering degraded upstreams.'
              )}
              checked={cfg.enabled}
              disabled={props.disabled}
              onChange={(enabled) => props.onChange({ ...cfg, enabled })}
            />
            <ToggleCard
              id='cooldown-immediate-429'
              label={t('Immediate Cooldown on HTTP 429')}
              desc={t(
                'Enter cooldown immediately after a single upstream 429 rate-limit response.'
              )}
              checked={cfg.immediate_on_429}
              disabled={props.disabled}
              onChange={(immediate_on_429) =>
                props.onChange({ ...cfg, immediate_on_429 })
              }
            />
            <ToggleCard
              id='cooldown-prevent-429-disable'
              label={t('Prevent Permanent Auto-Disable on 429')}
              desc={t(
                'Keep 429 channels enabled in DB and rely on temporary cooldown + automatic recovery instead.'
              )}
              checked={cfg.prevent_permanent_disable_on_429}
              disabled={props.disabled}
              onChange={(prevent_permanent_disable_on_429) =>
                props.onChange({ ...cfg, prevent_permanent_disable_on_429 })
              }
            />
            <ToggleCard
              id='cooldown-fallback-all'
              label={t('Fallback When All Channels Cooling')}
              desc={t(
                'When every channel in a group is cooling down, allow the earliest-expiring channel instead of hard-failing.'
              )}
              checked={cfg.fallback_when_all_cooling}
              disabled={props.disabled}
              onChange={(fallback_when_all_cooling) =>
                props.onChange({ ...cfg, fallback_when_all_cooling })
              }
            />
          </div>

          <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-5'>
            <div className='space-y-1'>
              <Label htmlFor='cooldown-codes' className='text-xs'>
                {t('Trigger HTTP Status Codes')}
              </Label>
              <Input
                id='cooldown-codes'
                className='h-8 font-mono text-xs'
                disabled={props.disabled}
                value={codesInput}
                onChange={(e) => commitStatusCodes(e.target.value)}
              />
            </div>

            <div className='space-y-1'>
              <Label htmlFor='cooldown-threshold' className='text-xs'>
                {t('Failure Threshold')}
              </Label>
              <Input
                id='cooldown-threshold'
                type='number'
                min={1}
                max={100}
                className='h-8 text-xs'
                disabled={props.disabled}
                value={cfg.failure_threshold}
                onChange={(e) =>
                  props.onChange({
                    ...cfg,
                    failure_threshold: parseIntOr(
                      e.target.value,
                      cfg.failure_threshold
                    ),
                  })
                }
              />
            </div>

            <div className='space-y-1'>
              <Label htmlFor='cooldown-window' className='text-xs'>
                {t('Failure Window (sec)')}
              </Label>
              <Input
                id='cooldown-window'
                type='number'
                min={5}
                max={3600}
                className='h-8 text-xs'
                disabled={props.disabled}
                value={cfg.failure_window_seconds}
                onChange={(e) =>
                  props.onChange({
                    ...cfg,
                    failure_window_seconds: parseIntOr(
                      e.target.value,
                      cfg.failure_window_seconds
                    ),
                  })
                }
              />
            </div>

            <div className='space-y-1'>
              <Label htmlFor='cooldown-base' className='text-xs'>
                {t('Base Cooldown (sec)')}
              </Label>
              <Input
                id='cooldown-base'
                type='number'
                min={5}
                max={3600}
                className='h-8 text-xs'
                disabled={props.disabled}
                value={cfg.base_cooldown_seconds}
                onChange={(e) =>
                  props.onChange({
                    ...cfg,
                    base_cooldown_seconds: parseIntOr(
                      e.target.value,
                      cfg.base_cooldown_seconds
                    ),
                  })
                }
              />
            </div>

            <div className='space-y-1'>
              <Label htmlFor='cooldown-max' className='text-xs'>
                {t('Max Cooldown (sec)')}
              </Label>
              <Input
                id='cooldown-max'
                type='number'
                min={5}
                max={86400}
                className='h-8 text-xs'
                disabled={props.disabled}
                value={cfg.max_cooldown_seconds}
                onChange={(e) =>
                  props.onChange({
                    ...cfg,
                    max_cooldown_seconds: parseIntOr(
                      e.target.value,
                      cfg.max_cooldown_seconds
                    ),
                  })
                }
              />
            </div>
          </div>
        </div>
      </TitledCard>
    </div>
  )
}

function ToggleCard(props: {
  id: string
  label: string
  desc: string
  checked: boolean
  disabled: boolean
  onChange: (checked: boolean) => void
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
