import * as React from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Activity,
  Archive,
  Bell,
  HardDrive,
  Info,
  Keyboard,
  LogOut,
  Monitor,
  Moon,
  Palette,
  Save,
  Shield,
  Sun,
  UserRound,
} from 'lucide-react'
import { toast } from 'sonner'
import { get, post, put, del } from '@/lib/api'
import type { AppInfo, BackupEntry } from '@/lib/types'
import { cn } from '@/lib/cn'
import { formatDateTime, humanSize } from '@/lib/format'
import { useApp } from '@/app/AppProvider'
import {
  Button,
  Card,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  Input,
  Kbd,
  NativeSelect,
  PageHeader,
  Skeleton,
  Switch,
} from '@/components/ui'

type Section = 'profile' | 'appearance' | 'sending' | 'notifications' | 'backup' | 'privacy' | 'diagnostics' | 'about'

const sections: { id: Section; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
  { id: 'profile', label: 'Профиль', icon: UserRound },
  { id: 'appearance', label: 'Оформление', icon: Palette },
  { id: 'sending', label: 'Отправка', icon: Activity },
  { id: 'notifications', label: 'Уведомления', icon: Bell },
  { id: 'backup', label: 'Резервные копии', icon: Archive },
  { id: 'privacy', label: 'Конфиденциальность', icon: Shield },
  { id: 'diagnostics', label: 'Диагностика', icon: Monitor },
  { id: 'about', label: 'О программе', icon: Info },
]

const timezones = ['Europe/Moscow', 'Europe/Kaliningrad', 'Europe/Samara', 'Asia/Yekaterinburg', 'Asia/Omsk', 'Asia/Novosibirsk', 'Asia/Krasnoyarsk', 'Asia/Irkutsk', 'Asia/Yakutsk', 'Asia/Vladivostok', 'Asia/Magadan', 'Asia/Kamchatka', 'Asia/Almaty', 'Asia/Tbilisi', 'Asia/Dubai', 'Europe/Berlin', 'Europe/London', 'America/New_York']

export function SettingsPage() {
  const { bootstrap, setTheme, theme, refreshBootstrap, timezone } = useApp()
  const queryClient = useQueryClient()
  const [section, setSection] = React.useState<Section>('profile')
  const [values, setValues] = React.useState<Record<string, string>>(bootstrap.settings)
  const [shutdownOpen, setShutdownOpen] = React.useState(false)
  const [shutdownDone, setShutdownDone] = React.useState(false)
  const [restartingTour, setRestartingTour] = React.useState(false)
  const info = useQuery({ queryKey: ['system-info'], queryFn: () => get<AppInfo>('/api/system/info'), refetchInterval: 30_000 })
  const backups = useQuery({ queryKey: ['backups'], queryFn: () => get<BackupEntry[]>('/api/backups') })

  React.useEffect(() => setValues(bootstrap.settings), [bootstrap.settings])

  const set = (key: string, value: string) => setValues((current) => ({ ...current, [key]: value }))

  const save = useMutation({
    mutationFn: () => put('/api/settings', values),
    onSuccess: async () => {
      toast.success('Настройки сохранены')
      await queryClient.invalidateQueries({ queryKey: ['bootstrap'] })
      await refreshBootstrap()
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось сохранить настройки'),
  })

  const shutdown = useMutation({
    mutationFn: () => post('/api/system/shutdown'),
    onSuccess: () => {
      setShutdownDone(true)
      toast.success('Сервер остановлен. Вкладку можно закрыть.')
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось завершить приложение'),
  })

  const createBackup = useMutation({
    mutationFn: () => post<BackupEntry>('/api/backups', { kind: 'manual' }),
    onSuccess: () => { toast.success('Резервная копия создана'); void queryClient.invalidateQueries({ queryKey: ['backups'] }) },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось создать копию'),
  })
  const stageRestore = useMutation({
    mutationFn: (id: number) => post<{ message: string }>(`/api/backups/${id}/restore`),
    onSuccess: (result) => {
      toast.success(result.message, { duration: 10_000 })
      void queryClient.invalidateQueries({ queryKey: ['backups'] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Восстановление отклонено'),
  })
  const deleteBackup = useMutation({
    mutationFn: (id: number) => del(`/api/backups/${id}`),
    onSuccess: () => { void queryClient.invalidateQueries({ queryKey: ['backups'] }) },
  })

  return (
    <div className="animate-fade-up">
      <PageHeader
        title="Настройки"
        description="Локальный профиль, лимиты, безопасность и обслуживание данных."
        actions={
          <Button size="sm" variant="primary" loading={save.isPending} onClick={() => save.mutate()}>
            <Save className="h-3.5 w-3.5" /> Сохранить
          </Button>
        }
      />

      <div className="grid gap-5 lg:grid-cols-[190px_1fr]">
        <nav className="space-y-0.5">
          {sections.map((item) => {
            const Icon = item.icon
            return (
              <button
                key={item.id}
                onClick={() => setSection(item.id)}
                className={cn(
                  'flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-[12px] font-medium transition-colors',
                  section === item.id ? 'bg-elevated text-ink' : 'text-muted hover:bg-elevated/60 hover:text-ink',
                )}
              >
                <Icon className="h-3.5 w-3.5" /> {item.label}
              </button>
            )
          })}
        </nav>

        <div className="max-w-3xl space-y-4">
          {section === 'profile' ? (
            <Card className="p-5">
              <SectionTitle title="Профиль отправителя" description="Эти данные доступны в шаблонах как переменные sender_*." />
              <div className="mt-4 grid grid-cols-2 gap-3">
                <Field label="Имя"><Input value={values['profile.name'] ?? ''} onChange={(event) => set('profile.name', event.target.value)} /></Field>
                <Field label="Имя отправителя"><Input value={values['profile.sender_name'] ?? ''} onChange={(event) => set('profile.sender_name', event.target.value)} /></Field>
                <Field label="Компания"><Input value={values['profile.company'] ?? ''} onChange={(event) => set('profile.company', event.target.value)} /></Field>
                <Field label="Должность"><Input value={values['profile.position'] ?? ''} onChange={(event) => set('profile.position', event.target.value)} /></Field>
                <Field label="Email"><Input value={values['profile.email'] ?? ''} onChange={(event) => set('profile.email', event.target.value)} type="email" /></Field>
                <Field label="Телефон"><Input value={values['profile.phone'] ?? ''} onChange={(event) => set('profile.phone', event.target.value)} /></Field>
                <Field label="Сайт" className="col-span-2"><Input value={values['profile.website'] ?? ''} onChange={(event) => set('profile.website', event.target.value)} /></Field>
                <Field label="Часовой пояс" hint={`Сейчас: ${timezone}`}>
                  <NativeSelect value={values['profile.timezone'] ?? 'Europe/Moscow'} onChange={(event) => set('profile.timezone', event.target.value)}>
                    {timezones.map((zone) => <option key={zone} value={zone}>{zone}</option>)}
                  </NativeSelect>
                </Field>
                <Field label="Язык интерфейса" hint="Архитектура i18n готова; английский перевод появится отдельно.">
                  <NativeSelect value={values['profile.language'] ?? 'ru'} onChange={(event) => set('profile.language', event.target.value)}>
                    <option value="ru">Русский</option>
                  </NativeSelect>
                </Field>
              </div>
            </Card>
          ) : null}

          {section === 'appearance' ? (
            <Card className="p-5">
              <SectionTitle title="Тема интерфейса" description="Светлая, тёмная или системная. Выбор сохраняется локально и в профиле." />
              <div className="mt-4 grid grid-cols-3 gap-3">
                {([
                  ['light', 'Светлая', Sun],
                  ['dark', 'Тёмная', Moon],
                  ['system', 'Системная', Monitor],
                ] as const).map(([id, label, Icon]) => (
                  <button
                    key={id}
                    onClick={() => { setTheme(id); set('ui.theme', id) }}
                    className={cn('rounded-lg border p-4 text-left transition-colors', theme === id ? 'border-accent bg-accent/[0.04]' : 'border-line hover:border-faint/50')}
                  >
                    <Icon className={cn('h-4 w-4', theme === id ? 'text-accent' : 'text-faint')} />
                    <div className="mt-3 text-[12px] font-semibold">{label}</div>
                    <div className="mt-0.5 text-[10px] text-faint">{id === 'system' ? 'по настройкам ОС' : id === 'dark' ? 'графит и янтарь' : 'бумага и киноварь'}</div>
                  </button>
                ))}
              </div>
              <div className="mt-5 rounded-md border border-line bg-elevated/50 px-3 py-2 text-[11px] text-muted">
                Интерфейс использует один акцентный цвет, спокойные поверхности и табличные числа. Без декоративных градиентов.
              </div>
            </Card>
          ) : null}

          {section === 'sending' ? (
            <Card className="p-5">
              <SectionTitle title="Глобальные лимиты" description="Более строгие ограничения провайдера и аккаунта всегда имеют приоритет." />
              <div className="mt-4 grid grid-cols-2 gap-3">
                <Field label="Писем в сутки" hint="Не более 500">
                  <Input type="number" min={1} max={500} value={values['limits.global_daily'] ?? '500'} onChange={(event) => set('limits.global_daily', event.target.value)} />
                </Field>
                <Field label="Писем в час">
                  <Input type="number" min={1} max={500} value={values['limits.global_hourly'] ?? '100'} onChange={(event) => set('limits.global_hourly', event.target.value)} />
                </Field>
                <Field label="Минимальный интервал, секунд">
                  <Input type="number" min={5} max={3600} value={values['limits.min_interval_seconds'] ?? '20'} onChange={(event) => set('limits.min_interval_seconds', event.target.value)} />
                </Field>
                <Field label="Отправка включена">
                  <div className="flex h-8 items-center gap-2">
                    <Switch checked={values['sending.enabled'] !== 'false'} onCheckedChange={(checked) => set('sending.enabled', String(checked))} />
                    <span className="text-[11px] text-muted">{values['sending.enabled'] !== 'false' ? 'да' : 'нет'}</span>
                  </div>
                </Field>
                <Field label="Публичный URL отписки" className="col-span-2" hint="HTTPS reverse proxy/tunnel к этому приложению, например https://mail.company.ru. Без него List-Unsubscribe не добавляется.">
                  <Input value={values['unsubscribe.public_base_url'] ?? ''} onChange={(event) => set('unsubscribe.public_base_url', event.target.value)} placeholder="https://mail.company.ru" />
                </Field>
                <div className="col-span-2 border-t border-line pt-3">
                  <ToggleRow title="Tracking открытий и переходов" description="Добавляет пиксель и redirect-ссылки в кампанейские письма. Требует публичный HTTPS URL и явного согласия на tracking." checked={values['tracking.enabled'] === 'true'} onChange={(checked) => set('tracking.enabled', String(checked))} />
                  <Field label="Публичный URL tracking" hint="Может совпадать с URL отписки; нужен только при включённом tracking.">
                    <Input value={values['tracking.public_base_url'] ?? ''} onChange={(event) => set('tracking.public_base_url', event.target.value)} placeholder="https://mail.company.ru" />
                  </Field>
                </div>
              </div>
              <div className="mt-4 rounded-md border border-warning/25 bg-warning/[0.06] px-3 py-2 text-[10.5px] leading-relaxed text-warning">
                При закрытии всех вкладок приложение приостанавливает отправку. Возобновление выполняется явно из верхней панели.
              </div>
            </Card>
          ) : null}

          {section === 'notifications' ? (
            <Card className="p-5">
              <SectionTitle title="Каналы уведомлений" description="Внутренние уведомления работают всегда. Внешние каналы требуют отдельной настройки." />
              <div className="mt-4 space-y-4">
                <ToggleRow title="Email-уведомления" description="Сводки и важные события на указанный адрес" checked={values['notifications.email_enabled'] === 'true'} onChange={(checked) => set('notifications.email_enabled', String(checked))} />
                <ToggleRow title="Telegram" description="Bot Token и Chat ID настраиваются в отдельном диалоге (после реализации адаптера)" checked={values['notifications.telegram_enabled'] === 'true'} onChange={(checked) => set('notifications.telegram_enabled', String(checked))} />
                <Field label="Email для отчётов">
                  <Input value={values['notifications.email_address'] ?? ''} onChange={(event) => set('notifications.email_address', event.target.value)} placeholder="alerts@company.ru" />
                </Field>
              </div>
              <p className="mt-4 text-[10.5px] leading-relaxed text-faint">
                По умолчанию полное содержание писем не передаётся во внешние каналы. Уведомления не отправляются, пока приложение закрыто.
              </p>
            </Card>
          ) : null}

          {section === 'backup' ? (
            <Card className="p-5">
              <SectionTitle title="Резервное копирование" description="Согласованный снимок SQLite и вложений. Пароли и токены в обычные копии не включаются." />
              <div className="mt-4 grid grid-cols-2 gap-3">
                <Field label="Автоматически">
                  <div className="flex h-8 items-center gap-2">
                    <Switch checked={values['backup.auto_enabled'] !== 'false'} onCheckedChange={(checked) => set('backup.auto_enabled', String(checked))} />
                    <span className="text-[11px] text-muted">{values['backup.auto_enabled'] !== 'false' ? 'включено' : 'выключено'}</span>
                  </div>
                </Field>
                <Field label="Интервал, часов">
                  <Input type="number" min={1} value={values['backup.interval_hours'] ?? '24'} onChange={(event) => set('backup.interval_hours', event.target.value)} />
                </Field>
                <Field label="Хранить, дней">
                  <Input type="number" min={1} value={values['backup.retention_days'] ?? '30'} onChange={(event) => set('backup.retention_days', event.target.value)} />
                </Field>
                <Field label="Директория" hint="Пусто = системная папка backups">
                  <Input value={values['backup.directory'] ?? ''} onChange={(event) => set('backup.directory', event.target.value)} />
                </Field>
              </div>
              <div className="mt-4 rounded-md border border-line bg-elevated/50 px-3 py-2 text-[10.5px] leading-relaxed text-muted">
                При восстановлении из копии автоматическая отправка будет приостановлена до проверки актуальности разрешений и стоп-листа.
              </div>
              <div className="mt-4 flex items-center justify-between">
                <div className="text-[12px] font-semibold">История копий</div>
                <Button size="sm" variant="primary" loading={createBackup.isPending} onClick={() => createBackup.mutate()}>
                  <Archive className="h-3.5 w-3.5" /> Создать копию
                </Button>
              </div>
              <div className="mt-2 overflow-hidden rounded-md border border-line">
                {backups.isLoading ? <div className="p-3"><Skeleton className="h-10" /></div> : backups.data?.length ? backups.data.map((backup) => (
                  <div key={backup.id} className="flex flex-wrap items-center gap-2 border-b border-line/60 px-3 py-2 last:border-0">
                    <div className="min-w-0 flex-1">
                      <div className="truncate font-mono text-[10px]">{backup.name}</div>
                      <div className="text-[9px] text-faint">{formatDateTime(backup.created_at, timezone)} · {backup.kind} · {humanSize(backup.size)} · {backup.status}</div>
                    </div>
                    <a href={`/api/backups/${backup.id}/download`} className="text-[10px] font-semibold text-accent hover:underline">Скачать</a>
                    <button className="text-[10px] text-warning hover:underline" onClick={() => { if (confirm('Подготовить восстановление? Потребуется перезапуск приложения.')) stageRestore.mutate(backup.id) }}>Восстановить</button>
                    <button className="text-[10px] text-danger hover:underline" onClick={() => { if (confirm('Удалить файл копии?')) deleteBackup.mutate(backup.id) }}>Удалить</button>
                  </div>
                )) : <p className="px-3 py-4 text-[10.5px] text-faint">Копий пока нет.</p>}
              </div>
            </Card>
          ) : null}

          {section === 'privacy' ? (
            <Card className="p-5">
              <SectionTitle title="Конфиденциальность и хранение" description="Основные данные остаются на этом компьютере. Скрытой телеметрии нет." />
              <div className="mt-4 space-y-4">
                <ToggleRow title="Приватный режим" description="Не сохранять фрагменты писем в журналах и уведомлениях" checked={values['security.privacy_mode'] === 'true'} onChange={(checked) => set('security.privacy_mode', String(checked))} />
                <div className="rounded-md border border-line px-3 py-2.5">
                  <div className="flex items-center gap-2 text-[11.5px] font-semibold"><HardDrive className="h-3.5 w-3.5 text-faint" /> Директория данных</div>
                  <p className="mt-1 break-all font-mono text-[10px] text-faint">{bootstrap.demo ? 'Демо-режим: ' : ''}{bootstrap.settings['data.dir'] || info.data?.data_dir || '—'}</p>
                </div>
                <p className="text-[10.5px] leading-relaxed text-faint">
                  Для экспорта или удаления персональных данных используйте экспорт контактов и резервные копии. Удаление контакта не удаляет запись стоп-листа.
                </p>
              </div>
            </Card>
          ) : null}

          {section === 'diagnostics' ? (
            <div className="space-y-3">
              <Card className="p-5">
                <SectionTitle title="Состояние приложения" description="Локальный сервер, очередь и встроенный интерфейс." />
                <div className="mt-4 grid grid-cols-2 gap-3 text-[11px]">
                  <Diagnostic label="Версия" value={bootstrap.version} />
                  <Diagnostic label="Коммит" value={bootstrap.commit} />
                  <Diagnostic label="Платформа" value={`${bootstrap.platform.os}/${bootstrap.platform.arch}`} />
                  <Diagnostic label="SSE-клиенты" value={String(info.data?.sse_clients ?? '—')} />
                  <Diagnostic label="Активные вкладки" value={String(info.data?.tabs ?? '—')} />
                  <Diagnostic label="Uptime" value={info.data ? `${Math.floor(info.data.uptime_seconds / 60)} мин` : '—'} />
                  <Diagnostic label="Данные" value={info.data?.data_dir ?? '—'} wide />
                </div>
              </Card>
              <Card className="border-danger/20 p-5">
                <div className="flex items-center justify-between gap-4">
                  <div>
                    <div className="text-[13px] font-semibold">Завершить приложение</div>
                    <p className="mt-1 text-[11px] text-muted">Останавливает отправку, закрывает очередь и базу данных. Несохранённые результаты отправки фиксируются.</p>
                  </div>
                  <Button variant="danger" size="sm" onClick={() => setShutdownOpen(true)}>
                    <LogOut className="h-3.5 w-3.5" /> Завершить
                  </Button>
                </div>
              </Card>
            </div>
          ) : null}

          {section === 'about' ? (
            <Card className="p-5">
              <div className="flex items-center gap-3">
                <span className="grid h-12 w-12 place-items-center rounded-xl bg-ink text-canvas">
                  <span className="text-[15px] font-black">MP</span>
                </span>
                <div>
                  <h2 className="text-[17px] font-semibold tracking-[-0.03em]">MailPilot</h2>
                  <p className="text-[11px] text-muted">Локальное приложение для B2B email-кампаний</p>
                </div>
              </div>
              <div className="mt-5 grid grid-cols-2 gap-3">
                <Diagnostic label="Версия" value={bootstrap.version} />
                <Diagnostic label="Сборка" value={bootstrap.commit} />
                <Diagnostic label="Демо-режим" value={bootstrap.demo ? 'да' : 'нет'} />
                <Diagnostic label="Данные" value={bootstrap.platform.os} />
              </div>
              <div className="mt-5 border-t border-line pt-4">
                <div className="mb-2 flex items-center gap-1.5 text-[12px] font-semibold"><Keyboard className="h-3.5 w-3.5 text-faint" /> Горячие клавиши</div>
                <div className="space-y-1.5 text-[11px] text-muted">
                  <div className="flex items-center justify-between"><span>Command palette</span><span><Kbd>Ctrl</Kbd> <Kbd>K</Kbd></span></div>
                  <div className="flex items-center justify-between"><span>Закрыть диалог</span><span><Kbd>Esc</Kbd></span></div>
                </div>
              </div>
              <p className="mt-5 text-[10px] leading-relaxed text-faint">
                Приложение не является сервисом гарантированной доставки. Внутренний Health Score — не репутация провайдера и не вероятность попадания во входящие.
              </p>
              <div className="mt-5 flex items-center justify-between gap-3 border-t border-line pt-4">
                <div>
                  <div className="text-[11.5px] font-semibold">Обучение при первом запуске</div>
                  <p className="mt-0.5 text-[10px] text-muted">Повторить знакомство, создание компании, подключение почты и импорт базы.</p>
                </div>
                <Button
                  size="sm"
                  variant="secondary"
                  loading={restartingTour}
                  onClick={async () => {
                    setRestartingTour(true)
                    try {
                      await post('/api/onboarding/reset')
                      await refreshBootstrap()
                      window.location.href = '/'
                    } catch (error) {
                      toast.error(error instanceof Error ? error.message : 'Не удалось запустить обучение')
                    } finally {
                      setRestartingTour(false)
                    }
                  }}
                >
                  Пройти заново
                </Button>
              </div>
            </Card>
          ) : null}
        </div>
      </div>

      <Dialog open={shutdownOpen} onOpenChange={setShutdownOpen}>
        <DialogContent size="sm">
          <DialogHeader>
            <DialogTitle>Завершить MailPilot?</DialogTitle>
            <DialogDescription>
              Активные отправки будут остановлены, неопределённые результаты зафиксированы. После остановки сервера откройте приложение заново.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="ghost" onClick={() => setShutdownOpen(false)}>Отмена</Button>
            <Button variant="danger" loading={shutdown.isPending} onClick={() => shutdown.mutate()}>Завершить</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <Dialog open={shutdownDone} onOpenChange={setShutdownDone}>
        <DialogContent size="sm">
          <DialogHeader>
            <DialogTitle>Приложение остановлено</DialogTitle>
            <DialogDescription>Локальный сервер завершил работу. Эту вкладку можно закрыть.</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="secondary" onClick={() => window.close()}>Закрыть вкладку</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}

function SectionTitle({ title, description }: { title: string; description: string }) {
  return (
    <div>
      <h2 className="text-[14px] font-semibold tracking-[-0.02em]">{title}</h2>
      <p className="mt-0.5 text-[11px] leading-relaxed text-muted">{description}</p>
    </div>
  )
}

function ToggleRow({ title, description, checked, onChange }: { title: string; description: string; checked: boolean; onChange: (checked: boolean) => void }) {
  return (
    <div className="flex items-start justify-between gap-4 rounded-md border border-line px-3 py-2.5">
      <div>
        <div className="text-[11.5px] font-semibold">{title}</div>
        <p className="mt-0.5 text-[10.5px] text-faint">{description}</p>
      </div>
      <Switch checked={checked} onCheckedChange={onChange} />
    </div>
  )
}

function Diagnostic({ label, value, wide }: { label: string; value: string; wide?: boolean }) {
  return (
    <div className={cn('rounded-md border border-line px-2.5 py-2', wide && 'col-span-2')}>
      <div className="eyebrow mb-1">{label}</div>
      <div className="break-all font-mono text-[10px]">{value}</div>
    </div>
  )
}

