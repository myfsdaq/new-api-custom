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
import { Ban, KeyRound, Network, ShieldAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Card, CardContent } from '@/components/ui/card'
import { IconBadge } from '@/components/ui/icon-badge'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import type { RiskOverviewSummary } from '../types'

interface RiskSummaryCardsProps {
  summary: RiskOverviewSummary
}

export function RiskSummaryCards(props: RiskSummaryCardsProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const s = props.summary

  return (
    <div className='space-y-3'>
      <div className='grid gap-3 sm:grid-cols-2 lg:grid-cols-4'>
        <Card className='py-4'>
          <CardContent className='flex items-start justify-between gap-3 px-4'>
            <div className='min-w-0 space-y-1'>
              <p className='text-muted-foreground text-xs font-medium'>
                {t('Flagged Users')}
              </p>
              <p className='text-2xl font-semibold tracking-tight'>
                {formatNumber(s.total_risk_users, locale)}
              </p>
              <p className='text-muted-foreground text-xs'>
                {t('High {{high}} / Medium {{medium}}', {
                  high: formatNumber(s.high_risk_users, locale),
                  medium: formatNumber(s.medium_risk_users, locale),
                })}
              </p>
            </div>
            <IconBadge tone='destructive'>
              <ShieldAlert className='size-4' aria-hidden='true' />
            </IconBadge>
          </CardContent>
        </Card>

        <Card className='py-4'>
          <CardContent className='flex items-start justify-between gap-3 px-4'>
            <div className='min-w-0 space-y-1'>
              <p className='text-muted-foreground text-xs font-medium'>
                {t('Flagged Tokens')}
              </p>
              <p className='text-2xl font-semibold tracking-tight'>
                {formatNumber(s.flagged_tokens, locale)}
              </p>
              <p className='text-muted-foreground text-xs'>
                {t('Live window: {{minutes}}m', {
                  minutes: formatNumber(s.window_minutes, locale),
                })}
              </p>
            </div>
            <IconBadge tone='warning'>
              <KeyRound className='size-4' aria-hidden='true' />
            </IconBadge>
          </CardContent>
        </Card>

        <Card className='py-4'>
          <CardContent className='flex items-start justify-between gap-3 px-4'>
            <div className='min-w-0 space-y-1'>
              <p className='text-muted-foreground text-xs font-medium'>
                {t('Active Temp Blocks')}
              </p>
              <p className='text-2xl font-semibold tracking-tight'>
                {formatNumber(s.active_temp_blocks, locale)}
              </p>
              <p className='text-muted-foreground text-xs'>
                {s.enabled
                  ? t('Real-time detection active')
                  : t('Detection paused')}
              </p>
            </div>
            <IconBadge tone='chart-4'>
              <Ban className='size-4' aria-hidden='true' />
            </IconBadge>
          </CardContent>
        </Card>

        <Card className='py-4'>
          <CardContent className='flex items-start justify-between gap-3 px-4'>
            <div className='min-w-0 space-y-1'>
              <p className='text-muted-foreground text-xs font-medium'>
                {t('Same-IP Clusters')}
              </p>
              <p className='text-2xl font-semibold tracking-tight'>
                {formatNumber(s.same_ip_clusters, locale)}
              </p>
              <p className='text-muted-foreground text-xs'>
                {s.truncated
                  ? t('Scanned {{count}}+ logs', {
                      count: formatNumber(s.scanned_logs, locale),
                    })
                  : t('Scanned {{count}} logs', {
                      count: formatNumber(s.scanned_logs, locale),
                    })}
              </p>
            </div>
            <IconBadge tone='chart-1'>
              <Network className='size-4' aria-hidden='true' />
            </IconBadge>
          </CardContent>
        </Card>
      </div>

      <div className='flex flex-wrap items-center gap-2 text-xs'>
        <Badge variant='outline'>
          {t('Liveness Probe')}: {formatNumber(s.probe_flagged_users, locale)}
        </Badge>
        <Badge variant='outline'>
          {t('Key Distribution')}: {formatNumber(s.dist_flagged_users, locale)}
        </Badge>
        <Badge variant='outline'>
          {t('Relay Reselling')}: {formatNumber(s.relay_flagged_users, locale)}
        </Badge>
        <Badge variant='outline'>
          {t('Policy Abuse')}: {formatNumber(s.violation_flagged_users, locale)}
        </Badge>
      </div>
    </div>
  )
}
