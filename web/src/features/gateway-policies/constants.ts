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
import type { AgentBridgeFormat } from './types'

export const GATEWAY_POLICY_QUERY_KEYS = {
  all: ['gateway-policy'] as const,
  config: () => ['gateway-policy', 'config'] as const,
  status: () => ['gateway-policy', 'status'] as const,
}

export const GATEWAY_CLIENT_PRESETS = [
  { id: 'claude-code', label: 'Claude Code' },
  { id: 'codex', label: 'Codex' },
  { id: 'gemini-cli', label: 'Gemini CLI' },
  { id: 'cursor', label: 'Cursor' },
  { id: 'cline', label: 'Cline' },
  { id: 'roo-code', label: 'Roo Code' },
  { id: 'windsurf', label: 'Windsurf' },
  { id: 'aider', label: 'Aider' },
  { id: 'opencode', label: 'OpenCode' },
  { id: 'sillytavern', label: 'SillyTavern' },
] as const

export const AGENT_BRIDGE_FORMATS: {
  id: AgentBridgeFormat
  label: string
}[] = [
  { id: 'claude', label: 'Claude (/v1/messages)' },
  { id: 'openai', label: 'OpenAI Chat (/v1/chat/completions)' },
  { id: 'openai_responses', label: 'OpenAI Responses (/v1/responses)' },
  { id: 'gemini', label: 'Gemini (/v1beta/models)' },
]
