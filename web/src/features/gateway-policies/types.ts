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
export type ScopedClientScope = 'group' | 'token' | 'channel'
export type ScopedClientMode = 'allow' | 'block'
export type ScopedClientAction = 'block' | 'fallback_group'
export type AgentBridgeFormat =
  | 'openai'
  | 'claude'
  | 'openai_responses'
  | 'gemini'

export interface ScopedClientRule {
  id: string
  name: string
  enabled: boolean
  scope_type: ScopedClientScope
  target: string
  mode: ScopedClientMode
  presets: string[]
  patterns: string
  action: ScopedClientAction
  fallback_group: string
  exempt_user_ids: string
}

export interface ScopedClientRestrictionConfig {
  enabled: boolean
  rules: ScopedClientRule[]
}

export interface RollingQuotaLimits {
  short_window_quota: number
  weekly_quota: number
  monthly_quota: number
}

export interface GroupRollingQuotaRule {
  group: string
  enabled: boolean
  short_window_quota: number
  weekly_quota: number
  monthly_quota: number
}

export interface RollingQuotaConfig {
  enabled: boolean
  short_window_hours: number
  exempt_user_ids: string
  global: RollingQuotaLimits
  group_rules: GroupRollingQuotaRule[]
}

export interface TokenLimitRule {
  rpm: number
  tpm: number
  max_concurrency: number
  daily_quota: number
}

export interface TokenLimitOverride {
  token_id: number
  note: string
  enabled: boolean
  rpm: number
  tpm: number
  max_concurrency: number
  daily_quota: number
}

export interface TokenLimitsConfig {
  enabled: boolean
  default: TokenLimitRule
  overrides: TokenLimitOverride[]
}

export interface ChannelCooldownConfig {
  enabled: boolean
  cooldown_status_codes: number[]
  immediate_on_429: boolean
  failure_threshold: number
  failure_window_seconds: number
  base_cooldown_seconds: number
  max_cooldown_seconds: number
  prevent_permanent_disable_on_429: boolean
  fallback_when_all_cooling: boolean
}

export interface AgentRewriteRule {
  id: string
  name: string
  enabled: boolean
  client_presets: string[]
  groups: string[]
  channel_ids: number[]
  models: string[]
  formats: AgentBridgeFormat[]
  remove_fields: string[]
  set_fields: Record<string, unknown>
  default_fields: Record<string, unknown>
  remove_headers: string[]
  set_headers: Record<string, string>
}

export interface AgentBridgeConfig {
  enabled: boolean
  strip_thinking_on_non_thinking_models: boolean
  strip_thinking_model_patterns: string[]
  ensure_anthropic_prompt_cache: boolean
  strip_anthropic_beta_headers: boolean
  blocked_beta_headers: string[]
  normalize_openai_responses_tools: boolean
  force_stream_include_usage: boolean
  rules: AgentRewriteRule[]
}

export interface GatewayPolicyConfig {
  scoped_client_restriction: ScopedClientRestrictionConfig
  rolling_quota: RollingQuotaConfig
  token_limits: TokenLimitsConfig
  channel_cooldown: ChannelCooldownConfig
  agent_bridge: AgentBridgeConfig
}

export interface GatewayPolicyConfigPayload {
  config: GatewayPolicyConfig
  can_edit: boolean
}

export interface ChannelCooldownSnapshot {
  channel_id: number
  channel_name: string
  status_code: number
  reason: string
  consecutive_failures: number
  trip_count: number
  tripped_at: number
  cooldown_until: number
  remaining_seconds: number
}

export interface GatewayLimitsRuntimeStats {
  tracked_rolling_users: number
  tracked_tokens: number
  active_token_in_flight: number
}

export interface GatewayPolicyStatusPayload {
  active_cooldowns: ChannelCooldownSnapshot[]
  limits_stats: GatewayLimitsRuntimeStats
}
