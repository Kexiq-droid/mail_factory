import * as React from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Bell, CheckCheck, Inbox, Mail, Send, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { del, get, post } from '@/lib/api'
import type { EmailAccount, NotificationChannel, NotificationItem } from '@/lib/types'
import { formatDateTime, relativeTime } from '@/lib/format'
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
  EmptyState,
  Field,
  Input,
  NativeSelect,
  PageHeader,
  Skeleton,
} from '@/components/ui'

const eventOptions = [
  ['reply', 'Новый ответ'], ['interested', 'Положительный ответ'], ['unsubscribe', 'Отписка'],
  ['account_error', 'Ошибка подключения'], ['account_paused', 'Аккаунт приостановлен'],
  ['campaign_completed', 'Кампания завершена'], ['campaign_paused', 'Кампания приостановлена'],
  ['ai_budget', 'Бюджет ИИ'], ['backup_error', 'Ошибка резервной копии'], ['delivery_unknown', 'Неизвестный результат'],
] as const

export function NotificationsPage() {
  const { timezone } = useApp()
  const queryClient = useQueryClient()
  const [telegramOpen, setTelegramOpen] = React.useState(false)
  const [emailOpen, setEmailOpen] = React.useState(false)
  const query = useQuery({
    queryKey: ['notifications', 'page'],
    queryFn: () => get<{ items: NotificationItem[]; unread: number }>('/api/notifications?limit=100'),
  })
  const channels = useQuery({ queryKey: ['notification-channels'], queryFn: () => get<NotificationChannel[]>('/api/notification-channels') })
  const accounts = useQuery({ queryKey: ['accounts'], queryFn: () => get<EmailAccount[]>('/api/accounts') })
  const markAll = useMutation({
    mutationFn: () => post('/api/notifications/read', { all: true }),
    onSuccess: () => {
      toast.success('Все уведомления прочитаны')
      void queryClient.invalidateQueries({ queryKey: ['notifications'] })
    },
  })
  const testChannel = useMutation({
    mutationFn: (id: number) => post(`/api/notification-channels/${id}/test`),
    onSuccess: () => toast.success('Тестовое уведомление отправлено'),
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось отправить'),
  })
  const deleteChannel = useMutation({
    mutationFn: (id: number) => del(`/api/notification-channels/${id}`),
    onSuccess: () => { toast.success('Канал удалён'); void queryClient.invalidateQueries({ queryKey: ['notification-channels'] }) },
  })
  const items = query.data?.items ?? []
  return (
    <div className="animate-fade-up">
      <PageHeader
        title="Уведомления"
        description="Внутренний центр событий. Внешние каналы получают только заголовок и краткое описание, без полного текста писем."
        actions={
          <Button size="sm" variant="secondary" loading={markAll.isPending} onClick={() => markAll.mutate()}>
            <CheckCheck className="h-3.5 w-3.5" /> Прочитать все
          </Button>
        }
      />
      <div className="grid gap-4 xl:grid-cols-[1.4fr_1fr]">
        <Card className="overflow-hidden">
          <div className="flex items-center justify-between border-b border-line px-4 py-3">
            <div className="flex items-center gap-2 text-[13px] font-semibold"><Bell className="h-4 w-4 text-faint" /> Внутренние</div>
            <Badge>{items.filter((item) => !item.is_read).length} новых</Badge>
          </div>
          {query.isLoading ? (
            <div className="space-y-2 p-4">{Array.from({ length: 5 }).map((_, index) => <Skeleton key={index} className="h-12" />)}</div>
          ) : items.length === 0 ? (
            <EmptyState icon={<Inbox className="h-4 w-4" />} title="Уведомлений нет" description="Новые ответы, ошибки и события кампаний появятся здесь." />
          ) : (
            <div className="divide-y divide-line">
              {items.map((item) => (
                <div key={item.id} className="flex items-start gap-3 px-4 py-3">
                  <span className={`mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full ${item.is_read ? 'bg-line' : 'bg-accent'}`} />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-baseline justify-between gap-3">
                      <p className="truncate text-[12px] font-semibold">{item.title}</p>
                      <span className="shrink-0 text-[10px] text-faint">{relativeTime(item.created_at)}</span>
                    </div>
                    {item.body ? <p className="mt-0.5 text-[11px] leading-relaxed text-muted">{item.body}</p> : null}
                    <p className="mt-1 text-[9.5px] text-faint">{item.type} · {formatDateTime(item.created_at, timezone)}</p>
                  </div>
                </div>
              ))}
            </div>
          )}
        </Card>
        <div className="space-y-3">
          <Card className="p-4">
            <div className="flex items-center gap-2 text-[12.5px] font-semibold"><Send className="h-4 w-4 text-faint" /> Telegram</div>
            <p className="mt-2 text-[11px] leading-relaxed text-muted">Bot Token хранится в защищённом хранилище. Создайте бота через @BotFather и укажите Chat ID.</p>
            <div className="mt-3 space-y-1.5">
              {channels.data?.filter((channel) => channel.kind === 'telegram').map((channel) => (
                <ChannelRow key={channel.id} channel={channel} onTest={() => testChannel.mutate(channel.id)} onDelete={() => { if (confirm('Удалить Telegram-канал?')) deleteChannel.mutate(channel.id) }} testing={testChannel.isPending && testChannel.variables === channel.id} />
              ))}
            </div>
            <Button className="mt-3 w-full" size="sm" variant="secondary" onClick={() => setTelegramOpen(true)}><Send className="h-3 w-3" /> Подключить Telegram</Button>
          </Card>
          <Card className="p-4">
            <div className="flex items-center gap-2 text-[12.5px] font-semibold"><Mail className="h-4 w-4 text-faint" /> Email-отчёты</div>
            <p className="mt-2 text-[11px] leading-relaxed text-muted">Сводки используют выбранный аккаунт и учитываются в его лимитах.</p>
            <div className="mt-3 space-y-1.5">
              {channels.data?.filter((channel) => channel.kind === 'email').map((channel) => (
                <ChannelRow key={channel.id} channel={channel} onTest={() => testChannel.mutate(channel.id)} onDelete={() => { if (confirm('Удалить email-канал?')) deleteChannel.mutate(channel.id) }} testing={testChannel.isPending && testChannel.variables === channel.id} />
              ))}
            </div>
            <Button className="mt-3 w-full" size="sm" variant="secondary" onClick={() => setEmailOpen(true)}><Mail className="h-3 w-3" /> Подключить email</Button>
          </Card>
        </div>
      </div>
      <TelegramDialog open={telegramOpen} onClose={() => setTelegramOpen(false)} onSaved={() => { setTelegramOpen(false); void queryClient.invalidateQueries({ queryKey: ['notification-channels'] }) }} />
      <EmailChannelDialog open={emailOpen} onClose={() => setEmailOpen(false)} accounts={accounts.data ?? []} onSaved={() => { setEmailOpen(false); void queryClient.invalidateQueries({ queryKey: ['notification-channels'] }) }} />
    </div>
  )
}

function ChannelRow({ channel, onTest, onDelete, testing }: { channel: NotificationChannel; onTest: () => void; onDelete: () => void; testing: boolean }) {
  return (
    <div className="rounded-md border border-line px-2.5 py-2">
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-[10.5px] font-semibold">{channel.name}</span>
        <div className="flex items-center gap-1">
          <Button size="sm" variant="ghost" loading={testing} onClick={onTest}>Тест</Button>
          <Button size="sm" variant="ghost" className="text-danger" onClick={onDelete}><Trash2 className="h-3 w-3" /></Button>
        </div>
      </div>
      <p className="mt-0.5 truncate text-[9px] text-faint">{channel.last_error || channel.config_json}</p>
    </div>
  )
}

function TelegramDialog({ open, onClose, onSaved }: { open: boolean; onClose: () => void; onSaved: () => void }) {
  const [name, setName] = React.useState('Основной Telegram')
  const [token, setToken] = React.useState('')
  const [chatID, setChatID] = React.useState('')
  const [events, setEvents] = React.useState<string[]>(eventOptions.map(([id]) => id))
  const [saving, setSaving] = React.useState(false)
  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()}>
      <DialogContent size="md">
        <DialogHeader>
          <DialogTitle>Подключить Telegram</DialogTitle>
          <DialogDescription>1. Создайте бота через @BotFather. 2. Напишите боту. 3. Укажите Chat ID и токен.</DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-3">
          <Field label="Название"><Input value={name} onChange={(event) => setName(event.target.value)} /></Field>
          <Field label="Bot Token *"><Input type="password" value={token} onChange={(event) => setToken(event.target.value)} placeholder="123456:ABC…" autoComplete="new-password" /></Field>
          <Field label="Chat ID *" hint="Можно узнать через @userinfobot"><Input value={chatID} onChange={(event) => setChatID(event.target.value)} placeholder="123456789" /></Field>
          <div>
            <div className="eyebrow mb-1.5">События</div>
            <div className="grid grid-cols-2 gap-1.5">
              {eventOptions.map(([id, label]) => <label key={id} className="flex items-center gap-1.5 text-[10px]"><Checkbox checked={events.includes(id)} onCheckedChange={(checked) => setEvents((current) => checked ? [...current, id] : current.filter((value) => value !== id))} /> {label}</label>)}
            </div>
          </div>
        </DialogBody>
        <DialogFooter><Button variant="ghost" onClick={onClose}>Отмена</Button><Button variant="primary" loading={saving} onClick={async () => {
          if (!token.trim() || !chatID.trim()) { toast.error('Укажите токен и Chat ID'); return }
          setSaving(true)
          try {
            await post('/api/notification-channels/telegram', { name, bot_token: token, chat_id: chatID, events })
            toast.success('Telegram подключён'); onSaved()
          } catch (error) { toast.error(error instanceof Error ? error.message : 'Не удалось подключить') } finally { setSaving(false) }
        }}>Подключить</Button></DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function EmailChannelDialog({ open, onClose, accounts, onSaved }: { open: boolean; onClose: () => void; accounts: EmailAccount[]; onSaved: () => void }) {
  const [name, setName] = React.useState('Email-отчёты')
  const [accountID, setAccountID] = React.useState('')
  const [to, setTo] = React.useState('')
  const [events, setEvents] = React.useState<string[]>(['campaign_completed', 'backup_error', 'account_error'])
  const [saving, setSaving] = React.useState(false)
  React.useEffect(() => { if (!accountID && accounts[0]) setAccountID(String(accounts[0].id)) }, [accounts, accountID])
  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()}>
      <DialogContent size="md">
        <DialogHeader><DialogTitle>Email-уведомления</DialogTitle><DialogDescription>Используется выбранный SMTP-аккаунт. Учитывается в его дневном лимите.</DialogDescription></DialogHeader>
        <DialogBody className="space-y-3">
          <Field label="Название"><Input value={name} onChange={(event) => setName(event.target.value)} /></Field>
          <Field label="Аккаунт отправки"><NativeSelect value={accountID} onChange={(event) => setAccountID(event.target.value)}>{accounts.map((account) => <option key={account.id} value={account.id}>{account.email}</option>)}</NativeSelect></Field>
          <Field label="Получать на *"><Input type="email" value={to} onChange={(event) => setTo(event.target.value)} /></Field>
          <div className="grid grid-cols-2 gap-1.5">{eventOptions.map(([id, label]) => <label key={id} className="flex items-center gap-1.5 text-[10px]"><Checkbox checked={events.includes(id)} onCheckedChange={(checked) => setEvents((current) => checked ? [...current, id] : current.filter((value) => value !== id))} /> {label}</label>)}</div>
        </DialogBody>
        <DialogFooter><Button variant="ghost" onClick={onClose}>Отмена</Button><Button variant="primary" loading={saving} onClick={async () => {
          setSaving(true)
          try {
            await post('/api/notification-channels/email', { name, account_id: Number(accountID), to, events })
            toast.success('Email-канал подключён'); onSaved()
          } catch (error) { toast.error(error instanceof Error ? error.message : 'Не удалось подключить') } finally { setSaving(false) }
        }}>Подключить</Button></DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
