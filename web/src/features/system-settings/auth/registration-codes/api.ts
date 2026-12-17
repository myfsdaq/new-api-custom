import { api } from '@/lib/api'

export interface RegistrationCode {
  id: number
  code: string
  status: number
  max_uses: number
  used_count: number
  expires_at: number
  created_by: number
  created_at: number
}

export interface RegistrationCodePage {
  page: number
  page_size: number
  total: number
  items: RegistrationCode[] | null
}

interface ApiResponse<T = unknown> {
  success: boolean
  message?: string
  data?: T
}

export async function getRegistrationCodes(params: {
  p: number
  page_size: number
  keyword?: string
  status?: number
}): Promise<ApiResponse<RegistrationCodePage>> {
  const res = await api.get('/api/registration_code/', { params })
  return res.data
}

export async function generateRegistrationCodes(payload: {
  count: number
  max_uses: number
  expires_in_days: number
}): Promise<ApiResponse<RegistrationCode[]>> {
  const res = await api.post('/api/registration_code/generate', payload)
  return res.data
}

export async function setRegistrationCodeStatus(
  id: number,
  enabled: boolean
): Promise<ApiResponse> {
  const action = enabled ? 'enable' : 'disable'
  const res = await api.post(`/api/registration_code/${id}/${action}`)
  return res.data
}

export async function deleteRegistrationCode(id: number): Promise<ApiResponse> {
  const res = await api.delete(`/api/registration_code/${id}`)
  return res.data
}
