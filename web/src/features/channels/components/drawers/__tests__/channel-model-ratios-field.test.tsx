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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { describe, expect, it, vi } from 'vitest'

import { ChannelModelRatiosField } from '../channel-model-ratios-field'

describe('ChannelModelRatiosField', () => {
  it('uses one as the default and updates only the edited model', async () => {
    const i18n = createInstance()
    await i18n.init({ lng: 'en', resources: { en: { translation: {} } } })
    const onChange = vi.fn()
    const user = userEvent.setup()
    render(
      <I18nextProvider i18n={i18n}>
        <ChannelModelRatiosField
          models={['model-a', 'model-b']}
          value={{ 'model-a': 2 }}
          onChange={onChange}
        />
      </I18nextProvider>
    )

    expect(screen.getByLabelText('Model ratio for model-a')).toHaveValue(2)
    expect(screen.getByLabelText('Model ratio for model-b')).toHaveValue(1)
    const second = screen.getByLabelText('Model ratio for model-b')
    await user.type(second, '.5')
    expect(onChange).toHaveBeenLastCalledWith({
      'model-a': 2,
      'model-b': 1.5,
    })
  })
})
