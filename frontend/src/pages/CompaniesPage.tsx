import * as React from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Building2, Download, ExternalLink, Globe2, MapPin, MoreHorizontal, Plus, Search, Users, X } from 'lucide-react'
import { toast } from 'sonner'
import { get, post, put, qs } from '@/lib/api'
import type { Company, Contact, Page } from '@/lib/types'
import { formatDate } from '@/lib/format'
import { useApp } from '@/app/AppProvider'
import {
  Avatar,
  Badge,
  Button,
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
  Input,
  NativeSelect,
  PageHeader,
  Pagination,
  Skeleton,
  Textarea,
} from '@/components/ui'

const pageSize = 40

export function CompaniesPage() {
  const { timezone } = useApp()
  const queryClient = useQueryClient()
  const [q, setQ] = React.useState('')
  const deferredQ = React.useDeferredValue(q)
  const [page, setPage] = React.useState(1)
  const [archived, setArchived] = React.useState('')
  const [formOpen, setFormOpen] = React.useState(false)
  const [editing, setEditing] = React.useState<Company | null>(null)
  const [viewing, setViewing] = React.useState<Company | null>(null)

  const query = useQuery({
    queryKey: ['companies', { q: deferredQ, page, archived }],
    queryFn: () => get<Page<Company>>(`/api/companies${qs({ q: deferredQ, page, page_size: pageSize, archived })}`),
  })

  const save = useMutation({
    mutationFn: (payload: Record<string, unknown>) =>
      editing ? put<Company>(`/api/companies/${editing.id}`, payload) : post<Company>('/api/companies', payload),
    onSuccess: () => {
      toast.success(editing ? 'Компания обновлена' : 'Компания создана')
      setFormOpen(false)
      setEditing(null)
      void queryClient.invalidateQueries({ queryKey: ['companies'] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось сохранить компанию'),
  })

  return (
    <div className="animate-fade-up">
      <PageHeader
        title="Компании"
        description="Карточки организаций, связанные контакты и контекст для персонализации."
        actions={
          <>
            <Button
              size="sm"
              variant="secondary"
              onClick={() => (window.location.href = `/api/contacts/export${qs({ q: '' })}`)}
            >
              <Download className="h-3.5 w-3.5" /> Экспорт контактов
            </Button>
            <Button
              size="sm"
              variant="primary"
              onClick={() => {
                setEditing(null)
                setFormOpen(true)
              }}
            >
              <Plus className="h-3.5 w-3.5" /> Новая компания
            </Button>
          </>
        }
      />

      <div className="mb-3 flex flex-wrap items-center gap-2">
        <div className="relative min-w-[220px] flex-1 md:max-w-[340px]">
          <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-faint" />
          <Input
            value={q}
            onChange={(event) => {
              setQ(event.target.value)
              setPage(1)
            }}
            placeholder="Название, ИНН, отрасль, город…"
            className="pl-8"
          />
        </div>
        <NativeSelect
          value={archived}
          onChange={(event) => {
            setArchived(event.target.value)
            setPage(1)
          }}
          className="w-[150px]"
        >
          <option value="">Активные</option>
          <option value="only">Архив</option>
          <option value="all">Все</option>
        </NativeSelect>
        {q ? (
          <Button variant="ghost" size="sm" onClick={() => setQ('')}>
            <X className="h-3.5 w-3.5" /> Сбросить
          </Button>
        ) : null}
      </div>

      <div className="overflow-hidden rounded-lg border border-line bg-surface shadow-card">
        <div className="overflow-x-auto">
          <table className="w-full min-w-[880px]">
            <thead>
              <tr className="border-b border-line bg-elevated/50 text-left text-[9.5px] font-bold uppercase tracking-[0.08em] text-faint">
                <th className="px-4 py-2">Компания</th>
                <th className="px-3 py-2">Отрасль</th>
                <th className="px-3 py-2">Локация</th>
                <th className="px-3 py-2">Контакты</th>
                <th className="px-3 py-2">Теги</th>
                <th className="px-3 py-2">Обновлено</th>
                <th className="px-4 py-2" />
              </tr>
            </thead>
            <tbody>
              {query.isLoading ? (
                Array.from({ length: 7 }).map((_, index) => (
                  <tr key={index} className="border-b border-line/60">
                    {Array.from({ length: 7 }).map((__, cell) => (
                      <td key={cell} className="px-3 py-3">
                        <Skeleton className="h-4 w-full" />
                      </td>
                    ))}
                  </tr>
                ))
              ) : query.data?.items.length ? (
                query.data.items.map((company) => (
                  <tr
                    key={company.id}
                    onClick={() => setViewing(company)}
                    className="cursor-pointer border-b border-line/60 transition-colors last:border-0 hover:bg-elevated/50"
                  >
                    <td className="px-4 py-2.5">
                      <div className="flex items-center gap-2.5">
                        <span className="grid h-7 w-7 shrink-0 place-items-center rounded-md border border-line bg-elevated text-[10px] font-bold text-muted">
                          {company.name.slice(0, 2).toUpperCase()}
                        </span>
                        <div className="min-w-0">
                          <div className="truncate text-[12px] font-semibold">{company.name}</div>
                          {company.website ? <div className="truncate text-[10px] text-faint">{company.website.replace(/^https?:\/\//, '')}</div> : null}
                        </div>
                      </div>
                    </td>
                    <td className="px-3 py-2.5 text-[11.5px] text-muted">{company.industry || '—'}</td>
                    <td className="px-3 py-2.5 text-[11.5px] text-muted">
                      {[company.city, company.country].filter(Boolean).join(', ') || '—'}
                    </td>
                    <td className="px-3 py-2.5">
                      <span className="numeric text-[11.5px]">{company.contact_count}</span>
                    </td>
                    <td className="px-3 py-2.5">
                      <div className="flex flex-wrap gap-1">
                        {company.tags.slice(0, 2).map((tag) => (
                          <Badge key={tag.id}>{tag.name}</Badge>
                        ))}
                        {company.tags.length > 2 ? <span className="text-[9.5px] text-faint">+{company.tags.length - 2}</span> : null}
                      </div>
                    </td>
                    <td className="px-3 py-2.5 text-[10.5px] text-faint">{formatDate(company.updated_at, timezone)}</td>
                    <td className="px-4 py-2.5 text-right">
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
                          <DropdownMenuItem onSelect={() => setViewing(company)}>Открыть</DropdownMenuItem>
                          <DropdownMenuItem
                            onSelect={() => {
                              setEditing(company)
                              setFormOpen(true)
                            }}
                          >
                            Редактировать
                          </DropdownMenuItem>
                        </DropdownMenuContent>
                      </DropdownMenu>
                    </td>
                  </tr>
                ))
              ) : (
                <tr>
                  <td colSpan={7}>
                    <EmptyState
                      icon={<Building2 className="h-4 w-4" />}
                      title={q ? 'Компании не найдены' : 'Компаний пока нет'}
                      description="Компании можно создать вручную или связать с контактами при импорте."
                      action={
                        <Button size="sm" variant="primary" onClick={() => { setEditing(null); setFormOpen(true) }}>
                          <Plus className="h-3.5 w-3.5" /> Новая компания
                        </Button>
                      }
                    />
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
        <Pagination page={page} pageSize={pageSize} total={query.data?.total ?? 0} onPage={setPage} />
      </div>

      <CompanyFormDialog
        open={formOpen}
        onClose={() => {
          setFormOpen(false)
          setEditing(null)
        }}
        company={editing}
        saving={save.isPending}
        onSubmit={(payload) => save.mutate(payload)}
      />
      <CompanyDrawer
        company={viewing}
        onClose={() => setViewing(null)}
        onEdit={(company) => {
          setViewing(null)
          setEditing(company)
          setFormOpen(true)
        }}
      />
    </div>
  )
}

function CompanyFormDialog({
  open,
  onClose,
  company,
  saving,
  onSubmit,
}: {
  open: boolean
  onClose: () => void
  company: Company | null
  saving: boolean
  onSubmit: (payload: Record<string, unknown>) => void
}) {
  const [form, setForm] = React.useState(() => blankCompany(company))
  React.useEffect(() => setForm(blankCompany(company)), [company, open])
  const set = (key: string, value: string) => setForm((current) => ({ ...current, [key]: value }))
  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()}>
      <DialogContent size="lg">
        <DialogHeader>
          <DialogTitle>{company ? 'Редактировать компанию' : 'Новая компания'}</DialogTitle>
          <DialogDescription>Карточка компании используется для персонализации и связи контактов.</DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            if (!form.name.trim()) {
              toast.error('Укажите название компании')
              return
            }
            onSubmit({
              name: form.name,
              inn: form.inn,
              industry: form.industry,
              website: form.website,
              country: form.country,
              city: form.city,
              address: form.address,
              phone: form.phone,
              description: form.description,
              tags: form.tags.split(',').map((tag) => tag.trim()).filter(Boolean),
              custom_fields: company?.custom_fields ?? {},
            })
          }}
        >
          <DialogBody className="grid grid-cols-2 gap-3">
            <Field label="Название *" className="col-span-2">
              <Input value={form.name} onChange={(event) => set('name', event.target.value)} autoFocus placeholder="ООО «Пример»" />
            </Field>
            <Field label="ИНН">
              <Input value={form.inn} onChange={(event) => set('inn', event.target.value)} />
            </Field>
            <Field label="Сфера деятельности">
              <Input value={form.industry} onChange={(event) => set('industry', event.target.value)} placeholder="Производство" />
            </Field>
            <Field label="Сайт">
              <Input value={form.website} onChange={(event) => set('website', event.target.value)} placeholder="https://" />
            </Field>
            <Field label="Телефон">
              <Input value={form.phone} onChange={(event) => set('phone', event.target.value)} />
            </Field>
            <Field label="Страна">
              <Input value={form.country} onChange={(event) => set('country', event.target.value)} />
            </Field>
            <Field label="Город">
              <Input value={form.city} onChange={(event) => set('city', event.target.value)} />
            </Field>
            <Field label="Адрес" className="col-span-2">
              <Input value={form.address} onChange={(event) => set('address', event.target.value)} />
            </Field>
            <Field label="Теги" hint="Через запятую" className="col-span-2">
              <Input value={form.tags} onChange={(event) => set('tags', event.target.value)} />
            </Field>
            <Field label="Описание" className="col-span-2">
              <Textarea value={form.description} onChange={(event) => set('description', event.target.value)} rows={3} />
            </Field>
          </DialogBody>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={onClose}>
              Отмена
            </Button>
            <Button type="submit" variant="primary" loading={saving}>
              Сохранить
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function blankCompany(company: Company | null) {
  return {
    name: company?.name ?? '',
    inn: company?.inn ?? '',
    industry: company?.industry ?? '',
    website: company?.website ?? '',
    country: company?.country ?? '',
    city: company?.city ?? '',
    address: company?.address ?? '',
    phone: company?.phone ?? '',
    description: company?.description ?? '',
    tags: company?.tags.map((tag) => tag.name).join(', ') ?? '',
  }
}

function CompanyDrawer({ company, onClose, onEdit }: { company: Company | null; onClose: () => void; onEdit: (company: Company) => void }) {
  const { timezone } = useApp()
  const contacts = useQuery({
    queryKey: ['company-contacts', company?.id],
    queryFn: () => get<Page<Contact>>(`/api/contacts${qs({ company_id: company?.id, page_size: 100 })}`),
    enabled: Boolean(company?.id),
  })
  return (
    <Dialog open={Boolean(company)} onOpenChange={(value) => !value && onClose()}>
      <DialogContent
        className="!left-auto !right-0 !top-0 !h-screen !max-h-screen !w-[560px] !max-w-[96vw] !translate-x-0 !translate-y-0 !rounded-none !border-y-0 !border-r-0"
        aria-describedby={undefined}
      >
        {company ? (
          <div className="flex h-full flex-col">
            <div className="border-b border-line px-5 py-4 pr-12">
              <div className="flex items-start justify-between gap-3">
                <div>
                  <h2 className="text-[17px] font-semibold tracking-[-0.03em]">{company.name}</h2>
                  <p className="mt-1 text-[11.5px] text-muted">
                    {[company.industry, company.city, company.country].filter(Boolean).join(' · ') || 'Без отрасли и локации'}
                  </p>
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {company.tags.map((tag) => (
                      <Badge key={tag.id}>{tag.name}</Badge>
                    ))}
                  </div>
                </div>
                <Button size="sm" variant="secondary" onClick={() => onEdit(company)}>
                  Редактировать
                </Button>
              </div>
            </div>
            <div className="flex-1 overflow-y-auto p-5">
              <div className="grid grid-cols-2 gap-2">
                <Info icon={<Globe2 className="h-3 w-3" />} label="Сайт" value={company.website || '—'} />
                <Info icon={<MapPin className="h-3 w-3" />} label="Адрес" value={company.address || company.city || '—'} />
                <Info icon={<Building2 className="h-3 w-3" />} label="ИНН" value={company.inn || '—'} />
                <Info label="Телефон" value={company.phone || '—'} />
                <Info label="Создана" value={formatDate(company.created_at, timezone)} />
                <Info label="Обновлена" value={formatDate(company.updated_at, timezone)} />
              </div>
              {company.description ? (
                <p className="mt-4 whitespace-pre-wrap text-[12px] leading-relaxed text-muted">{company.description}</p>
              ) : null}
              <div className="mt-5">
                <div className="mb-2 flex items-center justify-between">
                  <div className="flex items-center gap-1.5 text-[12px] font-semibold">
                    <Users className="h-3.5 w-3.5 text-faint" /> Контакты
                  </div>
                  <span className="numeric text-[10.5px] text-faint">{company.contact_count}</span>
                </div>
                {contacts.isLoading ? (
                  <Skeleton className="h-20" />
                ) : contacts.data?.items.length ? (
                  <div className="space-y-1.5">
                    {contacts.data.items.map((contact) => (
                      <a key={contact.id} href={`/contacts?contact=${contact.id}`} className="flex items-center gap-2 rounded-md border border-line px-2.5 py-2 hover:bg-elevated">
                        <Avatar name={contact.full_name} email={contact.email} />
                        <div className="min-w-0 flex-1">
                          <div className="truncate text-[11.5px] font-semibold">{contact.full_name || 'Без имени'}</div>
                          <div className="truncate text-[9.5px] text-faint">{contact.email}</div>
                        </div>
                        <Badge>{contact.status?.name ?? '—'}</Badge>
                      </a>
                    ))}
                  </div>
                ) : (
                  <p className="rounded-md border border-dashed border-line px-3 py-5 text-center text-[11px] text-faint">Нет связанных контактов</p>
                )}
              </div>
              {company.website ? (
                <a href={company.website} target="_blank" rel="noreferrer noopener" className="mt-4 inline-flex items-center gap-1 text-[11.5px] font-semibold text-accent hover:underline">
                  Открыть сайт <ExternalLink className="h-3 w-3" />
                </a>
              ) : null}
            </div>
          </div>
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

function Info({ icon, label, value }: { icon?: React.ReactNode; label: string; value: string }) {
  return (
    <div className="rounded-md border border-line px-2.5 py-2">
      <div className="mb-1 flex items-center gap-1 text-[9.5px] font-semibold uppercase tracking-wide text-faint">
        {icon} {label}
      </div>
      <div className="truncate text-[11.5px]">{value}</div>
    </div>
  )
}
