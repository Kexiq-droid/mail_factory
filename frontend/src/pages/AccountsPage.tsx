import * as React from 'react'
import { useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AtSign,
  CheckCircle2,
  CircleAlert,
  CirclePause,
  KeyRound,
  MoreHorizontal,
  Plus,
  RefreshCw,
  Send,
  ShieldAlert,
  Trash2,
} from 'lucide-react'
import { toast } from 'sonner'
import { del, get, post, put } from '@/lib/api'
import type { EmailAccount, OAuthGoogleConfig } from '@/lib/types'
import { cn } from '@/lib/cn'
import { formatDateTime, num, relativeTime } from '@/lib/format'
import { useApp } from '@/app/AppProvider'
import { GoogleOAuthDialog } from '@/components/GoogleOAuthDialog'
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
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  EmptyState,
  Field,
  Input,
  NativeSelect,
  PageHeader,
  Progress,
  Skeleton,
  Switch,
  Textarea,
} from '@/components/ui'

type CheckResult = {
  ok: boolean
  message: string
  smtp?: { ok: boolean; stage: string; message: string }
  imap?: { ok: boolean; stage: string; message: string; folders?: { name: string }[] }
}

const providerDefaults: Record<string, { smtpHost: string; smtpPort: number; smtpSecurity: 'starttls' | 'tls'; imapHost: string; imapPort: number; imapSecurity: 'tls' | 'starttls' }> = {
  gmail: { smtpHost: 'smtp.gmail.com', smtpPort: 587, smtpSecurity: 'starttls', imapHost: 'imap.gmail.com', imapPort: 993, imapSecurity: 'tls' },
  yandex: { smtpHost: 'smtp.yandex.ru', smtpPort: 465, smtpSecurity: 'tls', imapHost: 'imap.yandex.ru', imapPort: 993, imapSecurity: 'tls' },
  mailru: { smtpHost: 'smtp.mail.ru', smtpPort: 465, smtpSecurity: 'tls', imapHost: 'imap.mail.ru', imapPort: 993, imapSecurity: 'tls' },
  smtp: { smtpHost: '', smtpPort: 587, smtpSecurity: 'starttls', imapHost: '', imapPort: 993, imapSecurity: 'tls' },
}

export function AccountsPage() {
  const { timezone } = useApp()
  const queryClient = useQueryClient()
  const [searchParams, setSearchParams] = useSearchParams()
  const [formOpen, setFormOpen] = React.useState(false)
  const [oauthOpen, setOAuthOpen] = React.useState(false)
  const [editing, setEditing] = React.useState<EmailAccount | null>(null)
  const [checkResult, setCheckResult] = React.useState<CheckResult | null>(null)
  const [testTarget, setTestTarget] = React.useState<EmailAccount | null>(null)

  const query = useQuery({ queryKey: ['accounts'], queryFn: () => get<EmailAccount[]>('/api/accounts'), refetchInterval: 30_000 })
  const oauthConfig = useQuery({ queryKey: ['oauth-google-config'], queryFn: () => get<OAuthGoogleConfig>('/api/oauth/google/config') })

  React.useEffect(() => {
    if (searchParams.get('new') !== '1') return
    setFormOpen(true)
    const next = new URLSearchParams(searchParams)
    next.delete('new')
    setSearchParams(next, { replace: true })
  }, [searchParams, setSearchParams])

  React.useEffect(() => {
    const result = searchParams.get('oauth')
    if (!result) return
    if (result === 'success') toast.success('Google-аккаунт подключён. Выполните проверку SMTP/IMAP.')
    else toast.error(searchParams.get('message') || 'Не удалось подключить Google-аккаунт')
    const next = new URLSearchParams(searchParams)
    next.delete('oauth')
    next.delete('message')
    setSearchParams(next, { replace: true })
    void queryClient.invalidateQueries({ queryKey: ['accounts'] })
  }, [searchParams, setSearchParams, queryClient])

  const save = useMutation({
    mutationFn: (payload: Record<string, unknown>) =>
      editing ? put<EmailAccount>(`/api/accounts/${editing.id}`, payload) : post<EmailAccount>('/api/accounts', payload),
    onSuccess: () => {
      toast.success(editing ? 'Аккаунт обновлён' : 'Аккаунт добавлен')
      setFormOpen(false)
      setEditing(null)
      void queryClient.invalidateQueries({ queryKey: ['accounts'] })
      void queryClient.invalidateQueries({ queryKey: ['options'] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось сохранить аккаунт'),
  })

  const check = useMutation({
    mutationFn: (id: number) => post<CheckResult>(`/api/accounts/${id}/test`),
    onSuccess: (result) => {
      setCheckResult(result)
      if (result.ok) toast.success('SMTP и IMAP работают')
      else toast.error('Проверка подключения выявила ошибку')
      void queryClient.invalidateQueries({ queryKey: ['accounts'] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Проверка не удалась'),
  })

  const toggle = useMutation({
    mutationFn: ({ id, paused, reason }: { id: number; paused: boolean; reason: string }) =>
      post(`/api/accounts/${id}/pause`, { paused, reason }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['accounts'] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось изменить состояние'),
  })

  const remove = useMutation({
    mutationFn: (id: number) => del(`/api/accounts/${id}`),
    onSuccess: () => {
      toast.success('Аккаунт удалён')
      void queryClient.invalidateQueries({ queryKey: ['accounts'] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось удалить аккаунт'),
  })

  return (
    <div className="animate-fade-up">
      <PageHeader
        title="Почтовые аккаунты"
        description="До 20 ящиков. Пароли и токены хранятся только в защищённом хранилище ОС."
        actions={
          <>
            <Button size="sm" variant="secondary" onClick={() => setOAuthOpen(true)}>
              <KeyRound className="h-3.5 w-3.5" /> Google OAuth
            </Button>
            <Button size="sm" variant="primary" onClick={() => { setEditing(null); setFormOpen(true) }}>
              <Plus className="h-3.5 w-3.5" /> Подключить аккаунт
            </Button>
          </>
        }
      />

      <div className="mb-3 flex items-center gap-2 rounded-md border border-line bg-surface px-3 py-2 text-[11px] text-muted">
        <ShieldAlert className="h-3.5 w-3.5 shrink-0 text-warning" />
        Проверка подключения не отправляет письма. Тестовое письмо доступно только после явного подтверждения.
        Реальная отправка возможна только для контактов с подтверждённым разрешением.
      </div>

      {query.isLoading ? (
        <div className="grid gap-3 lg:grid-cols-2">
          {Array.from({ length: 3 }).map((_, index) => (
            <Skeleton key={index} className="h-[210px]" />
          ))}
        </div>
      ) : query.data?.length ? (
        <div className="grid gap-3 lg:grid-cols-2">
          {query.data.map((account) => {
            const usage = account.daily_limit > 0 ? (account.sent_today / account.daily_limit) * 100 : 0
            return (
              <Card key={account.id} className="overflow-hidden">
                <div className="flex items-start justify-between gap-3 border-b border-line px-4 py-3">
                  <div className="flex min-w-0 items-start gap-2.5">
                    <span className="grid h-9 w-9 shrink-0 place-items-center rounded-md border border-line bg-elevated text-[11px] font-bold uppercase text-muted">
                      {providerShort(account.provider)}
                    </span>
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <p className="truncate text-[13px] font-semibold">{account.email}</p>
                        <StatusBadge status={account.status} />
                      </div>
                      <p className="mt-0.5 truncate text-[10.5px] text-muted">
                        {account.display_name} · {account.provider} · {account.auth_type === 'oauth_google' ? 'OAuth' : 'пароль приложения'}
                      </p>
                    </div>
                  </div>
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <button className="grid h-7 w-7 place-items-center rounded text-faint hover:bg-elevated hover:text-ink" aria-label="Действия">
                        <MoreHorizontal className="h-4 w-4" />
                      </button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                      <DropdownMenuItem onSelect={() => { setEditing(account); setFormOpen(true) }}>
                        Редактировать
                      </DropdownMenuItem>
                      <DropdownMenuItem onSelect={() => check.mutate(account.id)}>
                        <RefreshCw className="h-3.5 w-3.5" /> Проверить подключение
                      </DropdownMenuItem>
                      <DropdownMenuItem onSelect={() => setTestTarget(account)}>
                        <Send className="h-3.5 w-3.5" /> Тестовое письмо
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem
                        onSelect={() => toggle.mutate({ id: account.id, paused: account.status !== 'paused', reason: 'Пауза включена вручную' })}
                      >
                        <CirclePause className="h-3.5 w-3.5" /> {account.status === 'paused' ? 'Возобновить' : 'Приостановить'}
                      </DropdownMenuItem>
                      <DropdownMenuItem
                        destructive
                        onSelect={() => {
                          if (!confirm(`Удалить аккаунт ${account.email}? История отправлений сохранится, если она есть.`)) return
                          remove.mutate(account.id)
                        }}
                      >
                        <Trash2 className="h-3.5 w-3.5" /> Удалить
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
                <div className="space-y-3 px-4 py-3">
                  <div className="grid grid-cols-3 gap-3">
                    <Metric label="Сегодня" value={`${num(account.sent_today)} / ${num(account.daily_limit)}`} hint="исходящих" />
                    <Metric label="За час" value={`${num(account.sent_this_hour)} / ${num(account.hourly_limit)}`} hint="исходящих" />
                    <Metric
                      label="Health"
                      value={account.health_score === null ? '—' : String(account.health_score)}
                      hint={account.health_state === 'insufficient' ? 'недостаточно данных' : 'внутренняя оценка'}
                    />
                  </div>
                  <div>
                    <div className="mb-1 flex items-center justify-between text-[10px] text-faint">
                      <span>Дневной лимит</span>
                      <span className="numeric">{Math.min(100, Math.round(usage))}%</span>
                    </div>
                    <Progress value={usage} />
                  </div>
                  <div className="flex flex-wrap items-center justify-between gap-2 border-t border-line pt-2 text-[10.5px] text-faint">
                    <span>
                      Проверка: {account.last_checked_at ? formatDateTime(account.last_checked_at, timezone) : 'не выполнялась'}
                    </span>
                    <span>Синхронизация: {account.last_sync_at ? relativeTime(account.last_sync_at) : '—'}</span>
                  </div>
                  {account.last_error ? (
                    <div className="flex items-start gap-1.5 rounded-md border border-danger/20 bg-danger/[0.05] px-2 py-1.5 text-[10.5px] text-danger">
                      <CircleAlert className="mt-0.5 h-3 w-3 shrink-0" />
                      <span className="line-clamp-2">{account.last_error}</span>
                    </div>
                  ) : null}
                  <div className="flex items-center gap-2">
                    <Button size="sm" variant="secondary" className="flex-1" loading={check.isPending && check.variables === account.id} onClick={() => check.mutate(account.id)}>
                      <RefreshCw className="h-3 w-3" /> Проверить
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => setTestTarget(account)}>
                      Тест
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => { setEditing(account); setFormOpen(true) }}>
                      Настроить
                    </Button>
                  </div>
                </div>
              </Card>
            )
          })}
        </div>
      ) : (
        <Card>
          <EmptyState
            icon={<AtSign className="h-4 w-4" />}
            title="Нет подключённых аккаунтов"
            description="Подключите Gmail, Яндекс, Mail.ru или универсальный SMTP/IMAP. Для Gmail и Яндекс/MAIL.RU обычно требуется пароль приложения."
            action={
              <Button size="sm" variant="primary" onClick={() => { setEditing(null); setFormOpen(true) }}>
                <Plus className="h-3.5 w-3.5" /> Подключить аккаунт
              </Button>
            }
          />
        </Card>
      )}

      <AccountFormDialog
        open={formOpen}
        onClose={() => { setFormOpen(false); setEditing(null) }}
        account={editing}
        saving={save.isPending}
        onSubmit={(payload) => save.mutate(payload)}
      />
      <GoogleOAuthDialog
        open={oauthOpen}
        onClose={() => setOAuthOpen(false)}
        config={oauthConfig.data}
        onConfigured={() => { void oauthConfig.refetch() }}
      />
      <TestMessageDialog
        account={testTarget}
        onClose={() => setTestTarget(null)}
      />
      <Dialog open={Boolean(checkResult)} onOpenChange={(open) => !open && setCheckResult(null)}>
        <DialogContent size="md">
          <DialogHeader>
            <DialogTitle>Проверка подключения</DialogTitle>
            <DialogDescription>{checkResult?.message}</DialogDescription>
          </DialogHeader>
          <DialogBody className="space-y-3">
            {checkResult?.smtp ? <CheckBlock title="SMTP" ok={checkResult.smtp.ok} message={checkResult.smtp.message} stage={checkResult.smtp.stage} /> : null}
            {checkResult?.imap ? (
              <CheckBlock
                title="IMAP"
                ok={checkResult.imap.ok}
                message={checkResult.imap.message}
                stage={checkResult.imap.stage}
                extra={checkResult.imap.folders?.map((folder) => folder.name).slice(0, 8).join(', ')}
              />
            ) : null}
          </DialogBody>
          <DialogFooter>
            <Button variant="secondary" onClick={() => setCheckResult(null)}>Закрыть</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}

function StatusBadge({ status }: { status: EmailAccount['status'] }) {
  const variant = status === 'connected' ? 'success' : status === 'error' ? 'danger' : status === 'paused' ? 'warning' : 'default'
  return <Badge variant={variant}>{status === 'connected' ? 'подключён' : status === 'error' ? 'ошибка' : status === 'paused' ? 'пауза' : 'не проверен'}</Badge>
}

function Metric({ label, value, hint }: { label: string; value: string; hint: string }) {
  return (
    <div>
      <div className="eyebrow">{label}</div>
      <div className="numeric mt-1 text-[15px] font-medium">{value}</div>
      <div className="text-[9px] text-faint">{hint}</div>
    </div>
  )
}

function providerShort(provider: EmailAccount['provider']) {
  if (provider === 'gmail') return 'GM'
  if (provider === 'yandex') return 'YA'
  if (provider === 'mailru') return 'MR'
  if (provider === 'smtp') return 'SM'
  return 'OT'
}

function CheckBlock({ title, ok, message, stage, extra }: { title: string; ok: boolean; message: string; stage: string; extra?: string }) {
  return (
    <div className={cn('rounded-md border px-3 py-2.5', ok ? 'border-success/20 bg-success/[0.05]' : 'border-danger/20 bg-danger/[0.05]')}>
      <div className="flex items-center gap-2 text-[12px] font-semibold">
        {ok ? <CheckCircle2 className="h-3.5 w-3.5 text-success" /> : <CircleAlert className="h-3.5 w-3.5 text-danger" />}
        {title}
        <Badge variant={ok ? 'success' : 'danger'} className="ml-auto">{stage}</Badge>
      </div>
      <p className="mt-1 text-[11px] leading-relaxed text-muted">{message}</p>
      {extra ? <p className="mt-1 truncate text-[10px] text-faint">Папки: {extra}</p> : null}
    </div>
  )
}

function blankAccount(account: EmailAccount | null): Record<string, unknown> {
  return {
    email: account?.email ?? '',
    display_name: account?.display_name ?? '',
    signature: account?.signature ?? '',
    provider: account?.provider ?? 'gmail',
    auth_type: account?.auth_type ?? 'password',
    username: account?.username ?? '',
    secret: '',
    smtp_host: account?.smtp_host ?? providerDefaults.gmail!.smtpHost,
    smtp_port: account?.smtp_port ?? providerDefaults.gmail!.smtpPort,
    smtp_security: account?.smtp_security ?? providerDefaults.gmail!.smtpSecurity,
    imap_host: account?.imap_host ?? providerDefaults.gmail!.imapHost,
    imap_port: account?.imap_port ?? providerDefaults.gmail!.imapPort,
    imap_security: account?.imap_security ?? providerDefaults.gmail!.imapSecurity,
    daily_limit: account?.daily_limit ?? 100,
    hourly_limit: account?.hourly_limit ?? 20,
    work_days: account?.work_days ?? [1, 2, 3, 4, 5],
    work_start: account?.work_start ?? '09:00',
    work_end: account?.work_end ?? '18:00',
    timezone: account?.timezone ?? 'Europe/Moscow',
    enabled: account?.enabled ?? true,
    warmup_enabled: account?.warmup_enabled ?? false,
  }
}

const timezones = ['Europe/Moscow', 'Europe/Kaliningrad', 'Europe/Samara', 'Asia/Yekaterinburg', 'Asia/Omsk', 'Asia/Novosibirsk', 'Asia/Krasnoyarsk', 'Asia/Irkutsk', 'Asia/Yakutsk', 'Asia/Vladivostok', 'Asia/Magadan', 'Asia/Kamchatka', 'Asia/Almaty', 'Asia/Tbilisi', 'Asia/Dubai', 'Europe/Berlin', 'Europe/London', 'America/New_York']

function AccountFormDialog({
  open,
  onClose,
  account,
  saving,
  onSubmit,
}: {
  open: boolean
  onClose: () => void
  account: EmailAccount | null
  saving: boolean
  onSubmit: (payload: Record<string, unknown>) => void
}) {
  const [form, setForm] = React.useState<Record<string, unknown>>(() => blankAccount(account))
  React.useEffect(() => setForm(blankAccount(account)), [account, open])
  const set = (key: string, value: unknown) => setForm((current) => ({ ...current, [key]: value }))
  const provider = String(form.provider)
  const workDays = (form.work_days as number[]) ?? []

  const changeProvider = (value: string) => {
    const defaults = providerDefaults[value] ?? providerDefaults.smtp!
    setForm((current) => ({
      ...current,
      provider: value,
      smtp_host: defaults.smtpHost,
      smtp_port: defaults.smtpPort,
      smtp_security: defaults.smtpSecurity,
      imap_host: defaults.imapHost,
      imap_port: defaults.imapPort,
      imap_security: defaults.imapSecurity,
    }))
  }

  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()}>
      <DialogContent size="xl">
        <DialogHeader>
          <DialogTitle>{account ? 'Настроить аккаунт' : 'Подключить почтовый аккаунт'}</DialogTitle>
          <DialogDescription>
            TLS обязателен. Для Gmail, Яндекс и Mail.ru используйте пароль приложения, если OAuth не настроен.
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            const payload: Record<string, unknown> = {
              ...form,
              smtp_port: Number(form.smtp_port),
              imap_port: Number(form.imap_port),
              daily_limit: Number(form.daily_limit),
              hourly_limit: Number(form.hourly_limit),
              secret: String(form.secret ?? ''),
            }
            if (!String(payload.email).includes('@')) {
              toast.error('Укажите корректный email')
              return
            }
            if (!payload.secret && !account) {
              toast.error('Укажите пароль приложения')
              return
            }
            onSubmit(payload)
          }}
        >
          <DialogBody className="space-y-5">
            <div className="grid grid-cols-2 gap-3">
              <Field label="Email *">
                <Input value={String(form.email)} onChange={(event) => set('email', event.target.value)} type="email" placeholder="sales@company.ru" autoFocus />
              </Field>
              <Field label="Имя отправителя">
                <Input value={String(form.display_name)} onChange={(event) => set('display_name', event.target.value)} placeholder="Иван Петров" />
              </Field>
              <Field label="Провайдер">
                <NativeSelect value={provider} onChange={(event) => changeProvider(event.target.value)}>
                  <option value="gmail">Gmail</option>
                  <option value="yandex">Яндекс Почта</option>
                  <option value="mailru">Mail.ru</option>
                  <option value="smtp">Универсальный SMTP/IMAP</option>
                  <option value="other">Другой</option>
                </NativeSelect>
              </Field>
              <Field label="Способ авторизации">
                <NativeSelect value={String(form.auth_type)} onChange={(event) => set('auth_type', event.target.value)} disabled={Boolean(account)}>
                  <option value="password">Пароль приложения</option>
                  {account?.auth_type === 'oauth_google' ? <option value="oauth_google">Google OAuth (отдельный мастер)</option> : null}
                </NativeSelect>
              </Field>
            </div>

            {String(form.auth_type) === 'oauth_google' ? (
              <div className="rounded-md border border-line bg-elevated/50 px-3 py-2 text-[11px] leading-relaxed text-muted">
                Этот аккаунт подключён через Google OAuth. Для повторной авторизации используйте отдельный мастер
                «Google OAuth» в верхней панели. Пароль приложения здесь не требуется.
              </div>
            ) : (
              <div className="grid grid-cols-2 gap-3">
                <Field label={account ? 'Новый пароль приложения' : 'Пароль приложения *'} hint={account ? 'Оставьте пустым, чтобы не менять' : 'Не хранится в базе в открытом виде'}>
                  <Input value={String(form.secret)} onChange={(event) => set('secret', event.target.value)} type="password" autoComplete="new-password" />
                </Field>
                <Field label="Логин" hint="Обычно совпадает с email">
                  <Input value={String(form.username)} onChange={(event) => set('username', event.target.value)} />
                </Field>
              </div>
            )}

            <div>
              <div className="eyebrow mb-2">SMTP</div>
              <div className="grid grid-cols-[1fr_100px_140px] gap-2">
                <Input value={String(form.smtp_host)} onChange={(event) => set('smtp_host', event.target.value)} placeholder="smtp.example.com" />
                <Input value={String(form.smtp_port)} onChange={(event) => set('smtp_port', event.target.value)} type="number" />
                <NativeSelect value={String(form.smtp_security)} onChange={(event) => set('smtp_security', event.target.value)}>
                  <option value="starttls">STARTTLS</option>
                  <option value="tls">TLS</option>
                </NativeSelect>
              </div>
            </div>
            <div>
              <div className="eyebrow mb-2">IMAP</div>
              <div className="grid grid-cols-[1fr_100px_140px] gap-2">
                <Input value={String(form.imap_host)} onChange={(event) => set('imap_host', event.target.value)} placeholder="imap.example.com" />
                <Input value={String(form.imap_port)} onChange={(event) => set('imap_port', event.target.value)} type="number" />
                <NativeSelect value={String(form.imap_security)} onChange={(event) => set('imap_security', event.target.value)}>
                  <option value="tls">TLS</option>
                  <option value="starttls">STARTTLS</option>
                </NativeSelect>
              </div>
            </div>

            <div className="grid grid-cols-3 gap-3">
              <Field label="Дневной лимит">
                <Input value={String(form.daily_limit)} onChange={(event) => set('daily_limit', event.target.value)} type="number" min={1} max={500} />
              </Field>
              <Field label="Часовой лимит">
                <Input value={String(form.hourly_limit)} onChange={(event) => set('hourly_limit', event.target.value)} type="number" min={1} max={500} />
              </Field>
              <Field label="Часовой пояс">
                <NativeSelect value={String(form.timezone)} onChange={(event) => set('timezone', event.target.value)}>
                  {timezones.map((zone) => <option key={zone} value={zone}>{zone}</option>)}
                </NativeSelect>
              </Field>
              <Field label="Начало окна">
                <Input value={String(form.work_start)} onChange={(event) => set('work_start', event.target.value)} type="time" />
              </Field>
              <Field label="Конец окна">
                <Input value={String(form.work_end)} onChange={(event) => set('work_end', event.target.value)} type="time" />
              </Field>
              <Field label="Аккаунт включён">
                <div className="flex h-8 items-center gap-2">
                  <Switch checked={Boolean(form.enabled)} onCheckedChange={(checked) => set('enabled', checked)} />
                  <span className="text-[11px] text-muted">{form.enabled ? 'да' : 'нет'}</span>
                </div>
              </Field>
            </div>

            <div>
              <div className="eyebrow mb-2">Рабочие дни</div>
              <div className="flex flex-wrap gap-2">
                {['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'].map((label, index) => {
                  const day = index + 1
                  return (
                    <label key={day} className="flex cursor-pointer items-center gap-1.5 rounded-md border border-line px-2 py-1 text-[11px]">
                      <Checkbox
                        checked={workDays.includes(day)}
                        onCheckedChange={(checked) => set('work_days', checked ? [...workDays, day].sort() : workDays.filter((value) => value !== day))}
                      />
                      {label}
                    </label>
                  )
                })}
              </div>
            </div>

            <Field label="Подпись" hint="Добавляется к исходящим письмам этого аккаунта">
              <Textarea value={String(form.signature)} onChange={(event) => set('signature', event.target.value)} rows={3} />
            </Field>

            <div className="flex items-center justify-between rounded-md border border-line bg-elevated/50 px-3 py-2">
              <div>
                <p className="text-[11.5px] font-semibold">Автоматический прогрев</p>
                <p className="text-[10px] text-faint">Консервативный рост нагрузки на основе реальных результатов</p>
              </div>
              <Switch checked={Boolean(form.warmup_enabled)} onCheckedChange={(checked) => set('warmup_enabled', checked)} />
            </div>
          </DialogBody>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={onClose}>Отмена</Button>
            <Button type="submit" variant="primary" loading={saving}>{account ? 'Сохранить' : 'Подключить'}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function TestMessageDialog({ account, onClose }: { account: EmailAccount | null; onClose: () => void }) {
  const [to, setTo] = React.useState('')
  const [subject, setSubject] = React.useState('MailPilot: проверка подключения')
  const [text, setText] = React.useState('Это тестовое письмо MailPilot. Если вы его получили, SMTP-подключение работает.')
  const [confirm, setConfirm] = React.useState(false)
  const [sending, setSending] = React.useState(false)
  const send = async () => {
    if (!account) return
    if (!confirm) {
      toast.error('Подтвердите отправку тестового письма')
      return
    }
    setSending(true)
    try {
      await post(`/api/accounts/${account.id}/test-message`, { to, subject, text, confirm })
      toast.success('Тестовое письмо принято SMTP-сервером')
      onClose()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось отправить письмо')
    } finally {
      setSending(false)
    }
  }
  return (
    <Dialog open={Boolean(account)} onOpenChange={(open) => !open && onClose()}>
      <DialogContent size="md">
        <DialogHeader>
          <DialogTitle>Тестовое письмо</DialogTitle>
          <DialogDescription>
            Будет выполнена реальная отправка с {account?.email}. Это учитывается в лимитах аккаунта.
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-3">
          <Field label="Кому *">
            <Input value={to} onChange={(event) => setTo(event.target.value)} type="email" placeholder="you@example.com" />
          </Field>
          <Field label="Тема">
            <Input value={subject} onChange={(event) => setSubject(event.target.value)} />
          </Field>
          <Field label="Текст">
            <Textarea value={text} onChange={(event) => setText(event.target.value)} rows={4} />
          </Field>
          <label className="flex items-start gap-2 rounded-md border border-line bg-elevated/50 px-3 py-2 text-[11px] leading-relaxed text-muted">
            <Checkbox checked={confirm} onCheckedChange={(checked) => setConfirm(Boolean(checked))} className="mt-0.5" />
            Подтверждаю отправку реального тестового письма на указанный адрес.
          </label>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>Отмена</Button>
          <Button variant="primary" loading={sending} onClick={() => void send()}>Отправить тест</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

