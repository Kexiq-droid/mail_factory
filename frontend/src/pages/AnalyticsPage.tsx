import * as React from 'react'
import { useQuery } from '@tanstack/react-query'
import { BarChart3, Download, FileSpreadsheet, Sparkles } from 'lucide-react'
import { Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip as ChartTooltip, XAxis, YAxis } from 'recharts'
import { get, qs } from '@/lib/api'
import type { AnalyticsData } from '@/lib/types'
import { cn } from '@/lib/cn'
import { money, num, pct } from '@/lib/format'
import { useApp } from '@/app/AppProvider'
import { Badge, Card, CardContent, CardHeader, CardTitle, EmptyState, PageHeader, Skeleton } from '@/components/ui'

const periods = [
  { id: '7d', label: '7 дней' }, { id: '30d', label: '30 дней' }, { id: 'month', label: 'Месяц' },
  { id: 'quarter', label: 'Квартал' }, { id: 'year', label: 'Год' },
]

export function AnalyticsPage() {
  const { timezone } = useApp()
  const [period, setPeriod] = React.useState('30d')
  const query = useQuery({ queryKey: ['analytics', period], queryFn: () => get<AnalyticsData>(`/api/analytics${qs({ period })}`) })
  const data = query.data
  const totalSent = data?.campaigns.reduce((sum, item) => sum + item.sent, 0) ?? 0
  const totalReplies = data?.campaigns.reduce((sum, item) => sum + item.replies, 0) ?? 0
  const totalPositive = data?.campaigns.reduce((sum, item) => sum + item.positive, 0) ?? 0
  const totalBounced = data?.campaigns.reduce((sum, item) => sum + item.bounced, 0) ?? 0

  return (
    <div className="animate-fade-up">
      <PageHeader
        title="Аналитика"
        description={`Кампании, аккаунты, шаблоны и ИИ на основе фактических событий. Часовой пояс: ${timezone}.`}
        actions={
          <>
            <div className="flex items-center rounded-md border border-line bg-surface p-0.5">
              {periods.map((item) => (
                <button key={item.id} onClick={() => setPeriod(item.id)} className={cn('h-6 rounded px-2 text-[10.5px] font-semibold', period === item.id ? 'bg-elevated text-ink' : 'text-faint hover:text-muted')}>{item.label}</button>
              ))}
            </div>
            <a href={`/api/analytics/export${qs({ period, format: 'csv' })}`} className="inline-flex h-8 items-center gap-1.5 rounded-md border border-line bg-surface px-3 text-[11.5px] font-semibold hover:bg-elevated"><Download className="h-3.5 w-3.5" /> CSV</a>
            <a href={`/api/analytics/export${qs({ period, format: 'xlsx' })}`} className="inline-flex h-8 items-center gap-1.5 rounded-md border border-line bg-surface px-3 text-[11.5px] font-semibold hover:bg-elevated"><FileSpreadsheet className="h-3.5 w-3.5" /> XLSX</a>
          </>
        }
      />

      {query.isLoading ? <div className="grid gap-3 md:grid-cols-4">{Array.from({ length: 4 }).map((_, index) => <Skeleton key={index} className="h-24" />)}</div> : !data ? (
        <Card><EmptyState icon={<BarChart3 className="h-4 w-4" />} title="Нет данных" description="Аналитика появится после первых отправлений." /></Card>
      ) : (
        <div className="space-y-4">
          <div className="grid grid-cols-2 gap-2 md:grid-cols-4">
            <Metric label="Принято сервером" value={num(totalSent)} />
            <Metric label="Уникальные ответы" value={num(totalReplies)} />
            <Metric label="Положительные" value={num(totalPositive)} tone="success" />
            <Metric label="Возвраты" value={num(totalBounced)} tone="danger" />
          </div>

          <div className="grid gap-4 xl:grid-cols-[1.4fr_1fr]">
            <Card>
              <CardHeader><div><CardTitle>Кампании</CardTitle><p className="mt-0.5 text-[11px] text-muted">Отправлено, ответы и положительные ответы</p></div></CardHeader>
              <CardContent className="pb-2 pl-1 pr-3">
                <div className="h-[280px]">
                  <ResponsiveContainer width="100%" height="100%">
                    <BarChart data={data.campaigns.slice(0, 10)} margin={{ top: 8, right: 8, left: -18, bottom: 30 }}>
                      <CartesianGrid stroke="rgb(var(--line))" strokeDasharray="2 4" vertical={false} />
                      <XAxis dataKey="name" tickLine={false} axisLine={false} interval={0} angle={-18} textAnchor="end" height={55} tick={{ fontSize: 9, fill: 'rgb(var(--faint))' }} />
                      <YAxis tickLine={false} axisLine={false} tick={{ fontSize: 9, fill: 'rgb(var(--faint))' }} width={36} />
                      <ChartTooltip contentStyle={{ background: 'rgb(var(--surface))', border: '1px solid rgb(var(--line))', borderRadius: 8, fontSize: 11 }} />
                      <Bar dataKey="sent" name="Отправлено" fill="rgb(var(--accent))" radius={[2, 2, 0, 0]} />
                      <Bar dataKey="replies" name="Ответы" fill="rgb(var(--info))" radius={[2, 2, 0, 0]} />
                      <Bar dataKey="positive" name="Положительные" fill="rgb(var(--success))" radius={[2, 2, 0, 0]} />
                    </BarChart>
                  </ResponsiveContainer>
                </div>
              </CardContent>
            </Card>

            <Card>
              <CardHeader><CardTitle>ИИ за период</CardTitle><Sparkles className="h-4 w-4 text-faint" /></CardHeader>
              <CardContent className="space-y-3">
                <div className="grid grid-cols-2 gap-3">
                  <Metric label="Запросы" value={num(data.ai.requests)} small />
                  <Metric label="Токены" value={num(data.ai.prompt_tokens + data.ai.completion_tokens)} small />
                  <Metric label="Стоимость" value={money(data.ai.cost_usd)} small />
                  <Metric label="Модели" value={(data.ai.models ?? []).length ? data.ai.models.join(', ') : '—'} small />
                </div>
                <p className="text-[10px] leading-relaxed text-faint">Стоимость рассчитывается по тарифам, указанным в настройках провайдера. Если тарифы не заданы, отображается 0.</p>
              </CardContent>
            </Card>
          </div>

          <Card className="overflow-hidden">
            <CardHeader><CardTitle>Кампании</CardTitle><Badge variant="outline">{data.campaigns.length}</Badge></CardHeader>
            <div className="overflow-x-auto">
              <table className="w-full min-w-[980px]">
                <thead><tr className="border-b border-line bg-elevated/50 text-left text-[9px] font-bold uppercase tracking-wide text-faint">
                  {['Кампания', 'Получатели', 'Отправлено', 'Открытия (люди)', 'Клики (люди)', 'Ответы', 'Положительные', 'Отписки', 'Возвраты', 'Конверсия', 'Ср. ответ'].map((header) => <th key={header} className="px-3 py-2">{header}</th>)}
                </tr></thead>
                <tbody>
                  {data.campaigns.map((campaign) => (
                    <tr key={campaign.id} className="border-b border-line/60 last:border-0">
                      <td className="max-w-[220px] truncate px-3 py-2 text-[11px] font-medium">{campaign.name}</td>
                      <td className="numeric px-3 py-2 text-[11px]">{num(campaign.recipients)}</td>
                      <td className="numeric px-3 py-2 text-[11px]">{num(campaign.sent)}</td>
                      <td className="numeric px-3 py-2 text-[11px] text-info">{num(campaign.opens)}</td>
                      <td className="numeric px-3 py-2 text-[11px] text-info">{num(campaign.clicks)}</td>
                      <td className="numeric px-3 py-2 text-[11px]">{num(campaign.replies)}</td>
                      <td className="numeric px-3 py-2 text-[11px] text-success">{num(campaign.positive)}</td>
                      <td className="numeric px-3 py-2 text-[11px] text-warning">{num(campaign.unsubscribes)}</td>
                      <td className="numeric px-3 py-2 text-[11px] text-danger">{num(campaign.bounced)}</td>
                      <td className="numeric px-3 py-2 text-[11px]">{pct(campaign.reply_rate)}</td>
                      <td className="numeric px-3 py-2 text-[11px]">{campaign.avg_response_hours ? `${campaign.avg_response_hours.toFixed(1)} ч` : '—'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Card>

          {data.ab?.length ? (
            <Card className="overflow-hidden">
              <CardHeader>
                <div>
                  <CardTitle>A/B варианты</CardTitle>
                  <p className="mt-0.5 text-[11px] text-muted">Сравнение отправок по вариантам первого отправленного письма</p>
                </div>
                <Badge variant="outline">{data.ab.length}</Badge>
              </CardHeader>
              <table className="w-full">
                <thead><tr className="border-b border-line bg-elevated/50 text-left text-[9px] uppercase tracking-wide text-faint">
                  {['Вариант', 'Отправлено', 'Ответы', 'Положительные', 'Reply rate'].map((header) => <th key={header} className="px-3 py-2">{header}</th>)}
                </tr></thead>
                <tbody>
                  {data.ab.map((item) => (
                    <tr key={item.variant} className="border-b border-line/60 last:border-0">
                      <td className="px-3 py-2"><Badge variant={item.variant === 'A' ? 'info' : 'warning'}>{item.variant}</Badge></td>
                      <td className="numeric px-3 py-2 text-[11px]">{num(item.sent)}</td>
                      <td className="numeric px-3 py-2 text-[11px]">{num(item.replies)}</td>
                      <td className="numeric px-3 py-2 text-[11px] text-success">{num(item.positive)}</td>
                      <td className="numeric px-3 py-2 text-[11px]">{pct(item.reply_rate)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </Card>
          ) : null}

          <Card>
            <CardHeader>
              <div>
                <CardTitle>Открытия и переходы</CardTitle>
                <p className="mt-0.5 text-[11px] text-muted">Опциональный tracking; данные только при настроенном публичном URL</p>
              </div>
              <Badge variant="outline">tracking</Badge>
            </CardHeader>
            <CardContent className="grid grid-cols-2 gap-3 md:grid-cols-4">
              <Metric label="Открытия (люди)" value={num(data.tracking?.opens ?? 0)} />
              <Metric label="Клики (люди)" value={num(data.tracking?.clicks ?? 0)} />
              <Metric label="Открытия (боты)" value={num(data.tracking?.bot_opens ?? 0)} small />
              <Metric label="Клики (боты)" value={num(data.tracking?.bot_clicks ?? 0)} small />
            </CardContent>
          </Card>

          <div className="grid gap-4 xl:grid-cols-2">
            <Card className="overflow-hidden">
              <CardHeader><CardTitle>Эффективность аккаунтов</CardTitle></CardHeader>
              <table className="w-full">
                <thead><tr className="border-b border-line bg-elevated/50 text-left text-[9px] uppercase tracking-wide text-faint"><th className="px-3 py-2">Аккаунт</th><th className="px-3 py-2">Отправлено</th><th className="px-3 py-2">Ответы</th><th className="px-3 py-2">Возвраты</th><th className="px-3 py-2">Health</th></tr></thead>
                <tbody>{data.accounts.map((account) => <tr key={account.id} className="border-b border-line/60 last:border-0"><td className="px-3 py-2 text-[11px]">{account.email}</td><td className="numeric px-3 py-2 text-[11px]">{num(account.sent)}</td><td className="numeric px-3 py-2 text-[11px]">{num(account.replies)}</td><td className="numeric px-3 py-2 text-[11px] text-danger">{num(account.bounced)}</td><td className="numeric px-3 py-2 text-[11px]">{account.health ?? '—'}</td></tr>)}</tbody>
              </table>
            </Card>
            <Card className="overflow-hidden">
              <CardHeader><CardTitle>Эффективность шаблонов</CardTitle></CardHeader>
              <table className="w-full">
                <thead><tr className="border-b border-line bg-elevated/50 text-left text-[9px] uppercase tracking-wide text-faint"><th className="px-3 py-2">Шаблон</th><th className="px-3 py-2">Использован</th><th className="px-3 py-2">Ответы</th><th className="px-3 py-2">Положительные</th></tr></thead>
                <tbody>{data.templates.map((template) => <tr key={template.id} className="border-b border-line/60 last:border-0"><td className="max-w-[200px] truncate px-3 py-2 text-[11px]">{template.name}</td><td className="numeric px-3 py-2 text-[11px]">{num(template.used)}</td><td className="numeric px-3 py-2 text-[11px]">{num(template.replies)}</td><td className="numeric px-3 py-2 text-[11px] text-success">{num(template.positive)}</td></tr>)}</tbody>
              </table>
            </Card>
          </div>
        </div>
      )}
    </div>
  )
}

function Metric({ label, value, tone, small }: { label: string; value: string; tone?: 'success' | 'danger'; small?: boolean }) {
  return (
    <Card className="p-3">
      <div className="eyebrow">{label}</div>
      <div className={cn('numeric mt-1.5 font-medium leading-none', small ? 'text-[16px]' : 'text-[23px]', tone === 'success' ? 'text-success' : tone === 'danger' ? 'text-danger' : 'text-ink')}>{value}</div>
    </Card>
  )
}
