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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

import { isValidPluginId } from '../feature-catalog'

type PluginIdInputProps = {
  onAdd: (pluginId: string) => void
}

export function PluginIdInput({ onAdd }: PluginIdInputProps) {
  const { t } = useTranslation()
  const [value, setValue] = useState('')
  const trimmed = value.trim()
  const isInvalid = trimmed !== '' && !isValidPluginId(trimmed)

  const handleAdd = () => {
    if (!trimmed || isInvalid) return
    onAdd(trimmed)
    setValue('')
  }

  return (
    <div className='flex flex-col gap-1'>
      <div className='flex items-center gap-2'>
        <Input
          value={value}
          placeholder={t('Add plugin by id, e.g. lawyer-wk')}
          aria-invalid={isInvalid}
          onChange={(e) => setValue(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              handleAdd()
            }
          }}
        />
        <Button
          type='button'
          variant='outline'
          disabled={!trimmed || isInvalid}
          onClick={handleAdd}
        >
          {t('Add')}
        </Button>
      </div>
      {isInvalid ? (
        <span className='text-destructive text-xs'>
          {t(
            'Plugin id must be lowercase letters, digits and hyphens, dot-separated, 2-64 characters'
          )}
        </span>
      ) : null}
    </div>
  )
}
