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
import { Ban, CheckCircle2, Eye, ShieldOff, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { StaticDataTable } from '@/components/data-table'
import { EmptyState } from '@/components/empty-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toIntlLocale } from '@/i18n/languages'
import {
  formatNumber,
  formatTimestampRelative,
  formatTimestampToDate,
} from '@/lib/format'
import { cn } from '@/lib/utils'

import {
  RISK_CATEGORY_META,
  RISK_EVENT_ACTION_LABEL,
  RISK_LEVEL_META,
  RISK_RULE_META,
} from '../constants'
import type {
  RiskEvent,
  RiskIPClusterItem,
  RiskRuleKey,
  RiskTempBlock,
  RiskTokenItem,
  RiskUserItem,
} from '../types'

interface RiskUsersTableProps {
  users: RiskUserItem[]
  onInspect: (user: RiskUserItem) => void
  onTempBlock: (user: RiskUserItem) => void
  onUnblock: (user: RiskUserItem) => void
  onToggleUserStatus: (user: RiskUserItem) => void
  onDismiss: (user: RiskUserItem) => void
}

export function RiskUsersTable(props: RiskUsersTableProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  if (props.users.length === 0) {
    return (
      <EmptyState
        title={t('No suspicious users detected')}
        description={t(
          'Users matching probing, key distribution, relay reselling, or policy abuse thresholds will appear here.'
        )}
        bordered
      />
    )
  }

  return (
    <StaticDataTable tableClassName='min-w-[980px]'>
      <TableHeader>
        <TableRow className='bg-muted/40 hover:bg-muted/40'>
          <TableHead className='h-9 w-[180px] px-4 text-xs'>
            {t('User')}
          </TableHead>
          <TableHead className='h-9 w-[125px] text-xs'>
            {t('Risk Score')}
          </TableHead>
          <TableHead className='h-9 w-[210px] text-xs'>
            {t('Abuse Types')}
          </TableHead>
          <TableHead className='h-9 min-w-[260px] text-xs'>
            {t('Key Signals')}
          </TableHead>
          <TableHead className='h-9 w-[120px] text-xs'>{t('Status')}</TableHead>
          <TableHead className='h-9 w-[120px] text-xs'>
            {t('Last Seen')}
          </TableHead>
          <TableHead className='h-9 w-[170px] px-4 text-right text-xs'>
            {t('Actions')}
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {props.users.map((user) => {
          const levelMeta = RISK_LEVEL_META[user.level]
          const isBlocked = user.temp_blocked_until > 0
          const isDisabled = user.user_status === 2
          return (
            <TableRow key={user.user_id}>
              <TableCell className='px-4 align-middle'>
                <div className='font-medium'>
                  {user.username || `#${user.user_id}`}
                </div>
                <div className='text-muted-foreground font-mono text-xs'>
                  UID {user.user_id}
                </div>
              </TableCell>
              <TableCell className='align-middle'>
                <Badge
                  variant='outline'
                  className={cn('text-xs', levelMeta?.badgeClassName)}
                >
                  {levelMeta ? t(levelMeta.labelKey) : user.level} ·{' '}
                  {formatNumber(user.score, locale)}
                </Badge>
              </TableCell>
              <TableCell className='align-middle'>
                <div className='flex flex-wrap gap-1'>
                  {user.categories.map((cat) => {
                    const meta = RISK_CATEGORY_META[cat]
                    return (
                      <Badge
                        key={cat}
                        variant='outline'
                        className={cn('text-xs', meta?.badgeClassName)}
                      >
                        {meta ? t(meta.labelKey) : cat}
                      </Badge>
                    )
                  })}
                </div>
              </TableCell>
              <TableCell className='align-middle'>
                <div className='text-muted-foreground flex flex-wrap gap-x-3 gap-y-0.5 font-mono text-xs'>
                  <span>
                    IP: {formatNumber(user.stats.distinct_ips, locale)}
                  </span>
                  <span>
                    UA: {formatNumber(user.stats.distinct_uas, locale)}
                  </span>
                  <span>
                    {t('Models')}:{' '}
                    {formatNumber(user.stats.distinct_models, locale)}
                  </span>
                  <span>
                    {t('Reqs')}: {formatNumber(user.stats.requests, locale)}
                  </span>
                  {user.stats.models_probe_count > 0 ? (
                    <span>
                      /models:{' '}
                      {formatNumber(user.stats.models_probe_count, locale)}
                    </span>
                  ) : null}
                  {user.stats.violations > 0 ? (
                    <span className='text-destructive'>
                      {t('Blocks')}:{' '}
                      {formatNumber(user.stats.violations, locale)}
                    </span>
                  ) : null}
                </div>
              </TableCell>
              <TableCell className='align-middle'>
                <EntityStatusBadge
                  isDisabled={isDisabled}
                  isBlocked={isBlocked}
                />
              </TableCell>
              <TableCell
                className='text-muted-foreground align-middle text-xs'
                title={
                  user.last_seen
                    ? formatTimestampToDate(user.last_seen)
                    : undefined
                }
              >
                {user.last_seen
                  ? formatTimestampRelative(user.last_seen, 'seconds', locale)
                  : '-'}
              </TableCell>
              <TableCell className='px-4 text-right align-middle'>
                <div className='inline-flex items-center gap-1'>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    aria-label={t('Inspect evidence')}
                    title={t('Inspect evidence')}
                    onClick={() => props.onInspect(user)}
                  >
                    <Eye className='size-4' aria-hidden='true' />
                  </Button>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    aria-label={
                      isBlocked ? t('Unblock User') : t('Temporary Block User')
                    }
                    title={
                      isBlocked ? t('Unblock User') : t('Temporary Block User')
                    }
                    onClick={() =>
                      isBlocked
                        ? props.onUnblock(user)
                        : props.onTempBlock(user)
                    }
                  >
                    {isBlocked ? (
                      <CheckCircle2
                        className='text-success size-4'
                        aria-hidden='true'
                      />
                    ) : (
                      <Ban className='size-4' aria-hidden='true' />
                    )}
                  </Button>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    aria-label={
                      isDisabled ? t('Enable User') : t('Disable User')
                    }
                    title={isDisabled ? t('Enable User') : t('Disable User')}
                    onClick={() => props.onToggleUserStatus(user)}
                  >
                    <ShieldOff
                      className={cn(
                        'size-4',
                        !isDisabled && 'text-destructive'
                      )}
                      aria-hidden='true'
                    />
                  </Button>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    aria-label={t('Dismiss alert')}
                    title={t('Dismiss alert')}
                    onClick={() => props.onDismiss(user)}
                  >
                    <X className='size-4' aria-hidden='true' />
                  </Button>
                </div>
              </TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </StaticDataTable>
  )
}

interface RiskTokensTableProps {
  tokens: RiskTokenItem[]
  onInspect: (token: RiskTokenItem) => void
  onTempBlock: (token: RiskTokenItem) => void
  onUnblock: (token: RiskTokenItem) => void
  onDisableToken: (token: RiskTokenItem) => void
  onDismiss: (token: RiskTokenItem) => void
}

export function RiskTokensTable(props: RiskTokensTableProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  if (props.tokens.length === 0) {
    return (
      <EmptyState
        title={t('No suspicious tokens detected')}
        description={t(
          'API keys showing multi-IP sharing, probing, or relay patterns will appear here.'
        )}
        bordered
      />
    )
  }

  return (
    <StaticDataTable tableClassName='min-w-[960px]'>
      <TableHeader>
        <TableRow className='bg-muted/40 hover:bg-muted/40'>
          <TableHead className='h-9 w-[200px] px-4 text-xs'>
            {t('Token')}
          </TableHead>
          <TableHead className='h-9 w-[150px] text-xs'>{t('User')}</TableHead>
          <TableHead className='h-9 w-[125px] text-xs'>
            {t('Risk Score')}
          </TableHead>
          <TableHead className='h-9 min-w-[260px] text-xs'>
            {t('Key Signals')}
          </TableHead>
          <TableHead className='h-9 w-[120px] text-xs'>{t('Status')}</TableHead>
          <TableHead className='h-9 w-[160px] px-4 text-right text-xs'>
            {t('Actions')}
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {props.tokens.map((token) => {
          const levelMeta = RISK_LEVEL_META[token.level]
          const isBlocked = token.temp_blocked_until > 0
          const isDisabled = token.token_status === 2
          return (
            <TableRow key={token.token_id}>
              <TableCell className='px-4 align-middle'>
                <div className='font-medium'>
                  {token.token_name || `#${token.token_id}`}
                </div>
                <div className='text-muted-foreground font-mono text-xs'>
                  #{token.token_id}
                </div>
              </TableCell>
              <TableCell className='align-middle'>
                <div className='text-sm'>
                  {token.username || `UID ${token.user_id}`}
                </div>
                <div className='text-muted-foreground font-mono text-xs'>
                  UID {token.user_id}
                </div>
              </TableCell>
              <TableCell className='align-middle'>
                <Badge
                  variant='outline'
                  className={cn('text-xs', levelMeta?.badgeClassName)}
                >
                  {levelMeta ? t(levelMeta.labelKey) : token.level} ·{' '}
                  {formatNumber(token.score, locale)}
                </Badge>
              </TableCell>
              <TableCell className='align-middle'>
                <div className='text-muted-foreground flex flex-wrap gap-x-3 gap-y-0.5 font-mono text-xs'>
                  <span>
                    IP: {formatNumber(token.stats.distinct_ips, locale)}
                  </span>
                  <span>
                    UA: {formatNumber(token.stats.distinct_uas, locale)}
                  </span>
                  <span>
                    {t('Models')}:{' '}
                    {formatNumber(token.stats.distinct_models, locale)}
                  </span>
                  <span>
                    {t('Reqs')}: {formatNumber(token.stats.requests, locale)}
                  </span>
                </div>
              </TableCell>
              <TableCell className='align-middle'>
                <EntityStatusBadge
                  isDisabled={isDisabled}
                  isBlocked={isBlocked}
                />
              </TableCell>
              <TableCell className='px-4 text-right align-middle'>
                <div className='inline-flex items-center gap-1'>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    aria-label={t('Inspect evidence')}
                    title={t('Inspect evidence')}
                    onClick={() => props.onInspect(token)}
                  >
                    <Eye className='size-4' aria-hidden='true' />
                  </Button>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    aria-label={
                      isBlocked
                        ? t('Unblock Token')
                        : t('Temporary Block Token')
                    }
                    title={
                      isBlocked
                        ? t('Unblock Token')
                        : t('Temporary Block Token')
                    }
                    onClick={() =>
                      isBlocked
                        ? props.onUnblock(token)
                        : props.onTempBlock(token)
                    }
                  >
                    {isBlocked ? (
                      <CheckCircle2
                        className='text-success size-4'
                        aria-hidden='true'
                      />
                    ) : (
                      <Ban className='size-4' aria-hidden='true' />
                    )}
                  </Button>
                  {!isDisabled ? (
                    <Button
                      variant='ghost'
                      size='icon-sm'
                      aria-label={t('Disable Token')}
                      title={t('Disable Token')}
                      onClick={() => props.onDisableToken(token)}
                    >
                      <ShieldOff
                        className='text-destructive size-4'
                        aria-hidden='true'
                      />
                    </Button>
                  ) : null}
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    aria-label={t('Dismiss alert')}
                    title={t('Dismiss alert')}
                    onClick={() => props.onDismiss(token)}
                  >
                    <X className='size-4' aria-hidden='true' />
                  </Button>
                </div>
              </TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </StaticDataTable>
  )
}

interface RiskIPClustersTableProps {
  clusters: RiskIPClusterItem[]
}

export function RiskIPClustersTable(props: RiskIPClustersTableProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  if (props.clusters.length === 0) {
    return (
      <EmptyState
        title={t('No shared-IP multi-account clusters detected')}
        description={t(
          'Client IPs shared by multiple distinct user accounts will appear here.'
        )}
        bordered
      />
    )
  }

  return (
    <StaticDataTable tableClassName='min-w-[820px]'>
      <TableHeader>
        <TableRow className='bg-muted/40 hover:bg-muted/40'>
          <TableHead className='h-9 w-[200px] px-4 text-xs'>
            {t('Client IP')}
          </TableHead>
          <TableHead className='h-9 w-[120px] text-xs'>
            {t('Accounts')}
          </TableHead>
          <TableHead className='h-9 min-w-[300px] text-xs'>
            {t('Associated Users')}
          </TableHead>
          <TableHead className='h-9 w-[120px] text-xs'>
            {t('Requests')}
          </TableHead>
          <TableHead className='h-9 w-[140px] px-4 text-right text-xs'>
            {t('Last Seen')}
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {props.clusters.map((cluster) => (
          <TableRow key={cluster.ip}>
            <TableCell className='px-4 align-middle'>
              <span className='inline-flex items-center gap-1 font-mono text-xs'>
                <span>{cluster.ip}</span>
                <CopyButton
                  value={cluster.ip}
                  className='size-6'
                  iconClassName='size-3'
                />
              </span>
            </TableCell>
            <TableCell className='align-middle'>
              <Badge variant='destructive' className='text-xs'>
                {formatNumber(cluster.distinct_users, locale)}
              </Badge>
            </TableCell>
            <TableCell className='align-middle'>
              <div className='flex flex-wrap gap-1'>
                {cluster.users.map((u) => (
                  <Badge key={u.user_id} variant='outline' className='text-xs'>
                    {u.username || `UID ${u.user_id}`} (
                    {formatNumber(u.requests, locale)})
                  </Badge>
                ))}
              </div>
            </TableCell>
            <TableCell className='align-middle font-mono text-xs'>
              {formatNumber(cluster.total_requests, locale)}
            </TableCell>
            <TableCell className='text-muted-foreground px-4 text-right align-middle text-xs'>
              {cluster.last_seen
                ? formatTimestampRelative(cluster.last_seen, 'seconds', locale)
                : '-'}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </StaticDataTable>
  )
}

interface RiskBlocksAndEventsPanelProps {
  blocks: RiskTempBlock[]
  events: RiskEvent[]
  onUnblock: (block: RiskTempBlock) => void
}

export function RiskBlocksAndEventsPanel(props: RiskBlocksAndEventsPanelProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  return (
    <div className='space-y-6'>
      <div className='space-y-2'>
        <h3 className='text-sm font-semibold'>{t('Active Temp Blocks')}</h3>
        {props.blocks.length === 0 ? (
          <EmptyState
            title={t('No active temporary blocks')}
            className='min-h-[160px]'
            bordered
          />
        ) : (
          <StaticDataTable tableClassName='min-w-[820px]'>
            <TableHeader>
              <TableRow className='bg-muted/40 hover:bg-muted/40'>
                <TableHead className='h-9 w-[180px] px-4 text-xs'>
                  {t('Target')}
                </TableHead>
                <TableHead className='h-9 w-[180px] text-xs'>
                  {t('Rule')}
                </TableHead>
                <TableHead className='h-9 min-w-[220px] text-xs'>
                  {t('Reason')}
                </TableHead>
                <TableHead className='h-9 w-[160px] text-xs'>
                  {t('Expires At')}
                </TableHead>
                <TableHead className='h-9 w-[110px] px-4 text-right text-xs'>
                  {t('Actions')}
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {props.blocks.map((block) => {
                const ruleMeta = RISK_RULE_META[block.rule as RiskRuleKey]
                return (
                  <TableRow key={`${block.target_type}-${block.target_id}`}>
                    <TableCell className='px-4 align-middle text-xs'>
                      <div className='font-medium'>
                        {block.target_type === 'token'
                          ? `${block.token_name || `#${block.target_id}`}`
                          : block.username || `UID ${block.user_id}`}
                      </div>
                      <div className='text-muted-foreground font-mono'>
                        {block.target_type === 'token'
                          ? `Token #${block.target_id}`
                          : `UID ${block.user_id}`}
                      </div>
                    </TableCell>
                    <TableCell className='align-middle text-xs'>
                      <Badge variant='outline' className='text-xs'>
                        {ruleMeta ? t(ruleMeta.labelKey) : block.rule}
                      </Badge>
                    </TableCell>
                    <TableCell className='text-muted-foreground align-middle text-xs'>
                      {block.reason}
                    </TableCell>
                    <TableCell className='align-middle font-mono text-xs'>
                      {formatTimestampToDate(block.expires_at)}
                    </TableCell>
                    <TableCell className='px-4 text-right align-middle'>
                      <Button
                        variant='outline'
                        size='sm'
                        onClick={() => props.onUnblock(block)}
                      >
                        {t('Unblock')}
                      </Button>
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </StaticDataTable>
        )}
      </div>

      <div className='space-y-2'>
        <h3 className='text-sm font-semibold'>
          {t('Recent Alerts & Actions')}
        </h3>
        {props.events.length === 0 ? (
          <EmptyState
            title={t('No recent risk events')}
            className='min-h-[160px]'
            bordered
          />
        ) : (
          <StaticDataTable tableClassName='min-w-[860px]'>
            <TableHeader>
              <TableRow className='bg-muted/40 hover:bg-muted/40'>
                <TableHead className='h-9 w-[150px] px-4 text-xs'>
                  {t('Time')}
                </TableHead>
                <TableHead className='h-9 w-[160px] text-xs'>
                  {t('Target')}
                </TableHead>
                <TableHead className='h-9 w-[180px] text-xs'>
                  {t('Rule')}
                </TableHead>
                <TableHead className='h-9 w-[140px] text-xs'>
                  {t('Action')}
                </TableHead>
                <TableHead className='h-9 min-w-[230px] px-4 text-xs'>
                  {t('Details')}
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {props.events.map((ev) => {
                const ruleMeta = RISK_RULE_META[ev.rule as RiskRuleKey]
                let ruleLabel = ev.rule
                if (ruleMeta) {
                  ruleLabel = t(ruleMeta.labelKey)
                } else if (ev.rule === 'auto_disable_after_blocks') {
                  ruleLabel = t('Auto Disable After Temp Blocks')
                }
                const actionKey = RISK_EVENT_ACTION_LABEL[ev.action]
                return (
                  <TableRow key={ev.id}>
                    <TableCell
                      className='text-muted-foreground px-4 align-middle text-xs'
                      title={formatTimestampToDate(ev.timestamp)}
                    >
                      {formatTimestampRelative(ev.timestamp, 'seconds', locale)}
                    </TableCell>
                    <TableCell className='align-middle text-xs'>
                      <span className='font-medium'>
                        {ev.username || `UID ${ev.user_id}`}
                      </span>
                      {ev.token_id ? (
                        <span className='text-muted-foreground ml-1 font-mono'>
                          (#{ev.token_id})
                        </span>
                      ) : null}
                    </TableCell>
                    <TableCell className='align-middle text-xs'>
                      {ruleLabel}
                    </TableCell>
                    <TableCell className='align-middle'>
                      <Badge
                        variant={ev.auto ? 'secondary' : 'outline'}
                        className='text-xs'
                      >
                        {actionKey ? t(actionKey) : ev.action}
                      </Badge>
                    </TableCell>
                    <TableCell className='text-muted-foreground px-4 align-middle text-xs'>
                      {ev.detail}
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </StaticDataTable>
        )}
      </div>
    </div>
  )
}

function EntityStatusBadge(props: { isDisabled: boolean; isBlocked: boolean }) {
  const { t } = useTranslation()
  if (props.isDisabled) {
    return (
      <Badge variant='destructive' className='text-xs'>
        {t('Disabled')}
      </Badge>
    )
  }
  if (props.isBlocked) {
    return (
      <Badge
        variant='outline'
        className='border-amber-300 bg-amber-50 text-xs text-amber-700 dark:border-amber-500/30 dark:bg-amber-500/15 dark:text-amber-300'
      >
        {t('Temp Blocked')}
      </Badge>
    )
  }
  return (
    <Badge variant='secondary' className='text-xs'>
      {t('Enabled')}
    </Badge>
  )
}
