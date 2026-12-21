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
import {
  Activity,
  Clock,
  Code2,
  RefreshCw,
  Save,
  ShieldCheck,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { IconBadge } from '@/components/ui/icon-badge'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { cn } from '@/lib/utils'

import {
  getGatewayPolicyConfig,
  getGatewayPolicyStatus,
  resetGatewayChannelCooldown,
  updateGatewayPolicyConfig,
} from './api'
import { AgentBridgeTab } from './components/agent-bridge-tab'
import { CooldownTab } from './components/cooldown-tab'
import { LimitsTab } from './components/limits-tab'
import { ScopedClientTab } from './components/scoped-client-tab'
import { GATEWAY_POLICY_QUERY_KEYS } from './constants'
import type { GatewayPolicyConfig } from './types'

export function GatewayPolicies() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()

  const [activeTab, setActiveTab] = useState<string>('client-scope')
  const [draft, setDraft] = useState<GatewayPolicyConfig | null>(null)

  const configQuery = useQuery({
    queryKey: GATEWAY_POLICY_QUERY_KEYS.config(),
    queryFn: getGatewayPolicyConfig,
  })

  const statusQuery = useQuery({
    queryKey: GATEWAY_POLICY_QUERY_KEYS.status(),
    queryFn: getGatewayPolicyStatus,
  })

  useEffect(() => {
    if (configQuery.data?.config) {
      setDraft(configQuery.data.config)
    }
  }, [configQuery.data?.config])

  const saveMutation = useMutation({
    mutationFn: (next: GatewayPolicyConfig) => updateGatewayPolicyConfig(next),
    onSuccess: (saved) => {
      setDraft(saved)
      toast.success(t('Gateway policies saved'))
      void queryClient.invalidateQueries({
        queryKey: GATEWAY_POLICY_QUERY_KEYS.all,
      })
    },
    onError: (err) => {
      handleServerError(err, t('Failed to save gateway policies'))
    },
  })

  const resetCooldownMutation = useMutation({
    mutationFn: (channelId: number) => resetGatewayChannelCooldown(channelId),
    onSuccess: () => {
      toast.success(t('Channel cooldown cleared'))
      void queryClient.invalidateQueries({
        queryKey: GATEWAY_POLICY_QUERY_KEYS.status(),
      })
    },
    onError: (err) => {
      handleServerError(err, t('Failed to clear channel cooldown'))
    },
  })

  const canEdit = configQuery.data?.can_edit ?? false
  const disabled = !canEdit || saveMutation.isPending
  const activeCooldowns = statusQuery.data?.active_cooldowns ?? []
  const limitsStats = statusQuery.data?.limits_stats

  let contentNode: React.ReactNode
  if (configQuery.isLoading) {
    contentNode = <LoadingState message={t('Loading gateway policies...')} />
  } else if (configQuery.isError || !draft) {
    contentNode = (
      <ErrorState
        title={t('Failed to load gateway policies')}
        onRetry={() => void configQuery.refetch()}
      />
    )
  } else {
    contentNode = (
      <>
        <div className='grid gap-3 sm:grid-cols-2 lg:grid-cols-4'>
          <Card className='py-4'>
            <CardContent className='flex items-start justify-between gap-3 px-4'>
              <div className='min-w-0 space-y-1'>
                <p className='text-muted-foreground text-xs font-medium'>
                  {t('Scoped Client Rules')}
                </p>
                <p className='text-2xl font-semibold tracking-tight'>
                  {formatNumber(
                    draft.scoped_client_restriction.rules.length,
                    locale
                  )}
                </p>
                <p className='text-muted-foreground text-xs'>
                  {draft.scoped_client_restriction.enabled
                    ? t('Enabled')
                    : t('Disabled')}
                </p>
              </div>
              <IconBadge tone='chart-1'>
                <ShieldCheck className='size-4' aria-hidden='true' />
              </IconBadge>
            </CardContent>
          </Card>

          <Card className='py-4'>
            <CardContent className='flex items-start justify-between gap-3 px-4'>
              <div className='min-w-0 space-y-1'>
                <p className='text-muted-foreground text-xs font-medium'>
                  {t('Active Cooldowns')}
                </p>
                <p className='text-2xl font-semibold tracking-tight'>
                  {formatNumber(activeCooldowns.length, locale)}
                </p>
                <p className='text-muted-foreground text-xs'>
                  {draft.channel_cooldown.enabled
                    ? t('429 Auto-Recovery On')
                    : t('Disabled')}
                </p>
              </div>
              <IconBadge
                tone={activeCooldowns.length > 0 ? 'destructive' : 'success'}
              >
                <Activity className='size-4' aria-hidden='true' />
              </IconBadge>
            </CardContent>
          </Card>

          <Card className='py-4'>
            <CardContent className='flex items-start justify-between gap-3 px-4'>
              <div className='min-w-0 space-y-1'>
                <p className='text-muted-foreground text-xs font-medium'>
                  {t('Rolling & Token Limiters')}
                </p>
                <p className='text-2xl font-semibold tracking-tight'>
                  {formatNumber(
                    limitsStats?.active_token_in_flight ?? 0,
                    locale
                  )}
                </p>
                <p className='text-muted-foreground text-xs'>
                  {t('In-flight · {{users}} users / {{tokens}} tokens', {
                    users: formatNumber(
                      limitsStats?.tracked_rolling_users ?? 0,
                      locale
                    ),
                    tokens: formatNumber(
                      limitsStats?.tracked_tokens ?? 0,
                      locale
                    ),
                  })}
                </p>
              </div>
              <IconBadge tone='warning'>
                <Clock className='size-4' aria-hidden='true' />
              </IconBadge>
            </CardContent>
          </Card>

          <Card className='py-4'>
            <CardContent className='flex items-start justify-between gap-3 px-4'>
              <div className='min-w-0 space-y-1'>
                <p className='text-muted-foreground text-xs font-medium'>
                  {t('Agent Bridge Rules')}
                </p>
                <p className='text-2xl font-semibold tracking-tight'>
                  {formatNumber(draft.agent_bridge.rules.length, locale)}
                </p>
                <p className='text-muted-foreground text-xs'>
                  {draft.agent_bridge.enabled ? t('Enabled') : t('Disabled')}
                </p>
              </div>
              <IconBadge tone='chart-4'>
                <Code2 className='size-4' aria-hidden='true' />
              </IconBadge>
            </CardContent>
          </Card>
        </div>

        <Tabs value={activeTab} onValueChange={setActiveTab}>
          <TabsList className='flex h-auto w-full flex-wrap justify-start gap-1 sm:w-fit'>
            <TabsTrigger value='client-scope' className='px-3 py-1.5'>
              {t('Client & Fallback')} (
              {draft.scoped_client_restriction.rules.length})
            </TabsTrigger>
            <TabsTrigger value='limits' className='px-3 py-1.5'>
              {t('Rolling & Token Limits')}
            </TabsTrigger>
            <TabsTrigger value='cooldown' className='px-3 py-1.5'>
              {t('Channel Cooldown')} ({activeCooldowns.length})
            </TabsTrigger>
            <TabsTrigger value='agent-bridge' className='px-3 py-1.5'>
              {t('Coding Agent Bridge')} ({draft.agent_bridge.rules.length})
            </TabsTrigger>
          </TabsList>

          <TabsContent value='client-scope' className='pt-2'>
            <ScopedClientTab
              value={draft.scoped_client_restriction}
              disabled={disabled}
              onChange={(scoped_client_restriction) =>
                setDraft((prev) =>
                  prev ? { ...prev, scoped_client_restriction } : prev
                )
              }
            />
          </TabsContent>

          <TabsContent value='limits' className='pt-2'>
            <LimitsTab
              rollingQuota={draft.rolling_quota}
              tokenLimits={draft.token_limits}
              disabled={disabled}
              onRollingQuotaChange={(rolling_quota) =>
                setDraft((prev) => (prev ? { ...prev, rolling_quota } : prev))
              }
              onTokenLimitsChange={(token_limits) =>
                setDraft((prev) => (prev ? { ...prev, token_limits } : prev))
              }
            />
          </TabsContent>

          <TabsContent value='cooldown' className='pt-2'>
            <CooldownTab
              value={draft.channel_cooldown}
              activeCooldowns={activeCooldowns}
              disabled={disabled}
              isResetting={resetCooldownMutation.isPending}
              onChange={(channel_cooldown) =>
                setDraft((prev) =>
                  prev ? { ...prev, channel_cooldown } : prev
                )
              }
              onResetChannel={(channelId) =>
                resetCooldownMutation.mutate(channelId)
              }
            />
          </TabsContent>

          <TabsContent value='agent-bridge' className='pt-2'>
            <AgentBridgeTab
              value={draft.agent_bridge}
              disabled={disabled}
              onChange={(agent_bridge) =>
                setDraft((prev) => (prev ? { ...prev, agent_bridge } : prev))
              }
            />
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
            <span className='truncate'>{t('Gateway Policies')}</span>
            {!canEdit && configQuery.data ? (
              <Badge variant='outline' className='shrink-0 text-xs'>
                {t('Read-only (Root required)')}
              </Badge>
            ) : null}
          </span>

          <div className='flex flex-wrap items-center gap-2'>
            <Button
              variant='outline'
              size='sm'
              disabled={configQuery.isFetching || statusQuery.isFetching}
              onClick={() => {
                void configQuery.refetch()
                void statusQuery.refetch()
              }}
            >
              <RefreshCw
                className={cn(
                  'mr-1.5 size-3.5',
                  (configQuery.isFetching || statusQuery.isFetching) &&
                    'animate-spin'
                )}
                aria-hidden='true'
              />
              {t('Refresh')}
            </Button>
            <Button
              size='sm'
              disabled={disabled || !draft}
              onClick={() => {
                if (draft) saveMutation.mutate(draft)
              }}
            >
              <Save className='mr-1.5 size-4' aria-hidden='true' />
              {saveMutation.isPending ? t('Saving...') : t('Save Policies')}
            </Button>
          </div>
        </div>
      </SectionPageLayout.Title>

      <SectionPageLayout.Content>
        <div className='space-y-4'>{contentNode}</div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
