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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { RefreshCw, Search } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { handleServerError } from '@/lib/handle-server-error'
import { cn } from '@/lib/utils'

import {
  executeRiskAction,
  getRiskConfig,
  getRiskOverview,
  updateRiskConfig,
} from './api'
import {
  RiskBlocksAndEventsPanel,
  RiskIPClustersTable,
  RiskTokensTable,
  RiskUsersTable,
} from './components/risk-entities-tables'
import {
  RiskEvidenceDialog,
  type RiskEvidenceTarget,
} from './components/risk-evidence-dialog'
import { RiskRulesPanel } from './components/risk-rules-panel'
import { RiskSummaryCards } from './components/risk-summary-cards'
import {
  RISK_CATEGORY_META,
  RISK_LEVEL_META,
  RISK_QUERY_KEYS,
  RISK_SCAN_HOUR_OPTIONS,
} from './constants'
import type {
  RiskActionPayload,
  RiskControlConfig,
  RiskDisposalAction,
  RiskTempBlock,
  RiskTokenItem,
  RiskUserItem,
} from './types'

interface PendingConfirmAction {
  action: RiskDisposalAction
  userId?: number
  tokenId?: number
  targetLabel: string
  destructive?: boolean
  supportsDuration?: boolean
}

function getConfirmCopy(
  t: (key: string, params?: Record<string, unknown>) => string,
  pending: PendingConfirmAction
): { title: string; desc: string; confirmText: string } {
  switch (pending.action) {
    case 'temp_block_user':
      return {
        title: t('Temporary Block User'),
        desc: t(
          'Temporarily block all API requests for {{target}} until the block expires or is removed.',
          { target: pending.targetLabel }
        ),
        confirmText: t('Block Now'),
      }
    case 'temp_block_token':
      return {
        title: t('Temporary Block Token'),
        desc: t(
          'Temporarily block API requests using token {{target}} until the block expires or is removed.',
          { target: pending.targetLabel }
        ),
        confirmText: t('Block Now'),
      }
    case 'disable_user':
      return {
        title: t('Disable User'),
        desc: t(
          'Disable account {{target}} immediately and invalidate cached API tokens?',
          { target: pending.targetLabel }
        ),
        confirmText: t('Disable User'),
      }
    case 'enable_user':
      return {
        title: t('Enable User'),
        desc: t('Re-enable account {{target}}?', {
          target: pending.targetLabel,
        }),
        confirmText: t('Enable User'),
      }
    case 'disable_token':
      return {
        title: t('Disable Token'),
        desc: t(
          'Disable API token {{target}} immediately so it can no longer authenticate?',
          { target: pending.targetLabel }
        ),
        confirmText: t('Disable Token'),
      }
    case 'whitelist_user':
      return {
        title: t('Add to Whitelist'),
        desc: t(
          'Add {{target}} to the risk control exemption whitelist and clear current alerts?',
          { target: pending.targetLabel }
        ),
        confirmText: t('Add to Whitelist'),
      }
    default:
      return {
        title: t('Confirm Action'),
        desc: t('Apply risk control action to {{target}}?', {
          target: pending.targetLabel,
        }),
        confirmText: t('Continue'),
      }
  }
}

export function RiskControl() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const [activeTab, setActiveTab] = useState<string>('users')
  const [hours, setHours] = useState<number>(24)
  const [categoryFilter, setCategoryFilter] = useState<string>('all')
  const [levelFilter, setLevelFilter] = useState<string>('all')
  const [searchInput, setSearchInput] = useState<string>('')
  const [evidenceTarget, setEvidenceTarget] =
    useState<RiskEvidenceTarget | null>(null)
  const [pendingConfirm, setPendingConfirm] =
    useState<PendingConfirmAction | null>(null)
  const [blockDurationMinutes, setBlockDurationMinutes] = useState<number>(30)
  const [actionReason, setActionReason] = useState<string>('')

  const queryParams = useMemo(
    () => ({
      hours,
      category: categoryFilter === 'all' ? '' : categoryFilter,
      level: levelFilter === 'all' ? '' : levelFilter,
      search: searchInput.trim(),
    }),
    [hours, categoryFilter, levelFilter, searchInput]
  )

  const overviewQuery = useQuery({
    queryKey: RISK_QUERY_KEYS.overview(queryParams),
    queryFn: () => getRiskOverview(queryParams),
  })

  const configQuery = useQuery({
    queryKey: RISK_QUERY_KEYS.config(),
    queryFn: getRiskConfig,
  })

  const actionMutation = useMutation({
    mutationFn: (payload: RiskActionPayload) => executeRiskAction(payload),
    onSuccess: () => {
      toast.success(t('Risk control action applied'))
      setPendingConfirm(null)
      setEvidenceTarget(null)
      setActionReason('')
      void queryClient.invalidateQueries({ queryKey: RISK_QUERY_KEYS.all })
    },
    onError: (err) => {
      handleServerError(err, t('Failed to apply risk control action'))
    },
  })

  const saveConfigMutation = useMutation({
    mutationFn: (next: RiskControlConfig) => updateRiskConfig(next),
    onSuccess: () => {
      toast.success(t('Risk control rules saved'))
      void queryClient.invalidateQueries({ queryKey: RISK_QUERY_KEYS.all })
    },
    onError: (err) => {
      handleServerError(err, t('Failed to save risk control rules'))
    },
  })

  const hourItems = useMemo(
    () =>
      RISK_SCAN_HOUR_OPTIONS.map((opt) => ({
        value: opt.value,
        label: t(opt.labelKey),
      })),
    [t]
  )

  const categoryItems = useMemo(
    () => [
      { value: 'all', label: t('All Categories') },
      { value: 'probe', label: t(RISK_CATEGORY_META.probe.labelKey) },
      {
        value: 'distribution',
        label: t(RISK_CATEGORY_META.distribution.labelKey),
      },
      { value: 'relay', label: t(RISK_CATEGORY_META.relay.labelKey) },
      { value: 'violation', label: t(RISK_CATEGORY_META.violation.labelKey) },
    ],
    [t]
  )

  const levelItems = useMemo(
    () => [
      { value: 'all', label: t('All Risk Levels') },
      { value: 'high', label: t(RISK_LEVEL_META.high.labelKey) },
      { value: 'medium', label: t(RISK_LEVEL_META.medium.labelKey) },
      { value: 'low', label: t(RISK_LEVEL_META.low.labelKey) },
    ],
    [t]
  )

  const openConfirm = (next: PendingConfirmAction) => {
    setBlockDurationMinutes(configQuery.data?.config.temp_block_minutes ?? 30)
    setActionReason('')
    setPendingConfirm(next)
  }

  const runDirectAction = (payload: RiskActionPayload) => {
    actionMutation.mutate(payload)
  }

  const handleConfirmAction = () => {
    if (!pendingConfirm) return
    actionMutation.mutate({
      action: pendingConfirm.action,
      user_id: pendingConfirm.userId,
      token_id: pendingConfirm.tokenId,
      duration_minutes: pendingConfirm.supportsDuration
        ? blockDurationMinutes
        : undefined,
      reason: actionReason.trim() || undefined,
    })
  }

  const handleUserTempBlock = (user: RiskUserItem) =>
    openConfirm({
      action: 'temp_block_user',
      userId: user.user_id,
      targetLabel: user.username || `UID ${user.user_id}`,
      destructive: true,
      supportsDuration: true,
    })

  const handleUserUnblock = (user: RiskUserItem) =>
    runDirectAction({ action: 'unblock_user', user_id: user.user_id })

  const handleToggleUserStatus = (user: RiskUserItem) =>
    openConfirm({
      action: user.user_status === 2 ? 'enable_user' : 'disable_user',
      userId: user.user_id,
      targetLabel: user.username || `UID ${user.user_id}`,
      destructive: user.user_status !== 2,
    })

  const handleTokenTempBlock = (token: RiskTokenItem) =>
    openConfirm({
      action: 'temp_block_token',
      tokenId: token.token_id,
      userId: token.user_id,
      targetLabel: token.token_name || `#${token.token_id}`,
      destructive: true,
      supportsDuration: true,
    })

  const handleTokenUnblock = (token: RiskTokenItem) =>
    runDirectAction({ action: 'unblock_token', token_id: token.token_id })

  const handleDisableToken = (token: RiskTokenItem) =>
    openConfirm({
      action: 'disable_token',
      tokenId: token.token_id,
      userId: token.user_id,
      targetLabel: token.token_name || `#${token.token_id}`,
      destructive: true,
    })

  const handleUnblockRow = (block: RiskTempBlock) => {
    if (block.target_type === 'token') {
      runDirectAction({ action: 'unblock_token', token_id: block.target_id })
    } else {
      runDirectAction({ action: 'unblock_user', user_id: block.target_id })
    }
  }

  const handleEvidenceAction = (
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
  ) => {
    if (action === 'unblock_user') {
      runDirectAction({ action, user_id: target.item.user_id })
      return
    }
    if (action === 'unblock_token' && target.kind === 'token') {
      runDirectAction({ action, token_id: target.item.token_id })
      return
    }
    openConfirm({
      action,
      userId: target.item.user_id,
      tokenId: target.kind === 'token' ? target.item.token_id : undefined,
      targetLabel:
        target.kind === 'token'
          ? target.item.token_name || `#${target.item.token_id}`
          : target.item.username || `UID ${target.item.user_id}`,
      destructive:
        action === 'disable_user' ||
        action === 'disable_token' ||
        action === 'temp_block_user' ||
        action === 'temp_block_token',
      supportsDuration:
        action === 'temp_block_user' || action === 'temp_block_token',
    })
  }

  const overview = overviewQuery.data
  const canEditConfig = configQuery.data?.can_edit ?? false
  const confirmCopy = pendingConfirm ? getConfirmCopy(t, pendingConfirm) : null

  let rulesContent: React.ReactNode
  if (configQuery.isLoading) {
    rulesContent = <LoadingState />
  } else if (configQuery.data) {
    rulesContent = (
      <RiskRulesPanel
        config={configQuery.data.config}
        canEdit={canEditConfig}
        isSaving={saveConfigMutation.isPending}
        onSave={(next) => saveConfigMutation.mutate(next)}
      />
    )
  } else {
    rulesContent = (
      <ErrorState
        title={t('Failed to load risk control rules')}
        onRetry={() => void configQuery.refetch()}
      />
    )
  }

  let mainContent: React.ReactNode
  if (overviewQuery.isLoading) {
    mainContent = (
      <LoadingState message={t('Scanning traffic and risk signals...')} />
    )
  } else if (overviewQuery.isError || !overview) {
    mainContent = (
      <ErrorState
        title={t('Failed to load risk control overview')}
        onRetry={() => void overviewQuery.refetch()}
      />
    )
  } else {
    mainContent = (
      <>
        <RiskSummaryCards summary={overview.summary} />

        <Tabs value={activeTab} onValueChange={setActiveTab}>
          <TabsList className='flex h-auto w-full flex-wrap justify-start gap-1 sm:w-fit'>
            <TabsTrigger value='users' className='px-3 py-1.5'>
              {t('Risk Users')} ({overview.users.length})
            </TabsTrigger>
            <TabsTrigger value='tokens' className='px-3 py-1.5'>
              {t('Risk Tokens')} ({overview.tokens.length})
            </TabsTrigger>
            <TabsTrigger value='clusters' className='px-3 py-1.5'>
              {t('Same-IP Clusters')} ({overview.ip_clusters.length})
            </TabsTrigger>
            <TabsTrigger value='events' className='px-3 py-1.5'>
              {t('Blocks & Events')} ({overview.active_blocks.length})
            </TabsTrigger>
            <TabsTrigger value='rules' className='px-3 py-1.5'>
              {t('Rules & Whitelist')}
            </TabsTrigger>
          </TabsList>

          {activeTab === 'users' || activeTab === 'tokens' ? (
            <div className='flex flex-wrap items-center gap-2 pt-2'>
              <div className='relative min-w-[200px] flex-1 sm:max-w-xs'>
                <Search
                  className='text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2'
                  aria-hidden='true'
                />
                <Input
                  value={searchInput}
                  onChange={(e) => setSearchInput(e.target.value)}
                  placeholder={t('Search username, UID, IP, or UA')}
                  className='h-8 pl-8 text-xs'
                />
              </div>
              <Select
                items={categoryItems}
                value={categoryFilter}
                onValueChange={(v) => {
                  if (v) setCategoryFilter(v)
                }}
              >
                <SelectTrigger
                  aria-label={t('Filter by abuse category')}
                  className='h-8 w-[160px] text-xs'
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    {categoryItems.map((item) => (
                      <SelectItem key={item.value} value={item.value}>
                        {item.label}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
              <Select
                items={levelItems}
                value={levelFilter}
                onValueChange={(v) => {
                  if (v) setLevelFilter(v)
                }}
              >
                <SelectTrigger
                  aria-label={t('Filter by risk level')}
                  className='h-8 w-[150px] text-xs'
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    {levelItems.map((item) => (
                      <SelectItem key={item.value} value={item.value}>
                        {item.label}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </div>
          ) : null}

          <TabsContent value='users' className='pt-2'>
            <RiskUsersTable
              users={overview.users}
              onInspect={(user) =>
                setEvidenceTarget({ kind: 'user', item: user })
              }
              onTempBlock={handleUserTempBlock}
              onUnblock={handleUserUnblock}
              onToggleUserStatus={handleToggleUserStatus}
              onDismiss={(user) =>
                runDirectAction({
                  action: 'dismiss',
                  user_id: user.user_id,
                })
              }
            />
          </TabsContent>

          <TabsContent value='tokens' className='pt-2'>
            <RiskTokensTable
              tokens={overview.tokens}
              onInspect={(token) =>
                setEvidenceTarget({ kind: 'token', item: token })
              }
              onTempBlock={handleTokenTempBlock}
              onUnblock={handleTokenUnblock}
              onDisableToken={handleDisableToken}
              onDismiss={(token) =>
                runDirectAction({
                  action: 'dismiss',
                  token_id: token.token_id,
                })
              }
            />
          </TabsContent>

          <TabsContent value='clusters' className='pt-2'>
            <RiskIPClustersTable clusters={overview.ip_clusters} />
          </TabsContent>

          <TabsContent value='events' className='pt-2'>
            <RiskBlocksAndEventsPanel
              blocks={overview.active_blocks}
              events={overview.recent_events}
              onUnblock={handleUnblockRow}
            />
          </TabsContent>

          <TabsContent value='rules' className='pt-2'>
            {rulesContent}
          </TabsContent>
        </Tabs>
      </>
    )
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        <div className='flex flex-wrap items-center justify-between gap-3'>
          <span className='inline-flex min-w-0 items-center gap-2'>
            <span className='truncate'>{t('Risk Control')}</span>
            {overview ? (
              <Badge
                variant={overview.summary.enabled ? 'secondary' : 'outline'}
                className='shrink-0 text-xs'
              >
                {overview.summary.enabled ? t('Monitoring') : t('Paused')}
              </Badge>
            ) : null}
          </span>

          <div className='flex flex-wrap items-center gap-2'>
            <Select
              items={hourItems}
              value={String(hours)}
              onValueChange={(value) => {
                if (value) {
                  setHours(Number.parseInt(value, 10))
                }
              }}
            >
              <SelectTrigger
                aria-label={t('Scan time range')}
                className='h-8 w-[150px] text-xs'
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  {hourItems.map((item) => (
                    <SelectItem key={item.value} value={item.value}>
                      {item.label}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
            <Button
              variant='outline'
              size='sm'
              disabled={overviewQuery.isFetching}
              onClick={() => {
                void overviewQuery.refetch()
                void configQuery.refetch()
              }}
            >
              <RefreshCw
                className={cn(
                  'mr-1.5 size-3.5',
                  overviewQuery.isFetching && 'animate-spin'
                )}
                aria-hidden='true'
              />
              {t('Refresh')}
            </Button>
          </div>
        </div>
      </SectionPageLayout.Title>

      <SectionPageLayout.Content>
        <div className='space-y-4'>{mainContent}</div>

        <RiskEvidenceDialog
          target={evidenceTarget}
          open={evidenceTarget != null}
          onOpenChange={(open) => {
            if (!open) setEvidenceTarget(null)
          }}
          onRequestAction={handleEvidenceAction}
          canEditConfig={canEditConfig}
        />

        {pendingConfirm && confirmCopy ? (
          <ConfirmDialog
            open
            onOpenChange={(open) => {
              if (!open) setPendingConfirm(null)
            }}
            title={confirmCopy.title}
            desc={confirmCopy.desc}
            confirmText={confirmCopy.confirmText}
            destructive={pendingConfirm.destructive}
            isLoading={actionMutation.isPending}
            handleConfirm={handleConfirmAction}
          >
            <div className='space-y-3 py-1'>
              {pendingConfirm.supportsDuration ? (
                <div className='space-y-1.5'>
                  <Label htmlFor='risk-action-duration'>
                    {t('Block Duration (minutes)')}
                  </Label>
                  <Input
                    id='risk-action-duration'
                    type='number'
                    min={1}
                    max={10080}
                    value={blockDurationMinutes}
                    onChange={(e) => {
                      const v = Number.parseInt(e.target.value, 10)
                      if (!Number.isNaN(v)) setBlockDurationMinutes(v)
                    }}
                  />
                </div>
              ) : null}
              <div className='space-y-1.5'>
                <Label htmlFor='risk-action-reason'>
                  {t('Reason (optional)')}
                </Label>
                <Input
                  id='risk-action-reason'
                  value={actionReason}
                  onChange={(e) => setActionReason(e.target.value)}
                  placeholder={t('e.g. Confirmed key reselling or probing')}
                />
              </div>
            </div>
          </ConfirmDialog>
        ) : null}
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
