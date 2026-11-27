import * as React from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { EditorContent, useEditor } from '@tiptap/react'
import StarterKit from '@tiptap/starter-kit'
import {
  ArrowLeft,
  Bold,
  ChevronDown,
  Copy,
  Eye,
  FileText,
  Heading1,
  Heading2,
  Italic,
  List,
  ListOrdered,
  MoreHorizontal,
  Paperclip,
  Plus,
  Quote,
  Redo2,
  Save,
  Search,
  Star,
  Trash2,
  Undo2,
  Upload,
  Variable,
} from 'lucide-react'
import { toast } from 'sonner'
import { api, del, get, post, put } from '@/lib/api'
import type { Contact, Page, RenderedTemplate, Template, TemplateAttachment, TemplateVersion } from '@/lib/types'
import { cn } from '@/lib/cn'
import { formatDateTime, humanSize } from '@/lib/format'
import { useApp } from '@/app/AppProvider'
import {
  Button,
  Card,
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
  Skeleton,
  Textarea,
  Tooltip,
} from '@/components/ui'

export function TemplatesPage() {
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const queryClient = useQueryClient()
  const [q, setQ] = React.useState('')
  const [category, setCategory] = React.useState('')
  const [createOpen, setCreateOpen] = React.useState(params.get('new') === '1')
  const [name, setName] = React.useState('')
  const [newCategory, setNewCategory] = React.useState('')
  const { timezone } = useApp()

  const query = useQuery({ queryKey: ['templates'], queryFn: () => get<Template[]>('/api/templates') })
  const create = useMutation({
    mutationFn: () =>
      post<Template>('/api/templates', {
        name,
        category: newCategory,
        subject: '',
        body_html: '<p></p>',
        body_text: '',
        format: 'html',
        is_favorite: false,
      }),
    onSuccess: (template) => {
      toast.success('Шаблон создан')
      setCreateOpen(false)
      setName('')
      setNewCategory('')
      setParams({}, { replace: true })
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
      navigate(`/templates/${template.id}`)
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось создать шаблон'),
  })
  const remove = useMutation({
    mutationFn: (id: number) => del(`/api/templates/${id}`),
    onSuccess: () => {
      toast.success('Шаблон удалён')
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось удалить шаблон'),
  })

  const categories = Array.from(new Set((query.data ?? []).map((template) => template.category).filter(Boolean)))
  const items = (query.data ?? []).filter((template) => {
    if (category && template.category !== category) return false
    if (q && !`${template.name} ${template.subject}`.toLowerCase().includes(q.toLowerCase())) return false
    return true
  })

  return (
    <div className="animate-fade-up">
      <PageHeader
        title="Шаблоны"
        description="Письма и коммерческие предложения с переменными, версиями и предпросмотром на реальных контактах."
        actions={
          <Button size="sm" variant="primary" onClick={() => setCreateOpen(true)}>
            <Plus className="h-3.5 w-3.5" /> Новый шаблон
          </Button>
        }
      />

      <div className="mb-3 flex flex-wrap items-center gap-2">
        <div className="relative min-w-[220px] flex-1 md:max-w-[340px]">
          <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-faint" />
          <Input value={q} onChange={(event) => setQ(event.target.value)} placeholder="Название или тема…" className="pl-8" />
        </div>
        <NativeSelect value={category} onChange={(event) => setCategory(event.target.value)} className="w-[190px]">
          <option value="">Все категории</option>
          {categories.map((item) => <option key={item} value={item}>{item}</option>)}
        </NativeSelect>
      </div>

      {query.isLoading ? (
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          {Array.from({ length: 6 }).map((_, index) => <Skeleton key={index} className="h-[180px]" />)}
        </div>
      ) : items.length ? (
        <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          {items.map((template) => (
            <Card key={template.id} className="group flex flex-col transition-colors hover:border-faint/50">
              <div className="flex items-start justify-between gap-2 border-b border-line px-4 py-3">
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5">
                    {template.is_favorite ? <Star className="h-3 w-3 fill-accent text-accent" /> : null}
                    <Link to={`/templates/${template.id}`} className="truncate text-[12.5px] font-semibold hover:text-accent">
                      {template.name}
                    </Link>
                  </div>
                  <p className="mt-0.5 truncate text-[10.5px] text-faint">
                    {template.category || 'Без категории'} · v{template.current_version}
                  </p>
                </div>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <button className="grid h-6 w-6 place-items-center rounded text-faint hover:bg-elevated hover:text-ink" aria-label="Действия">
                      <MoreHorizontal className="h-3.5 w-3.5" />
                    </button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem onSelect={() => navigate(`/templates/${template.id}`)}>Открыть</DropdownMenuItem>
                    <DropdownMenuItem
                      onSelect={() => {
                        void post<Template>(`/api/templates/${template.id}/duplicate`).then(() => {
                          toast.success('Шаблон скопирован')
                          void queryClient.invalidateQueries({ queryKey: ['templates'] })
                        })
                      }}
                    >
                      <Copy className="h-3.5 w-3.5" /> Дублировать
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      destructive
                      onSelect={() => {
                        if (!confirm(`Удалить шаблон «${template.name}»?`)) return
                        remove.mutate(template.id)
                      }}
                    >
                      <Trash2 className="h-3.5 w-3.5" /> Удалить
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>
              <Link to={`/templates/${template.id}`} className="flex flex-1 flex-col px-4 py-3">
                <p className="line-clamp-1 text-[12px] font-medium">{template.subject || 'Тема не задана'}</p>
                <p className="mt-1 line-clamp-3 flex-1 text-[11px] leading-relaxed text-muted">
                  {htmlToText(template.body_html)}
                </p>
                <div className="mt-2 flex flex-wrap gap-1">
                  {template.variables.slice(0, 4).map((variable) => (
                    <span key={variable} className="rounded bg-elevated px-1.5 py-0.5 font-mono text-[9px] text-muted">{`{{${variable}}}`}</span>
                  ))}
                  {template.variables.length > 4 ? <span className="text-[9px] text-faint">+{template.variables.length - 4}</span> : null}
                </div>
                <p className="mt-2 text-[9.5px] text-faint">Обновлён {formatDateTime(template.updated_at, timezone)}</p>
              </Link>
            </Card>
          ))}
        </div>
      ) : (
        <Card>
          <EmptyState
            icon={<FileText className="h-4 w-4" />}
            title={q || category ? 'Шаблоны не найдены' : 'Шаблонов пока нет'}
            description="Создайте первое коммерческое предложение. Переменные заполняются из карточки контакта и компании."
            action={
              <Button variant="primary" size="sm" onClick={() => setCreateOpen(true)}>
                <Plus className="h-3.5 w-3.5" /> Новый шаблон
              </Button>
            }
          />
        </Card>
      )}

      <Dialog open={createOpen} onOpenChange={(open) => { setCreateOpen(open); if (!open) setParams({}, { replace: true }) }}>
        <DialogContent size="sm">
          <DialogHeader>
            <DialogTitle>Новый шаблон</DialogTitle>
            <DialogDescription>После создания откроется редактор с предпросмотром.</DialogDescription>
          </DialogHeader>
          <DialogBody className="space-y-3">
            <Field label="Название *">
              <Input value={name} onChange={(event) => setName(event.target.value)} autoFocus placeholder="Коммерческое предложение — производство" />
            </Field>
            <Field label="Категория">
              <Input value={newCategory} onChange={(event) => setNewCategory(event.target.value)} placeholder="Продажи" />
            </Field>
          </DialogBody>
          <DialogFooter>
            <Button variant="ghost" onClick={() => setCreateOpen(false)}>Отмена</Button>
            <Button variant="primary" loading={create.isPending} onClick={() => { if (!name.trim()) { toast.error('Укажите название'); return }; create.mutate() }}>
              Создать
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}

type TemplateDetail = { template: Template; versions: TemplateVersion[] }

export function TemplateEditorPage() {
  const { id } = useParams()
  const templateID = Number(id)
  const { timezone } = useApp()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [name, setName] = React.useState('')
  const [category, setCategory] = React.useState('')
  const [subject, setSubject] = React.useState('')
  const [bodyText, setBodyText] = React.useState('')
  const [format, setFormat] = React.useState<'html' | 'text' | 'multipart'>('html')
  const [favorite, setFavorite] = React.useState(false)
  const [contactID, setContactID] = React.useState<number>(0)
  const [preview, setPreview] = React.useState<RenderedTemplate | null>(null)
  const [showImages, setShowImages] = React.useState(false)
  const [dirty, setDirty] = React.useState(false)

  const detail = useQuery({
    queryKey: ['template', templateID],
    queryFn: () => get<TemplateDetail>(`/api/templates/${templateID}`),
    enabled: Number.isFinite(templateID) && templateID > 0,
  })
  const contacts = useQuery({
    queryKey: ['contacts', 'preview-picker'],
    queryFn: () => get<Page<Contact>>('/api/contacts?page_size=100'),
  })
  const attachments = useQuery({
    queryKey: ['template-attachments', templateID],
    queryFn: () => get<TemplateAttachment[]>(`/api/templates/${templateID}/attachments`),
    enabled: Number.isFinite(templateID) && templateID > 0,
  })
  const [uploading, setUploading] = React.useState(false)
  const fileRef = React.useRef<HTMLInputElement>(null)

  const uploadAttachment = async (file: File) => {
    if (file.size > 25 << 20) {
      toast.error('Файл больше 25 МБ')
      return
    }
    setUploading(true)
    try {
      const form = new FormData()
      form.append('file', file)
      await api(`/api/templates/${templateID}/attachments`, { method: 'POST', body: form })
      toast.success('Вложение добавлено')
      void attachments.refetch()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось добавить вложение')
    } finally {
      setUploading(false)
      if (fileRef.current) fileRef.current.value = ''
    }
  }

  const removeAttachment = async (attachment: TemplateAttachment) => {
    if (!window.confirm(`Удалить вложение «${attachment.filename}»?`)) return
    try {
      await del(`/api/templates/${templateID}/attachments/${attachment.id}`)
      toast.success('Вложение удалено')
      void attachments.refetch()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось удалить вложение')
    }
  }

  const editor = useEditor({
    extensions: [StarterKit],
    content: '',
    editorProps: {
      attributes: {
        class: 'focus:outline-none',
        'aria-label': 'HTML-редактор шаблона',
      },
    },
    onUpdate: ({ editor: instance }) => {
      setDirty(true)
      void instance
    },
  })

  React.useEffect(() => {
    const template = detail.data?.template
    if (!template || !editor) return
    setName(template.name)
    setCategory(template.category)
    setSubject(template.subject)
    setBodyText(template.body_text)
    setFormat(template.format)
    setFavorite(template.is_favorite)
    editor.commands.setContent(template.body_html || '<p></p>', { emitUpdate: false })
    setDirty(false)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [detail.data?.template?.id, editor])

  React.useEffect(() => {
    const first = contacts.data?.items[0]
    if (first && !contactID) setContactID(first.id)
  }, [contacts.data, contactID])

  const save = useMutation({
    mutationFn: () =>
      put<Template>(`/api/templates/${templateID}`, {
        name,
        category,
        subject,
        body_html: editor?.getHTML() ?? '',
        body_text: bodyText,
        format,
        is_favorite: favorite,
      }),
    onSuccess: () => {
      toast.success('Шаблон сохранён как новая версия')
      setDirty(false)
      void queryClient.invalidateQueries({ queryKey: ['template', templateID] })
      void queryClient.invalidateQueries({ queryKey: ['templates'] })
      void queryClient.invalidateQueries({ queryKey: ['template-attachments', templateID] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось сохранить шаблон'),
  })

  const renderPreview = useMutation({
    mutationFn: () => post<RenderedTemplate[]>(`/api/templates/${templateID}/preview`, { contact_ids: contactID ? [contactID] : [] }),
    onSuccess: (items) => {
      setPreview(items[0] ?? null)
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось построить предпросмотр'),
  })

  if (!Number.isFinite(templateID) || templateID <= 0) {
    return <EmptyState title="Некорректный шаблон" />
  }

  return (
    <div className="animate-fade-up">
      <div className="mb-3 flex items-center justify-between gap-3">
        <button onClick={() => navigate('/templates')} className="flex items-center gap-1.5 text-[11.5px] font-semibold text-muted hover:text-ink">
          <ArrowLeft className="h-3.5 w-3.5" /> Все шаблоны
        </button>
        <div className="flex items-center gap-2">
          <Button size="sm" variant="secondary" onClick={() => { if (!dirty) { toast.info('Нет несохранённых изменений'); return }; save.mutate() }} disabled={!dirty} loading={save.isPending}>
            <Save className="h-3.5 w-3.5" /> {dirty ? 'Сохранить версию' : 'Сохранено'}
          </Button>
          <Button size="sm" variant="primary" onClick={() => renderPreview.mutate()} loading={renderPreview.isPending}>
            <Eye className="h-3.5 w-3.5" /> Предпросмотр
          </Button>
        </div>
      </div>

      {detail.isLoading ? (
        <Skeleton className="h-[70vh]" />
      ) : !detail.data ? (
        <EmptyState title="Шаблон не найден" description="Возможно, он был удалён." />
      ) : (
        <div className="grid gap-4 xl:grid-cols-[1fr_420px]">
          <Card className="overflow-hidden">
            <div className="space-y-3 border-b border-line p-4">
              <div className="flex items-center gap-2">
                <input
                  value={name}
                  onChange={(event) => { setName(event.target.value); setDirty(true) }}
                  className="min-w-0 flex-1 border-0 bg-transparent text-[18px] font-semibold tracking-[-0.03em] outline-none placeholder:text-faint"
                  placeholder="Название шаблона"
                />
                <button onClick={() => { setFavorite((value) => !value); setDirty(true) }} aria-label="В избранное">
                  <Star className={cn('h-4 w-4', favorite ? 'fill-accent text-accent' : 'text-faint hover:text-ink')} />
                </button>
              </div>
              <div className="grid grid-cols-[1fr_180px] gap-2">
                <div>
                  <div className="eyebrow mb-1">Тема письма</div>
                  <Input value={subject} onChange={(event) => { setSubject(event.target.value); setDirty(true) }} placeholder="{{first_name}}, предложение для {{company_name}}" />
                </div>
                <div>
                  <div className="eyebrow mb-1">Формат</div>
                  <NativeSelect value={format} onChange={(event) => { setFormat(event.target.value as typeof format); setDirty(true) }}>
                    <option value="html">HTML + текст</option>
                    <option value="text">Только текст</option>
                    <option value="multipart">Multipart</option>
                  </NativeSelect>
                </div>
              </div>
              <div>
                <div className="eyebrow mb-1">Категория</div>
                <Input value={category} onChange={(event) => { setCategory(event.target.value); setDirty(true) }} placeholder="Продажи, повторное письмо…" />
              </div>
            </div>

            <div className="sticky top-0 z-10 flex flex-wrap items-center gap-0.5 border-b border-line bg-surface/95 px-2 py-1.5 backdrop-blur">
              <ToolbarButton active={editor?.isActive('bold')} onClick={() => editor?.chain().focus().toggleBold().run()} label="Жирный"><Bold className="h-3.5 w-3.5" /></ToolbarButton>
              <ToolbarButton active={editor?.isActive('italic')} onClick={() => editor?.chain().focus().toggleItalic().run()} label="Курсив"><Italic className="h-3.5 w-3.5" /></ToolbarButton>
              <span className="mx-1 h-4 w-px bg-line" />
              <ToolbarButton active={editor?.isActive('heading', { level: 1 })} onClick={() => editor?.chain().focus().toggleHeading({ level: 1 }).run()} label="Заголовок 1"><Heading1 className="h-3.5 w-3.5" /></ToolbarButton>
              <ToolbarButton active={editor?.isActive('heading', { level: 2 })} onClick={() => editor?.chain().focus().toggleHeading({ level: 2 }).run()} label="Заголовок 2"><Heading2 className="h-3.5 w-3.5" /></ToolbarButton>
              <span className="mx-1 h-4 w-px bg-line" />
              <ToolbarButton active={editor?.isActive('bulletList')} onClick={() => editor?.chain().focus().toggleBulletList().run()} label="Список"><List className="h-3.5 w-3.5" /></ToolbarButton>
              <ToolbarButton active={editor?.isActive('orderedList')} onClick={() => editor?.chain().focus().toggleOrderedList().run()} label="Нумерованный список"><ListOrdered className="h-3.5 w-3.5" /></ToolbarButton>
              <ToolbarButton active={editor?.isActive('blockquote')} onClick={() => editor?.chain().focus().toggleBlockquote().run()} label="Цитата"><Quote className="h-3.5 w-3.5" /></ToolbarButton>
              <span className="mx-1 h-4 w-px bg-line" />
              <ToolbarButton onClick={() => editor?.chain().focus().undo().run()} label="Отменить"><Undo2 className="h-3.5 w-3.5" /></ToolbarButton>
              <ToolbarButton onClick={() => editor?.chain().focus().redo().run()} label="Повторить"><Redo2 className="h-3.5 w-3.5" /></ToolbarButton>
              <span className="mx-1 h-4 w-px bg-line" />
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <button className="flex h-7 items-center gap-1 rounded px-1.5 text-[10.5px] font-semibold text-muted hover:bg-elevated hover:text-ink">
                    <Variable className="h-3.5 w-3.5" /> Вставить переменную <ChevronDown className="h-2.5 w-2.5" />
                  </button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="start" className="max-h-[300px] overflow-y-auto">
                  {['first_name', 'last_name', 'full_name', 'company_name', 'position', 'industry', 'city', 'website', 'sender_name', 'sender_company', 'sender_email'].map((variable) => (
                    <DropdownMenuItem key={variable} onSelect={() => { editor?.chain().focus().insertContent(`{{${variable}}}`).run(); setDirty(true) }}>
                      <span className="font-mono text-[10.5px]">{`{{${variable}}}`}</span>
                    </DropdownMenuItem>
                  ))}
                </DropdownMenuContent>
              </DropdownMenu>
              <span className="ml-auto text-[9.5px] text-faint">{editor?.storage.characterCount?.characters?.() ?? 0} симв.</span>
            </div>
            <div className="min-h-[420px] px-4 py-3">
              <EditorContent editor={editor} />
            </div>
            <div className="border-t border-line p-4">
              <div className="eyebrow mb-1">Текстовая версия</div>
              <Textarea value={bodyText} onChange={(event) => { setBodyText(event.target.value); setDirty(true) }} rows={3} placeholder="Plain-text fallback. Если пусто, будет сгенерирован из HTML." />
            </div>
          </Card>

          <div className="space-y-3">
            <Card className="overflow-hidden">
              <div className="flex items-center justify-between border-b border-line px-3 py-2">
                <div className="text-[12px] font-semibold">Предпросмотр</div>
                <div className="flex items-center gap-1.5 text-[10px] text-muted">
                  <span>Внешние изображения</span>
                  <input type="checkbox" checked={showImages} onChange={(event) => setShowImages(event.target.checked)} className="accent-[rgb(var(--accent))]" />
                </div>
              </div>
              <div className="border-b border-line px-3 py-2">
                <NativeSelect value={String(contactID)} onChange={(event) => setContactID(Number(event.target.value))}>
                  <option value="0">Автоматически (3 контакта)</option>
                  {contacts.data?.items.map((contact) => (
                    <option key={contact.id} value={contact.id}>{contact.full_name || contact.email}</option>
                  ))}
                </NativeSelect>
              </div>
              <div className="p-3">
                {preview ? (
                  <>
                    <div className="rounded-md border border-line bg-elevated/50 px-3 py-2">
                      <div className="eyebrow mb-1">Тема</div>
                      <p className="text-[12px] font-medium">{preview.subject || '—'}</p>
                    </div>
                    {preview.missing.length ? (
                      <div className="mt-2 rounded-md border border-warning/25 bg-warning/[0.06] px-3 py-2 text-[10.5px] text-warning">
                        Не заполнено: {preview.missing.join(', ')}
                      </div>
                    ) : null}
                    <div className="mt-2 overflow-hidden rounded-md border border-line bg-white">
                      <iframe
                        title="Предпросмотр письма"
                        sandbox=""
                        srcDoc={previewDocument(preview.html, showImages)}
                        className="h-[360px] w-full"
                      />
                    </div>
                    <p className="mt-2 text-[9.5px] text-faint">Контакт: {preview.contact}</p>
                  </>
                ) : (
                  <EmptyState className="py-8" icon={<Eye className="h-4 w-4" />} title="Предпросмотр не построен" description="Нажмите «Предпросмотр». Переменные берутся из реальной карточки контакта." />
                )}
              </div>
            </Card>

            <Card>
              <div className="border-b border-line px-3 py-2 text-[12px] font-semibold">Переменные шаблона</div>
              <div className="max-h-[180px] overflow-y-auto p-3">
                {detail.data.template.variables.length ? (
                  <div className="flex flex-wrap gap-1.5">
                    {detail.data.template.variables.map((variable) => (
                      <span key={variable} className="rounded border border-line bg-elevated px-1.5 py-0.5 font-mono text-[9.5px] text-muted">{`{{${variable}}}`}</span>
                    ))}
                  </div>
                ) : (
                  <p className="text-[10.5px] text-faint">Переменных пока нет. Вставьте их из меню редактора.</p>
                )}
              </div>
            </Card>

            <Card>
              <div className="flex items-center justify-between border-b border-line px-3 py-2">
                <span className="text-[12px] font-semibold">Версии</span>
                <span className="text-[10px] text-faint">Текущая v{detail.data.template.current_version}</span>
              </div>
              <div className="max-h-[200px] divide-y divide-line overflow-y-auto">
                {detail.data.versions.map((version) => (
                  <div key={version.id} className="flex items-center justify-between px-3 py-2">
                    <span className="numeric text-[11px]">v{version.version}</span>
                    <span className="text-[9.5px] text-faint">{formatDateTime(version.created_at, timezone)}</span>
                  </div>
                ))}
              </div>
            </Card>

            <Card>
              <div className="flex items-center justify-between border-b border-line px-3 py-2">
                <span className="flex items-center gap-1.5 text-[12px] font-semibold">
                  <Paperclip className="h-3.5 w-3.5 text-faint" /> Вложения
                </span>
                <span className="text-[10px] text-faint">{attachments.data?.length ?? 0}/10</span>
              </div>
              <div className="divide-y divide-line">
                {attachments.data?.length ? attachments.data.map((attachment) => (
                  <div key={attachment.id} className="px-3 py-2">
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <a
                          href={`/api/templates/${templateID}/attachments/${attachment.id}/download`}
                          className="block truncate text-[11px] font-medium hover:text-accent"
                          title={attachment.filename}
                        >
                          {attachment.filename}
                        </a>
                        <div className="mt-0.5 text-[9.5px] text-faint">
                          {humanSize(attachment.size)} · {attachment.content_type}
                        </div>
                      </div>
                      <button
                        type="button"
                        onClick={() => void removeAttachment(attachment)}
                        className="rounded p-1 text-faint hover:bg-danger/10 hover:text-danger"
                        aria-label={`Удалить ${attachment.filename}`}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                )) : (
                  <p className="px-3 py-4 text-[10.5px] leading-relaxed text-faint">
                    Вложений нет. Файлы прикрепляются к текущей версии шаблона и попадают в каждое письмо кампании.
                  </p>
                )}
              </div>
              <div className="border-t border-line p-3">
                <input
                  ref={fileRef}
                  type="file"
                  className="hidden"
                  onChange={(event) => {
                    const file = event.target.files?.[0]
                    if (file) void uploadAttachment(file)
                  }}
                />
                <Button
                  size="sm"
                  variant="secondary"
                  className="w-full"
                  loading={uploading}
                  disabled={(attachments.data?.length ?? 0) >= 10}
                  onClick={() => fileRef.current?.click()}
                >
                  <Upload className="h-3.5 w-3.5" /> Прикрепить файл
                </Button>
                <p className="mt-2 text-[9.5px] leading-relaxed text-faint">
                  До 25 МБ на файл, 40 МБ на версию. Исполняемые файлы и макросы Office блокируются. Файлы не сканируются антивирусом.
                </p>
              </div>
            </Card>
          </div>
        </div>
      )}
    </div>
  )
}

function ToolbarButton({ onClick, active, label, children }: { onClick: () => void; active?: boolean; label: string; children: React.ReactNode }) {
  return (
    <Tooltip content={label}>
      <button
        type="button"
        onClick={onClick}
        className={cn('grid h-7 w-7 place-items-center rounded text-muted hover:bg-elevated hover:text-ink', active && 'bg-accent/10 text-accent')}
        aria-label={label}
      >
        {children}
      </button>
    </Tooltip>
  )
}

function previewDocument(html: string, images: boolean) {
  const imgPolicy = images ? "img-src data: https:;" : "img-src data:;"
  return `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; ${imgPolicy} style-src 'unsafe-inline';"><style>
    body{margin:0;padding:18px;font-family:Arial,sans-serif;font-size:13px;line-height:1.6;color:#1a1a1a;background:#fff}
    a{color:#d34c25} img{max-width:100%;height:auto} table{border-collapse:collapse} td,th{border:1px solid #ddd;padding:6px}
  </style></head><body>${html}</body></html>`
}

function htmlToText(html: string) {
  const div = document.createElement('div')
  div.innerHTML = html
  return (div.textContent ?? '').replace(/\s+/g, ' ').trim() || 'Пустой шаблон'
}

