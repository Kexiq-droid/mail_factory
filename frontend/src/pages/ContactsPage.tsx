import * as React from 'react'
import { useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Archive,
  ChevronDown,
  Download,
  FileSpreadsheet,
  Filter,
  KanbanSquare,
  Mail,
  MoreHorizontal,
  Plus,
  RefreshCw,
  Search,
  ShieldCheck,
  Table2,
  Tag as TagIcon,
  UserRound,
  Users,
  X,
} from 'lucide-react'
import {
  createColumnHelper,
  flexRender,
  getCoreRowModel,
  useReactTable,
  type RowSelectionState,
} from '@tanstack/react-table'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { toast } from 'sonner'
import { get, post, put, qs } from '@/lib/api'
import type { Company, Contact, ContactInput, Options, Page, Status, TimelineEvent } from '@/lib/types'
import { cn } from '@/lib/cn'
import {
  formatDate,
  formatDateTime,
  permissionLabels,
} from '@/lib/format'
import { useApp } from '@/app/AppProvider'
import { ImportWizard } from '@/components/ImportWizard'
import {
  Avatar,
  Badge,
  Button,
  Checkbox,
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
  EmptyState,
  Field,
  IconButton,
  Input,
  NativeSelect,
  PageHeader,
  Pagination,
  Skeleton,
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
  Textarea,
  Tooltip,
} from '@/components/ui'

const pageSize = 50

export function ContactsPage() {
  const { timezone } = useApp()
  const queryClient = useQueryClient()
  const [params, setParams] = useSearchParams()
  const [q, setQ] = React.useState('')
  const deferredQ = React.useDeferredValue(q)
  const [status, setStatus] = React.useState('')
  const [permission, setPermission] = React.useState('')
  const [archived, setArchived] = React.useState('')
  const [page, setPage] = React.useState(1)
  const [sort, setSort] = React.useState('updated_at')
  const [order, setOrder] = React.useState<'asc' | 'desc'>('desc')
  const [view, setView] = React.useState<'table' | 'kanban'>('table')
  const [selected, setSelected] = React.useState<RowSelectionState>({})
  const [formOpen, setFormOpen] = React.useState(params.get('new') === '1')
  const [editing, setEditing] = React.useState<Contact | null>(null)
  const [bulkStatusOpen, setBulkStatusOpen] = React.useState(false)
  const [grantOpen, setGrantOpen] = React.useState(false)
  const [importOpen, setImportOpen] = React.useState(false)

  React.useEffect(() => {
    if (params.get('import') !== '1') return
    setImportOpen(true)
    const next = new URLSearchParams(params)
    next.delete('import')
    setParams(next, { replace: true })
  }, [params, setParams])

  const optionsQuery = useQuery({ queryKey: ['options'], queryFn: () => get<Options>('/api/options') })
  const companiesQuery = useQuery({
    queryKey: ['companies', 'selector'],
    queryFn: () => get<Page<Company>>('/api/companies?page_size=200'),
  })
  const contactsQuery = useQuery({
    queryKey: ['contacts', { q: deferredQ, status, permission, archived, page, sort, order }],
    queryFn: () =>
      get<Page<Contact>>(
        `/api/contacts${qs({
          q: deferredQ,
          status,
          permission,
          archived,
          page,
          page_size: pageSize,
          sort,
          order,
        })}`,
      ),
  })

  const selectedContactID = Number(params.get('contact') || 0)
  const openContact = (id: number) => {
    const next = new URLSearchParams(params)
    next.set('contact', String(id))
    next.delete('new')
    setParams(next, { replace: true })
  }
  const closeContact = () => {
    const next = new URLSearchParams(params)
    next.delete('contact')
    setParams(next, { replace: true })
  }
  const closeForm = () => {
    setFormOpen(false)
    setEditing(null)
    const next = new URLSearchParams(params)
    next.delete('new')
    setParams(next, { replace: true })
  }

  const createMutation = useMutation({
    mutationFn: (input: ContactInput) =>
      editing ? put<Contact>(`/api/contacts/${editing.id}`, input) : post<Contact>('/api/contacts', input),
    onSuccess: (contact) => {
      toast.success(editing ? 'Контакт обновлён' : 'Контакт создан')
      closeForm()
      void queryClient.invalidateQueries({ queryKey: ['contacts'] })
      void queryClient.invalidateQueries({ queryKey: ['dashboard'] })
      openContact(contact.id)
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось сохранить контакт'),
  })

  const bulkMutation = useMutation({
    mutationFn: (body: Record<string, unknown>) => post<{ affected: number }>('/api/contacts/bulk', body),
    onSuccess: (result) => {
      toast.success(`Обновлено контактов: ${result.affected}`)
      setSelected({})
      setBulkStatusOpen(false)
      setGrantOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['contacts'] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось выполнить действие'),
  })

  const items = contactsQuery.data?.items ?? []
  const total = contactsQuery.data?.total ?? 0
  const statuses = optionsQuery.data?.statuses ?? []
  const selectedIds = Object.keys(selected)
    .filter((key) => selected[key])
    .map(Number)

  const columns = React.useMemo(() => {
    const helper = createColumnHelper<Contact>()
    return [
      helper.display({
        id: 'select',
        size: 34,
        header: ({ table }) => (
          <Checkbox
            checked={table.getIsAllPageRowsSelected() ? true : table.getIsSomePageRowsSelected() ? 'indeterminate' : false}
            onCheckedChange={(value) => table.toggleAllPageRowsSelected(Boolean(value))}
            aria-label="Выбрать все"
          />
        ),
        cell: ({ row }) => (
          <Checkbox
            checked={row.getIsSelected()}
            onCheckedChange={(value) => row.toggleSelected(Boolean(value))}
            aria-label={`Выбрать ${row.original.email}`}
            onClick={(event) => event.stopPropagation()}
          />
        ),
      }),
      helper.accessor((row) => row.full_name || row.email, {
        id: 'name',
        header: 'Контакт',
        cell: ({ row }) => (
          <div className="flex min-w-0 items-center gap-2.5">
            <Avatar name={row.original.full_name} email={row.original.email} />
            <div className="min-w-0">
              <div className="flex items-center gap-1.5">
                <span className="truncate text-[12px] font-semibold text-ink">
                  {row.original.full_name || 'Без имени'}
                </span>
                {row.original.is_suppressed ? (
                  <Tooltip content="Адрес находится в глобальном стоп-листе">
                    <ShieldCheck className="h-3 w-3 shrink-0 text-danger" />
                  </Tooltip>
                ) : null}
              </div>
              <div className="truncate font-mono text-[10.5px] text-faint">{row.original.email}</div>
            </div>
          </div>
        ),
      }),
      helper.accessor((row) => row.company?.name ?? '', {
        id: 'company',
        header: 'Компания',
        cell: ({ row }) => (
          <div className="min-w-0">
            <div className="truncate text-[11.5px]">{row.original.company?.name || '—'}</div>
            <div className="truncate text-[10px] text-faint">{row.original.position || ''}</div>
          </div>
        ),
      }),
      helper.accessor((row) => row.status?.name ?? '', {
        id: 'status',
        header: 'Статус',
        cell: ({ row }) => {
          const status = row.original.status
          if (!status) return '—'
          return (
            <span className="inline-flex items-center gap-1.5 text-[11px]">
              <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: status.color }} />
              <span className="truncate">{status.name}</span>
            </span>
          )
        },
      }),
      helper.accessor('permission_status', {
        header: 'Разрешение',
        cell: ({ row }) => (
          <Badge
            variant={
              row.original.permission_status === 'granted'
                ? 'success'
                : row.original.permission_status === 'withdrawn'
                  ? 'danger'
                  : 'warning'
            }
          >
            {permissionLabels[row.original.permission_status] ?? row.original.permission_status}
          </Badge>
        ),
      }),
      helper.accessor((row) => row.tags.map((tag) => tag.name).join(','), {
        id: 'tags',
        header: 'Теги',
        cell: ({ row }) => (
          <div className="flex max-w-[180px] flex-wrap gap-1">
            {row.original.tags.slice(0, 2).map((tag) => (
              <span key={tag.id} className="rounded border border-line bg-elevated px-1.5 py-0.5 text-[9.5px] text-muted">
                {tag.name}
              </span>
            ))}
            {row.original.tags.length > 2 ? <span className="text-[9.5px] text-faint">+{row.original.tags.length - 2}</span> : null}
          </div>
        ),
      }),
      helper.accessor((row) => row.last_interaction_at, {
        header: 'Последнее',
        cell: ({ row }) => (
          <span className="numeric text-[10.5px] text-muted">
            {row.original.last_interaction_at ? formatDate(row.original.last_interaction_at, timezone) : '—'}
          </span>
        ),
      }),
      helper.display({
        id: 'actions',
        size: 34,
        cell: ({ row }) => (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                className="grid h-6 w-6 place-items-center rounded text-faint hover:bg-elevated hover:text-ink"
                onClick={(event) => event.stopPropagation()}
                aria-label="Действия"
              >
                <MoreHorizontal className="h-3.5 w-3.5" />
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onSelect={() => openContact(row.original.id)}>
                <UserRound className="h-3.5 w-3.5" /> Открыть карточку
              </DropdownMenuItem>
              <DropdownMenuItem
                onSelect={() => {
                  setEditing(row.original)
                  setFormOpen(true)
                }}
              >
                <Plus className="h-3.5 w-3.5" /> Редактировать
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => void navigator.clipboard.writeText(row.original.email).then(() => toast.success('Email скопирован'))}>
                <Mail className="h-3.5 w-3.5" /> Скопировать email
              </DropdownMenuItem>
              <DropdownMenuItem
                destructive
                onSelect={() => {
                  if (!confirm(`Архивировать контакт ${row.original.email}?`)) return
                  void post(`/api/contacts/${row.original.id}/archive`, { archived: true }).then(() => {
                    toast.success('Контакт архивирован')
                    void queryClient.invalidateQueries({ queryKey: ['contacts'] })
                  })
                }}
              >
                <Archive className="h-3.5 w-3.5" /> Архивировать
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        ),
      }),
    ]
  }, [queryClient, timezone])

  const table = useReactTable({
    data: items,
    columns,
    getCoreRowModel: getCoreRowModel(),
    getRowId: (row) => String(row.id),
    state: { rowSelection: selected },
    onRowSelectionChange: setSelected,
    enableRowSelection: true,
  })

  const handleSort = (column: string) => {
    if (sort === column) setOrder(order === 'asc' ? 'desc' : 'asc')
    else {
      setSort(column)
      setOrder('asc')
    }
    setPage(1)
  }

  return (
    <div className="animate-fade-up">
      <PageHeader
        title="Контакты"
        description="Единая база людей и оснований для коммуникации. Импорт не равен согласию."
        actions={
          <>
            <Button variant="secondary" size="sm" onClick={() => setImportOpen(true)}>
              <FileSpreadsheet className="h-3.5 w-3.5" /> Импорт Excel
            </Button>
            <Button variant="secondary" size="sm" onClick={() => (window.location.href = `/api/contacts/export${qs({ q: deferredQ, status })}`)}>
              <Download className="h-3.5 w-3.5" /> Экспорт
            </Button>
            <Button
              variant="primary"
              size="sm"
              onClick={() => {
                setEditing(null)
                setFormOpen(true)
              }}
            >
              <Plus className="h-3.5 w-3.5" /> Новый контакт
            </Button>
          </>
        }
      />

      <div className="mb-3 flex flex-wrap items-center gap-2">
        <div className="relative min-w-[220px] flex-1 md:max-w-[320px]">
          <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-faint" />
          <Input
            value={q}
            onChange={(event) => {
              setQ(event.target.value)
              setPage(1)
            }}
            placeholder="Имя, email, компания…"
            className="pl-8"
            aria-label="Поиск контактов"
          />
        </div>
        <NativeSelect
          value={status}
          onChange={(event) => {
            setStatus(event.target.value)
            setPage(1)
          }}
          className="w-[170px]"
          aria-label="Фильтр по статусу"
        >
          <option value="">Все статусы</option>
          {statuses.map((item) => (
            <option key={item.id} value={item.slug}>
              {item.name}
            </option>
          ))}
        </NativeSelect>
        <NativeSelect
          value={permission}
          onChange={(event) => {
            setPermission(event.target.value)
            setPage(1)
          }}
          className="w-[168px]"
          aria-label="Фильтр по разрешению"
        >
          <option value="">Любое разрешение</option>
          <option value="granted">Разрешение есть</option>
          <option value="unknown">Не подтверждено</option>
          <option value="withdrawn">Отозвано</option>
          <option value="expired">Истекло</option>
        </NativeSelect>
        <NativeSelect
          value={archived}
          onChange={(event) => {
            setArchived(event.target.value)
            setPage(1)
          }}
          className="w-[148px]"
          aria-label="Архив"
        >
          <option value="">Активные</option>
          <option value="only">Архив</option>
          <option value="all">Все</option>
        </NativeSelect>
        {(q || status || permission || archived) && (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              setQ('')
              setStatus('')
              setPermission('')
              setArchived('')
              setPage(1)
            }}
          >
            <X className="h-3.5 w-3.5" /> Сбросить
          </Button>
        )}
        <div className="ml-auto flex items-center rounded-md border border-line bg-surface p-0.5">
          <button
            onClick={() => setView('table')}
            className={cn('flex h-6 items-center gap-1 rounded px-1.5 text-[10.5px] font-semibold', view === 'table' ? 'bg-elevated text-ink' : 'text-faint')}
          >
            <Table2 className="h-3 w-3" /> Таблица
          </button>
          <button
            onClick={() => setView('kanban')}
            className={cn('flex h-6 items-center gap-1 rounded px-1.5 text-[10.5px] font-semibold', view === 'kanban' ? 'bg-elevated text-ink' : 'text-faint')}
          >
            <KanbanSquare className="h-3 w-3" /> Канбан
          </button>
        </div>
        <Tooltip content="Обновить данные">
          <IconButton label="Обновить" onClick={() => void contactsQuery.refetch()}>
            <RefreshCw className={cn('h-3.5 w-3.5', contactsQuery.isFetching && 'animate-spin')} />
          </IconButton>
        </Tooltip>
      </div>

      {selectedIds.length > 0 ? (
        <div className="mb-2 flex flex-wrap items-center gap-2 rounded-md border border-accent/25 bg-accent/[0.05] px-3 py-2 text-[11.5px]">
          <span className="font-semibold">{selectedIds.length} выбрано</span>
          <Button size="sm" variant="secondary" onClick={() => setBulkStatusOpen(true)}>
            <Filter className="h-3 w-3" /> Сменить статус
          </Button>
          <Button size="sm" variant="secondary" onClick={() => setGrantOpen(true)}>
            <ShieldCheck className="h-3 w-3" /> Подтвердить разрешение
          </Button>
          <Button
            size="sm"
            variant="secondary"
            onClick={() => {
              if (!confirm(`Отозвать разрешение у ${selectedIds.length} контактов? Адреса попадут в стоп-лист.`)) return
              void bulkMutation.mutateAsync({ action: 'withdraw_permission', ids: selectedIds })
            }}
          >
            Отозвать
          </Button>
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              if (!confirm(`Архивировать ${selectedIds.length} контактов?`)) return
              void bulkMutation.mutateAsync({ action: 'archive', ids: selectedIds })
            }}
          >
            <Archive className="h-3 w-3" /> Архивировать
          </Button>
          <button className="ml-auto text-faint hover:text-ink" onClick={() => setSelected({})} aria-label="Снять выбор">
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      ) : null}

      {view === 'table' ? (
        <div className="overflow-hidden rounded-lg border border-line bg-surface shadow-card">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1060px] border-collapse">
              <thead>
                {table.getHeaderGroups().map((headerGroup) => (
                  <tr key={headerGroup.id} className="border-b border-line bg-elevated/50">
                    {headerGroup.headers.map((header) => {
                      const sortable = ['name', 'company', 'status', 'permission_status', 'tags'].includes(header.column.id)
                      return (
                        <th
                          key={header.id}
                          className="whitespace-nowrap px-3 py-2 text-left text-[9.5px] font-bold uppercase tracking-[0.08em] text-faint first:pl-4 last:pr-4"
                          style={{ width: header.getSize() !== 150 ? header.getSize() : undefined }}
                        >
                          {header.isPlaceholder ? null : sortable ? (
                            <button
                              className="inline-flex items-center gap-1 hover:text-muted"
                              onClick={() => handleSort(header.column.id === 'permission_status' ? 'name' : header.column.id)}
                            >
                              {flexRender(header.column.columnDef.header, header.getContext())}
                              <ChevronDown className={cn('h-2.5 w-2.5 transition-transform', sort === header.column.id && order === 'asc' && 'rotate-180')} />
                            </button>
                          ) : (
                            flexRender(header.column.columnDef.header, header.getContext())
                          )}
                        </th>
                      )
                    })}
                  </tr>
                ))}
              </thead>
              <tbody>
                {contactsQuery.isLoading ? (
                  Array.from({ length: 8 }).map((_, index) => (
                    <tr key={index} className="border-b border-line/60">
                      {columns.map((_, cellIndex) => (
                        <td key={cellIndex} className="px-3 py-2.5">
                          <Skeleton className="h-4 w-full" />
                        </td>
                      ))}
                    </tr>
                  ))
                ) : table.getRowModel().rows.length === 0 ? (
                  <tr>
                    <td colSpan={columns.length}>
                      <EmptyState
                        icon={<Users className="h-4 w-4" />}
                        title={q || status || permission ? 'Ничего не найдено' : 'База контактов пуста'}
                        description={
                          q || status || permission
                            ? 'Измените фильтры или поисковый запрос.'
                            : 'Импортируйте Excel или создайте первый контакт. Импорт не подтверждает согласие на коммуникацию.'
                        }
                        action={
                          !q && !status && !permission ? (
                            <Button
                              variant="primary"
                              size="sm"
                              onClick={() => {
                                setEditing(null)
                                setFormOpen(true)
                              }}
                            >
                              <Plus className="h-3.5 w-3.5" /> Создать контакт
                            </Button>
                          ) : null
                        }
                      />
                    </td>
                  </tr>
                ) : (
                  table.getRowModel().rows.map((row) => (
                    <tr
                      key={row.id}
                      onClick={() => openContact(row.original.id)}
                      className="cursor-pointer border-b border-line/60 transition-colors last:border-0 hover:bg-elevated/50"
                    >
                      {row.getVisibleCells().map((cell) => (
                        <td key={cell.id} className="px-3 py-2 first:pl-4 last:pr-4">
                          {flexRender(cell.column.columnDef.cell, cell.getContext())}
                        </td>
                      ))}
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
          <Pagination page={page} pageSize={pageSize} total={total} onPage={setPage} />
        </div>
      ) : (
        <KanbanBoard contacts={items} statuses={statuses} onOpen={openContact} />
      )}

      <ContactFormDialog
        open={formOpen}
        onClose={closeForm}
        contact={editing}
        statuses={statuses}
        options={optionsQuery.data}
        companies={companiesQuery.data?.items ?? []}
        saving={createMutation.isPending}
        onSubmit={(input) => createMutation.mutate(input)}
      />
      <ContactDrawer contactID={selectedContactID || null} onClose={closeContact} onEdit={(contact) => {
        setEditing(contact)
        setFormOpen(true)
      }} />

      <Dialog open={bulkStatusOpen} onOpenChange={setBulkStatusOpen}>
        <DialogContent size="sm">
          <DialogHeader>
            <DialogTitle>Сменить статус</DialogTitle>
            <DialogDescription>Будет обновлено контактов: {selectedIds.length}.</DialogDescription>
          </DialogHeader>
          <DialogBody>
            <div className="space-y-1">
              {statuses.map((item) => (
                <button
                  key={item.id}
                  className="flex w-full items-center gap-2 rounded-md px-2 py-2 text-left text-[12px] hover:bg-elevated"
                  onClick={() => void bulkMutation.mutateAsync({ action: 'set_status', ids: selectedIds, status_id: item.id })}
                >
                  <span className="h-2 w-2 rounded-full" style={{ backgroundColor: item.color }} />
                  {item.name}
                </button>
              ))}
            </div>
          </DialogBody>
        </DialogContent>
      </Dialog>

      <GrantDialog
        open={grantOpen}
        count={selectedIds.length}
        onClose={() => setGrantOpen(false)}
        onGrant={(basis) => void bulkMutation.mutateAsync({ action: 'grant_permission', ids: selectedIds, basis })}
      />
      <ImportWizard open={importOpen} onClose={() => setImportOpen(false)} />
    </div>
  )
}

function ContactDrawer({
  contactID,
  onClose,
  onEdit,
}: {
  contactID: number | null
  onClose: () => void
  onEdit: (contact: Contact) => void
}) {
  const { timezone } = useApp()
  const query = useQuery({
    queryKey: ['contact', contactID],
    queryFn: () => get<Contact>(`/api/contacts/${contactID}`),
    enabled: Boolean(contactID),
  })
  const timeline = useQuery({
    queryKey: ['contact-timeline', contactID],
    queryFn: () => get<TimelineEvent[]>(`/api/contacts/${contactID}/timeline?limit=60`),
    enabled: Boolean(contactID),
  })
  const contact = query.data

  return (
    <Dialog open={Boolean(contactID)} onOpenChange={(open) => !open && onClose()}>
      <DialogContent
        className="!left-auto !right-0 !top-0 !h-screen !max-h-screen !w-[560px] !max-w-[96vw] !translate-x-0 !translate-y-0 !rounded-none !border-y-0 !border-r-0"
        aria-describedby={undefined}
      >
        {query.isLoading ? (
          <div className="space-y-3 p-5">
            <Skeleton className="h-12 w-2/3" />
            <Skeleton className="h-5 w-1/2" />
            <Skeleton className="h-24 w-full" />
          </div>
        ) : !contact ? (
          <div className="p-5">
            <EmptyState title="Контакт не найден" description="Возможно, запись была удалена." />
          </div>
        ) : (
          <>
            <div className="border-b border-line px-5 py-4 pr-12">
              <div className="flex items-start gap-3">
                <Avatar name={contact.full_name} email={contact.email} className="h-10 w-10 text-[13px]" />
                <div className="min-w-0 flex-1">
                  <h2 className="truncate text-[17px] font-semibold tracking-[-0.03em]">{contact.full_name || 'Без имени'}</h2>
                  <p className="mt-0.5 truncate font-mono text-[11px] text-muted">{contact.email}</p>
                  <div className="mt-2 flex flex-wrap items-center gap-1.5">
                    {contact.status ? (
                      <Badge variant={contact.status.kind === 'positive' ? 'success' : contact.status.kind === 'negative' ? 'danger' : 'default'}>
                        {contact.status.name}
                      </Badge>
                    ) : null}
                    <Badge variant={contact.permission_status === 'granted' ? 'success' : contact.permission_status === 'withdrawn' ? 'danger' : 'warning'}>
                      {permissionLabels[contact.permission_status]}
                    </Badge>
                    {contact.is_suppressed ? <Badge variant="danger">Стоп-лист</Badge> : null}
                  </div>
                </div>
                <Button size="sm" variant="secondary" onClick={() => onEdit(contact)}>
                  Редактировать
                </Button>
              </div>
            </div>
            <Tabs defaultValue="overview" className="flex min-h-0 flex-1 flex-col">
              <div className="px-5 pt-3">
                <TabsList>
                  <TabsTrigger value="overview">Обзор</TabsTrigger>
                  <TabsTrigger value="timeline">История</TabsTrigger>
                  <TabsTrigger value="notes">Заметки</TabsTrigger>
                </TabsList>
              </div>
              <div className="min-h-0 flex-1 overflow-y-auto px-5 pb-6">
                <TabsContent value="overview" className="space-y-4">
                  <div className="grid grid-cols-2 gap-3">
                    <Info label="Компания" value={contact.company?.name || '—'} />
                    <Info label="Должность" value={contact.position || '—'} />
                    <Info label="Телефон" value={contact.phone || '—'} />
                    <Info label="Сайт" value={contact.website || '—'} />
                    <Info label="Источник" value={contact.source || '—'} />
                    <Info label="Создан" value={formatDateTime(contact.created_at, timezone)} />
                    <Info label="Первое взаимодействие" value={formatDateTime(contact.first_interaction_at, timezone)} />
                    <Info label="Последнее взаимодействие" value={formatDateTime(contact.last_interaction_at, timezone)} />
                  </div>
                  <div className="rounded-md border border-line bg-elevated/50 p-3">
                    <div className="eyebrow mb-1">Основание разрешения</div>
                    <p className="text-[12px] leading-relaxed text-muted">{contact.permission_basis || 'Основание не указано. Контакт не должен использоваться в рекламных кампаниях.'}</p>
                  </div>
                  {contact.tags.length > 0 ? (
                    <div>
                      <div className="eyebrow mb-1.5">Теги</div>
                      <div className="flex flex-wrap gap-1.5">
                        {contact.tags.map((tag) => (
                          <Badge key={tag.id}>
                            <TagIcon className="h-2.5 w-2.5" /> {tag.name}
                          </Badge>
                        ))}
                      </div>
                    </div>
                  ) : null}
                  {Object.keys(contact.custom_fields).length > 0 ? (
                    <div>
                      <div className="eyebrow mb-1.5">Дополнительные поля</div>
                      <div className="grid grid-cols-2 gap-2">
                        {Object.entries(contact.custom_fields).map(([key, value]) => (
                          <Info key={key} label={key} value={value || '—'} />
                        ))}
                      </div>
                    </div>
                  ) : null}
                  <div className="flex gap-2">
                    <Button size="sm" variant="secondary" className="flex-1" onClick={() => (window.location.href = `mailto:${contact.email}`)}>
                      <Mail className="h-3.5 w-3.5" /> Написать
                    </Button>
                    <Button size="sm" variant="secondary" onClick={() => void navigator.clipboard.writeText(contact.email)}>
                      Скопировать email
                    </Button>
                  </div>
                </TabsContent>
                <TabsContent value="timeline">
                  {timeline.isLoading ? (
                    <Skeleton className="h-40" />
                  ) : timeline.data?.length ? (
                    <div className="space-y-0">
                      {timeline.data.map((event) => (
                        <div key={`${event.type}-${event.id}`} className="flex gap-3 border-l border-line pb-4 pl-4 last:pb-0">
                          <div className="relative -ml-[21px] mt-1 h-2.5 w-2.5 rounded-full border-2 border-surface bg-faint" />
                          <div className="min-w-0 flex-1">
                            <div className="flex items-baseline justify-between gap-2">
                              <p className="truncate text-[12px] font-semibold">{event.title || event.type}</p>
                              <span className="shrink-0 text-[9.5px] text-faint">{formatDateTime(event.at, timezone)}</span>
                            </div>
                            <p className="mt-0.5 text-[10.5px] text-muted">{timelineTypeLabel(event.type)}{event.detail ? ` · ${event.detail}` : ''}</p>
                          </div>
                        </div>
                      ))}
                    </div>
                  ) : (
                    <EmptyState title="История пуста" description="Отправления и входящие письма появятся здесь." />
                  )}
                </TabsContent>
                <TabsContent value="notes">
                  {contact.notes ? (
                    <p className="whitespace-pre-wrap text-[12.5px] leading-relaxed text-muted">{contact.notes}</p>
                  ) : (
                    <EmptyState title="Заметок нет" description="Добавьте комментарий в карточке редактирования контакта." />
                  )}
                </TabsContent>
              </div>
            </Tabs>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}

function Info({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-md border border-line px-2.5 py-2">
      <div className="eyebrow mb-1">{label}</div>
      <div className="text-[11.5px] leading-snug">{value}</div>
    </div>
  )
}

function timelineTypeLabel(type: string) {
  if (type === 'outbound') return 'Исходящее'
  if (type === 'inbound') return 'Входящее'
  if (type === 'audit') return 'Событие'
  return type
}

const formSchema = z
  .object({
    email: z.string().min(3, 'Укажите email').email('Некорректный email'),
    first_name: z.string(),
    last_name: z.string(),
    middle_name: z.string(),
    position: z.string(),
    company_id: z.string(),
    status_id: z.string(),
    permission_status: z.enum(['granted', 'unknown', 'withdrawn', 'expired']),
    permission_basis: z.string(),
    source: z.string(),
    phone: z.string(),
    website: z.string(),
    additional_emails: z.string(),
    tags: z.string(),
    notes: z.string(),
  })
  .superRefine((value, ctx) => {
    if (value.permission_status === 'granted' && !value.permission_basis.trim()) {
      ctx.addIssue({ code: z.ZodIssueCode.custom, path: ['permission_basis'], message: 'Для подтверждённого разрешения нужно указать основание' })
    }
  })

type FormValues = z.infer<typeof formSchema>

function ContactFormDialog({
  open,
  onClose,
  contact,
  statuses,
  options,
  companies,
  saving,
  onSubmit,
}: {
  open: boolean
  onClose: () => void
  contact: Contact | null
  statuses: Status[]
  options?: Options
  companies: Company[]
  saving: boolean
  onSubmit: (input: ContactInput) => void
}) {
  const [customValues, setCustomValues] = React.useState<Record<string, string>>({})
  const {
    register,
    handleSubmit,
    reset,
    watch,
    formState: { errors },
  } = useForm<FormValues>({
    resolver: zodResolver(formSchema),
    defaultValues: defaults(contact, statuses),
  })

  React.useEffect(() => {
    if (!open) return
    reset(defaults(contact, statuses))
    setCustomValues(contact?.custom_fields ?? {})
  }, [open, contact, statuses, reset])

  const permission = watch('permission_status')

  const submit = (values: FormValues) => {
    const statusID = Number(values.status_id)
    onSubmit({
      first_name: values.first_name,
      last_name: values.last_name,
      middle_name: values.middle_name,
      position: values.position,
      company_id: values.company_id ? Number(values.company_id) : null,
      email: values.email,
      additional_emails: values.additional_emails
        .split(/[\n,;]+/)
        .map((value) => value.trim())
        .filter(Boolean),
      phone: values.phone,
      website: values.website,
      source: values.source,
      status_id: Number.isFinite(statusID) ? statusID : 0,
      permission_status: values.permission_status,
      permission_basis: values.permission_basis,
      permission_at: contact?.permission_at ?? '',
      notes: values.notes,
      tags: values.tags
        .split(',')
        .map((value) => value.trim())
        .filter(Boolean),
      custom_fields: customValues,
      next_contact_at: contact?.next_contact_at ?? '',
    })
  }

  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()}>
      <DialogContent size="lg" aria-describedby={undefined}>
        <DialogHeader>
          <DialogTitle>{contact ? 'Редактировать контакт' : 'Новый контакт'}</DialogTitle>
          <DialogDescription>
            Импорт и создание контакта не означают согласие на рекламную коммуникацию.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={handleSubmit(submit)}>
          <DialogBody className="grid grid-cols-2 gap-3">
            <Field label="Имя" error={errors.first_name?.message}>
              <Input {...register('first_name')} autoFocus placeholder="Иван" />
            </Field>
            <Field label="Фамилия" error={errors.last_name?.message}>
              <Input {...register('last_name')} placeholder="Петров" />
            </Field>
            <Field label="Отчество">
              <Input {...register('middle_name')} placeholder="Сергеевич" />
            </Field>
            <Field label="Должность">
              <Input {...register('position')} placeholder="Директор по закупкам" />
            </Field>
            <Field label="Email *" error={errors.email?.message}>
              <Input {...register('email')} placeholder="ivan@example.com" type="email" />
            </Field>
            <Field label="Дополнительные email" hint="По одному в строке">
              <Textarea {...register('additional_emails')} className="min-h-[38px]" rows={2} />
            </Field>
            <Field label="Компания">
              <NativeSelect {...register('company_id')}>
                <option value="">Без компании</option>
                {companies.map((company) => (
                  <option key={company.id} value={company.id}>
                    {company.name}
                  </option>
                ))}
              </NativeSelect>
            </Field>
            <Field label="Статус">
              <NativeSelect {...register('status_id')}>
                {statuses.map((status) => (
                  <option key={status.id} value={status.id}>
                    {status.name}
                  </option>
                ))}
              </NativeSelect>
            </Field>
            <Field label="Разрешение на коммуникацию">
              <NativeSelect {...register('permission_status')}>
                <option value="unknown">Не подтверждено</option>
                <option value="granted">Подтверждено</option>
                <option value="withdrawn">Отозвано</option>
                <option value="expired">Истекло</option>
              </NativeSelect>
            </Field>
            <Field label="Источник">
              <Input {...register('source')} placeholder="Excel, конференция, сайт…" />
            </Field>
            {permission === 'granted' ? (
              <Field label="Основание разрешения *" error={errors.permission_basis?.message} className="col-span-2">
                <Input {...register('permission_basis')} placeholder="Например: заявка на сайте 12.11.2026, чек согласия" />
              </Field>
            ) : null}
            <Field label="Телефон">
              <Input {...register('phone')} placeholder="+7 …" />
            </Field>
            <Field label="Сайт">
              <Input {...register('website')} placeholder="https://" />
            </Field>
            <Field label="Теги" hint="Через запятую" className="col-span-2">
              <Input {...register('tags')} placeholder="B2B, конференция" />
            </Field>
            <Field label="Заметки" className="col-span-2">
              <Textarea {...register('notes')} rows={3} placeholder="Контекст, договорённости, ограничения…" />
            </Field>
            {options?.custom_fields.length ? (
              <div className="col-span-2 mt-1 border-t border-line pt-3">
                <div className="eyebrow mb-2">Дополнительные поля</div>
                <div className="grid grid-cols-2 gap-3">
                  {options.custom_fields.map((field) => (
                    <Field key={field.id} label={field.name}>
                      <Input
                        value={customValues[field.key] ?? ''}
                        onChange={(event) => setCustomValues((current) => ({ ...current, [field.key]: event.target.value }))}
                        placeholder={field.field_type}
                      />
                    </Field>
                  ))}
                </div>
              </div>
            ) : null}
          </DialogBody>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={onClose}>
              Отмена
            </Button>
            <Button type="submit" variant="primary" loading={saving}>
              {contact ? 'Сохранить' : 'Создать контакт'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function defaults(contact: Contact | null, statuses: Status[]): FormValues {
  const defaultStatus = statuses.find((status) => status.slug === 'new') ?? statuses[0]
  return {
    email: contact?.email ?? '',
    first_name: contact?.first_name ?? '',
    last_name: contact?.last_name ?? '',
    middle_name: contact?.middle_name ?? '',
    position: contact?.position ?? '',
    company_id: contact?.company_id ? String(contact.company_id) : '',
    status_id: String(contact?.status_id ?? defaultStatus?.id ?? ''),
    permission_status: (contact?.permission_status ?? 'unknown') as FormValues['permission_status'],
    permission_basis: contact?.permission_basis ?? '',
    source: contact?.source ?? '',
    phone: contact?.phone ?? '',
    website: contact?.website ?? '',
    additional_emails: contact?.additional_emails.join('\n') ?? '',
    tags: contact?.tags.map((tag) => tag.name).join(', ') ?? '',
    notes: contact?.notes ?? '',
  }
}

function KanbanBoard({ contacts, statuses, onOpen }: { contacts: Contact[]; statuses: Status[]; onOpen: (id: number) => void }) {
  return (
    <div className="flex gap-3 overflow-x-auto pb-4">
      {statuses.map((status) => {
        const cards = contacts.filter((contact) => contact.status_id === status.id)
        return (
          <div key={status.id} className="w-[240px] shrink-0 rounded-lg border border-line bg-surface">
            <div className="flex items-center justify-between border-b border-line px-3 py-2">
              <div className="flex items-center gap-1.5 text-[11px] font-semibold">
                <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: status.color }} />
                {status.name}
              </div>
              <span className="numeric text-[10px] text-faint">{cards.length}</span>
            </div>
            <div className="max-h-[calc(100vh-280px)] min-h-[100px] space-y-2 overflow-y-auto p-2">
              {cards.map((contact) => (
                <button
                  key={contact.id}
                  onClick={() => onOpen(contact.id)}
                  className="w-full rounded-md border border-line bg-elevated/40 p-2 text-left transition-colors hover:border-faint/40 hover:bg-elevated"
                >
                  <div className="truncate text-[11.5px] font-semibold">{contact.full_name || contact.email}</div>
                  <div className="mt-0.5 truncate font-mono text-[9.5px] text-faint">{contact.email}</div>
                  {contact.company ? <div className="mt-1 truncate text-[10px] text-muted">{contact.company.name}</div> : null}
                </button>
              ))}
              {cards.length === 0 ? <p className="px-1 py-4 text-center text-[10px] text-faint">Нет контактов</p> : null}
            </div>
          </div>
        )
      })}
    </div>
  )
}

function GrantDialog({
  open,
  count,
  onClose,
  onGrant,
}: {
  open: boolean
  count: number
  onClose: () => void
  onGrant: (basis: string) => void
}) {
  const [basis, setBasis] = React.useState('')
  const [error, setError] = React.useState('')
  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()}>
      <DialogContent size="sm">
        <DialogHeader>
          <DialogTitle>Подтвердить разрешение</DialogTitle>
          <DialogDescription>
            Для {count} контактов будет зафиксировано основание. Не подтверждайте согласие без документального основания.
          </DialogDescription>
        </DialogHeader>
        <DialogBody>
          <Field label="Основание *" error={error}>
            <Input value={basis} onChange={(event) => setBasis(event.target.value)} placeholder="Заявка, договор, публичный опт-ин…" />
          </Field>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            Отмена
          </Button>
          <Button
            variant="primary"
            onClick={() => {
              if (!basis.trim()) {
                setError('Укажите основание')
                return
              }
              onGrant(basis.trim())
            }}
          >
            Подтвердить
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

