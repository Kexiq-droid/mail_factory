import * as React from 'react'
import { useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Archive,
  ArrowLeft,
  ArrowRight,
  CheckCircle2,
  CirclePause,
  Copy,
  MoreHorizontal,
  Pause,
  Play,
  Plus,
  Send,
  Sparkles,
  Users,
  XCircle,
} from 'lucide-react'
import { toast } from 'sonner'
import { del, get, post, qs } from '@/lib/api'
import type { AIDraft, Campaign, CampaignDetail, Contact, EmailAccount, Options, Page, Template, Workflow, WorkflowEdge, WorkflowNode } from '@/lib/types'
import { cn } from '@/lib/cn'
import { formatDateTime, num, relativeTime } from '@/lib/format'
import { useApp } from '@/app/AppProvider'
import {
  Badge,
  Button,
  Card,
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
  Input,
  NativeSelect,
  PageHeader,
  Progress,
  Skeleton,
} from '@/components/ui'

const statusLabels: Record<string, string> = {
  draft: 'Черновик', scheduled: 'Запланирована', running: 'Идёт', paused: 'Пауза', waiting: 'Ожидание',
  completed: 'Завершена', failed: 'Ошибка', cancelled: 'Отменена', archived: 'Архив',
}

export function CampaignsPage() {
  const { timezone, bootstrap } = useApp()
  const queryClient = useQueryClient()
  const [status, setStatus] = React.useState('all')
  const [searchParams, setSearchParams] = useSearchParams()
  const [wizardOpen, setWizardOpen] = React.useState(searchParams.get('new') === '1')
  const [detailID, setDetailID] = React.useState<number | null>(null)

  const query = useQuery({
    queryKey: ['campaigns', status],
    queryFn: () => get<Campaign[]>(`/api/campaigns${qs({ status })}`),
    refetchInterval: 20_000,
  })
  const options = useQuery({ queryKey: ['options'], queryFn: () => get<Options>('/api/options') })
  const templates = useQuery({ queryKey: ['templates'], queryFn: () => get<Template[]>('/api/templates') })
  const workflows = useQuery({ queryKey: ['workflows'], queryFn: () => get<Workflow[]>('/api/workflows') })

  const action = useMutation({
    mutationFn: ({ id, name }: { id: number; name: string }) => post(`/api/campaigns/${id}/${name}`),
    onSuccess: (_, vars) => {
      toast.success(vars.name === 'start' ? 'Кампания запущена' : vars.name === 'pause' ? 'Кампания приостановлена' : vars.name === 'resume' ? 'Кампания возобновлена' : 'Готово')
      void queryClient.invalidateQueries({ queryKey: ['campaigns'] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Действие не выполнено'),
  })
  const duplicate = useMutation({
    mutationFn: (id: number) => post<Campaign>(`/api/campaigns/${id}/duplicate`),
    onSuccess: () => {
      toast.success('Кампания скопирована')
      void queryClient.invalidateQueries({ queryKey: ['campaigns'] })
    },
  })
  const archive = useMutation({
    mutationFn: (id: number) => del(`/api/campaigns/${id}`),
    onSuccess: () => {
      toast.success('Кампания архивирована')
      void queryClient.invalidateQueries({ queryKey: ['campaigns'] })
    },
  })

  React.useEffect(() => {
    if (searchParams.get('new') === '1') {
      setWizardOpen(true)
      const next = new URLSearchParams(searchParams)
      next.delete('new')
      setSearchParams(next, { replace: true })
    }
  }, [searchParams, setSearchParams])

  const items = query.data ?? []
  return (
    <div className="animate-fade-up">
      <PageHeader
        title="Кампании"
        description="Последовательности писем, версии сценария и персистентная очередь. Отправка только для подтверждённых контактов."
        actions={
          <Button size="sm" variant="primary" onClick={() => setWizardOpen(true)}>
            <Plus className="h-3.5 w-3.5" /> Новая кампания
          </Button>
        }
      />

      {!bootstrap.settings['unsubscribe.public_base_url'] ? (
        <div className="mb-3 rounded-md border border-warning/25 bg-warning/[0.06] px-3 py-2 text-[10.5px] leading-relaxed text-warning">
          Публичная ссылка отписки не настроена. В письма не будет добавлен List-Unsubscribe. Укажите HTTPS reverse proxy/tunnel в Настройках → Отправка.
        </div>
      ) : null}

      <div className="mb-3 flex flex-wrap items-center gap-2">
        <div className="flex flex-wrap items-center gap-0.5 rounded-md border border-line bg-surface p-0.5">
          {['all', 'draft', 'running', 'paused', 'completed', 'cancelled'].map((value) => (
            <button
              key={value}
              onClick={() => setStatus(value)}
              className={cn('h-6 rounded px-2 text-[10.5px] font-semibold', status === value ? 'bg-elevated text-ink' : 'text-faint hover:text-muted')}
            >
              {value === 'all' ? 'Все' : statusLabels[value]}
            </button>
          ))}
        </div>
        <div className="ml-auto text-[10.5px] text-faint">
          Активных: <span className="numeric text-ink">{items.filter((c) => ['running', 'scheduled', 'waiting'].includes(c.status)).length}</span>
        </div>
      </div>

      {query.isLoading ? (
        <div className="space-y-2">{Array.from({ length: 5 }).map((_, index) => <Skeleton key={index} className="h-[76px]" />)}</div>
      ) : items.length === 0 ? (
        <Card>
          <EmptyState
            icon={<Send className="h-4 w-4" />}
            title={status === 'all' ? 'Кампаний пока нет' : 'В этом статусе кампаний нет'}
            description="Создайте кампанию: выберите аудиторию, сценарий, аккаунты и шаблон. Перед запуском проверяются разрешения и стоп-лист."
            action={<Button size="sm" variant="primary" onClick={() => setWizardOpen(true)}><Plus className="h-3.5 w-3.5" /> Создать кампанию</Button>}
          />
        </Card>
      ) : (
        <div className="space-y-2">
          {items.map((campaign) => (
            <Card key={campaign.id} className="group cursor-pointer px-4 py-3 transition-colors hover:border-faint/50" onClick={() => setDetailID(campaign.id)}>
              <div className="flex flex-wrap items-center gap-3">
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    <span className="truncate text-[13px] font-semibold">{campaign.name}</span>
                    <Status status={campaign.status} />
                    {campaign.paused_reason ? <span className="truncate text-[10px] text-warning">{campaign.paused_reason}</span> : null}
                  </div>
                  <div className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1 text-[10px] text-faint">
                    <span><span className="numeric text-muted">{num(campaign.contact_count)}</span> контактов</span>
                    <span><span className="numeric text-muted">{num(campaign.sent_count)}</span> отправлено</span>
                    <span><span className="numeric text-muted">{num(campaign.reply_count)}</span> ответов</span>
                    <span>{campaign.account_count} аккаунтов</span>
                    <span>обновлена {relativeTime(campaign.updated_at)}</span>
                  </div>
                </div>
                <div className="flex items-center gap-2" onClick={(event) => event.stopPropagation()}>
                  {campaign.status === 'running' || campaign.status === 'scheduled' || campaign.status === 'waiting' ? (
                    <Button size="sm" variant="secondary" onClick={() => action.mutate({ id: campaign.id, name: 'pause' })}>
                      <Pause className="h-3 w-3" /> Пауза
                    </Button>
                  ) : null}
                  {campaign.status === 'paused' ? (
                    <Button size="sm" variant="secondary" onClick={() => action.mutate({ id: campaign.id, name: 'resume' })}>
                      <Play className="h-3 w-3" /> Продолжить
                    </Button>
                  ) : null}
                  {campaign.status === 'draft' || campaign.status === 'failed' ? (
                    <Button size="sm" variant="primary" onClick={() => action.mutate({ id: campaign.id, name: 'start' })}>
                      <Play className="h-3 w-3" /> Запустить
                    </Button>
                  ) : null}
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <button className="grid h-7 w-7 place-items-center rounded text-faint hover:bg-elevated hover:text-ink" aria-label="Действия">
                        <MoreHorizontal className="h-4 w-4" />
                      </button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                      <DropdownMenuItem onSelect={() => setDetailID(campaign.id)}>Открыть</DropdownMenuItem>
                      <DropdownMenuItem onSelect={() => duplicate.mutate(campaign.id)}><Copy className="h-3.5 w-3.5" /> Дублировать</DropdownMenuItem>
                      {!['completed', 'cancelled', 'archived'].includes(campaign.status) ? (
                        <DropdownMenuItem destructive onSelect={() => { if (confirm('Отменить кампанию? Ожидающие письма будут отменены.')) action.mutate({ id: campaign.id, name: 'cancel' }) }}>
                          <XCircle className="h-3.5 w-3.5" /> Отменить
                        </DropdownMenuItem>
                      ) : null}
                      <DropdownMenuItem destructive onSelect={() => archive.mutate(campaign.id)}><Archive className="h-3.5 w-3.5" /> В архив</DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
              </div>
            </Card>
          ))}
        </div>
      )}

      <CampaignWizard
        open={wizardOpen}
        onClose={() => setWizardOpen(false)}
        templates={templates.data ?? []}
        workflows={workflows.data ?? []}
        accounts={options.data?.accounts ?? []}
        timezone={timezone}
        onCreated={(id) => {
          setWizardOpen(false)
          void queryClient.invalidateQueries({ queryKey: ['campaigns'] })
          setDetailID(id)
        }}
      />
      <CampaignDetailDialog campaignID={detailID} onClose={() => setDetailID(null)} />
    </div>
  )
}

function Status({ status }: { status: string }) {
  const variant = status === 'running' ? 'success' : status === 'paused' ? 'warning' : status === 'completed' ? 'info' : status === 'failed' || status === 'cancelled' ? 'danger' : 'default'
  return <Badge variant={variant}>{statusLabels[status] ?? status}</Badge>
}

function CampaignWizard({
  open,
  onClose,
  templates,
  workflows,
  accounts,
  timezone,
  onCreated,
}: {
  open: boolean
  onClose: () => void
  templates: Template[]
  workflows: Workflow[]
  accounts: EmailAccount[]
  timezone: string
  onCreated: (id: number) => void
}) {
  const [step, setStep] = React.useState(0)
  const [name, setName] = React.useState('')
  const [templateID, setTemplateID] = React.useState<number>(templates[0]?.id ?? 0)
  const [workflowID, setWorkflowID] = React.useState<number>(0)
  const [followup, setFollowup] = React.useState(true)
  const [waitDays, setWaitDays] = React.useState(5)
  const [selectAll, setSelectAll] = React.useState(true)
  const [selectedContacts, setSelectedContacts] = React.useState<number[]>([])
  const [selectedAccounts, setSelectedAccounts] = React.useState<number[]>(accounts.filter((a) => a.status === 'connected').map((a) => a.id))
  const [startNow, setStartNow] = React.useState(true)
  const [starting, setStarting] = React.useState(false)
  const [search, setSearch] = React.useState('')

  const contacts = useQuery({
    queryKey: ['campaign-audience', search],
    queryFn: () => get<Page<Contact>>(`/api/contacts${qs({ permission: 'granted', page_size: 200, q: search })}`),
    enabled: open && step === 1,
  })
  const totalAvailable = contacts.data?.total ?? 0

  React.useEffect(() => {
    if (!open) {
      setStep(0)
      setName('')
      setTemplateID(templates[0]?.id ?? 0)
      setWorkflowID(0)
      setFollowup(true)
      setWaitDays(5)
      setSelectAll(true)
      setSelectedContacts([])
      setSelectedAccounts(accounts.filter((a) => a.status === 'connected').map((a) => a.id))
      setStartNow(true)
      setSearch('')
    }
  }, [open, templates, accounts])

  React.useEffect(() => {
    if (!templateID && templates[0]) setTemplateID(templates[0].id)
  }, [templates, templateID])

  const connectedAccounts = accounts.filter((account) => account.status === 'connected' && account.enabled)
  const canCreate = name.trim() && (workflowID > 0 || templateID > 0) && (selectAll ? totalAvailable > 0 : selectedContacts.length > 0) && selectedAccounts.length > 0

  const create = async () => {
    if (!canCreate) return
    setStarting(true)
    try {
      let workflow = workflowID
      if (!workflow) {
        const nodes: WorkflowNode[] = [
          { node_key: 'start', node_type: 'start', config_json: '{}', position_x: 40, position_y: 160 },
          { node_key: 'send_1', node_type: 'send_email', config_json: JSON.stringify({ template_id: templateID }), position_x: 260, position_y: 160 },
        ]
        const edges: WorkflowEdge[] = [{ edge_key: 'e_start', source_key: 'start', target_key: 'send_1', condition_json: '{}' }]
        if (followup) {
          nodes.push(
            { node_key: 'wait_1', node_type: 'wait', config_json: JSON.stringify({ days: waitDays }), position_x: 480, position_y: 160 },
            { node_key: 'reply_1', node_type: 'check_reply', config_json: '{}', position_x: 700, position_y: 160 },
            { node_key: 'send_2', node_type: 'send_email', config_json: JSON.stringify({ template_id: templateID }), position_x: 920, position_y: 160 },
            { node_key: 'end', node_type: 'end', config_json: '{}', position_x: 1140, position_y: 160 },
          )
          edges.push(
            { edge_key: 'e_wait', source_key: 'send_1', target_key: 'wait_1', condition_json: '{}' },
            { edge_key: 'e_reply', source_key: 'wait_1', target_key: 'reply_1', condition_json: '{}' },
            { edge_key: 'e_follow', source_key: 'reply_1', target_key: 'send_2', condition_json: '{}' },
            { edge_key: 'e_end', source_key: 'send_2', target_key: 'end', condition_json: '{}' },
          )
        } else {
          nodes.push({ node_key: 'end', node_type: 'end', config_json: '{}', position_x: 520, position_y: 160 })
          edges.push({ edge_key: 'e_end', source_key: 'send_1', target_key: 'end', condition_json: '{}' })
        }
        const createdWorkflow = await post<Workflow>('/api/workflows', {
          name: `${name} — сценарий`, description: 'Создан мастером кампании', status: 'active',
          nodes, edges,
        })
        workflow = createdWorkflow.id
      }
      const campaign = await post<Campaign>('/api/campaigns', {
        name,
        workflow_id: workflow,
        template_id: templateID || null,
        contact_ids: selectAll ? [] : selectedContacts,
        select_all_available: selectAll,
        account_ids: selectedAccounts,
        segment_json: '{}',
        settings_json: JSON.stringify({ followup, wait_days: waitDays }),
        timezone,
        start_at: '',
        end_at: '',
      })
      if (startNow) {
        const started = await post<Campaign>(`/api/campaigns/${campaign.id}/start`)
        if (started.status === 'paused') toast.warning('Кампания создана, но приостановлена: проверьте аккаунты')
        else toast.success('Кампания запущена')
      } else {
        toast.success('Кампания создана как черновик')
      }
      onCreated(campaign.id)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось создать кампанию')
    } finally {
      setStarting(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()}>
      <DialogContent size="xl" aria-describedby={undefined}>
        <DialogHeader>
          <DialogTitle>Новая кампания</DialogTitle>
          <DialogDescription>Мастер проверит аудиторию, аккаунты и зафиксирует версию сценария при запуске.</DialogDescription>
        </DialogHeader>
        <div className="flex items-center gap-2 border-b border-line px-5 py-2">
          <Progress value={((step + 1) / 4) * 100} className="h-1" />
          <span className="numeric text-[9px] text-faint">{step + 1} / 4</span>
          <div className="ml-3 flex gap-2 text-[10px] text-faint">
            {['Параметры', 'Аудитория', 'Аккаунты', 'Проверка'].map((label, index) => (
              <span key={label} className={index === step ? 'font-semibold text-ink' : ''}>{label}</span>
            ))}
          </div>
        </div>
        <DialogBody className="min-h-[380px]">
          {step === 0 ? (
            <div className="space-y-4">
              <Field label="Название кампании *">
                <Input value={name} onChange={(event) => setName(event.target.value)} autoFocus placeholder="Производственные компании — ноябрь" />
              </Field>
              <Field label="Сценарий">
                <NativeSelect value={String(workflowID)} onChange={(event) => setWorkflowID(Number(event.target.value))}>
                  <option value="0">Создать простую последовательность</option>
                  {workflows.map((workflow) => <option key={workflow.id} value={workflow.id}>{workflow.name} · v{workflow.current_version}</option>)}
                </NativeSelect>
              </Field>
              {workflowID === 0 ? (
                <>
                  <Field label="Шаблон письма *">
                    <NativeSelect value={String(templateID)} onChange={(event) => setTemplateID(Number(event.target.value))}>
                      <option value="0">Выберите шаблон</option>
                      {templates.map((template) => <option key={template.id} value={template.id}>{template.name}</option>)}
                    </NativeSelect>
                  </Field>
                  <label className="flex items-start justify-between gap-3 rounded-md border border-line px-3 py-2.5">
                    <div>
                      <div className="text-[11.5px] font-semibold">Повторное письмо</div>
                      <div className="text-[10px] text-faint">После ожидания и проверки ответа. Без бесконечных циклов.</div>
                    </div>
                    <Checkbox checked={followup} onCheckedChange={(checked) => setFollowup(Boolean(checked))} />
                  </label>
                  {followup ? (
                    <Field label="Ожидание перед повторным письмом, дней">
                      <Input type="number" min={1} max={60} value={waitDays} onChange={(event) => setWaitDays(Math.max(1, Number(event.target.value)))} />
                    </Field>
                  ) : null}
                </>
              ) : null}
              <div className="rounded-md border border-line bg-elevated/40 px-3 py-2 text-[10.5px] leading-relaxed text-muted">
                При запуске версия шаблона и сценария фиксируется. Последующие изменения шаблона не меняют уже подготовленные письма.
              </div>
            </div>
          ) : null}

          {step === 1 ? (
            <div className="space-y-3">
              <div className="flex items-center justify-between rounded-md border border-line px-3 py-2.5">
                <div>
                  <div className="text-[11.5px] font-semibold">Все доступные контакты</div>
                  <div className="text-[10px] text-faint">Подтверждённое разрешение, без стоп-листа и архива · {totalAvailable} записей</div>
                </div>
                <Checkbox checked={selectAll} onCheckedChange={(checked) => setSelectAll(Boolean(checked))} />
              </div>
              {!selectAll ? (
                <>
                  <Input value={search} onChange={(event) => setSearch(event.target.value)} placeholder="Поиск по контактам…" />
                  <div className="max-h-[300px] overflow-y-auto rounded-md border border-line">
                    {contacts.isLoading ? <div className="p-3"><Skeleton className="h-20" /></div> : contacts.data?.items.map((contact) => (
                      <label key={contact.id} className="flex items-center gap-2 border-b border-line/60 px-3 py-2 last:border-0 hover:bg-elevated/40">
                        <Checkbox
                          checked={selectedContacts.includes(contact.id)}
                          onCheckedChange={(checked) => setSelectedContacts((current) => checked ? [...current, contact.id] : current.filter((id) => id !== contact.id))}
                        />
                        <div className="min-w-0 flex-1">
                          <div className="truncate text-[11.5px] font-semibold">{contact.full_name || contact.email}</div>
                          <div className="truncate font-mono text-[9.5px] text-faint">{contact.email}</div>
                        </div>
                        <span className="text-[9.5px] text-faint">{contact.company?.name ?? ''}</span>
                      </label>
                    ))}
                  </div>
                  <div className="text-[10px] text-faint">Выбрано: {selectedContacts.length}. Показаны первые 200; для больших баз используйте «Все доступные».</div>
                </>
              ) : null}
              <div className="rounded-md border border-warning/25 bg-warning/[0.06] px-3 py-2 text-[10.5px] leading-relaxed text-warning">
                Контакты без подтверждённого разрешения и адреса из стоп-листа исключаются автоматически. Повторная проверка выполняется перед каждым письмом.
              </div>
            </div>
          ) : null}

          {step === 2 ? (
            <div className="space-y-3">
              {connectedAccounts.length === 0 ? (
                <EmptyState
                  icon={<Users className="h-4 w-4" />}
                  title="Нет подключённых аккаунтов"
                  description="Сначала подключите SMTP/IMAP-аккаунт и успешно проверьте его."
                  action={<Button size="sm" variant="primary" onClick={() => (window.location.href = '/accounts')}>К аккаунтам</Button>}
                />
              ) : (
                connectedAccounts.map((account) => (
                  <label key={account.id} className="flex items-center gap-2 rounded-md border border-line px-3 py-2.5">
                    <Checkbox
                      checked={selectedAccounts.includes(account.id)}
                      onCheckedChange={(checked) => setSelectedAccounts((current) => checked ? [...current, account.id] : current.filter((id) => id !== account.id))}
                    />
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-[11.5px] font-semibold">{account.email}</div>
                      <div className="text-[10px] text-faint">{account.display_name} · {account.sent_today}/{account.daily_limit} сегодня · {account.provider}</div>
                    </div>
                    <Badge variant="success">подключён</Badge>
                  </label>
                ))
              )}
              <p className="text-[10px] leading-relaxed text-faint">
                Аккаунт не переключается автоматически при блокировке провайдера. Более строгие лимиты провайдера и часовой пояс аккаунта соблюдаются.
              </p>
            </div>
          ) : null}

          {step === 3 ? (
            <div className="space-y-4">
              <div className="rounded-md border border-line bg-elevated/40 p-4">
                <div className="eyebrow mb-2">Проверка перед запуском</div>
                <div className="space-y-1.5 text-[11px]">
                  <CheckRow ok={Boolean(name.trim())} label="Название кампании" />
                  <CheckRow ok={workflowID > 0 || templateID > 0} label="Сценарий и шаблон" />
                  <CheckRow ok={selectAll ? totalAvailable > 0 : selectedContacts.length > 0} label={`Аудитория: ${selectAll ? totalAvailable : selectedContacts.length}`} />
                  <CheckRow ok={selectedAccounts.length > 0} label={`Аккаунты: ${selectedAccounts.length}`} />
                  <CheckRow ok={Boolean(workflowID > 0 || templateID > 0)} label="Версия шаблона будет зафиксирована при запуске" />
                </div>
              </div>
              <label className="flex items-start justify-between gap-3 rounded-md border border-line px-3 py-2.5">
                <div>
                  <div className="text-[11.5px] font-semibold">Запустить сразу</div>
                  <div className="text-[10px] text-faint">Иначе кампания сохранится как черновик.</div>
                </div>
                <Checkbox checked={startNow} onCheckedChange={(checked) => setStartNow(Boolean(checked))} />
              </label>
              <div className="rounded-md border border-danger/20 bg-danger/[0.04] px-3 py-2 text-[10.5px] leading-relaxed text-muted">
                Проверьте, что у вас есть законное основание для коммуникации. Публичная ссылка отписки в локальной сборке не создаётся;
                кампании, которым необходима такая ссылка, будут отклонены. Отказ обрабатывается через входящий ответ и стоп-лист.
              </div>
            </div>
          ) : null}
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>Отмена</Button>
          {step > 0 ? <Button variant="secondary" onClick={() => setStep((value) => value - 1)}><ArrowLeft className="h-3.5 w-3.5" /> Назад</Button> : null}
          {step < 3 ? (
            <Button
              variant="primary"
              disabled={(step === 0 && (!name.trim() || (workflowID === 0 && !templateID))) || (step === 1 && !selectAll && selectedContacts.length === 0)}
              onClick={() => setStep((value) => value + 1)}
            >
              Далее <ArrowRight className="h-3.5 w-3.5" />
            </Button>
          ) : (
            <Button variant="primary" loading={starting} disabled={!canCreate} onClick={() => void create()}>
              <Send className="h-3.5 w-3.5" /> Создать и запустить
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function CheckRow({ ok, label }: { ok: boolean; label: string }) {
  return (
    <div className="flex items-center gap-2">
      {ok ? <CheckCircle2 className="h-3.5 w-3.5 text-success" /> : <CirclePause className="h-3.5 w-3.5 text-warning" />}
      <span className={ok ? 'text-ink' : 'text-warning'}>{label}</span>
    </div>
  )
}

function CampaignDetailDialog({ campaignID, onClose }: { campaignID: number | null; onClose: () => void }) {
  const { timezone } = useApp()
  const queryClient = useQueryClient()
  const query = useQuery({
    queryKey: ['campaign', campaignID],
    queryFn: () => get<{ campaign: CampaignDetail; progress: { completed: number; total: number } }>(`/api/campaigns/${campaignID}`),
    enabled: Boolean(campaignID),
    refetchInterval: 10_000,
  })
  const action = useMutation({
    mutationFn: ({ name }: { name: string }) => post(`/api/campaigns/${campaignID}/${name}`),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['campaign', campaignID] })
      void queryClient.invalidateQueries({ queryKey: ['campaigns'] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Действие не выполнено'),
  })
  const aiDrafts = useQuery({
    queryKey: ['campaign-ai-drafts', campaignID],
    queryFn: () => get<AIDraft[]>(`/api/campaigns/${campaignID}/ai-drafts`),
    enabled: Boolean(campaignID),
    refetchInterval: 10_000,
  })
  const draftAction = useMutation({
    mutationFn: ({ id, action: draftActionName }: { id: number; action: 'approve' | 'reject' }) =>
      post(`/api/campaigns/${campaignID}/ai-drafts/${id}/${draftActionName}`),
    onSuccess: (_, vars) => {
      toast.success(vars.action === 'approve' ? 'Черновик согласован' : 'Черновик отклонён')
      void queryClient.invalidateQueries({ queryKey: ['campaign-ai-drafts', campaignID] })
      void queryClient.invalidateQueries({ queryKey: ['campaign', campaignID] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось обработать черновик'),
  })
  const batchDraftAction = useMutation({
    mutationFn: (action: 'approve' | 'reject') =>
      post(`/api/campaigns/${campaignID}/ai-drafts/${action}-all`),
    onSuccess: (_, action) => {
      toast.success(action === 'approve' ? 'Все черновики согласованы' : 'Все черновики отклонены')
      void queryClient.invalidateQueries({ queryKey: ['campaign-ai-drafts', campaignID] })
      void queryClient.invalidateQueries({ queryKey: ['campaign', campaignID] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось обработать черновики'),
  })
  const detail = query.data?.campaign
  return (
    <Dialog open={Boolean(campaignID)} onOpenChange={(value) => !value && onClose()}>
      <DialogContent
        className="!left-auto !right-0 !top-0 !h-screen !max-h-screen !w-[640px] !max-w-[96vw] !translate-x-0 !translate-y-0 !rounded-none !border-y-0 !border-r-0"
        aria-describedby={undefined}
      >
        {query.isLoading ? <div className="p-5"><Skeleton className="h-24" /></div> : !detail ? <EmptyState title="Кампания не найдена" /> : (
          <div className="flex h-full flex-col">
            <div className="border-b border-line px-5 py-4 pr-12">
              <div className="flex items-start justify-between gap-3">
                <div>
                  <div className="flex items-center gap-2">
                    <h2 className="text-[17px] font-semibold tracking-[-0.03em]">{detail.name}</h2>
                    <Status status={detail.status} />
                  </div>
                  <p className="mt-1 text-[10.5px] text-faint">
                    Версия {detail.current_version} · обновлена {formatDateTime(detail.updated_at, timezone)}
                    {detail.paused_reason ? ` · ${detail.paused_reason}` : ''}
                  </p>
                </div>
                <div className="flex gap-1">
                  {detail.status === 'running' ? <Button size="sm" variant="secondary" onClick={() => action.mutate({ name: 'pause' })}><Pause className="h-3 w-3" /> Пауза</Button> : null}
                  {detail.status === 'paused' ? <Button size="sm" variant="secondary" onClick={() => action.mutate({ name: 'resume' })}><Play className="h-3 w-3" /> Продолжить</Button> : null}
                  {detail.status === 'draft' ? <Button size="sm" variant="primary" onClick={() => action.mutate({ name: 'start' })}><Play className="h-3 w-3" /> Запустить</Button> : null}
                </div>
              </div>
            </div>
            <div className="flex-1 overflow-y-auto p-5">
              <div className="grid grid-cols-4 gap-2">
                <Metric label="Контакты" value={num(detail.contact_count)} />
                <Metric label="Отправлено" value={num(detail.sent_count)} />
                <Metric label="Ответы" value={num(detail.reply_count)} />
                <Metric label="Аккаунты" value={num(detail.account_count)} />
              </div>
              <div className="mt-4">
                <div className="mb-1 flex justify-between text-[10.5px] text-muted">
                  <span>Прогресс сценария</span>
                  <span className="numeric">{query.data?.progress.completed ?? 0} / {query.data?.progress.total ?? 0}</span>
                </div>
                <Progress value={query.data?.progress.total ? (query.data.progress.completed / query.data.progress.total) * 100 : 0} />
              </div>
              <div className="mt-5">
                <div className="mb-2 text-[12px] font-semibold">Аккаунты</div>
                <div className="flex flex-wrap gap-1.5">
                  {detail.accounts.map((account) => (
                    <Badge key={account.id} variant={account.status === 'connected' ? 'success' : 'warning'}>{account.email}</Badge>
                  ))}
                  {detail.accounts.length === 0 ? <span className="text-[10.5px] text-faint">Нет аккаунтов</span> : null}
                </div>
              </div>
              {aiDrafts.data?.length ? (
                <div className="mt-5">
                  <div className="mb-2 flex items-center justify-between">
                    <div className="flex items-center gap-1.5 text-[12px] font-semibold"><Sparkles className="h-3.5 w-3.5 text-info" /> ИИ-черновики</div>
                    <div className="flex items-center gap-1.5">
                      {aiDrafts.data.some((draft) => draft.status === 'draft') ? (
                        <>
                          <Button size="sm" variant="secondary" loading={batchDraftAction.isPending} onClick={() => batchDraftAction.mutate('approve')}>Согласовать все</Button>
                          <Button size="sm" variant="ghost" onClick={() => batchDraftAction.mutate('reject')}>Отклонить все</Button>
                        </>
                      ) : null}
                      <Badge variant="outline">{aiDrafts.data.length}</Badge>
                    </div>
                  </div>
                  <div className="space-y-2">
                    {aiDrafts.data.map((draft) => (
                      <div key={draft.id} className="rounded-md border border-line bg-elevated/30 p-3">
                        <div className="flex items-start justify-between gap-2">
                          <div className="min-w-0">
                            <div className="truncate text-[11.5px] font-semibold">{draft.subject || 'Без темы'}</div>
                            <div className="mt-0.5 text-[9px] text-faint">контакт #{draft.contact_id} · {draft.provider || 'AI'} {draft.model}</div>
                          </div>
                          <Badge variant={draft.status === 'approved' ? 'success' : draft.status === 'rejected' ? 'danger' : draft.status === 'used' ? 'info' : 'warning'}>{draft.status}</Badge>
                        </div>
                        <p className="mt-1.5 max-h-[64px] overflow-hidden whitespace-pre-wrap text-[10px] leading-relaxed text-muted">{draft.body_text}</p>
                        {draft.status === 'draft' || draft.status === 'rejected' ? (
                          <div className="mt-2 flex gap-1.5">
                            <Button size="sm" variant="primary" loading={draftAction.isPending} onClick={() => draftAction.mutate({ id: draft.id, action: 'approve' })}>Согласовать</Button>
                            {draft.status === 'draft' ? <Button size="sm" variant="ghost" onClick={() => draftAction.mutate({ id: draft.id, action: 'reject' })}>Отклонить</Button> : null}
                          </div>
                        ) : null}
                      </div>
                    ))}
                  </div>
                </div>
              ) : null}
              <div className="mt-5">
                <div className="mb-2 flex items-center justify-between">
                  <div className="text-[12px] font-semibold">Контакты</div>
                  <span className="text-[10px] text-faint">показаны первые {Math.min(500, detail.contacts.length)}</span>
                </div>
                <div className="overflow-hidden rounded-md border border-line">
                  <table className="w-full">
                    <thead><tr className="bg-elevated text-left text-[9px] uppercase tracking-wide text-faint"><th className="px-3 py-2">Контакт</th><th className="px-3 py-2">Этап</th><th className="px-3 py-2">Состояние</th></tr></thead>
                    <tbody>
                      {detail.contacts.slice(0, 500).map((contact) => (
                        <tr key={contact.contact_id} className="border-t border-line/60">
                          <td className="px-3 py-1.5"><div className="truncate text-[11px] font-medium">{contact.full_name || contact.email}</div><div className="truncate font-mono text-[9px] text-faint">{contact.email}</div></td>
                          <td className="px-3 py-1.5 text-[10px] text-muted">{contact.current_node_key || '—'}</td>
                          <td className="px-3 py-1.5"><Badge variant={contact.state === 'completed' ? 'success' : contact.state === 'failed' || contact.state === 'stopped' ? 'danger' : 'default'}>{contact.state}</Badge></td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
            </div>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}

function Metric({ label, value }: { label: string; value: string }) {
  return <div className="rounded-md border border-line px-2.5 py-2"><div className="eyebrow">{label}</div><div className="numeric mt-1 text-[16px] font-medium">{value}</div></div>
}

