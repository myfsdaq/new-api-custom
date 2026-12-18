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
*/
import { useTranslation } from 'react-i18next'

import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

interface ChannelModelRatiosFieldProps {
  models: string[]
  value?: Record<string, number>
  onChange: (value: Record<string, number>) => void
}

export function ChannelModelRatiosField(props: ChannelModelRatiosFieldProps) {
  const { t } = useTranslation()
  if (props.models.length === 0) return null
  const ratios = props.value ?? {}
  return (
    <div className='space-y-3 rounded-md border p-3'>
      <div className='space-y-1'>
        <Label>{t('Model-specific billing ratios')}</Label>
        <p className='text-muted-foreground text-sm'>
          {t(
            'Set a separate billing multiplier for each fetched model. 1 keeps the global price.'
          )}
        </p>
      </div>
      <div className='grid gap-3 md:grid-cols-2'>
        {props.models.map((model) => (
          <div key={model} className='space-y-1.5'>
            <Label className='font-mono text-xs break-all'>{model}</Label>
            <Input
              aria-label={t('Model ratio for {{model}}', { model })}
              type='number'
              min={0.000001}
              max={1000}
              step='any'
              value={ratios[model] ?? 1}
              onChange={(event) => {
                const parsed = Number.parseFloat(event.target.value)
                props.onChange({
                  ...ratios,
                  [model]: Number.isFinite(parsed) && parsed > 0 ? parsed : 1,
                })
              }}
            />
          </div>
        ))}
      </div>
    </div>
  )
}
