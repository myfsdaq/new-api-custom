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
export type RiskActionMode =
  | 'alert'
  | 'temp_block'
  | 'disable_token'
  | 'disable_user'

export type RiskCategory = 'probe' | 'distribution' | 'relay' | 'violation'

export type RiskLevel = 'high' | 'medium' | 'low'

export type RiskRuleKey =
  | 'models_probe'
  | 'model_sweep'
  | 'tiny_probe_ratio'
  | 'error_burst'
  | 'multi_ip'
  | 'multi_ua'
  | 'relay_proxy'
  | 'sustained_relay'
  | 'policy_violation_burst'
  | 'same_ip_multi_account'

export interface RiskTrigger {
  rule: RiskRuleKey
  category: RiskCategory
  weight: number
  action: RiskActionMode
  value: string
  threshold: string
  detail?: string
}

export interface RiskEntityStats {
  requests: number
  error_count: number
  error_rate_percent: number
  tiny_count: number
  tiny_ratio_percent: number
  avg_tokens: number
  models_probe_count: number
  distinct_models: number
  distinct_ips: number
  distinct_uas: number
  active_hours: number
  violations: number
  same_ip_max_users: number
  total_quota: number
}

export interface RiskUserItem {
  user_id: number
  username: string
  user_status: number
  user_role: number
  score: number
  level: RiskLevel
  categories: RiskCategory[]
  triggers: RiskTrigger[]
  stats: RiskEntityStats
  sample_ips: string[]
  sample_uas: string[]
  sample_models: string[]
  temp_blocked_until: number
  last_seen: number
}

export interface RiskTokenItem {
  token_id: number
  token_name: string
  token_status: number
  user_id: number
  username: string
  score: number
  level: RiskLevel
  categories: RiskCategory[]
  triggers: RiskTrigger[]
  stats: RiskEntityStats
  sample_ips: string[]
  sample_uas: string[]
  sample_models: string[]
  temp_blocked_until: number
  last_seen: number
}

export interface RiskIPClusterUser {
  user_id: number
  username: string
  requests: number
}

export interface RiskIPClusterItem {
  ip: string
  distinct_users: number
  total_requests: number
  users: RiskIPClusterUser[]
  last_seen: number
}

export interface RiskTempBlock {
  target_type: 'user' | 'token'
  target_id: number
  user_id: number
  username: string
  token_name?: string
  rule: string
  reason: string
  created_at: number
  expires_at: number
  auto: boolean
}

export interface RiskEvent {
  id: string
  timestamp: number
  target_type: 'user' | 'token' | 'ip'
  target_id: number
  user_id: number
  username: string
  token_id?: number
  token_name?: string
  ip?: string
  rule: string
  category: string
  action: string
  score: number
  auto: boolean
  detail: string
}

export interface RiskOverviewSummary {
  enabled: boolean
  window_minutes: number
  scan_hours: number
  high_risk_users: number
  medium_risk_users: number
  total_risk_users: number
  flagged_tokens: number
  active_temp_blocks: number
  same_ip_clusters: number
  probe_flagged_users: number
  dist_flagged_users: number
  relay_flagged_users: number
  violation_flagged_users: number
  scanned_logs: number
  truncated: boolean
}

export interface RiskOverviewResponse {
  summary: RiskOverviewSummary
  users: RiskUserItem[]
  tokens: RiskTokenItem[]
  ip_clusters: RiskIPClusterItem[]
  active_blocks: RiskTempBlock[]
  recent_events: RiskEvent[]
}

export interface RiskControlRulesConfig {
  models_probe: {
    enabled: boolean
    action: RiskActionMode
    weight: number
    min_count: number
  }
  model_sweep: {
    enabled: boolean
    action: RiskActionMode
    weight: number
    min_distinct_models: number
    max_avg_tokens: number
  }
  tiny_probe_ratio: {
    enabled: boolean
    action: RiskActionMode
    weight: number
    min_requests: number
    max_tokens_per_req: number
    min_ratio_percent: number
  }
  error_burst: {
    enabled: boolean
    action: RiskActionMode
    weight: number
    min_errors: number
    min_error_rate_percent: number
  }
  multi_ip: {
    enabled: boolean
    action: RiskActionMode
    weight: number
    min_distinct_ips: number
  }
  multi_ua: {
    enabled: boolean
    action: RiskActionMode
    weight: number
    min_distinct_uas: number
  }
  relay_proxy: {
    enabled: boolean
    action: RiskActionMode
    weight: number
    min_requests: number
    min_distinct_models: number
  }
  sustained_relay: {
    enabled: boolean
    action: RiskActionMode
    weight: number
    min_active_hours: number
    min_requests: number
    min_distinct_models: number
    min_distinct_ips: number
  }
  policy_violation_burst: {
    enabled: boolean
    action: RiskActionMode
    weight: number
    min_violations: number
  }
  same_ip_multi_account: {
    enabled: boolean
    action: Exclude<RiskActionMode, 'disable_token'>
    weight: number
    min_distinct_users: number
  }
}

export interface RiskControlConfig {
  enabled: boolean
  window_minutes: number
  scan_hours: number
  temp_block_minutes: number
  auto_disable_after_blocks: number
  exempt_user_ids: string
  relay_user_agents: string[]
  rules: RiskControlRulesConfig
}

export interface RiskControlConfigPayload {
  config: RiskControlConfig
  can_edit: boolean
}

export interface RiskOverviewQueryParams {
  hours: number
  category?: string
  level?: string
  search?: string
}

export type RiskDisposalAction =
  | 'temp_block_user'
  | 'unblock_user'
  | 'temp_block_token'
  | 'unblock_token'
  | 'disable_token'
  | 'disable_user'
  | 'enable_user'
  | 'whitelist_user'
  | 'dismiss'

export interface RiskActionPayload {
  action: RiskDisposalAction
  user_id?: number
  token_id?: number
  duration_minutes?: number
  reason?: string
}
