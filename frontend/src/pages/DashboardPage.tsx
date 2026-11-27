import * as React from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import {
  Activity,
  CalendarClock,
  CheckCircle2,
  CircleAlert,
  Clock3,
  Inbox,
  MailCheck,
  MessageSquare,
  Send,
  Sparkles,
  Users,
} from 'lucide-react'
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip as ChartTooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { get, qs } from '@/lib/api'
import type { DashboardData } from '@/lib/types'
import { cn } from '@/lib/cn'
import { categoryLabels, compact, formatDateTime, formatTime, money, num, pct, relativeTime } from '@/lib/format'
import { useApp } from '@/app/AppProvider'
import {
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  EmptyState,
  PageHeader,
  Skeleton,
} from '@/components/ui'

const periods = [
  { id: 'today', label: 'Сегодня' },
  { id: '7d', label: '7 дней' },
  { id: '30d', label: '30 дней' },
  { id: 'month', label: 'Месяц' },
  { id: 'quarter', label: 'Квартал' },
  { id: 'year', label: 'Год' },
]

const chartColors = {
  accent: 'rgb(var(--accent))',
  ink: 'rgb(var(--ink))',
  muted: 'rgb(var(--muted))',
  success: 'rgb(var(--success))',
  info: 'rgb(var(--info))',
  line: 'rgb(var(--line))',
  faint: 'rgb(var(--faint))',
}

export function DashboardPage() {
  const { timezone } = useApp()
  const [period, setPeriod] = React.useState('7d')
  const query = useQuery({
    queryKey: ['dashboard', period],
    queryFn: () => get<DashboardData>(`/api/dashboard${qs({ period })}`),
    refetchInterval: 60_000,
  })

  const data = query.data

  return (
    <div className="animate-fade-up">
      <PageHeader
        eyebrow="Оперативная сводка"
        title="Главная"
        description="Что происходит с кампаниями, почтой и очередью прямо сейчас."
        actions={
          <div className="flex items-center gap-2">
            <div className="flex items-center rounded-md border border-line bg-surface p-0.5">
              {periods.map((item) => (
                <button
                  key={item.id}
                  onClick={() => setPeriod(item.id)}
                  className={cn(
                    'h-6 rounded px-2 text-[11px] font-semibold transition-colors',
                    period === item.id ? 'bg-elevated text-ink shadow-sm' : 'text-faint hover:text-muted',
                  )}
                >
                  {item.label}
                </button>
              ))}
            </div>
            <Button size="sm" variant="primary" onClick={() => (window.location.href = '/campaigns?new=1')}>
              <Send className="h-3.5 w-3.5" /> Новая кампания
            </Button>
          </div>
        }
      />

      {query.isLoading ? (
        <DashboardSkeleton />
      ) : query.isError || !data ? (
        <Card>
          <EmptyState
            icon={<CircleAlert className="h-4 w-4" />}
            title="Не удалось загрузить сводку"
            description={query.error instanceof Error ? query.error.message : 'Проверьте подключение к локальному серверу.'}
            action={<Button onClick={() => void query.refetch()}>Повторить</Button>}
          />
        </Card>
      ) : (
        <div className="space-y-4">
          <section className="grid grid-cols-2 gap-2 lg:grid-cols-4 xl:grid-cols-6">
            <Kpi label="Отправлено сегодня" value={num(data.kpi.sent_today)} icon={<Send className="h-3.5 w-3.5" />} tone="accent" hint={data.kpi_detail.sent_today} />
            <Kpi label="Запланировано" value={num(data.kpi.scheduled_today)} icon={<CalendarClock className="h-3.5 w-3.5" />} hint="Очередь на сегодня" />
            <Kpi label="Получено ответов" value={num(data.kpi.replies)} icon={<MessageSquare className="h-3.5 w-3.5" />} tone="success" hint="За выбранный период" />
            <Kpi label="Конверсия в ответ" value={pct(data.kpi.reply_rate)} icon={<MailCheck className="h-3.5 w-3.5" />} hint={data.kpi_detail.reply_rate} />
            <Kpi label="Доступны для связи" value={num(data.kpi.contacts_available)} icon={<Users className="h-3.5 w-3.5" />} hint="Разрешение подтверждено, нет в стоп-листе" />
            <Kpi label="Активные кампании" value={num(data.kpi.active_campaigns)} icon={<Activity className="h-3.5 w-3.5" />} hint="Running, scheduled или waiting" />
          </section>

          <div className="grid gap-4 xl:grid-cols-[1.5fr_1fr]">
            <Card>
              <CardHeader>
                <div>
                  <CardTitle>Динамика взаимодействия</CardTitle>
                  <p className="mt-0.5 text-[11px] text-muted">Принятые письма и ответы по дням, часовой пояс {timezone}</p>
                </div>
                <div className="flex items-center gap-3 text-[10.5px] text-muted">
                  <LegendDot color="bg-accent" label="Отправлено" />
                  <LegendDot color="bg-info" label="Ответы" />
                  <LegendDot color="bg-success" label="Положительные" />
                </div>
              </CardHeader>
              <CardContent className="pb-2 pl-1 pr-3">
                <div className="h-[248px]">
                  <ResponsiveContainer width="100%" height="100%">
                    <AreaChart data={mergeSeries(data)} margin={{ top: 8, right: 8, left: -18, bottom: 0 }}>
                      <defs>
                        <linearGradient id="gSent" x1="0" y1="0" x2="0" y2="1">
                          <stop offset="0%" stopColor={chartColors.accent} stopOpacity={0.18} />
                          <stop offset="100%" stopColor={chartColors.accent} stopOpacity={0} />
                        </linearGradient>
                      </defs>
                      <CartesianGrid stroke={chartColors.line} strokeDasharray="2 4" vertical={false} />
                      <XAxis dataKey="label" tickLine={false} axisLine={false} tick={{ fontSize: 10, fill: chartColors.faint }} minTickGap={28} />
                      <YAxis tickLine={false} axisLine={false} tick={{ fontSize: 10, fill: chartColors.faint }} allowDecimals={false} width={38} />
                      <ChartTooltip content={<DashboardTooltip />} />
                      <Area type="monotone" dataKey="sent" name="Отправлено" stroke={chartColors.accent} strokeWidth={1.8} fill="url(#gSent)" />
                      <Area type="monotone" dataKey="replies" name="Ответы" stroke={chartColors.info} strokeWidth={1.5} fill="transparent" />
                      <Area type="monotone" dataKey="positive" name="Положительные" stroke={chartColors.success} strokeWidth={1.3} fill="transparent" strokeDasharray="3 3" />
                    </AreaChart>
                  </ResponsiveContainer>
                </div>
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <div>
                  <CardTitle>Воронка взаимодействия</CardTitle>
                  <p className="mt-0.5 text-[11px] text-muted">От базы до положительного ответа</p>
                </div>
                <Badge variant="outline">{num(data.kpi.contacts_total)} контактов</Badge>
              </CardHeader>
              <CardContent className="space-y-3">
                {data.funnel.map((step, index) => (
                  <FunnelRow
                    key={step.label}
                    label={step.label}
                    value={step.value}
                    max={Math.max(1, data.funnel[0]?.value ?? 1)}
                    active={index === data.funnel.length - 1}
                  />
                ))}
                <div className="mt-4 flex items-center justify-between rounded-md border border-line bg-elevated px-3 py-2">
                  <span className="text-[11px] text-muted">Конверсия в заинтересованность</span>
                  <span className="numeric text-[15px] font-semibold">{pct(data.kpi.interest_rate)}</span>
                </div>
              </CardContent>
            </Card>
          </div>

          <div className="grid gap-4 xl:grid-cols-3">
            <Card className="xl:col-span-2">
              <CardHeader>
                <div>
                  <CardTitle>Плановые и фактические отправления</CardTitle>
                  <p className="mt-0.5 text-[11px] text-muted">Сравнение очереди и фактического принятия сервером</p>
                </div>
              </CardHeader>
              <CardContent className="pb-2 pl-1 pr-3">
                <div className="h-[210px]">
                  <ResponsiveContainer width="100%" height="100%">
                    <BarChart data={mergeSeries(data)} margin={{ top: 4, right: 8, left: -20, bottom: 0 }} barGap={2}>
                      <CartesianGrid stroke={chartColors.line} strokeDasharray="2 4" vertical={false} />
                      <XAxis dataKey="label" tickLine={false} axisLine={false} tick={{ fontSize: 10, fill: chartColors.faint }} minTickGap={28} />
                      <YAxis tickLine={false} axisLine={false} tick={{ fontSize: 10, fill: chartColors.faint }} allowDecimals={false} width={36} />
                      <ChartTooltip content={<DashboardTooltip />} />
                      <Bar dataKey="planned" name="Запланировано" fill={chartColors.faint} radius={[2, 2, 0, 0]} maxBarSize={14} />
                      <Bar dataKey="sent" name="Отправлено" fill={chartColors.accent} radius={[2, 2, 0, 0]} maxBarSize={14} />
                    </BarChart>
                  </ResponsiveContainer>
                </div>
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>Состояние очереди</CardTitle>
                <Badge variant={data.queue.failed || data.queue.unknown ? 'warning' : 'outline'}>
                  {data.queue.failed || data.queue.unknown ? 'требует внимания' : 'штатно'}
                </Badge>
              </CardHeader>
              <CardContent className="space-y-2.5">
                <QueueRow label="Ожидают" value={data.queue.pending} />
                <QueueRow label="Запланированы" value={data.queue.scheduled} />
                <QueueRow label="Отправляются" value={data.queue.sending} />
                <QueueRow label="Отложены" value={data.queue.deferred} />
                <QueueRow label="Ошибки" value={data.queue.failed} danger />
                <QueueRow label="Неизвестный результат" value={data.queue.unknown} danger />
                <div className="mt-3 border-t border-line pt-2 text-[10.5px] leading-relaxed text-faint">
                  «Принято сервером» не означает доставку во входящие. Результат без подтверждения не повторяется автоматически.
                </div>
              </CardContent>
            </Card>
          </div>

          <div className="grid gap-4 xl:grid-cols-[1.2fr_1fr_1fr]">
            <Card>
              <CardHeader>
                <CardTitle>Новые ответы</CardTitle>
                <Link to="/mail" className="text-[11px] font-semibold text-accent hover:underline">
                  Открыть почту
                </Link>
              </CardHeader>
              <div>
                {data.recent_replies.length === 0 ? (
                  <EmptyState icon={<Inbox className="h-4 w-4" />} title="Ответов пока нет" description="Здесь появятся входящие, привязанные к контактам и кампаниям." />
                ) : (
                  data.recent_replies.map((reply) => (
                    <Link
                      key={reply.id}
                      to={`/mail?message=${reply.id}`}
                      className="flex items-start gap-2.5 border-b border-line/70 px-4 py-2.5 last:border-0 hover:bg-elevated/60"
                    >
                      <span className={cn('mt-1 h-1.5 w-1.5 shrink-0 rounded-full', reply.is_read ? 'bg-line' : 'bg-accent')} />
                      <div className="min-w-0 flex-1">
                        <div className="flex items-baseline justify-between gap-2">
                          <p className="truncate text-[12px] font-semibold">{reply.from_name || reply.from_email}</p>
                          <span className="shrink-0 text-[10px] text-faint">{relativeTime(reply.received_at)}</span>
                        </div>
                        <p className="mt-0.5 truncate text-[11.5px] text-muted">{reply.subject || '(без темы)'}</p>
                        <div className="mt-1 flex items-center gap-1.5">
                          <Badge variant={reply.category === 'interested' || reply.category === 'meeting_request' ? 'success' : reply.category === 'unsubscribe' || reply.category === 'not_interested' ? 'danger' : 'default'}>
                            {categoryLabels[reply.category] ?? reply.category}
                          </Badge>
                        </div>
                      </div>
                    </Link>
                  ))
                )}
              </div>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>Аккаунты, требующие внимания</CardTitle>
                <Link to="/accounts" className="text-[11px] font-semibold text-accent hover:underline">
                  Все аккаунты
                </Link>
              </CardHeader>
              {data.attention.length === 0 ? (
                <EmptyState icon={<CheckCircle2 className="h-4 w-4" />} title="Всё в порядке" description="Нет аккаунтов с ошибками или приостановкой." />
              ) : (
                <div className="divide-y divide-line">
                  {data.attention.map((account) => (
                    <div key={account.account_id} className="flex items-start gap-2.5 px-4 py-3">
                      <CircleAlert className={cn('mt-0.5 h-3.5 w-3.5 shrink-0', account.status === 'error' ? 'text-danger' : 'text-warning')} />
                      <div className="min-w-0 flex-1">
                        <p className="truncate text-[12px] font-semibold">{account.email}</p>
                        <p className="mt-0.5 line-clamp-2 text-[10.5px] leading-relaxed text-muted">{account.reason || 'Аккаунт приостановлен'}</p>
                      </div>
                      <Badge variant={account.status === 'error' ? 'danger' : 'warning'}>{account.status}</Badge>
                    </div>
                  ))}
                </div>
              )}
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>Ближайшие отправления</CardTitle>
                <Link to="/scheduler" className="text-[11px] font-semibold text-accent hover:underline">
                  Планировщик
                </Link>
              </CardHeader>
              {data.upcoming.length === 0 ? (
                <EmptyState icon={<Clock3 className="h-4 w-4" />} title="Очередь пуста" description="Запланированные письма появятся здесь." />
              ) : (
                <div className="divide-y divide-line">
                  {data.upcoming.map((send) => (
                    <div key={send.id} className="px-4 py-2.5">
                      <div className="flex items-baseline justify-between gap-2">
                        <p className="truncate text-[11.5px] font-semibold">{send.subject || '(без темы)'}</p>
                        <span className="numeric shrink-0 text-[10px] text-faint">{formatTime(send.scheduled_at, timezone)}</span>
                      </div>
                      <p className="mt-0.5 truncate text-[10.5px] text-muted">
                        {send.to_email} {send.campaign ? `· ${send.campaign}` : ''}
                      </p>
                    </div>
                  ))}
                </div>
              )}
            </Card>
          </div>

          <div className="grid gap-4 xl:grid-cols-[1fr_1.4fr]">
            <Card>
              <CardHeader>
                <CardTitle>Расходы на ИИ</CardTitle>
                <Link to="/ai" className="text-[11px] font-semibold text-accent hover:underline">
                  Настроить
                </Link>
              </CardHeader>
              <CardContent>
                {data.ai_cost.requests === 0 ? (
                  <EmptyState className="py-4" icon={<Sparkles className="h-4 w-4" />} title="ИИ ещё не использовался" description="Подключите провайдера и создайте промпт в разделе ИИ-ассистент." />
                ) : (
                  <div className="grid grid-cols-3 gap-3">
                    <MiniMetric label="Запросы" value={num(data.ai_cost.requests)} />
                    <MiniMetric label="Токены" value={compact(data.ai_cost.tokens)} />
                    <MiniMetric label="Стоимость" value={money(data.ai_cost.cost_usd)} hint={data.ai_cost.cost_kind === 'estimated' ? 'оценка' : 'факт'} />
                  </div>
                )}
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>Сравнение кампаний</CardTitle>
                <Link to="/analytics" className="text-[11px] font-semibold text-accent hover:underline">
                  Аналитика
                </Link>
              </CardHeader>
              {data.campaigns.length === 0 ? (
                <EmptyState icon={<Send className="h-4 w-4" />} title="Кампаний пока нет" description="Создайте первую кампанию во вкладке «Кампании»." />
              ) : (
                <div className="overflow-x-auto">
                  <table className="w-full text-[11.5px]">
                    <thead>
                      <tr className="border-b border-line text-left text-[10px] uppercase tracking-wide text-faint">
                        <th className="px-4 py-2 font-semibold">Кампания</th>
                        <th className="px-2 py-2 text-right font-semibold">Отправлено</th>
                        <th className="px-2 py-2 text-right font-semibold">Ответы</th>
                        <th className="px-2 py-2 text-right font-semibold">Положит.</th>
                        <th className="px-4 py-2 text-right font-semibold">Ошибки</th>
                      </tr>
                    </thead>
                    <tbody>
                      {data.campaigns.map((campaign) => (
                        <tr key={campaign.id} className="border-b border-line/60 last:border-0">
                          <td className="max-w-[220px] truncate px-4 py-2 font-medium">{campaign.name}</td>
                          <td className="numeric px-2 py-2 text-right">{num(campaign.sent)}</td>
                          <td className="numeric px-2 py-2 text-right">{num(campaign.replies)}</td>
                          <td className="numeric px-2 py-2 text-right text-success">{num(campaign.positive)}</td>
                          <td className="numeric px-4 py-2 text-right text-danger">{num(campaign.bounced)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </Card>
          </div>

          <Card>
            <CardHeader>
              <CardTitle>Последние события</CardTitle>
              <Link to="/audit" className="text-[11px] font-semibold text-accent hover:underline">
                Журнал
              </Link>
            </CardHeader>
            {data.events.length === 0 ? (
              <EmptyState icon={<Activity className="h-4 w-4" />} title="Событий пока нет" description="Действия и фоновые операции будут записываться в журнал." />
            ) : (
              <div className="grid gap-x-8 gap-y-2 px-4 py-3 md:grid-cols-2">
                {data.events.map((event) => (
                  <div key={event.id} className="flex items-start gap-2 border-b border-line/50 py-1.5 last:border-0">
                    <span className="mt-1.5 h-1 w-1 shrink-0 rounded-full bg-faint" />
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-[11.5px] font-medium">{event.action}</p>
                      <p className="text-[10px] text-faint">
                        {event.entity_type || 'system'} · {formatDateTime(event.created_at, timezone)}
                      </p>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </div>
      )}
    </div>
  )
}

function Kpi({
  label,
  value,
  icon,
  hint,
  tone,
}: {
  label: string
  value: string
  icon: React.ReactNode
  hint?: string
  tone?: 'accent' | 'success'
}) {
  return (
    <Card className="group relative overflow-hidden p-3">
      <div className="flex items-center justify-between">
        <span className="text-[10.5px] font-semibold text-muted">{label}</span>
        <span className={cn('text-faint', tone === 'accent' && 'text-accent', tone === 'success' && 'text-success')}>{icon}</span>
      </div>
      <div className={cn('numeric mt-2 text-[24px] font-medium leading-none tracking-[-0.04em]', tone === 'success' && 'text-success')}>{value}</div>
      {hint ? <p className="mt-1.5 line-clamp-1 text-[9.5px] text-faint">{hint}</p> : null}
      <div className="absolute inset-x-0 bottom-0 h-px bg-accent opacity-0 transition-opacity group-hover:opacity-60" />
    </Card>
  )
}

function MiniMetric({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <div>
      <div className="eyebrow">{label}</div>
      <div className="numeric mt-1 text-[18px] font-medium leading-none">{value}</div>
      {hint ? <div className="mt-0.5 text-[9px] text-faint">{hint}</div> : null}
    </div>
  )
}

function QueueRow({ label, value, danger }: { label: string; value: number; danger?: boolean }) {
  return (
    <div className="flex items-center justify-between text-[11.5px]">
      <span className="text-muted">{label}</span>
      <span className={cn('numeric font-medium', danger && value > 0 ? 'text-danger' : 'text-ink')}>{num(value)}</span>
    </div>
  )
}

function FunnelRow({ label, value, max, active }: { label: string; value: number; max: number; active?: boolean }) {
  const width = Math.max(2, (value / max) * 100)
  return (
    <div>
      <div className="mb-1 flex items-center justify-between text-[11px]">
        <span className={cn('font-medium', active ? 'text-ink' : 'text-muted')}>{label}</span>
        <span className="numeric text-[11px]">{num(value)}</span>
      </div>
      <div className="h-1.5 rounded-full bg-line/60">
        <div className={cn('h-full rounded-full transition-all', active ? 'bg-accent' : 'bg-faint/60')} style={{ width: `${width}%` }} />
      </div>
    </div>
  )
}

function LegendDot({ color, label }: { color: string; label: string }) {
  return (
    <span className="flex items-center gap-1.5">
      <span className={cn('h-1.5 w-1.5 rounded-full', color)} /> {label}
    </span>
  )
}

function mergeSeries(data: DashboardData) {
  const sent = data.series.sent ?? []
  return sent.map((point, index) => {
    const date = new Date(`${point.date}T12:00:00`)
    return {
      label: new Intl.DateTimeFormat('ru-RU', { day: '2-digit', month: 'short' }).format(date),
      sent: point.value,
      planned: data.series.planned?.[index]?.value ?? 0,
      replies: data.series.replies?.[index]?.value ?? 0,
      positive: data.series.positive?.[index]?.value ?? 0,
      negative: data.series.negative?.[index]?.value ?? 0,
      errors: data.series.errors?.[index]?.value ?? 0,
    }
  })
}

function DashboardTooltip({ active, payload, label }: { active?: boolean; payload?: { name?: string; value?: number; color?: string }[]; label?: string }) {
  if (!active || !payload?.length) return null
  return (
    <div className="rounded-md border border-line bg-surface px-2.5 py-2 shadow-pop">
      <div className="mb-1 text-[10px] font-semibold text-muted">{label}</div>
      {payload.map((item) => (
        <div key={item.name} className="flex items-center gap-2 text-[10.5px]">
          <span className="h-1.5 w-1.5 rounded-full" style={{ background: item.color }} />
          <span className="text-muted">{item.name}</span>
          <span className="numeric ml-auto font-semibold">{item.value}</span>
        </div>
      ))}
    </div>
  )
}

function DashboardSkeleton() {
  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-2 lg:grid-cols-4 xl:grid-cols-6">
        {Array.from({ length: 6 }).map((_, index) => (
          <Skeleton key={index} className="h-[86px]" />
        ))}
      </div>
      <div className="grid gap-4 xl:grid-cols-[1.5fr_1fr]">
        <Skeleton className="h-[320px]" />
        <Skeleton className="h-[320px]" />
      </div>
      <div className="grid gap-4 xl:grid-cols-3">
        <Skeleton className="h-[280px] xl:col-span-2" />
        <Skeleton className="h-[280px]" />
      </div>
    </div>
  )
}




