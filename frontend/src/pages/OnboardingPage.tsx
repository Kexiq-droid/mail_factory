import * as React from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ArrowLeft,
  ArrowRight,
  ArrowUpRight,
  AtSign,
  Building2,
  Check,
  CheckCircle2,
  FileSpreadsheet,
  Monitor,
  Moon,
  Send,
  Sparkles,
  Sun,
  UserRound,
  Wand2,
} from 'lucide-react'
import { toast } from 'sonner'
import { get, post, put } from '@/lib/api'
import { cn } from '@/lib/cn'
import { useApp } from '@/app/AppProvider'
import { Button, Card, Field, Input, NativeSelect, Progress } from '@/components/ui'
import type { Campaign, Company, Contact, EmailAccount, Options, Page } from '@/lib/types'

const steps = [
  { id: 'welcome', label: 'Знакомство', icon: Sparkles },
  { id: 'profile', label: 'Профиль', icon: UserRound },
  { id: 'company', label: 'Компания', icon: Building2 },
  { id: 'account', label: 'Почта', icon: AtSign },
  { id: 'import', label: 'База', icon: FileSpreadsheet },
  { id: 'campaign', label: 'Кампания', icon: Send },
  { id: 'done', label: 'Старт', icon: Check },
] as const

type StepID = (typeof steps)[number]['id']

type CheckResult = {
  ok: boolean
  message: string
  smtp?: { ok: boolean; message: string }
  imap?: { ok: boolean; message: string }
}

const providers = [
  { id: 'gmail', label: 'Gmail', hint: 'Пароль приложения Google' },
  { id: 'yandex', label: 'Яндекс', hint: 'Пароль приложения Яндекс' },
  { id: 'mailru', label: 'Mail.ru', hint: 'Пароль для внешнего приложения' },
] as const


export function OnboardingPage() {
  const { bootstrap, setTheme, theme, refreshBootstrap, timezone: accountTimezone } = useApp()
  const queryClient = useQueryClient()
  const [step, setStep] = React.useState<StepID>(() => {
    const saved = bootstrap.settings['onboarding.step'] ?? (typeof window !== 'undefined' ? window.localStorage.getItem('mailpilot.onboarding.step') : null)
    return steps.some((item) => item.id === saved) ? (saved as StepID) : 'welcome'
  })
  const [name, setName] = React.useState(bootstrap.settings['profile.name'] ?? '')
  const [senderName, setSenderName] = React.useState(bootstrap.settings['profile.sender_name'] ?? '')
  const [profileCompany, setProfileCompany] = React.useState(bootstrap.settings['profile.company'] ?? '')
  const [profileEmail, setProfileEmail] = React.useState(bootstrap.settings['profile.email'] ?? '')
  const [timezone, setTimezone] = React.useState(bootstrap.settings['profile.timezone'] ?? 'Europe/Moscow')
  const [companyName, setCompanyName] = React.useState(bootstrap.settings['profile.company'] ?? '')
  const [industry, setIndustry] = React.useState('')
  const [website, setWebsite] = React.useState('')
  const [city, setCity] = React.useState('')
  const [provider, setProvider] = React.useState<string>('gmail')
  const [accountEmail, setAccountEmail] = React.useState('')
  const [accountName, setAccountName] = React.useState('')
  const [secret, setSecret] = React.useState('')
  const [createdCompany, setCreatedCompany] = React.useState<Company | null>(null)
  const [createdAccount, setCreatedAccount] = React.useState<EmailAccount | null>(null)
  const [accountCheck, setAccountCheck] = React.useState<CheckResult | null>(null)
  const [saving, setSaving] = React.useState(false)
  const [connecting, setConnecting] = React.useState(false)
  const [testing, setTesting] = React.useState(false)

  const index = steps.findIndex((item) => item.id === step)
  const firstName = name.trim().split(/\s+/)[0] || 'коллега'

  const companiesQuery = useQuery({
    queryKey: ['onboarding', 'companies'],
    queryFn: () => get<Page<Company>>('/api/companies?page_size=1'),
    enabled: step === 'company' || step === 'done',
  })
  const accountsQuery = useQuery({
    queryKey: ['onboarding', 'accounts'],
    queryFn: () => get<EmailAccount[]>('/api/accounts'),
    enabled: step === 'account' || step === 'campaign' || step === 'done',
  })
  const contactsQuery = useQuery({
    queryKey: ['onboarding', 'contacts'],
    queryFn: () => get<Page<Contact>>('/api/contacts?page_size=1'),
    enabled: step === 'campaign' || step === 'done',
  })
  const campaignsQuery = useQuery({
    queryKey: ['onboarding', 'campaigns'],
    queryFn: () => get<Campaign[]>('/api/campaigns'),
    enabled: step === 'done',
  })
  const optionsQuery = useQuery({
    queryKey: ['options'],
    queryFn: () => get<Options>('/api/options'),
    enabled: step === 'campaign' || step === 'done',
  })

  const existingCompany = createdCompany ?? companiesQuery.data?.items?.[0] ?? null
  const existingAccount = createdAccount ?? accountsQuery.data?.[0] ?? null
  const templateCount = optionsQuery.data?.templates?.length ?? 0

  const go = (next: StepID) => {
    setStep(next)
    window.localStorage.setItem('mailpilot.onboarding.step', next)
    void put('/api/settings', { 'onboarding.step': next }).catch(() => undefined)
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  const persistProfile = async () => {
    await put('/api/settings', {
      'profile.name': name,
      'profile.sender_name': senderName || firstName,
      'profile.company': profileCompany,
      'profile.email': profileEmail,
      'profile.timezone': timezone,
      'ui.theme': theme,
    })
  }

  const finish = async (then = '/') => {
    setSaving(true)
    try {
      await persistProfile()
      await post('/api/onboarding/complete')
      window.localStorage.removeItem('mailpilot.onboarding.step')
      await queryClient.invalidateQueries()
      await refreshBootstrap()
      window.location.href = then
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось завершить настройку')
    } finally {
      setSaving(false)
    }
  }

  const saveProfileAndContinue = async () => {
    if (!name.trim()) {
      toast.error('Укажите имя — так проще персонально подсказывать')
      return
    }
    setSaving(true)
    try {
      await persistProfile()
      go('company')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось сохранить профиль')
    } finally {
      setSaving(false)
    }
  }

  const createCompany = async () => {
    if (!companyName.trim()) {
      toast.error('Введите название компании')
      return
    }
    setSaving(true)
    try {
      const created = await post<Company>('/api/companies', {
        name: companyName.trim(),
        industry: industry.trim(),
        website: website.trim(),
        city: city.trim(),
      })
      setCreatedCompany(created)
      setProfileCompany(created.name)
      await put('/api/settings', { 'profile.company': created.name })
      await queryClient.invalidateQueries({ queryKey: ['companies'] })
      await queryClient.invalidateQueries({ queryKey: ['options'] })
      toast.success('Компания создана — теперь подключим почту')
      go('account')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось создать компанию')
    } finally {
      setSaving(false)
    }
  }

  const connectAccount = async () => {
    if (!accountEmail.trim() || !secret) {
      toast.error('Нужны email и пароль приложения')
      return
    }
    setConnecting(true)
    setAccountCheck(null)
    try {
      const created = await post<EmailAccount>('/api/accounts', {
        email: accountEmail.trim(),
        display_name: (accountName.trim() || name.trim() || 'Основной отправитель'),
        provider,
        auth_type: 'password',
        username: accountEmail.trim(),
        secret,
        daily_limit: 100,
        hourly_limit: 20,
        work_days: [1, 2, 3, 4, 5],
        work_start: '09:00',
        work_end: '18:00',
        timezone: timezone || accountTimezone || 'Europe/Moscow',
        enabled: true,
      })
      setCreatedAccount(created)
      setProfileEmail(created.email)
      setSecret('')
      await put('/api/settings', { 'profile.email': created.email })
      await queryClient.invalidateQueries({ queryKey: ['accounts'] })
      await queryClient.invalidateQueries({ queryKey: ['options'] })
      toast.success('Аккаунт добавлен. Проверьте SMTP/IMAP перед первой отправкой.')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось добавить аккаунт')
    } finally {
      setConnecting(false)
    }
  }

  const testAccount = async () => {
    if (!existingAccount) return
    setTesting(true)
    setAccountCheck(null)
    try {
      const result = await post<CheckResult>(`/api/accounts/${existingAccount.id}/test`)
      setAccountCheck(result)
      if (result.ok) toast.success('SMTP и IMAP отвечают')
      else toast.error('Проверка выявила ошибку — аккаунт сохранён, но отправка не гарантирована')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось проверить аккаунт')
    } finally {
      setTesting(false)
    }
  }

  return (
    <div className="flex min-h-screen bg-canvas">
      <aside className="hidden w-[280px] shrink-0 flex-col border-r border-line bg-surface p-5 lg:flex">
        <div className="flex items-center gap-2.5">
          <span className="grid h-8 w-8 place-items-center rounded-lg bg-ink text-canvas">
            <Send className="h-4 w-4" />
          </span>
          <div>
            <div className="text-[14px] font-bold tracking-[-0.03em]">MailPilot</div>
            <div className="eyebrow mt-0.5">первый запуск</div>
          </div>
        </div>

        <div className="mt-8 space-y-1">
          {steps.map((item, itemIndex) => {
            const Icon = item.icon
            const active = item.id === step
            const done = itemIndex < index
            return (
              <button
                key={item.id}
                onClick={() => { if (itemIndex <= index) go(item.id) }}
                disabled={itemIndex > index}
                className={cn(
                  'flex w-full items-center gap-2.5 rounded-md px-2.5 py-2 text-left text-[12px] transition-colors disabled:cursor-default',
                  active ? 'bg-elevated font-semibold text-ink' : 'text-muted hover:bg-elevated/60 disabled:hover:bg-transparent',
                )}
              >
                <span className={cn('grid h-5 w-5 place-items-center rounded-full border text-[9px]', done ? 'border-success bg-success text-white' : active ? 'border-accent text-accent' : 'border-line text-faint')}>
                  {done ? <Check className="h-2.5 w-2.5" /> : <Icon className="h-2.5 w-2.5" />}
                </span>
                {item.label}
              </button>
            )
          })}
        </div>

        <div className="mt-auto rounded-md border border-line bg-elevated/40 p-3 text-[10px] leading-relaxed text-muted">
          <div className="mb-1 font-semibold text-ink">Можно пропустить</div>
          Любой шаг можно отложить: настройки и подсказки останутся доступны в разделах приложения.
        </div>
      </aside>

      <main className="flex flex-1 flex-col">
        <header className="flex h-[52px] items-center justify-between border-b border-line px-5">
          <div className="flex items-center gap-2 text-[12px] text-muted">
            <span className="font-semibold text-ink">Настройка</span>
            <span className="text-faint">/</span>
            <span>{steps[index]?.label}</span>
          </div>
          <button className="text-[11.5px] font-semibold text-muted hover:text-ink" onClick={() => void finish('/')}>
            Пропустить настройку
          </button>
        </header>

        <div className="flex flex-1 items-center justify-center p-6">
          <div className="w-full max-w-[680px]">
            <div className="mb-4 flex items-center gap-2">
              <Progress value={((index + 1) / steps.length) * 100} className="h-1" />
              <span className="numeric shrink-0 text-[9.5px] text-faint">{index + 1} / {steps.length}</span>
            </div>

            <Card className="p-7 shadow-pop">
              {step === 'welcome' ? (
                <StepShell
                  title={`Здравствуйте${name.trim() ? `, ${firstName}` : ''}!`}
                  description="Это ваш локальный пилот для B2B-рассылок. Проведу по четырём действиям: компания, почта, база и первая кампания. Данные остаются на этом компьютере."
                >
                  <div className="grid grid-cols-2 gap-2">
                    <TourCard icon={<Building2 className="h-4 w-4" />} title="Компания" text="Профиль отправителя и контекст для писем." />
                    <TourCard icon={<AtSign className="h-4 w-4" />} title="Почта" text="SMTP/IMAP, пароль приложения или Google OAuth." />
                    <TourCard icon={<FileSpreadsheet className="h-4 w-4" />} title="База" text="Импорт Excel/CSV с проверкой дублей." />
                    <TourCard icon={<Send className="h-4 w-4" />} title="Кампания" text="Сценарий, шаблон, аудитория и отправка." />
                  </div>

                  <div className="mt-4 rounded-lg border border-line bg-elevated/40 p-4 text-[11px] leading-relaxed text-muted">
                    <div className="mb-2 flex items-center gap-1.5 font-semibold text-ink"><Wand2 className="h-3.5 w-3.5 text-accent" /> Где что находится</div>
                    <div className="grid grid-cols-2 gap-x-5 gap-y-1.5">
                      <span><strong className="text-ink">Контакты</strong> — база, импорт, согласия</span>
                      <span><strong className="text-ink">Аккаунты</strong> — подключение почты</span>
                      <span><strong className="text-ink">Кампании</strong> — запуск и очередь</span>
                      <span><strong className="text-ink">Аналитика</strong> — ответы и открытия</span>
                    </div>
                  </div>

                  <div className="mt-5 flex items-center justify-between gap-3">
                    <div className="flex items-center gap-2">
                      {([['light', 'Светлая', Sun], ['dark', 'Тёмная', Moon], ['system', 'Системная', Monitor]] as const).map(([id, label, Icon]) => (
                        <button
                          key={id}
                          onClick={() => setTheme(id)}
                          className={cn('flex items-center gap-1.5 rounded-md border px-2 py-1.5 text-[10px] transition-colors', theme === id ? 'border-accent/60 bg-accent/[0.04] text-ink' : 'border-line text-muted hover:border-faint/60')}
                        >
                          <Icon className="h-3 w-3" /> {label}
                        </button>
                      ))}
                    </div>
                    <Button variant="primary" onClick={() => go('profile')}>Начать <ArrowRight className="h-3.5 w-3.5" /></Button>
                  </div>
                </StepShell>
              ) : null}

              {step === 'profile' ? (
                <StepShell title="Как вас представить?" description="Имя и подпись подставляются в шаблоны. Часовой пояс влияет на рабочие окна и даты.">
                  <div className="grid grid-cols-2 gap-3">
                    <Field label="Ваше имя"><Input value={name} onChange={(event) => setName(event.target.value)} placeholder="Иван Петров" autoFocus /></Field>
                    <Field label="Имя отправителя" hint="Можно короче"><Input value={senderName} onChange={(event) => setSenderName(event.target.value)} placeholder="Иван" /></Field>
                    <Field label="Рабочий email" hint="Можно изменить позже"><Input value={profileEmail} onChange={(event) => setProfileEmail(event.target.value)} type="email" placeholder="sales@company.ru" /></Field>
                    <Field label="Часовой пояс">
                      <NativeSelect value={timezone} onChange={(event) => setTimezone(event.target.value)}>
                        {['Europe/Moscow', 'Europe/Kaliningrad', 'Asia/Yekaterinburg', 'Asia/Novosibirsk', 'Asia/Krasnoyarsk', 'Asia/Irkutsk', 'Asia/Vladivostok', 'Asia/Almaty', 'Asia/Tbilisi', 'Asia/Dubai'].map((zone) => <option key={zone} value={zone}>{zone}</option>)}
                      </NativeSelect>
                    </Field>
                  </div>
                  <div className="mt-5 flex items-center gap-2">
                    <Button variant="ghost" onClick={() => go('welcome')}><ArrowLeft className="h-3.5 w-3.5" /> Назад</Button>
                    <Button variant="primary" loading={saving} onClick={() => void saveProfileAndContinue()}>Дальше: компания <ArrowRight className="h-3.5 w-3.5" /></Button>
                  </div>
                </StepShell>
              ) : null}

              {step === 'company' ? (
                <StepShell title={`Компания${firstName !== 'коллега' ? `, ${firstName}` : ''}`} description="Компания — контекст для шаблонов, аналитики и будущих клиентов. Поля можно заполнить позже.">
                  {existingCompany ? (
                    <div className="rounded-lg border border-success/25 bg-success/[0.05] p-4">
                      <div className="flex items-center gap-2 text-[12px] font-semibold"><CheckCircle2 className="h-4 w-4 text-success" /> {existingCompany.name}</div>
                      <p className="mt-1 text-[11px] text-muted">Компания уже создана. Следующий шаг — подключить почту.</p>
                    </div>
                  ) : (
                    <div className="grid grid-cols-2 gap-3">
                      <Field label="Название *"><Input value={companyName} onChange={(event) => setCompanyName(event.target.value)} placeholder="ООО «Пример»" autoFocus /></Field>
                      <Field label="Сфера"><Input value={industry} onChange={(event) => setIndustry(event.target.value)} placeholder="B2B SaaS" /></Field>
                      <Field label="Сайт"><Input value={website} onChange={(event) => setWebsite(event.target.value)} placeholder="https://example.ru" /></Field>
                      <Field label="Город"><Input value={city} onChange={(event) => setCity(event.target.value)} placeholder="Москва" /></Field>
                    </div>
                  )}
                  <div className="mt-5 flex items-center gap-2">
                    <Button variant="ghost" onClick={() => go('profile')}><ArrowLeft className="h-3.5 w-3.5" /> Назад</Button>
                    {existingCompany ? (
                      <Button variant="primary" loading={saving} onClick={() => { setProfileCompany(existingCompany.name); void put('/api/settings', { 'profile.company': existingCompany.name }); go('account') }}>Дальше: почта <ArrowRight className="h-3.5 w-3.5" /></Button>
                    ) : (
                      <Button variant="primary" loading={saving} onClick={() => void createCompany()}>Создать и продолжить <ArrowRight className="h-3.5 w-3.5" /></Button>
                    )}
                    <Button variant="ghost" onClick={() => go('account')}>Пропустить</Button>
                  </div>
                </StepShell>
              ) : null}

              {step === 'account' ? (
                <StepShell title="Подключите первую почту" description="Аккаунт нужен для отправки и ответов. Начните с одного; остальные можно добавить позже в разделе «Аккаунты».">
                  {existingAccount ? (
                    <div className="space-y-3">
                      <div className="rounded-lg border border-success/25 bg-success/[0.05] p-4">
                        <div className="flex items-center gap-2 text-[12px] font-semibold"><CheckCircle2 className="h-4 w-4 text-success" /> {existingAccount.email}</div>
                        <p className="mt-1 text-[11px] text-muted">{existingAccount.provider} · {existingAccount.auth_type === 'oauth_google' ? 'Google OAuth' : 'пароль приложения'} · проверка: {existingAccount.last_checked_at ? 'выполнялась' : 'ещё не выполнялась'}</p>
                      </div>
                      {accountCheck ? (
                        <div className={cn('rounded-md border px-3 py-2 text-[11px]', accountCheck.ok ? 'border-success/25 bg-success/[0.05] text-muted' : 'border-danger/25 bg-danger/[0.05] text-muted')}>
                          <strong className={accountCheck.ok ? 'text-success' : 'text-danger'}>{accountCheck.ok ? 'Подключение работает' : 'Есть ошибка'}</strong>
                          <span className="ml-1">{accountCheck.message}</span>
                          {accountCheck.smtp ? <div className="mt-1 text-[10px]">SMTP: {accountCheck.smtp.ok ? 'OK' : accountCheck.smtp.message}</div> : null}
                          {accountCheck.imap ? <div className="text-[10px]">IMAP: {accountCheck.imap.ok ? 'OK' : accountCheck.imap.message}</div> : null}
                        </div>
                      ) : null}
                      <div className="flex flex-wrap items-center gap-2">
                        <Button variant="secondary" loading={testing} onClick={() => void testAccount()}>Проверить SMTP/IMAP</Button>
                        <Button variant="primary" onClick={() => go('import')}>Дальше: база <ArrowRight className="h-3.5 w-3.5" /></Button>
                      </div>
                    </div>
                  ) : (
                    <div className="space-y-4">
                      <div className="grid grid-cols-3 gap-2">
                        {providers.map((item) => (
                          <button
                            key={item.id}
                            onClick={() => setProvider(item.id)}
                            className={cn('rounded-md border px-3 py-2 text-left transition-colors', provider === item.id ? 'border-accent/60 bg-accent/[0.04]' : 'border-line hover:border-faint/60')}
                          >
                            <div className="text-[11.5px] font-semibold">{item.label}</div>
                            <div className="mt-0.5 text-[9px] leading-snug text-faint">{item.hint}</div>
                          </button>
                        ))}
                      </div>
                      <div className="grid grid-cols-2 gap-3">
                        <Field label="Email *"><Input value={accountEmail} onChange={(event) => setAccountEmail(event.target.value)} type="email" placeholder="you@company.ru" autoFocus /></Field>
                        <Field label="Имя в письмах"><Input value={accountName} onChange={(event) => setAccountName(event.target.value)} placeholder={name || 'Иван'} /></Field>
                        <Field label="Пароль приложения *" hint="Не хранится в открытом виде" className="col-span-2"><Input value={secret} onChange={(event) => setSecret(event.target.value)} type="password" autoComplete="new-password" placeholder="Пароль приложения, не обычный пароль" /></Field>
                      </div>
                      <div className="rounded-md border border-line bg-elevated/40 px-3 py-2 text-[10px] leading-relaxed text-muted">
                        Для Gmail/Яндекса включите двухфакторную защиту и создайте пароль приложения. SMTP/IMAP-хосты подставятся автоматически; лимиты — 100/день и 20/час, их можно изменить позже.
                      </div>
                      <div className="flex flex-wrap items-center gap-2">
                        <Button variant="primary" loading={connecting} onClick={() => void connectAccount()}>Подключить аккаунт <ArrowRight className="h-3.5 w-3.5" /></Button>
                        <Button variant="ghost" onClick={() => void finish('/accounts?new=1')}>Другой провайдер</Button>
                        <Button variant="ghost" onClick={() => go('import')}>Позже</Button>
                      </div>
                    </div>
                  )}
                </StepShell>
              ) : null}

              {step === 'import' ? (
                <StepShell title="Загрузите первую базу" description="XLSX, XLS или CSV. Импорт проверит email, дубли, стоп-лист и сохранит нейтральное разрешение — согласие нужно подтвердить отдельно.">
                  <div className="space-y-2">
                    <Feature icon={<FileSpreadsheet className="h-3.5 w-3.5" />} title="Автоматическое распознавание" description="Русские и английские колонки: email, имя, компания, должность, телефон." />
                    <Feature icon={<Check className="h-3.5 w-3.5" />} title="Предпросмотр до импорта" description="Можно исключить строки и выбрать компанию; дубликаты не создаются." />
                    <Feature icon={<AtSign className="h-3.5 w-3.5" />} title="Согласие не выдумывается" description="Импорт не даёт права на рекламную рассылку. Основание указывается вручную." />
                  </div>
                  <div className="mt-5 flex flex-wrap items-center gap-2">
                    <Button variant="primary" loading={saving} onClick={() => void finish('/contacts?import=1')}>Открыть импорт <ArrowUpRight className="h-3.5 w-3.5" /></Button>
                    <Button variant="ghost" onClick={() => go('campaign')}>Продолжить без импорта</Button>
                  </div>
                </StepShell>
              ) : null}

              {step === 'campaign' ? (
                <StepShell title="Соберите первую кампанию" description="Кампания соединяет аудиторию, шаблон и сценарий. Перед запуском можно проверить получателей и тестовое письмо.">
                  <div className="grid grid-cols-3 gap-2">
                    <MiniStep number="01" title="База" done={Boolean(contactsQuery.data?.total)} />
                    <MiniStep number="02" title="Шаблон" done={templateCount > 0} />
                    <MiniStep number="03" title="Сценарий" done={false} />
                  </div>
                  <div className="mt-4 rounded-lg border border-line bg-elevated/40 p-3 text-[11px] leading-relaxed text-muted">
                    {existingAccount ? <p><strong className="text-ink">Почта:</strong> {existingAccount.email} уже подключена.</p> : <p className="text-danger">Сначала подключите почту — без неё кампанию нельзя отправить.</p>}
                    {templateCount === 0 ? <p className="mt-1">Шаблон можно создать в разделе «Шаблоны» — или выбрать готовый в мастере кампании.</p> : <p className="mt-1">Доступно шаблонов: {templateCount}.</p>}
                  </div>
                  <div className="mt-5 flex flex-wrap items-center gap-2">
                    <Button variant="primary" loading={saving} disabled={!existingAccount} onClick={() => void finish('/campaigns?new=1')}>Создать кампанию <ArrowRight className="h-3.5 w-3.5" /></Button>
                    <Button variant="secondary" onClick={() => void finish('/templates')}>Сначала шаблон</Button>
                    <Button variant="ghost" onClick={() => go('done')}>Позже</Button>
                  </div>
                </StepShell>
              ) : null}

              {step === 'done' ? (
                <StepShell title="Готово — можно начинать" description="Этот экран можно закрыть. Всё, что пропустили, доступно в разделах приложения и в настройках.">
                  <div className="space-y-2">
                    <SummaryRow label="Компания" value={existingCompany?.name ?? 'не создана'} done={Boolean(existingCompany)} />
                    <SummaryRow label="Почта" value={existingAccount?.email ?? 'не подключена'} done={Boolean(existingAccount)} />
                    <SummaryRow label="База" value={contactsQuery.data?.total ? `${contactsQuery.data.total} контактов` : 'пока пусто'} done={Boolean(contactsQuery.data?.total)} />
                    <SummaryRow label="Кампании" value={campaignsQuery.data?.length ? `${campaignsQuery.data.length}` : 'ещё нет'} done={Boolean(campaignsQuery.data?.length)} />
                  </div>
                  <div className="mt-5 flex flex-wrap items-center gap-2">
                    <Button variant="primary" loading={saving} onClick={() => void finish('/')}>Открыть главную <ArrowRight className="h-3.5 w-3.5" /></Button>
                    <Button variant="secondary" onClick={() => void finish('/contacts?import=1')}>Загрузить базу</Button>
                    <Button variant="ghost" onClick={() => void finish('/campaigns?new=1')}>Создать кампанию</Button>
                  </div>
                  <p className="mt-4 text-[10px] leading-relaxed text-faint">Подсказка: шаблоны и сценарии можно менять без перезапуска кампании; уже запущенные версии фиксируются автоматически.</p>
                </StepShell>
              ) : null}
            </Card>
          </div>
        </div>
      </main>
    </div>
  )
}

function StepShell({ title, description, children }: { title: string; description: string; children: React.ReactNode }) {
  return (
    <div>
      <h1 className="text-[22px] font-semibold tracking-[-0.035em]">{title}</h1>
      <p className="mt-1.5 max-w-lg text-[12px] leading-relaxed text-muted">{description}</p>
      <div className="mt-6">{children}</div>
    </div>
  )
}

function Feature({ icon, title, description }: { icon: React.ReactNode; title: string; description: string }) {
  return (
    <div className="flex gap-3 rounded-md border border-line px-3 py-2.5">
      <span className="mt-0.5 text-accent">{icon}</span>
      <div>
        <div className="text-[11.5px] font-semibold">{title}</div>
        <div className="mt-0.5 text-[10.5px] leading-relaxed text-muted">{description}</div>
      </div>
    </div>
  )
}

function TourCard({ icon, title, text }: { icon: React.ReactNode; title: string; text: string }) {
  return (
    <div className="rounded-md border border-line bg-surface px-3 py-2.5">
      <div className="flex items-center gap-2 text-[11px] font-semibold"><span className="text-accent">{icon}</span>{title}</div>
      <p className="mt-1 text-[10px] leading-relaxed text-muted">{text}</p>
    </div>
  )
}

function MiniStep({ number, title, done }: { number: string; title: string; done: boolean }) {
  return (
    <div className={cn('rounded-md border px-3 py-2.5', done ? 'border-success/30 bg-success/[0.04]' : 'border-line')}>
      <div className="flex items-center justify-between text-[9px] text-faint"><span>{number}</span>{done ? <CheckCircle2 className="h-3 w-3 text-success" /> : null}</div>
      <div className="mt-2 text-[11px] font-semibold">{title}</div>
    </div>
  )
}

function SummaryRow({ label, value, done }: { label: string; value: string; done: boolean }) {
  return (
    <div className="flex items-center justify-between rounded-md border border-line px-3 py-2 text-[11px]">
      <span className="text-muted">{label}</span>
      <span className="flex items-center gap-1.5 font-medium"><span className={cn('h-1.5 w-1.5 rounded-full', done ? 'bg-success' : 'bg-line')} />{value}</span>
    </div>
  )
}
