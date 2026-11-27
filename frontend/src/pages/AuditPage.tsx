import * as React from 'react'
import { useQuery } from '@tanstack/react-query'
import { ScrollText, Search } from 'lucide-react'
import { get, qs } from '@/lib/api'
import type { AuditEntry } from '@/lib/types'
import { formatDateTime } from '@/lib/format'
import { useApp } from '@/app/AppProvider'
import { Badge, Button, Card, EmptyState, Input, PageHeader, Pagination, Skeleton } from '@/components/ui'

export function AuditPage() {
  const { timezone } = useApp()
  const [page, setPage] = React.useState(1)
  const [q, setQ] = React.useState('')
  const deferredQ = React.useDeferredValue(q)
  const query = useQuery({
    queryKey: ['audit', page],
    queryFn: () => get<{ items: AuditEntry[]; total: number }>(`/api/audit${qs({ page, page_size: 50 })}`),
  })
  const items = (query.data?.items ?? []).filter((entry) =>
    deferredQ ? `${entry.action} ${entry.entity_type} ${entry.details_json}`.toLowerCase().includes(deferredQ.toLowerCase()) : true,
  )
  return (
    <div className="animate-fade-up">
      <PageHeader
        title="Журнал событий"
        description="Аудит действий пользователя и фоновых операций. Секреты и тела писем сюда не записываются."
        actions={<Badge variant="outline">{query.data?.total ?? 0} записей</Badge>}
      />
      <div className="mb-3 flex items-center gap-2">
        <div className="relative w-full max-w-[360px]">
          <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-faint" />
          <Input value={q} onChange={(event) => setQ(event.target.value)} placeholder="Фильтр по действию или сущности…" className="pl-8" />
        </div>
        <Button size="sm" variant="secondary" onClick={() => void query.refetch()}>Обновить</Button>
      </div>
      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full min-w-[760px]">
            <thead>
              <tr className="border-b border-line bg-elevated/50 text-left text-[9.5px] font-bold uppercase tracking-[0.08em] text-faint">
                <th className="px-4 py-2">Действие</th>
                <th className="px-3 py-2">Сущность</th>
                <th className="px-3 py-2">Детали</th>
                <th className="px-4 py-2 text-right">Время</th>
              </tr>
            </thead>
            <tbody>
              {query.isLoading ? (
                Array.from({ length: 10 }).map((_, index) => (
                  <tr key={index}><td colSpan={4} className="px-4 py-2"><Skeleton className="h-4" /></td></tr>
                ))
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={4}>
                    <EmptyState icon={<ScrollText className="h-4 w-4" />} title="Записей нет" description="Журнал начнёт заполняться после действий в приложении." />
                  </td>
                </tr>
              ) : (
                items.map((entry) => (
                  <tr key={entry.id} className="border-b border-line/60 last:border-0">
                    <td className="px-4 py-2 font-mono text-[10.5px]">{entry.action}</td>
                    <td className="px-3 py-2 text-[11px] text-muted">{entry.entity_type || '—'}{entry.entity_id ? ` #${entry.entity_id}` : ''}</td>
                    <td className="max-w-[460px] truncate px-3 py-2 font-mono text-[9.5px] text-faint">{entry.details_json}</td>
                    <td className="numeric px-4 py-2 text-right text-[10px] text-faint">{formatDateTime(entry.created_at, timezone)}</td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
        <Pagination page={page} pageSize={50} total={query.data?.total ?? 0} onPage={setPage} />
      </Card>
    </div>
  )
}
