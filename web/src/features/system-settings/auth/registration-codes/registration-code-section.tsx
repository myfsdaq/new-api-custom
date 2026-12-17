import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { CopyButton } from '@/components/copy-button'
import {
  StaticDataTable,
  type StaticDataTableColumn,
} from '@/components/data-table'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { formatTimestampToDate } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import { SettingsSection } from '../../components/settings-section'
import {
  deleteRegistrationCode,
  generateRegistrationCodes,
  getRegistrationCodes,
  setRegistrationCodeStatus,
  type RegistrationCode,
} from './api'

const PAGE_SIZE = 10

export function RegistrationCodeSection() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [page, setPage] = useState(1)
  const [count, setCount] = useState('1')
  const [maxUses, setMaxUses] = useState('1')
  const [expiresInDays, setExpiresInDays] = useState('0')
  const [generatedCodes, setGeneratedCodes] = useState<RegistrationCode[]>([])
  const [deleteTarget, setDeleteTarget] = useState<RegistrationCode | null>(
    null
  )

  const query = useQuery({
    queryKey: ['registration-codes', page],
    queryFn: async () => {
      const res = requireServerSuccess(
        await getRegistrationCodes({ p: page, page_size: PAGE_SIZE })
      )
      return res.data
    },
  })

  const invalidateCodes = () =>
    queryClient.invalidateQueries({ queryKey: ['registration-codes'] })

  const generateMutation = useMutation({
    mutationFn: async () =>
      requireServerSuccess(
        await generateRegistrationCodes({
          count: Number(count),
          max_uses: Number(maxUses),
          expires_in_days: Number(expiresInDays),
        })
      ),
    onSuccess: (result) => {
      if (!result.success) return
      setGeneratedCodes(result.data ?? [])
      toast.success(t('Registration codes generated successfully'))
      setPage(1)
      void invalidateCodes()
    },
    onError: (error: Error) =>
      handleServerError(error, t('Failed to generate registration codes')),
  })

  const statusMutation = useMutation({
    mutationFn: async (vars: { id: number; enabled: boolean }) =>
      requireServerSuccess(
        await setRegistrationCodeStatus(vars.id, vars.enabled)
      ),
    onSuccess: (result, vars) => {
      if (!result.success) return
      toast.success(
        vars.enabled
          ? t('Registration code enabled')
          : t('Registration code disabled')
      )
      void invalidateCodes()
    },
    onError: (error: Error) =>
      handleServerError(error, t('Failed to update registration code')),
  })

  const deleteMutation = useMutation({
    mutationFn: async (id: number) =>
      requireServerSuccess(await deleteRegistrationCode(id)),
    onSuccess: (result) => {
      if (!result.success) return
      toast.success(t('Registration code deleted'))
      setDeleteTarget(null)
      void invalidateCodes()
    },
    onError: (error: Error) =>
      handleServerError(error, t('Failed to delete registration code')),
  })

  if (query.isPending) {
    return (
      <SettingsSection title={t('Registration Codes')}>
        <LoadingState />
      </SettingsSection>
    )
  }

  if (query.isError) {
    return (
      <SettingsSection title={t('Registration Codes')}>
        <ErrorState
          description={t('Failed to load registration codes')}
          onRetry={() => void query.refetch()}
        />
      </SettingsSection>
    )
  }

  const items = query.data?.items ?? []
  const total = query.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  const nowSeconds = Math.floor(Date.now() / 1000)

  const columns: StaticDataTableColumn<RegistrationCode>[] = [
    {
      id: 'code',
      header: t('Code'),
      cell: (row) => (
        <span className='flex items-center gap-1.5'>
          <code className='bg-muted rounded px-1.5 py-0.5 font-mono text-xs'>
            {row.code}
          </code>
          <CopyButton
            value={row.code}
            size='icon'
            className='size-7'
            tooltip={t('Copy registration code')}
            aria-label={t('Copy registration code')}
          />
        </span>
      ),
    },
    {
      id: 'status',
      header: t('Status'),
      cell: (row) => {
        if (row.status !== 1) {
          return <Badge variant='outline'>{t('Disabled')}</Badge>
        }
        if (row.used_count >= row.max_uses) {
          return <Badge variant='secondary'>{t('Used up')}</Badge>
        }
        if (row.expires_at > 0 && row.expires_at <= nowSeconds) {
          return <Badge variant='secondary'>{t('Expired')}</Badge>
        }
        return <Badge>{t('Enabled')}</Badge>
      },
    },
    {
      id: 'usage',
      header: t('Usage'),
      cell: (row) => `${row.used_count} / ${row.max_uses}`,
    },
    {
      id: 'expires_at',
      header: t('Expires at'),
      cell: (row) =>
        row.expires_at > 0 ? formatTimestampToDate(row.expires_at) : t('Never'),
    },
    {
      id: 'created_at',
      header: t('Created at'),
      cell: (row) => formatTimestampToDate(row.created_at),
    },
    {
      id: 'actions',
      header: t('Actions'),
      cell: (row) => (
        <span className='flex items-center gap-2'>
          <Button
            type='button'
            variant='outline'
            size='sm'
            disabled={statusMutation.isPending}
            onClick={() =>
              statusMutation.mutate({
                id: row.id,
                enabled: row.status !== 1,
              })
            }
          >
            {row.status === 1 ? t('Disable') : t('Enable')}
          </Button>
          <Button
            type='button'
            variant='ghost'
            size='sm'
            onClick={() => setDeleteTarget(row)}
          >
            {t('Delete')}
          </Button>
        </span>
      ),
    },
  ]

  return (
    <SettingsSection title={t('Registration Codes')}>
      <p className='text-muted-foreground text-sm'>
        {t(
          'Generate registration codes for new users. Enable "Registration Code Required" in Basic Authentication to require a code during sign-up.'
        )}
      </p>

      <div className='grid gap-3 sm:grid-cols-4 sm:items-end'>
        <div className='space-y-1.5'>
          <Label htmlFor='registration-code-count'>{t('Quantity')}</Label>
          <Input
            id='registration-code-count'
            type='number'
            min={1}
            max={100}
            value={count}
            onChange={(event) => setCount(event.target.value)}
          />
        </div>
        <div className='space-y-1.5'>
          <Label htmlFor='registration-code-max-uses'>{t('Max uses')}</Label>
          <Input
            id='registration-code-max-uses'
            type='number'
            min={1}
            max={1000}
            value={maxUses}
            onChange={(event) => setMaxUses(event.target.value)}
          />
        </div>
        <div className='space-y-1.5'>
          <Label htmlFor='registration-code-expires-in'>
            {t('Valid days (0 = never expires)')}
          </Label>
          <Input
            id='registration-code-expires-in'
            type='number'
            min={0}
            max={3650}
            value={expiresInDays}
            onChange={(event) => setExpiresInDays(event.target.value)}
          />
        </div>
        <Button
          type='button'
          disabled={generateMutation.isPending}
          onClick={() => generateMutation.mutate()}
        >
          {generateMutation.isPending ? t('Generating...') : t('Generate')}
        </Button>
      </div>

      {generatedCodes.length > 0 && (
        <div className='space-y-2 rounded-md border p-3'>
          <div className='flex items-center justify-between gap-2'>
            <h3 className='text-sm font-medium'>{t('Newly generated codes')}</h3>
            <CopyButton
              value={generatedCodes.map((item) => item.code).join('\n')}
              variant='outline'
              size='sm'
              tooltip={t('Copy all newly generated codes')}
              successTooltip={t('Copied!')}
              aria-label={t('Copy all newly generated codes')}
            >
              {t('Copy all')}
            </CopyButton>
          </div>
          <pre className='bg-muted max-h-48 overflow-auto rounded p-3 font-mono text-xs break-all whitespace-pre-wrap'>
            {generatedCodes.map((item) => item.code).join('\n')}
          </pre>
        </div>
      )}

      {items.length === 0 ? (
        <EmptyState
          title={t('No registration codes yet')}
          description={t(
            'Generate registration codes and share them with new users.'
          )}
        />
      ) : (
        <StaticDataTable
          columns={columns}
          data={items}
          getRowKey={(row) => row.id}
        />
      )}

      {totalPages > 1 && (
        <div className='flex items-center justify-between gap-2'>
          <p className='text-muted-foreground text-sm'>
            {t('Page {{page}} of {{total}}', {
              page,
              total: totalPages,
            })}
          </p>
          <div className='flex items-center gap-2'>
            <Button
              type='button'
              variant='outline'
              size='sm'
              disabled={page <= 1}
              onClick={() => setPage((current) => Math.max(1, current - 1))}
            >
              {t('Previous')}
            </Button>
            <Button
              type='button'
              variant='outline'
              size='sm'
              disabled={page >= totalPages}
              onClick={() => setPage((current) => current + 1)}
            >
              {t('Next')}
            </Button>
          </div>
        </div>
      )}

      <ConfirmDialog
        open={deleteTarget !== null}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(null)
        }}
        title={t('Delete registration code?')}
        desc={
          deleteTarget
            ? t(
                'The registration code {{code}} will no longer be usable for sign-up.',
                { code: deleteTarget.code }
              )
            : ''
        }
        confirmText={t('Delete')}
        destructive
        isLoading={deleteMutation.isPending}
        handleConfirm={() => {
          if (deleteTarget) deleteMutation.mutate(deleteTarget.id)
        }}
      />
    </SettingsSection>
  )
}
