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
import type {
  RiskActionMode,
  RiskCategory,
  RiskLevel,
  RiskRuleKey,
} from './types'

export const RISK_QUERY_KEYS = {
  all: ['risk-control'] as const,
  overview: (params: {
    hours: number
    category: string
    level: string
    search: string
  }) => ['risk-control', 'overview', params] as const,
  config: () => ['risk-control', 'config'] as const,
}

export const RISK_SCAN_HOUR_OPTIONS = [
  { value: '1', labelKey: 'Last 1 hour' },
  { value: '6', labelKey: 'Last 6 hours' },
  { value: '24', labelKey: 'Last 24 hours' },
  { value: '72', labelKey: 'Last 3 days' },
  { value: '168', labelKey: 'Last 7 days' },
] as const

export const RISK_CATEGORY_META: Record<
  RiskCategory,
  { labelKey: string; badgeClassName: string }
> = {
  probe: {
    labelKey: 'Liveness Probe',
    badgeClassName:
      'bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-500/15 dark:text-amber-300 dark:border-amber-500/30',
  },
  distribution: {
    labelKey: 'Key Distribution',
    badgeClassName:
      'bg-purple-50 text-purple-700 border-purple-200 dark:bg-purple-500/15 dark:text-purple-300 dark:border-purple-500/30',
  },
  relay: {
    labelKey: 'Relay Reselling',
    badgeClassName:
      'bg-sky-50 text-sky-700 border-sky-200 dark:bg-sky-500/15 dark:text-sky-300 dark:border-sky-500/30',
  },
  violation: {
    labelKey: 'Policy Abuse',
    badgeClassName:
      'bg-rose-50 text-rose-700 border-rose-200 dark:bg-rose-500/15 dark:text-rose-300 dark:border-rose-500/30',
  },
}

export const RISK_LEVEL_META: Record<
  RiskLevel,
  { labelKey: string; badgeClassName: string }
> = {
  high: {
    labelKey: 'High Risk',
    badgeClassName:
      'bg-destructive/15 text-destructive border-destructive/30 font-semibold',
  },
  medium: {
    labelKey: 'Medium Risk',
    badgeClassName:
      'bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-500/15 dark:text-amber-300 dark:border-amber-500/30',
  },
  low: {
    labelKey: 'Low Risk',
    badgeClassName: 'bg-muted text-muted-foreground border-border',
  },
}

export const RISK_ACTION_MODE_META: Record<
  RiskActionMode,
  { labelKey: string }
> = {
  alert: { labelKey: 'Alert Only' },
  temp_block: { labelKey: 'Auto Temp Block' },
  disable_token: { labelKey: 'Auto Disable Token' },
  disable_user: { labelKey: 'Auto Disable User' },
}

export const RISK_RULE_META: Record<
  RiskRuleKey,
  { labelKey: string; descKey: string; category: RiskCategory }
> = {
  models_probe: {
    labelKey: 'High-Frequency /v1/models Probing',
    descKey:
      'Flags accounts repeatedly polling model listing endpoints within the live window.',
    category: 'probe',
  },
  model_sweep: {
    labelKey: 'Multi-Model Liveness Sweep',
    descKey:
      'Flags rapid calls across many distinct models with low average token usage.',
    category: 'probe',
  },
  tiny_probe_ratio: {
    labelKey: 'Tiny-Token Probe Ratio',
    descKey:
      'Flags traffic dominated by ultra-short probe requests below the token threshold.',
    category: 'probe',
  },
  error_burst: {
    labelKey: 'High Error Rate Probing',
    descKey:
      'Flags bursts of failed requests that indicate model brute-forcing or automated checks.',
    category: 'probe',
  },
  multi_ip: {
    labelKey: 'Multi-IP Shared Account or Token',
    descKey:
      'Alerts whenever a single token or user is accessed from multiple IP addresses; User-Agent is not required.',
    category: 'distribution',
  },
  multi_ua: {
    labelKey: 'Multi-Client Fingerprint Spread',
    descKey:
      'Flags a single token or user presenting many distinct User-Agent fingerprints.',
    category: 'distribution',
  },
  relay_proxy: {
    labelKey: 'Upstream Relay Proxy Signature',
    descKey:
      'Flags known gateway or script User-Agents combined with high request volume and model diversity.',
    category: 'relay',
  },
  sustained_relay: {
    labelKey: 'Sustained Multi-Model Multi-IP Traffic',
    descKey:
      'Flags continuous high-volume multi-model usage from multiple IPs; no User-Agent signature is required.',
    category: 'relay',
  },
  policy_violation_burst: {
    labelKey: 'Repeated Policy & Moderation Blocks',
    descKey:
      'Flags repeated content-moderation or client-restriction rejections.',
    category: 'violation',
  },
  same_ip_multi_account: {
    labelKey: 'Same-IP Multi-Account Cluster',
    descKey:
      'Flags multiple distinct user accounts calling the API from the same client IP.',
    category: 'violation',
  },
}

export const RISK_EVENT_ACTION_LABEL: Record<string, string> = {
  alert: 'Alert Only',
  temp_block: 'Auto Temp Block',
  disable_token: 'Auto Disable Token',
  disable_user: 'Auto Disable User',
  temp_block_user: 'Temporary Block User',
  unblock_user: 'Unblock User',
  temp_block_token: 'Temporary Block Token',
  unblock_token: 'Unblock Token',
  enable_user: 'Enable User',
  whitelist_user: 'Add to Whitelist',
}
