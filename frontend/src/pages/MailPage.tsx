import * as React from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Archive,
  AtSign,
  ChevronLeft,
  FileText,
  Inbox,
  Mail,
  MailOpen,
  MessageSquareReply,
  Paperclip,
  RefreshCw,
  Search,
  Send,
  Star,
  Trash2,
  Upload,
  X,
} from 'lucide-react'
import { toast } from 'sonner'
import { api, del, get, post, qs } from '@/lib/api'
import type { AttachmentLibraryItem, ComposeAttachment, EmailAccount, InboxSummary, MailMessage, OutboundItem } from '@/lib/types'
import { cn } from '@/lib/cn'
import { categoryLabels, formatDateTime, humanSize, relativeTime } from '@/lib/format'
import { useApp } from '@/app/AppProvider'
import {
  Avatar,
  Badge,
  Button,
  Card,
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
  Textarea,
} from '@/components/ui'

const folders = [
  { id: 'inbox', label: 'Входящие', icon: Inbox },
  { id: 'unread', label: 'Непрочитанные', icon: Mail },
  { id: 'replies', label: 'Ответы на кампании', icon: MessageSquareReply },
  { id: 'sent', label: 'Отправленные', icon: Send },
  { id: 'archived', label: 'Архив', icon: Archive },
  { id: 'spam', label: 'Спам', icon: Star },
]

export function MailPage() {
  const { timezone } = useApp()
  const queryClient = useQueryClient()
  const [folder, setFolder] = React.useState('inbox')
  const [accountID, setAccountID] = React.useState('')
  const [q, setQ] = React.useState('')
  const deferredQ = React.useDeferredValue(q)
  const [page, setPage] = React.useState(1)
  const [selected, setSelected] = React.useState<number | null>(null)
  const [composeOpen, setComposeOpen] = React.useState(false)
  const [showImages, setShowImages] = React.useState(false)

  const accounts = useQuery({ queryKey: ['accounts'], queryFn: () => get<EmailAccount[]>('/api/accounts') })
  const library = useQuery({ queryKey: ['attachment-library'], queryFn: () => get<AttachmentLibraryItem[]>('/api/attachments/library') })
  const inbox = useQuery({
    queryKey: ['mail-inbox', folder, accountID, deferredQ, page],
    queryFn: () => get<{ items: InboxSummary[]; total: number; unread: number }>(`/api/mail/inbox${qs({ folder, account_id: accountID, q: deferredQ, page, page_size: 40 })}`),
    refetchInterval: 30_000,
  })
  const sent = useQuery({
    queryKey: ['mail-sent', page],
    queryFn: () => get<{ items: OutboundItem[]; total: number }>(`/api/mail/inbox${qs({ folder: 'sent', page, page_size: 40 })}`),
    enabled: folder === 'sent',
  })
  const message = useQuery({
    queryKey: ['mail-message', selected],
    queryFn: () => get<MailMessage>(`/api/mail/messages/${selected}`),
    enabled: Boolean(selected) && folder !== 'sent',
  })

  React.useEffect(() => {
    if (message.data && !message.data.is_read) {
      void post(`/api/mail/messages/${message.data.id}/read`, { read: true }).then(() => {
        void queryClient.invalidateQueries({ queryKey: ['mail-inbox'] })
      })
    }
  }, [message.data, queryClient])

  const sync = useMutation({
    mutationFn: () => post('/api/mail/sync', accountID ? { account_id: Number(accountID) } : {}),
    onSuccess: () => {
      toast.success('Синхронизация завершена')
      void queryClient.invalidateQueries({ queryKey: ['mail-inbox'] })
      void queryClient.invalidateQueries({ queryKey: ['accounts'] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Синхронизация не удалась'),
  })

  const items = inbox.data?.items ?? []
  const currentAccount = accounts.data?.find((account) => String(account.id) === accountID)

  return (
    <div className="animate-fade-up">
      <PageHeader
        title="Почта"
        description="Входящие, ответы на кампании и ручная переписка из подключённых аккаунтов."
        actions={
          <>
            <Button size="sm" variant="secondary" loading={sync.isPending} onClick={() => sync.mutate()}>
              <RefreshCw className={cn('h-3.5 w-3.5', sync.isPending && 'animate-spin')} /> Синхронизировать
            </Button>
            <Button size="sm" variant="primary" onClick={() => setComposeOpen(true)} disabled={!accounts.data?.length}>
              <Send className="h-3.5 w-3.5" /> Написать
            </Button>
          </>
        }
      />

      {!accounts.isLoading && !accounts.data?.length ? (
        <Card>
          <EmptyState
            icon={<AtSign className="h-4 w-4" />}
            title="Нет почтовых аккаунтов"
            description="Подключите SMTP/IMAP, чтобы читать входящие и отправлять ответы."
            action={<Button variant="primary" size="sm" onClick={() => (window.location.href = '/accounts')}>Подключить аккаунт</Button>}
          />
        </Card>
      ) : (
        <div className="grid h-[calc(100vh-190px)] min-h-[520px] grid-cols-[190px_340px_1fr] overflow-hidden rounded-lg border border-line bg-surface shadow-card">
          <aside className="border-r border-line">
            <div className="border-b border-line p-2">
              <NativeSelect value={accountID} onChange={(event) => { setAccountID(event.target.value); setPage(1); setSelected(null) }} className="text-[10.5px]">
                <option value="">Все аккаунты</option>
                {accounts.data?.map((account) => <option key={account.id} value={account.id}>{account.email}</option>)}
              </NativeSelect>
            </div>
            <div className="p-1.5">
              {folders.map((item) => {
                const Icon = item.icon
                const unread = item.id === 'unread' ? inbox.data?.unread : 0
                return (
                  <button
                    key={item.id}
                    onClick={() => { setFolder(item.id); setSelected(null); setPage(1) }}
                    className={cn('flex h-8 w-full items-center gap-2 rounded-md px-2 text-left text-[11.5px] transition-colors', folder === item.id ? 'bg-elevated font-semibold text-ink' : 'text-muted hover:bg-elevated/60 hover:text-ink')}
                  >
                    <Icon className="h-3.5 w-3.5 text-faint" /> <span className="flex-1">{item.label}</span>
                    {unread ? <span className="numeric text-[9px] text-accent">{unread}</span> : null}
                  </button>
                )
              })}
            </div>
            {currentAccount ? (
              <div className="mx-2 mt-3 rounded-md border border-line bg-elevated/50 p-2.5">
                <div className="eyebrow mb-1">Аккаунт</div>
                <p className="truncate text-[10px] font-semibold">{currentAccount.email}</p>
                <p className="mt-0.5 text-[9px] text-faint">Синхр.: {currentAccount.last_sync_at ? relativeTime(currentAccount.last_sync_at) : '—'}</p>
              </div>
            ) : null}
          </aside>

          <section className="flex min-h-0 flex-col border-r border-line">
            <div className="border-b border-line p-2">
              <div className="relative">
                <Search className="pointer-events-none absolute left-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-faint" />
                <Input value={q} onChange={(event) => { setQ(event.target.value); setPage(1) }} placeholder="Поиск писем…" className="pl-7 text-[11px]" />
              </div>
            </div>
            <div className="min-h-0 flex-1 overflow-y-auto">
              {folder === 'sent' ? (
                sent.isLoading ? <ListSkeleton /> : sent.data?.items.length ? sent.data.items.map((item) => (
                  <div key={item.id} className="border-b border-line/60 px-3 py-2.5">
                    <div className="flex items-baseline justify-between gap-2">
                      <span className="truncate text-[10px] text-muted">Кому: {item.to_email}</span>
                      <span className="shrink-0 text-[9px] text-faint">{formatDateTime(item.actual_at, timezone)}</span>
                    </div>
                    <p className="mt-0.5 truncate text-[11.5px] font-semibold">{item.subject || '(без темы)'}</p>
                    <Badge variant={item.status === 'accepted' ? 'success' : item.status === 'delivery_unknown' ? 'warning' : 'default'}>{item.status}</Badge>
                  </div>
                )) : <EmptyState icon={<Send className="h-4 w-4" />} title="Отправленных нет" description="Принятые сервером письма появятся здесь." />
              ) : inbox.isLoading ? (
                <ListSkeleton />
              ) : items.length ? (
                items.map((item) => (
                  <button
                    key={item.id}
                    onClick={() => setSelected(item.id)}
                    className={cn('w-full border-b border-line/60 px-3 py-2.5 text-left transition-colors hover:bg-elevated/50', selected === item.id && 'bg-elevated')}
                  >
                    <div className="flex items-baseline justify-between gap-2">
                      <span className={cn('truncate text-[11.5px]', item.is_read ? 'text-muted' : 'font-semibold text-ink')}>{item.from_name || item.from_email}</span>
                      <span className="shrink-0 text-[9px] text-faint">{relativeTime(item.received_at)}</span>
                    </div>
                    <p className={cn('mt-0.5 truncate text-[11px]', item.is_read ? 'text-muted' : 'font-medium text-ink')}>{item.subject || '(без темы)'}</p>
                    <p className="mt-0.5 line-clamp-1 text-[9.5px] text-faint">{item.snippet}</p>
                    <div className="mt-1 flex items-center gap-1">
                      {!item.is_read ? <span className="h-1 w-1 rounded-full bg-accent" /> : null}
                      <ClassificationBadge category={item.category} />
                    </div>
                  </button>
                ))
              ) : (
                <EmptyState icon={<Inbox className="h-4 w-4" />} title="Писем нет" description="Нажмите «Синхронизировать», чтобы загрузить входящие." />
              )}
            </div>
            <div className="flex items-center justify-between border-t border-line px-2 py-1.5 text-[10px] text-faint">
              <span>{inbox.data?.total ?? sent.data?.total ?? 0} писем</span>
              <div className="flex gap-1">
                <button disabled={page <= 1} onClick={() => setPage((value) => value - 1)} className="rounded px-1.5 py-0.5 disabled:opacity-30">←</button>
                <span className="numeric">{page}</span>
                <button disabled={(inbox.data?.items.length ?? sent.data?.items.length ?? 0) < 40} onClick={() => setPage((value) => value + 1)} className="rounded px-1.5 py-0.5 disabled:opacity-30">→</button>
              </div>
            </div>
          </section>

          <section className="min-h-0 overflow-y-auto">
            {selected && folder !== 'sent' ? (
              <MessageView
                message={message.data}
                loading={message.isLoading}
                timezone={timezone}
                showImages={showImages}
                onToggleImages={setShowImages}
                onClose={() => setSelected(null)}
                onChanged={() => {
                  void queryClient.invalidateQueries({ queryKey: ['mail-inbox'] })
                  void queryClient.invalidateQueries({ queryKey: ['mail-message', selected] })
                }}
                library={library.data ?? []}
              />
            ) : (
              <EmptyState className="h-full" icon={<MailOpen className="h-5 w-5" />} title="Выберите письмо" description="Содержимое отображается в изолированном iframe. Внешние изображения заблокированы по умолчанию." />
            )}
          </section>
        </div>
      )}

      <ComposeDialog
        open={composeOpen}
        onClose={() => setComposeOpen(false)}
        accounts={accounts.data ?? []}
        library={library.data ?? []}
        onSent={() => { setComposeOpen(false); void queryClient.invalidateQueries({ queryKey: ['mail-inbox'] }) }}
      />
    </div>
  )
}

function ListSkeleton() {
  return <div className="space-y-2 p-3">{Array.from({ length: 6 }).map((_, index) => <Skeleton key={index} className="h-12" />)}</div>
}

function ClassificationBadge({ category }: { category: string }) {
  if (!category || category === 'unknown') return null
  const positive = ['interested', 'question', 'request_for_proposal', 'need_more_information', 'meeting_request'].includes(category)
  const negative = ['not_interested', 'unsubscribe', 'complaint'].includes(category)
  return <Badge variant={positive ? 'success' : negative ? 'danger' : category === 'bounce' ? 'warning' : 'default'}>{categoryLabels[category] ?? category}</Badge>
}

function MessageView({
  message,
  loading,
  timezone,
  showImages,
  onToggleImages,
  onClose,
  onChanged,
  library,
}: {
  message?: MailMessage
  loading: boolean
  timezone: string
  showImages: boolean
  onToggleImages: (value: boolean) => void
  onClose: () => void
  onChanged: () => void
  library: AttachmentLibraryItem[]
}) {
  const [replyText, setReplyText] = React.useState('')
  const [replyAttachmentIDs, setReplyAttachmentIDs] = React.useState<number[]>([])
  const [replyUploads, setReplyUploads] = React.useState<ComposeAttachment[]>([])
  const [sending, setSending] = React.useState(false)
  const [classifyOpen, setClassifyOpen] = React.useState(false)
  React.useEffect(() => { setReplyText(''); setReplyAttachmentIDs([]); setReplyUploads([]) }, [message?.id])

  if (loading || !message) {
    return <div className="space-y-3 p-5"><Skeleton className="h-6 w-2/3" /><Skeleton className="h-4 w-1/2" /><Skeleton className="h-48" /></div>
  }

  const archive = async () => {
    await post(`/api/mail/messages/${message.id}/archive`, { archived: !message.is_archived })
    toast.success(message.is_archived ? 'Возвращено во входящие' : 'В архиве')
    onChanged()
  }
  const remove = async () => {
    if (!confirm('Переместить письмо в корзину?')) return
    await post(`/api/mail/messages/${message.id}/delete`)
    toast.success('Письмо удалено')
    onClose()
    onChanged()
  }
  const reply = async () => {
    if (!replyText.trim()) {
      toast.error('Введите текст ответа')
      return
    }
    setSending(true)
    try {
      await post('/api/mail/reply', {
        message_id: message.id,
        body_text: replyText,
        body_html: `<p>${escapeHTML(replyText).replace(/\n/g, '<br>')}</p>`,
        attachment_ids: replyAttachmentIDs,
        upload_ids: replyUploads.map((item) => item.id),
      })
      toast.success('Ответ отправлен')
      setReplyText('')
      onChanged()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось отправить ответ')
    } finally {
      setSending(false)
    }
  }

  return (
    <div className="flex min-h-full flex-col">
      <div className="sticky top-0 z-10 flex items-center justify-between gap-2 border-b border-line bg-surface/95 px-4 py-2 backdrop-blur">
        <div className="flex items-center gap-1">
          <button onClick={onClose} className="grid h-6 w-6 place-items-center rounded text-faint hover:bg-elevated hover:text-ink lg:hidden" aria-label="Назад"><ChevronLeft className="h-3.5 w-3.5" /></button>
          <Button size="sm" variant="ghost" onClick={() => void archive()}><Archive className="h-3 w-3" /> {message.is_archived ? 'Вернуть' : 'Архив'}</Button>
          <Button size="sm" variant="ghost" onClick={() => setClassifyOpen(true)}><AtSign className="h-3 w-3" /> Классификация</Button>
        </div>
        <div className="flex items-center gap-1">
          <label className="flex items-center gap-1 text-[9.5px] text-faint"><input type="checkbox" checked={showImages} onChange={(event) => onToggleImages(event.target.checked)} className="accent-[rgb(var(--accent))]" /> изображения</label>
          <Button size="sm" variant="ghost" className="text-danger" onClick={() => void remove()}><Trash2 className="h-3 w-3" /></Button>
        </div>
      </div>
      <div className="border-b border-line px-5 py-4">
        <h2 className="text-[16px] font-semibold tracking-[-0.02em]">{message.subject || '(без темы)'}</h2>
        <div className="mt-2 flex items-start gap-2.5">
          <Avatar name={message.from_name} email={message.from_email} className="h-8 w-8" />
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-baseline gap-2">
              <span className="text-[11.5px] font-semibold">{message.from_name || message.from_email}</span>
              <span className="font-mono text-[9.5px] text-faint">{message.from_email}</span>
            </div>
            <div className="mt-0.5 flex flex-wrap items-center gap-2 text-[9.5px] text-faint">
              <span>{formatDateTime(message.received_at, timezone)}</span>
              {message.is_auto_reply ? <Badge variant="warning">автоответ</Badge> : null}
              {message.is_bounce ? <Badge variant="danger">возврат</Badge> : null}
              <ClassificationBadge category={message.classification.category} />
              {message.contact_id ? <a className="font-semibold text-accent hover:underline" href={`/contacts?contact=${message.contact_id}`}>Карточка клиента</a> : null}
              {message.campaign_id ? <span>Кампания: {message.campaign}</span> : null}
            </div>
          </div>
        </div>
      </div>
      <div className="min-h-[220px] flex-1 px-5 py-4">
        {message.classification.reason ? <p className="mb-3 rounded-md border border-line bg-elevated/50 px-2.5 py-1.5 text-[9.5px] text-faint">Классификатор: {message.classification.reason}</p> : null}
        <iframe
          title="Содержимое письма"
          sandbox=""
          srcDoc={mailDocument(message.body_html, message.body_text, showImages)}
          className="h-[420px] w-full rounded-md border border-line bg-white"
        />
        {message.attachments.length ? (
          <div className="mt-3">
            <div className="eyebrow mb-1.5 flex items-center gap-1"><Paperclip className="h-3 w-3" /> Вложения</div>
            <div className="space-y-1">
              {message.attachments.map((attachment) => (
                <a key={attachment.id} href={attachment.url} className="flex items-center gap-2 rounded-md border border-line px-2.5 py-1.5 text-[10.5px] hover:bg-elevated">
                  <FileText className="h-3.5 w-3.5 text-faint" />
                  <span className="min-w-0 flex-1 truncate">{attachment.filename}</span>
                  <span className="text-faint">{humanSize(attachment.size)}</span>
                </a>
              ))}
            </div>
          </div>
        ) : null}
      </div>
      <div className="border-t border-line p-4">
        <div className="mb-2 flex items-center gap-1.5 text-[11px] font-semibold"><MessageSquareReply className="h-3.5 w-3.5 text-faint" /> Ответить</div>
        <Textarea value={replyText} onChange={(event) => setReplyText(event.target.value)} rows={3} placeholder="Текст ответа. Будет отправлен с исходного аккаунта в той же переписке." />
        <AttachmentPicker items={library} selected={replyAttachmentIDs} onChange={setReplyAttachmentIDs} />
        <UploadAttachmentPicker items={replyUploads} onChange={setReplyUploads} />
        <div className="mt-2 flex items-center justify-between">
          <span className="text-[9.5px] text-faint">Ответ не отправляется автоматически без вашего действия.</span>
          <Button size="sm" variant="primary" loading={sending} onClick={() => void reply()}><Send className="h-3 w-3" /> Отправить</Button>
        </div>
      </div>
      <ClassifyDialog open={classifyOpen} onClose={() => setClassifyOpen(false)} message={message} onDone={() => { setClassifyOpen(false); onChanged() }} />
    </div>
  )
}

function ClassifyDialog({ open, onClose, message, onDone }: { open: boolean; onClose: () => void; message: MailMessage; onDone: () => void }) {
  const [category, setCategory] = React.useState(message.classification.category || 'unknown')
  const [saving, setSaving] = React.useState(false)
  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()}>
      <DialogContent size="sm">
        <DialogHeader>
          <DialogTitle>Классификация ответа</DialogTitle>
          <DialogDescription>Ручная корректировка сохраняется с источником «manual» и влияет на кампанию.</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <Field label="Категория">
            <NativeSelect value={category} onChange={(event) => setCategory(event.target.value)}>
              {Object.entries(categoryLabels).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
            </NativeSelect>
          </Field>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>Отмена</Button>
          <Button variant="primary" loading={saving} onClick={async () => {
            setSaving(true)
            try {
              await post(`/api/mail/messages/${message.id}/classify`, { category })
              toast.success('Классификация обновлена')
              onDone()
            } catch (error) {
              toast.error(error instanceof Error ? error.message : 'Не удалось обновить')
            } finally { setSaving(false) }
          }}>Сохранить</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function ComposeDialog({ open, onClose, accounts, library, onSent }: { open: boolean; onClose: () => void; accounts: EmailAccount[]; library: AttachmentLibraryItem[]; onSent: () => void }) {
  const [accountID, setAccountID] = React.useState('')
  const [to, setTo] = React.useState('')
  const [subject, setSubject] = React.useState('')
  const [text, setText] = React.useState('')
  const [attachmentIDs, setAttachmentIDs] = React.useState<number[]>([])
  const [uploads, setUploads] = React.useState<ComposeAttachment[]>([])
  const [sending, setSending] = React.useState(false)
  React.useEffect(() => {
    if (!accountID && accounts[0]) setAccountID(String(accounts[0].id))
  }, [accounts, accountID])
  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()}>
      <DialogContent size="md">
        <DialogHeader>
          <DialogTitle>Новое письмо</DialogTitle>
          <DialogDescription>Ручная отправка через подключённый SMTP-аккаунт. Учитывается в лимитах аккаунта.</DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-3">
          <Field label="Аккаунт">
            <NativeSelect value={accountID} onChange={(event) => setAccountID(event.target.value)}>
              {accounts.map((account) => <option key={account.id} value={account.id}>{account.email}</option>)}
            </NativeSelect>
          </Field>
          <Field label="Кому *"><Input type="email" value={to} onChange={(event) => setTo(event.target.value)} placeholder="client@example.com" /></Field>
          <Field label="Тема"><Input value={subject} onChange={(event) => setSubject(event.target.value)} /></Field>
          <Field label="Текст"><Textarea value={text} onChange={(event) => setText(event.target.value)} rows={6} /></Field>
          <AttachmentPicker items={library} selected={attachmentIDs} onChange={setAttachmentIDs} />
          <UploadAttachmentPicker items={uploads} onChange={setUploads} />
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>Отмена</Button>
          <Button variant="primary" loading={sending} onClick={async () => {
            if (!accountID || !to.trim()) { toast.error('Укажите аккаунт и получателя'); return }
            setSending(true)
            try {
              await post('/api/mail/compose', { account_id: Number(accountID), to, subject, text, body_text: text, body_html: `<p>${escapeHTML(text).replace(/\n/g, '<br>')}</p>`, attachment_ids: attachmentIDs, upload_ids: uploads.map((item) => item.id) })
              toast.success('Письмо отправлено')
              setTo(''); setSubject(''); setText(''); setAttachmentIDs([]); setUploads([])
              onSent()
            } catch (error) {
              toast.error(error instanceof Error ? error.message : 'Не удалось отправить')
            } finally { setSending(false) }
          }}>Отправить</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}


function UploadAttachmentPicker({ items, onChange }: { items: ComposeAttachment[]; onChange: (items: ComposeAttachment[]) => void }) {
  const inputRef = React.useRef<HTMLInputElement>(null)
  const [uploading, setUploading] = React.useState(false)
  const upload = async (file: File) => {
    if (file.size > 25 << 20) {
      toast.error('Файл больше 25 МБ')
      return
    }
    setUploading(true)
    try {
      const form = new FormData()
      form.append('file', file)
      const created = await api<ComposeAttachment>('/api/mail/attachments', { method: 'POST', body: form })
      onChange([...items, created])
      toast.success('Файл прикреплён')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось прикрепить файл')
    } finally {
      setUploading(false)
      if (inputRef.current) inputRef.current.value = ''
    }
  }
  const remove = async (item: ComposeAttachment) => {
    try {
      await del(`/api/mail/attachments/${item.id}`)
      onChange(items.filter((current) => current.id !== item.id))
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось удалить файл')
    }
  }
  return (
    <div className="rounded-md border border-line bg-elevated/30 p-2">
      <div className="mb-1.5 flex items-center justify-between">
        <div className="flex items-center gap-1.5 text-[10px] font-semibold text-muted"><Paperclip className="h-3 w-3" /> Новые вложения</div>
        <input ref={inputRef} type="file" className="hidden" onChange={(event) => { const file = event.target.files?.[0]; if (file) void upload(file) }} />
        <Button size="sm" variant="ghost" loading={uploading} onClick={() => inputRef.current?.click()}><Upload className="h-3 w-3" /> Файл</Button>
      </div>
      {items.length ? (
        <div className="space-y-1">
          {items.map((item) => (
            <div key={item.id} className="flex items-center gap-2 rounded border border-line bg-surface px-2 py-1 text-[10px]">
              <FileText className="h-3 w-3 text-faint" />
              <span className="min-w-0 flex-1 truncate">{item.filename}</span>
              <span className="text-[9px] text-faint">{humanSize(item.size)}</span>
              <button type="button" onClick={() => void remove(item)} className="text-faint hover:text-danger" aria-label={`Удалить ${item.filename}`}><X className="h-3 w-3" /></button>
            </div>
          ))}
        </div>
      ) : (
        <p className="text-[9.5px] text-faint">До 25 МБ; исполняемые файлы и макросы Office блокируются.</p>
      )}
    </div>
  )
}

function AttachmentPicker({ items, selected, onChange }: { items: AttachmentLibraryItem[]; selected: number[]; onChange: (ids: number[]) => void }) {
  if (!items.length) return null
  return (
    <div className="rounded-md border border-line bg-elevated/30 p-2">
      <div className="mb-1.5 flex items-center gap-1.5 text-[10px] font-semibold text-muted"><Paperclip className="h-3 w-3" /> Вложения из шаблонов</div>
      <div className="max-h-[110px] space-y-1 overflow-y-auto">
        {items.map((item) => (
          <label key={item.id} className="flex cursor-pointer items-center gap-2 rounded px-1.5 py-1 text-[10px] hover:bg-elevated">
            <input
              type="checkbox"
              checked={selected.includes(item.id)}
              onChange={(event) => onChange(event.target.checked ? [...selected, item.id] : selected.filter((id) => id !== item.id))}
              className="accent-[rgb(var(--accent))]"
            />
            <span className="min-w-0 flex-1 truncate">{item.filename}</span>
            <span className="shrink-0 text-[9px] text-faint">{item.template_name} · {humanSize(item.size)}</span>
          </label>
        ))}
      </div>
    </div>
  )
}

function mailDocument(htmlBody: string, textBody: string, images: boolean) {
  const imgPolicy = images ? "img-src data: https: http:;" : "img-src data:;"
  const body = htmlBody || `<p>${escapeHTML(textBody).replace(/\n/g, '<br>')}</p>`
  return `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; ${imgPolicy} style-src 'unsafe-inline';"><style>
    body{margin:0;padding:16px;font-family:Arial,sans-serif;font-size:13px;line-height:1.6;color:#1b1b1b;background:#fff;word-break:break-word}
    a{color:#c44926} img{max-width:100%;height:auto} table{border-collapse:collapse;max-width:100%} td,th{border:1px solid #ddd;padding:5px}
    blockquote{border-left:2px solid #ddd;margin:8px 0;padding-left:10px;color:#555}
  </style></head><body>${body}</body></html>`
}

function escapeHTML(value: string) {
  return value.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}
