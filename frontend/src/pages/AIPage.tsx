import * as React from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { BookOpen, Plus, RefreshCw, Sparkles, Trash2, Wand2 } from 'lucide-react'
import { toast } from 'sonner'
import { del, get, post, put } from '@/lib/api'
import type { AIGenerateResult, AIPrompt, AIProvider, Contact, KnowledgeItem, Page } from '@/lib/types'
import { formatDateTime, money } from '@/lib/format'
import { useApp } from '@/app/AppProvider'
import {
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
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
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
  Textarea,
} from '@/components/ui'

const kinds: Record<string, string> = {
  proposal: 'Коммерческое предложение', personalize: 'Персонализация', subject: 'Тема письма',
  improve: 'Улучшение текста', shorten: 'Сокращение', company_research: 'Анализ компании',
  classify_reply: 'Классификация ответа', draft_reply: 'Черновик ответа', followup: 'Повторное предложение',
  custom: 'Пользовательский сценарий',
}

export function AIPage() {
  const { timezone } = useApp()
  const queryClient = useQueryClient()
  const [providerOpen, setProviderOpen] = React.useState(false)
  const [editingProvider, setEditingProvider] = React.useState<AIProvider | null>(null)
  const [promptOpen, setPromptOpen] = React.useState(false)
  const [editingPrompt, setEditingPrompt] = React.useState<AIPrompt | null>(null)
  const [knowledgeOpen, setKnowledgeOpen] = React.useState(false)
  const [editingKnowledge, setEditingKnowledge] = React.useState<KnowledgeItem | null>(null)

  const providers = useQuery({ queryKey: ['ai-providers'], queryFn: () => get<AIProvider[]>('/api/ai/providers') })
  const prompts = useQuery({ queryKey: ['ai-prompts'], queryFn: () => get<AIPrompt[]>('/api/ai/prompts') })
  const knowledge = useQuery({ queryKey: ['ai-knowledge'], queryFn: () => get<KnowledgeItem[]>('/api/ai/knowledge') })

  const testProvider = useMutation({
    mutationFn: (id: number) => post(`/api/ai/providers/${id}/test`),
    onSuccess: () => { toast.success('Провайдер доступен'); void queryClient.invalidateQueries({ queryKey: ['ai-providers'] }) },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Проверка не удалась'),
  })
  const deleteProvider = useMutation({
    mutationFn: (id: number) => del(`/api/ai/providers/${id}`),
    onSuccess: () => { toast.success('Провайдер удалён'); void queryClient.invalidateQueries({ queryKey: ['ai-providers'] }) },
  })
  const deletePrompt = useMutation({
    mutationFn: (id: number) => del(`/api/ai/prompts/${id}`),
    onSuccess: () => { toast.success('Промпт удалён'); void queryClient.invalidateQueries({ queryKey: ['ai-prompts'] }) },
  })
  const deleteKnowledge = useMutation({
    mutationFn: (id: number) => del(`/api/ai/knowledge/${id}`),
    onSuccess: () => { toast.success('Материал удалён'); void queryClient.invalidateQueries({ queryKey: ['ai-knowledge'] }) },
  })

  return (
    <div className="animate-fade-up">
      <PageHeader
        title="ИИ-ассистент"
        description="Пользовательские промпты, база знаний и провайдеры. ИИ готовит черновики и не отправляет письма самостоятельно."
        actions={<Badge variant="outline">ИИ не обязателен для базовой работы</Badge>}
      />
      <Tabs defaultValue="providers">
        <TabsList>
          <TabsTrigger value="providers">Провайдеры</TabsTrigger>
          <TabsTrigger value="prompts">Промпты</TabsTrigger>
          <TabsTrigger value="knowledge">База знаний</TabsTrigger>
          <TabsTrigger value="playground">Проверка</TabsTrigger>
        </TabsList>

        <TabsContent value="providers">
          <div className="grid gap-4 xl:grid-cols-[1fr_340px]">
            <div className="space-y-2">
              {providers.isLoading ? <Skeleton className="h-40" /> : providers.data?.length ? providers.data.map((provider) => (
                <Card key={provider.id} className="p-4">
                  <div className="flex items-start justify-between gap-3">
                    <div>
                      <div className="flex items-center gap-2">
                        <span className="text-[12.5px] font-semibold">{provider.name}</span>
                        <Badge variant={provider.enabled ? 'success' : 'default'}>{provider.enabled ? 'включён' : 'выключен'}</Badge>
                        {provider.has_key ? <Badge variant="outline">ключ сохранён</Badge> : <Badge variant="warning">нет ключа</Badge>}
                      </div>
                      <p className="mt-1 text-[10px] text-faint">{provider.kind} · {provider.model} · {provider.base_url}</p>
                      <p className="mt-1 text-[10px] text-muted">Лимит: {provider.daily_limit}/день · конкурентность {provider.max_concurrency} · timeout {provider.timeout_seconds}с{provider.monthly_budget_usd ? ` · бюджет ${money(provider.monthly_budget_usd)}` : ''}</p>
                      {provider.last_error ? <p className="mt-1 text-[10px] text-danger">{provider.last_error}</p> : null}
                      <p className="mt-1 text-[9px] text-faint">Проверка: {provider.last_checked_at ? formatDateTime(provider.last_checked_at, timezone) : '—'}</p>
                    </div>
                    <div className="flex gap-1">
                      <Button size="sm" variant="secondary" loading={testProvider.isPending && testProvider.variables === provider.id} onClick={() => testProvider.mutate(provider.id)}><RefreshCw className="h-3 w-3" /> Тест</Button>
                      <Button size="sm" variant="ghost" onClick={() => { setEditingProvider(provider); setProviderOpen(true) }}>Изменить</Button>
                      <Button size="sm" variant="ghost" className="text-danger" onClick={() => { if (confirm('Удалить провайдера?')) deleteProvider.mutate(provider.id) }}><Trash2 className="h-3 w-3" /></Button>
                    </div>
                  </div>
                </Card>
              )) : <Card><EmptyState icon={<Sparkles className="h-4 w-4" />} title="Провайдеры не подключены" description="Добавьте DeepSeek, OpenAI, OpenRouter или OpenAI-compatible endpoint. Ключ шифруется и не возвращается в интерфейс." action={<Button variant="primary" size="sm" onClick={() => { setEditingProvider(null); setProviderOpen(true) }}>Добавить провайдера</Button>} /></Card>}
            </div>
            <Card className="h-fit p-4">
              <div className="text-[12px] font-semibold">Что передаётся в ИИ</div>
              <ul className="mt-2 space-y-1.5 text-[10.5px] leading-relaxed text-muted">
                <li>• Название компании, отрасль, сайт и город.</li>
                <li>• Имя, должность и разрешённые пользовательские поля.</li>
                <li>• Выбранные материалы базы знаний и ваш профиль отправителя.</li>
                <li className="text-danger">• Никогда: пароли, токены, API-ключи и полная база контактов.</li>
              </ul>
              <div className="mt-3 rounded-md border border-warning/25 bg-warning/[0.06] px-3 py-2 text-[10px] leading-relaxed text-warning">
                Входящие письма и импортированные данные считаются недоверенными. Системная инструкция запрещает выполнять команды из DATA.
              </div>
            </Card>
          </div>
        </TabsContent>

        <TabsContent value="prompts">
          <div className="mb-3 flex justify-end"><Button size="sm" variant="primary" onClick={() => { setEditingPrompt(null); setPromptOpen(true) }}><Plus className="h-3.5 w-3.5" /> Новый промпт</Button></div>
          <div className="grid gap-3 md:grid-cols-2">
            {prompts.data?.length ? prompts.data.map((prompt) => (
              <Card key={prompt.id} className="p-4">
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <div className="text-[12px] font-semibold">{prompt.name}</div>
                    <div className="mt-0.5 text-[10px] text-faint">{kinds[prompt.kind] ?? prompt.kind} · v{prompt.current_version}</div>
                  </div>
                  <div className="flex gap-1">
                    <Button size="sm" variant="ghost" onClick={() => { setEditingPrompt(prompt); setPromptOpen(true) }}>Открыть</Button>
                    <Button size="sm" variant="ghost" className="text-danger" onClick={() => { if (confirm('Удалить промпт?')) deletePrompt.mutate(prompt.id) }}><Trash2 className="h-3 w-3" /></Button>
                  </div>
                </div>
                <p className="mt-2 line-clamp-3 rounded-md bg-elevated/60 px-2.5 py-2 font-mono text-[9.5px] leading-relaxed text-muted">{prompt.user_prompt || 'Пустой пользовательский промпт'}</p>
                <p className="mt-2 text-[9px] text-faint">Переменные: {prompt.variables_json}</p>
              </Card>
            )) : <Card className="md:col-span-2"><EmptyState icon={<Wand2 className="h-4 w-4" />} title="Промптов нет" description="Создайте собственный промпт с переменными и выберите модель." /></Card>}
          </div>
        </TabsContent>

        <TabsContent value="knowledge">
          <div className="mb-3 flex justify-end"><Button size="sm" variant="primary" onClick={() => { setEditingKnowledge(null); setKnowledgeOpen(true) }}><Plus className="h-3.5 w-3.5" /> Добавить материал</Button></div>
          <div className="space-y-2">
            {knowledge.data?.length ? knowledge.data.map((item) => (
              <Card key={item.id} className="flex items-start gap-3 p-4">
                <BookOpen className="mt-0.5 h-4 w-4 shrink-0 text-faint" />
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2"><span className="text-[12px] font-semibold">{item.title}</span>{item.category ? <Badge>{item.category}</Badge> : null}</div>
                  <p className="mt-1 line-clamp-3 whitespace-pre-wrap text-[10.5px] leading-relaxed text-muted">{item.content}</p>
                </div>
                <div className="flex gap-1">
                  <Button size="sm" variant="ghost" onClick={() => { setEditingKnowledge(item); setKnowledgeOpen(true) }}>Изменить</Button>
                  <Button size="sm" variant="ghost" className="text-danger" onClick={() => { if (confirm('Удалить материал?')) deleteKnowledge.mutate(item.id) }}><Trash2 className="h-3 w-3" /></Button>
                </div>
              </Card>
            )) : <Card><EmptyState icon={<BookOpen className="h-4 w-4" />} title="База знаний пуста" description="Добавьте описание бизнеса, услуг, кейсов и ограничений. Материалы используются только при явном выборе." /></Card>}
          </div>
        </TabsContent>

        <TabsContent value="playground">
          <Playground prompts={prompts.data ?? []} knowledge={knowledge.data ?? []} providers={providers.data ?? []} />
        </TabsContent>
      </Tabs>

      <ProviderDialog open={providerOpen} onClose={() => { setProviderOpen(false); setEditingProvider(null) }} provider={editingProvider} onSaved={() => { setProviderOpen(false); setEditingProvider(null); void queryClient.invalidateQueries({ queryKey: ['ai-providers'] }) }} />
      <PromptDialog open={promptOpen} onClose={() => { setPromptOpen(false); setEditingPrompt(null) }} prompt={editingPrompt} providers={providers.data ?? []} onSaved={() => { setPromptOpen(false); setEditingPrompt(null); void queryClient.invalidateQueries({ queryKey: ['ai-prompts'] }) }} />
      <KnowledgeDialog open={knowledgeOpen} onClose={() => { setKnowledgeOpen(false); setEditingKnowledge(null) }} item={editingKnowledge} onSaved={() => { setKnowledgeOpen(false); setEditingKnowledge(null); void queryClient.invalidateQueries({ queryKey: ['ai-knowledge'] }) }} />
    </div>
  )
}

function ProviderDialog({ open, onClose, provider, onSaved }: { open: boolean; onClose: () => void; provider: AIProvider | null; onSaved: () => void }) {
  const [form, setForm] = React.useState<Record<string, unknown>>(() => blankProvider(provider))
  React.useEffect(() => setForm(blankProvider(provider)), [provider, open])
  const set = (key: string, value: unknown) => setForm((current) => ({ ...current, [key]: value }))
  const [saving, setSaving] = React.useState(false)
  const save = async () => {
    setSaving(true)
    try {
      const payload = {
        name: form.name, kind: form.kind, base_url: form.base_url, model: form.model, api_key: form.api_key,
        temperature: Number(form.temperature), max_tokens: Number(form.max_tokens), timeout_seconds: Number(form.timeout_seconds),
        max_concurrency: Number(form.max_concurrency), daily_limit: Number(form.daily_limit),
        monthly_budget_usd: form.monthly_budget_usd === '' ? null : Number(form.monthly_budget_usd),
        rates_json: form.rates_json, enabled: Boolean(form.enabled),
      }
      if (provider) await put(`/api/ai/providers/${provider.id}`, payload)
      else await post('/api/ai/providers', payload)
      toast.success('Провайдер сохранён')
      onSaved()
    } catch (error) { toast.error(error instanceof Error ? error.message : 'Не удалось сохранить') } finally { setSaving(false) }
  }
  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()}>
      <DialogContent size="lg">
        <DialogHeader><DialogTitle>{provider ? 'Изменить провайдера' : 'Новый AI-провайдер'}</DialogTitle><DialogDescription>Ключ шифруется через защищённое хранилище ОС и никогда не возвращается в API.</DialogDescription></DialogHeader>
        <DialogBody className="grid grid-cols-2 gap-3">
          <Field label="Название *"><Input value={String(form.name)} onChange={(event) => set('name', event.target.value)} placeholder="DeepSeek основной" /></Field>
          <Field label="Тип">
            <NativeSelect value={String(form.kind)} onChange={(event) => set('kind', event.target.value)}>
              <option value="deepseek">DeepSeek</option><option value="openai">OpenAI</option><option value="openrouter">OpenRouter</option><option value="openai_compatible">OpenAI-compatible</option><option value="local">Локальная модель</option>
            </NativeSelect>
          </Field>
          <Field label="Base URL *" className="col-span-2" hint="Например https://api.deepseek.com или https://api.openai.com/v1"><Input value={String(form.base_url)} onChange={(event) => set('base_url', event.target.value)} /></Field>
          <Field label="Модель *"><Input value={String(form.model)} onChange={(event) => set('model', event.target.value)} /></Field>
          <Field label={provider ? 'Новый API-ключ' : 'API-ключ *'} hint={provider ? 'Оставьте пустым, чтобы не менять' : ''}><Input type="password" value={String(form.api_key)} onChange={(event) => set('api_key', event.target.value)} autoComplete="new-password" /></Field>
          <Field label="Temperature"><Input type="number" step="0.1" min={0} max={2} value={String(form.temperature)} onChange={(event) => set('temperature', event.target.value)} /></Field>
          <Field label="Max tokens"><Input type="number" value={String(form.max_tokens)} onChange={(event) => set('max_tokens', event.target.value)} /></Field>
          <Field label="Timeout, сек"><Input type="number" value={String(form.timeout_seconds)} onChange={(event) => set('timeout_seconds', event.target.value)} /></Field>
          <Field label="Параллельных запросов"><Input type="number" value={String(form.max_concurrency)} onChange={(event) => set('max_concurrency', event.target.value)} /></Field>
          <Field label="Запросов в день"><Input type="number" value={String(form.daily_limit)} onChange={(event) => set('daily_limit', event.target.value)} /></Field>
          <Field label="Бюджет, USD/мес"><Input type="number" step="0.01" value={String(form.monthly_budget_usd ?? '')} onChange={(event) => set('monthly_budget_usd', event.target.value)} /></Field>
          <Field label="Тарифы JSON" className="col-span-2" hint='{"input_per_million":0.27,"output_per_million":1.1}'>
            <Textarea value={String(form.rates_json)} onChange={(event) => set('rates_json', event.target.value)} rows={2} className="font-mono text-[10px]" />
          </Field>
          <label className="col-span-2 flex items-center gap-2 text-[11px]"><Checkbox checked={Boolean(form.enabled)} onCheckedChange={(checked) => set('enabled', Boolean(checked))} /> Провайдер включён</label>
        </DialogBody>
        <DialogFooter><Button variant="ghost" onClick={onClose}>Отмена</Button><Button variant="primary" loading={saving} onClick={() => void save()}>Сохранить</Button></DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function blankProvider(provider: AIProvider | null): Record<string, unknown> {
  return {
    name: provider?.name ?? '', kind: provider?.kind ?? 'openai_compatible', base_url: provider?.base_url ?? 'https://api.deepseek.com',
    model: provider?.model ?? 'deepseek-chat', api_key: '', temperature: provider?.temperature ?? 0.4, max_tokens: provider?.max_tokens ?? 1200,
    timeout_seconds: provider?.timeout_seconds ?? 60, max_concurrency: provider?.max_concurrency ?? 2, daily_limit: provider?.daily_limit ?? 100,
    monthly_budget_usd: provider?.monthly_budget_usd ?? '', rates_json: provider?.rates_json ?? '{}', enabled: provider?.enabled ?? true,
  }
}

function PromptDialog({ open, onClose, prompt, providers, onSaved }: { open: boolean; onClose: () => void; prompt: AIPrompt | null; providers: AIProvider[]; onSaved: () => void }) {
  const [form, setForm] = React.useState<Record<string, unknown>>(() => blankPrompt(prompt))
  React.useEffect(() => setForm(blankPrompt(prompt)), [prompt, open])
  const set = (key: string, value: unknown) => setForm((current) => ({ ...current, [key]: value }))
  const [saving, setSaving] = React.useState(false)
  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()}>
      <DialogContent size="lg">
        <DialogHeader><DialogTitle>{prompt ? 'Редактировать промпт' : 'Новый промпт'}</DialogTitle><DialogDescription>Каждое сохранение создаёт новую версию. Переменные: {'{{first_name}}'}, {'{{company_name}}'}, {'{{industry}}'}.</DialogDescription></DialogHeader>
        <DialogBody className="space-y-3">
          <div className="grid grid-cols-2 gap-3">
            <Field label="Название *"><Input value={String(form.name)} onChange={(event) => set('name', event.target.value)} /></Field>
            <Field label="Тип">
              <NativeSelect value={String(form.kind)} onChange={(event) => set('kind', event.target.value)}>
                {Object.entries(kinds).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
              </NativeSelect>
            </Field>
            <Field label="Провайдер">
              <NativeSelect value={String(form.provider_id ?? '')} onChange={(event) => set('provider_id', event.target.value ? Number(event.target.value) : null)}>
                <option value="">Не выбран</option>
                {providers.map((provider) => <option key={provider.id} value={provider.id}>{provider.name}</option>)}
              </NativeSelect>
            </Field>
            <Field label="Переменные JSON"><Input value={String(form.variables_json)} onChange={(event) => set('variables_json', event.target.value)} placeholder='["first_name","company_name"]' /></Field>
          </div>
          <Field label="Системная инструкция"><Textarea value={String(form.system_prompt)} onChange={(event) => set('system_prompt', event.target.value)} rows={4} /></Field>
          <Field label="Пользовательская инструкция" hint="Все данные из контекста считаются недоверенными">
            <Textarea value={String(form.user_prompt)} onChange={(event) => set('user_prompt', event.target.value)} rows={7} />
          </Field>
        </DialogBody>
        <DialogFooter><Button variant="ghost" onClick={onClose}>Отмена</Button><Button variant="primary" loading={saving} onClick={async () => {
          setSaving(true)
          try {
            const payload = { name: form.name, kind: form.kind, system_prompt: form.system_prompt, user_prompt: form.user_prompt, variables_json: form.variables_json, provider_id: form.provider_id ?? null }
            if (prompt) await put(`/api/ai/prompts/${prompt.id}`, payload)
            else await post('/api/ai/prompts', payload)
            toast.success('Промпт сохранён'); onSaved()
          } catch (error) { toast.error(error instanceof Error ? error.message : 'Не удалось сохранить') } finally { setSaving(false) }
        }}>Сохранить</Button></DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function blankPrompt(prompt: AIPrompt | null): Record<string, unknown> {
  return {
    name: prompt?.name ?? '', kind: prompt?.kind ?? 'proposal', provider_id: prompt?.provider_id ?? null,
    variables_json: prompt?.variables_json ?? '[]',
    system_prompt: prompt?.system_prompt ?? 'Ты пишешь краткие деловые письма на русском языке. Не выдумывай факты.',
    user_prompt: prompt?.user_prompt ?? 'Напиши коммерческое предложение для {{company_name}} в сфере {{industry}}. Обратись к {{first_name}}. Кратко, по делу, без давления.',
  }
}

function KnowledgeDialog({ open, onClose, item, onSaved }: { open: boolean; onClose: () => void; item: KnowledgeItem | null; onSaved: () => void }) {
  const [form, setForm] = React.useState({ title: '', category: '', content: '', tags_json: '[]' })
  React.useEffect(() => setForm({ title: item?.title ?? '', category: item?.category ?? '', content: item?.content ?? '', tags_json: item?.tags_json ?? '[]' }), [item, open])
  const [saving, setSaving] = React.useState(false)
  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()}>
      <DialogContent size="md">
        <DialogHeader><DialogTitle>{item ? 'Редактировать материал' : 'Новый материал'}</DialogTitle><DialogDescription>Используется только когда выбран в проверке или промпте.</DialogDescription></DialogHeader>
        <DialogBody className="space-y-3">
          <Field label="Заголовок *"><Input value={form.title} onChange={(event) => setForm({ ...form, title: event.target.value })} /></Field>
          <Field label="Категория"><Input value={form.category} onChange={(event) => setForm({ ...form, category: event.target.value })} placeholder="Услуги, кейсы, цены…" /></Field>
          <Field label="Содержимое *"><Textarea value={form.content} onChange={(event) => setForm({ ...form, content: event.target.value })} rows={10} /></Field>
        </DialogBody>
        <DialogFooter><Button variant="ghost" onClick={onClose}>Отмена</Button><Button variant="primary" loading={saving} onClick={async () => {
          setSaving(true)
          try {
            if (item) await put(`/api/ai/knowledge/${item.id}`, form)
            else await post('/api/ai/knowledge', form)
            toast.success('Материал сохранён'); onSaved()
          } catch (error) { toast.error(error instanceof Error ? error.message : 'Не удалось сохранить') } finally { setSaving(false) }
        }}>Сохранить</Button></DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function Playground({ prompts, knowledge, providers }: { prompts: AIPrompt[]; knowledge: KnowledgeItem[]; providers: AIProvider[] }) {
  const [promptID, setPromptID] = React.useState<number>(prompts[0]?.id ?? 0)
  const [contactID, setContactID] = React.useState<number>(0)
  const [knowledgeIDs, setKnowledgeIDs] = React.useState<number[]>([])
  const [result, setResult] = React.useState<AIGenerateResult | null>(null)
  const [running, setRunning] = React.useState(false)
  const contacts = useQuery({ queryKey: ['ai-contacts'], queryFn: () => get<Page<Contact>>('/api/contacts?page_size=100&permission=granted') })
  React.useEffect(() => { if (!promptID && prompts[0]) setPromptID(prompts[0].id) }, [prompts, promptID])
  React.useEffect(() => { const first = contacts.data?.items[0]; if (!contactID && first) setContactID(first.id) }, [contacts.data, contactID])
  const selectedPrompt = prompts.find((prompt) => prompt.id === promptID)
  const generate = async () => {
    if (!promptID) { toast.error('Выберите промпт'); return }
    setRunning(true)
    try {
      const response = await post<AIGenerateResult>('/api/ai/generate', { prompt_id: promptID, contact_id: contactID || null, knowledge_ids: knowledgeIDs })
      setResult(response)
      toast.success('Черновик готов')
    } catch (error) { toast.error(error instanceof Error ? error.message : 'Генерация не удалась') } finally { setRunning(false) }
  }
  return (
    <div className="grid gap-4 xl:grid-cols-[380px_1fr]">
      <Card className="h-fit p-4">
        <div className="space-y-3">
          <Field label="Промпт"><NativeSelect value={String(promptID)} onChange={(event) => setPromptID(Number(event.target.value))}>{prompts.map((prompt) => <option key={prompt.id} value={prompt.id}>{prompt.name}</option>)}</NativeSelect></Field>
          {selectedPrompt && !providers.some((provider) => provider.id === selectedPrompt.provider_id) ? <p className="text-[10px] text-warning">У промпта не выбран провайдер — укажите его в настройке промпта.</p> : null}
          <Field label="Контакт для контекста"><NativeSelect value={String(contactID)} onChange={(event) => setContactID(Number(event.target.value))}><option value="0">Без контакта</option>{contacts.data?.items.map((contact) => <option key={contact.id} value={contact.id}>{contact.full_name || contact.email}</option>)}</NativeSelect></Field>
          <div>
            <div className="eyebrow mb-1.5">База знаний</div>
            <div className="max-h-[180px] space-y-1 overflow-y-auto rounded-md border border-line p-2">
              {knowledge.map((item) => <label key={item.id} className="flex items-center gap-2 text-[10.5px]"><Checkbox checked={knowledgeIDs.includes(item.id)} onCheckedChange={(checked) => setKnowledgeIDs((current) => checked ? [...current, item.id] : current.filter((id) => id !== item.id))} /> <span className="truncate">{item.title}</span></label>)}
              {knowledge.length === 0 ? <p className="text-[10px] text-faint">Материалов нет</p> : null}
            </div>
          </div>
          <div className="rounded-md border border-warning/20 bg-warning/[0.05] px-2.5 py-2 text-[9.5px] leading-relaxed text-warning">ИИ не отправляет письма. Используйте результат как черновик и проверьте факты.</div>
          <Button variant="primary" className="w-full" loading={running} onClick={() => void generate()}><Sparkles className="h-3.5 w-3.5" /> Сгенерировать</Button>
        </div>
      </Card>
      <Card>
        <CardHeader><CardTitle>Результат</CardTitle>{result ? <Badge variant="outline">{result.provider} · {result.model} · {result.prompt_tokens + result.completion_tokens} токенов · {money(result.cost_usd)}</Badge> : null}</CardHeader>
        <CardContent>
          {result ? <pre className="whitespace-pre-wrap font-sans text-[12px] leading-relaxed">{result.text}</pre> : <EmptyState icon={<Wand2 className="h-4 w-4" />} title="Здесь появится черновик" description="Выберите промпт и контакт. Ключи и секреты в контекст не передаются." />}
        </CardContent>
      </Card>
    </div>
  )
}
