import * as React from 'react'
import { useQueryClient } from '@tanstack/react-query'
import {
  ArrowRight,
  AtSign,
  Check,
  FileSpreadsheet,
  FileText,
  Mail,
  Moon,
  Send,
  Sparkles,
  Sun,
  Monitor,
  UserRound,
} from 'lucide-react'
import { toast } from 'sonner'
import { post, put } from '@/lib/api'
import { cn } from '@/lib/cn'
import { useApp } from '@/app/AppProvider'
import { Button, Card, Field, Input, NativeSelect, Progress } from '@/components/ui'

const steps = [
  { id: 'welcome', label: 'Добро пожаловать', icon: Mail },
  { id: 'theme', label: 'Оформление', icon: Sun },
  { id: 'profile', label: 'Профиль', icon: UserRound },
  { id: 'account', label: 'Почта', icon: AtSign },
  { id: 'import', label: 'Контакты', icon: FileSpreadsheet },
  { id: 'template', label: 'Шаблон', icon: FileText },
  { id: 'ai', label: 'ИИ', icon: Sparkles },
  { id: 'done', label: 'Готово', icon: Check },
] as const

type StepID = (typeof steps)[number]['id']

export function OnboardingPage() {
  const { bootstrap, setTheme, theme, refreshBootstrap } = useApp()
  const queryClient = useQueryClient()
  const [step, setStep] = React.useState<StepID>('welcome')
  const [name, setName] = React.useState(bootstrap.settings['profile.name'] ?? '')
  const [senderName, setSenderName] = React.useState(bootstrap.settings['profile.sender_name'] ?? '')
  const [company, setCompany] = React.useState(bootstrap.settings['profile.company'] ?? '')
  const [email, setEmail] = React.useState(bootstrap.settings['profile.email'] ?? '')
  const [timezone, setTimezone] = React.useState(bootstrap.settings['profile.timezone'] ?? 'Europe/Moscow')
  const [saving, setSaving] = React.useState(false)
  const index = steps.findIndex((item) => item.id === step)

  const finish = async (then?: string) => {
    setSaving(true)
    try {
      await put('/api/settings', {
        'profile.name': name,
        'profile.sender_name': senderName,
        'profile.company': company,
        'profile.email': email,
        'profile.timezone': timezone,
        'ui.theme': theme,
      })
      await post('/api/onboarding/complete')
      await queryClient.invalidateQueries()
      await refreshBootstrap()
      if (then) window.location.href = then
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось завершить настройку')
    } finally {
      setSaving(false)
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
                onClick={() => setStep(item.id)}
                className={cn(
                  'flex w-full items-center gap-2.5 rounded-md px-2.5 py-2 text-left text-[12px] transition-colors',
                  active ? 'bg-elevated font-semibold text-ink' : 'text-muted hover:bg-elevated/60',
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
        <div className="mt-auto text-[10px] leading-relaxed text-faint">
          Необязательные шаги можно пропустить. Настройка займёт несколько минут.
        </div>
      </aside>

      <main className="flex flex-1 flex-col">
        <header className="flex h-[52px] items-center justify-between border-b border-line px-5">
          <div className="flex items-center gap-2 text-[12px] text-muted">
            <span className="font-semibold text-ink">Настройка</span>
            <span className="text-faint">/</span>
            <span>{steps[index]?.label}</span>
          </div>
          <button className="text-[11.5px] font-semibold text-muted hover:text-ink" onClick={() => void finish()}>
            Пропустить настройку
          </button>
        </header>
        <div className="flex flex-1 items-center justify-center p-6">
          <div className="w-full max-w-[620px]">
            <div className="mb-4 flex items-center gap-2">
              <Progress value={((index + 1) / steps.length) * 100} className="h-1" />
              <span className="numeric shrink-0 text-[9.5px] text-faint">{index + 1} / {steps.length}</span>
            </div>
            <Card className="p-7 shadow-pop">
              {step === 'welcome' ? (
                <StepShell title="Добро пожаловать в MailPilot" description="Локальное рабочее место для B2B email-кампаний. Данные остаются на этом компьютере.">
                  <div className="space-y-3 rounded-lg border border-line bg-elevated/50 p-4 text-[11.5px] leading-relaxed text-muted">
                    <p><strong className="text-ink">Что внутри:</strong> контакты и компании, импорт Excel, шаблоны, кампании, почтовый клиент, доставляемость, ИИ и аналитика.</p>
                    <p><strong className="text-ink">Чего нет:</strong> обязательного облака, телеметрии и скрытой отправки. Приложение работает, только пока оно запущено.</p>
                    <p><strong className="text-ink">Важно:</strong> импорт контакта не подтверждает согласие на рекламную коммуникацию. Основание нужно указать отдельно.</p>
                  </div>
                  <Next onClick={() => setStep('theme')} />
                </StepShell>
              ) : null}

              {step === 'theme' ? (
                <StepShell title="Выберите оформление" description="Светлая тема использует тёплую бумагу и киноварь, тёмная — графит и янтарь.">
                  <div className="grid grid-cols-3 gap-3">
                    {([
                      ['light', 'Светлая', Sun],
                      ['dark', 'Тёмная', Moon],
                      ['system', 'Системная', Monitor],
                    ] as const).map(([id, label, Icon]) => (
                      <button
                        key={id}
                        onClick={() => setTheme(id)}
                        className={cn('rounded-lg border p-4 text-left transition-colors', theme === id ? 'border-accent bg-accent/[0.04]' : 'border-line hover:border-faint/50')}
                      >
                        <Icon className={cn('h-4 w-4', theme === id ? 'text-accent' : 'text-faint')} />
                        <div className="mt-3 text-[12px] font-semibold">{label}</div>
                      </button>
                    ))}
                  </div>
                  <Next onClick={() => setStep('profile')} />
                </StepShell>
              ) : null}

              {step === 'profile' ? (
                <StepShell title="Профиль отправителя" description="Эти значения подставляются в шаблоны и подпись. Их можно изменить позже.">
                  <div className="grid grid-cols-2 gap-3">
                    <Field label="Ваше имя"><Input value={name} onChange={(event) => setName(event.target.value)} placeholder="Иван Петров" /></Field>
                    <Field label="Имя отправителя"><Input value={senderName} onChange={(event) => setSenderName(event.target.value)} placeholder="Иван" /></Field>
                    <Field label="Компания"><Input value={company} onChange={(event) => setCompany(event.target.value)} placeholder="ООО «Пример»" /></Field>
                    <Field label="Email"><Input value={email} onChange={(event) => setEmail(event.target.value)} type="email" placeholder="sales@company.ru" /></Field>
                    <Field label="Часовой пояс" className="col-span-2">
                      <NativeSelect value={timezone} onChange={(event) => setTimezone(event.target.value)}>
                        {['Europe/Moscow', 'Asia/Yekaterinburg', 'Asia/Novosibirsk', 'Asia/Krasnoyarsk', 'Asia/Irkutsk', 'Asia/Vladivostok', 'Europe/Kaliningrad', 'Asia/Almaty', 'Asia/Tbilisi', 'Asia/Dubai'].map((zone) => <option key={zone} value={zone}>{zone}</option>)}
                      </NativeSelect>
                    </Field>
                  </div>
                  <Next onClick={() => setStep('account')} />
                </StepShell>
              ) : null}

              {step === 'account' ? (
                <StepShell title="Подключите почту" description="До 20 аккаунтов SMTP/IMAP. Gmail, Яндекс и Mail.ru требуют пароль приложения или OAuth.">
                  <div className="space-y-2">
                    <Feature icon={<AtSign className="h-3.5 w-3.5" />} title="TLS обязателен" description="STARTTLS для 587, TLS для 465 и IMAP 993. Отключение проверки сертификата недоступно." />
                    <Feature icon={<Check className="h-3.5 w-3.5" />} title="Проверка без отправки" description="Проверяются SMTP, IMAP, TLS, авторизация и папки. Тестовое письмо — только по явному подтверждению." />
                  </div>
                  <div className="mt-5 flex gap-2">
                    <Button variant="secondary" onClick={() => void finish('/accounts')}>Подключить сейчас <ArrowRight className="h-3.5 w-3.5" /></Button>
                    <Button variant="ghost" onClick={() => setStep('import')}>Сделать позже</Button>
                  </div>
                </StepShell>
              ) : null}

              {step === 'import' ? (
                <StepShell title="Загрузите базу" description="XLSX, XLS и CSV с автоматическим распознаванием русских и английских заголовков.">
                  <div className="rounded-lg border border-line bg-elevated/50 p-4 text-[11.5px] leading-relaxed text-muted">
                    Импорт проверяет синтаксис email, домены, дубликаты и стоп-лист. Контакты сохраняются с нейтральным
                    статусом разрешения; рекламная коммуникация будет заблокирована до подтверждения основания.
                  </div>
                  <div className="mt-5 flex gap-2">
                    <Button variant="secondary" onClick={() => void finish('/contacts')}>Перейти к контактам <ArrowRight className="h-3.5 w-3.5" /></Button>
                    <Button variant="ghost" onClick={() => setStep('template')}>Позже</Button>
                  </div>
                </StepShell>
              ) : null}

              {step === 'template' ? (
                <StepShell title="Создайте шаблон" description="HTML-редактор с переменными, версиями и предпросмотром на реальном контакте.">
                  <div className="rounded-lg border border-line bg-elevated/50 p-4 font-mono text-[11px] leading-relaxed text-muted">
                    <div className="text-faint">Тема</div>
                    <div>{'{{first_name}}, предложение для {{company_name}}'}</div>
                    <div className="mt-3 text-faint">Текст</div>
                    <div>Здравствуйте, {'{{first_name}}'}! Мы помогаем компаниям в сфере {'{{industry}}'}…</div>
                  </div>
                  <div className="mt-5 flex gap-2">
                    <Button variant="secondary" onClick={() => void finish('/templates')}>Открыть шаблоны <ArrowRight className="h-3.5 w-3.5" /></Button>
                    <Button variant="ghost" onClick={() => setStep('ai')}>Позже</Button>
                  </div>
                </StepShell>
              ) : null}

              {step === 'ai' ? (
                <StepShell title="Подключите ИИ" description="Необязательно. Базовые функции работают без ИИ, а сгенерированные тексты требуют согласования.">
                  <div className="space-y-2">
                    <Feature icon={<Sparkles className="h-3.5 w-3.5" />} title="Свой провайдер" description="DeepSeek, OpenAI, OpenRouter, OpenAI-compatible или локальная модель." />
                    <Feature icon={<Check className="h-3.5 w-3.5" />} title="Свой промпт" description="Библиотека промптов, версии, тестовый запуск и учёт расходов." />
                  </div>
                  <div className="mt-5 flex gap-2">
                    <Button variant="secondary" onClick={() => void finish('/ai')}>Настроить ИИ <ArrowRight className="h-3.5 w-3.5" /></Button>
                    <Button variant="primary" onClick={() => setStep('done')}>Продолжить</Button>
                  </div>
                </StepShell>
              ) : null}

              {step === 'done' ? (
                <StepShell title="Всё готово" description="Можно переходить на главный экран. Необязательные шаги остаются доступны в любой момент.">
                  <div className="rounded-lg border border-success/20 bg-success/[0.05] p-4 text-[11.5px] leading-relaxed text-muted">
                    <p><strong className="text-ink">Безопасный старт:</strong> отправка включается только для кампаний и контактов с подтверждённым разрешением. При закрытии всех вкладок очередь приостанавливается.</p>
                  </div>
                  <Button className="mt-5" variant="primary" loading={saving} onClick={() => void finish('/')}>
                    Открыть главную <ArrowRight className="h-3.5 w-3.5" />
                  </Button>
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

function Next({ onClick }: { onClick: () => void }) {
  return (
    <Button className="mt-6" variant="primary" onClick={onClick}>
      Продолжить <ArrowRight className="h-3.5 w-3.5" />
    </Button>
  )
}

