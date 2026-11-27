import * as React from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Activity, AlertTriangle, CheckCircle2, Globe2, HelpCircle, RefreshCw, Search } from 'lucide-react'
import { toast } from 'sonner'
import { get, post, qs } from '@/lib/api'
import type { AccountHealthDetail, DomainReport } from '@/lib/types'
import { cn } from '@/lib/cn'
import { formatDateTime } from '@/lib/format'
import { useApp } from '@/app/AppProvider'
import {
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  EmptyState,
  Field,
  Input,
  PageHeader,
  Progress,
  Skeleton,
} from '@/components/ui'

export function DeliverabilityPage() {
  const { timezone } = useApp()
  const [checks, setChecks] = React.useState<Record<number, AccountHealthDetail>>({})
  const [domain, setDomain] = React.useState('')
  const [domainReport, setDomainReport] = React.useState<DomainReport | null>(null)
  const [checkingDomain, setCheckingDomain] = React.useState(false)

  const query = useQuery({ queryKey: ['deliverability'], queryFn: () => get<{ accounts: AccountHealthDetail[] }>('/api/deliverability?refresh=true') })
  const check = useMutation({
    mutationFn: (accountID: number) => post<AccountHealthDetail>(`/api/accounts/${accountID}/health?dns=true`),
    onSuccess: (health) => {
      setChecks((current) => ({ ...current, [health.account_id]: health }))
      toast.success('Проверка завершена')
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Проверка не удалась'),
  })

  const checkDomain = async () => {
    if (!domain.trim()) return
    setCheckingDomain(true)
    try {
      setDomainReport(await get<DomainReport>(`/api/deliverability/domain${qs({ domain: domain.trim() })}`))
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'DNS-проверка не удалась')
    } finally {
      setCheckingDomain(false)
    }
  }

  const accounts = query.data?.accounts.map((account) => checks[account.account_id] ?? account) ?? []

  return (
    <div className="animate-fade-up">
      <PageHeader
        title="Доставляемость"
        description="Внутренняя оценка состояния аккаунтов и DNS-проверки домена. Не является репутацией провайдера."
        actions={<Button size="sm" variant="secondary" loading={query.isFetching} onClick={() => void query.refetch()}><RefreshCw className={cn('h-3.5 w-3.5', query.isFetching && 'animate-spin')} /> Пересчитать</Button>}
      />

      <div className="mb-4 flex items-start gap-2 rounded-md border border-line bg-surface px-3 py-2 text-[10.5px] leading-relaxed text-muted">
        <HelpCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-faint" />
        Health Score учитывает только доступные приложению сигналы: авторизацию, синхронизацию, ошибки, возвраты и DNS.
        Он не измеряет репутацию домена у провайдера и не гарантирует попадание во входящие.
      </div>

      {query.isLoading ? (
        <div className="grid gap-3 xl:grid-cols-2">{Array.from({ length: 3 }).map((_, index) => <Skeleton key={index} className="h-[280px]" />)}</div>
      ) : accounts.length === 0 ? (
        <Card><EmptyState icon={<Activity className="h-4 w-4" />} title="Нет аккаунтов для оценки" description="Подключите почтовый аккаунт и выполните проверку." /></Card>
      ) : (
        <div className="grid gap-3 xl:grid-cols-2">
          {accounts.map((health) => <HealthCard key={health.account_id} health={health} checking={check.isPending && check.variables === health.account_id} onCheck={() => check.mutate(health.account_id)} timezone={timezone} />)}
        </div>
      )}

      <Card className="mt-4">
        <CardHeader>
          <div>
            <CardTitle>Проверка домена</CardTitle>
            <p className="mt-0.5 text-[11px] text-muted">SPF, DMARC, MX и DKIM по известным селекторам.</p>
          </div>
          <Globe2 className="h-4 w-4 text-faint" />
        </CardHeader>
        <CardContent>
          <div className="flex items-end gap-2">
            <Field label="Домен" className="max-w-sm flex-1">
              <Input value={domain} onChange={(event) => setDomain(event.target.value)} placeholder="company.ru" />
            </Field>
            <Button variant="secondary" loading={checkingDomain} onClick={() => void checkDomain()}><Search className="h-3.5 w-3.5" /> Проверить</Button>
          </div>
          {domainReport ? (
            <div className="mt-4 grid gap-2 md:grid-cols-3">
              <DNSBlock title="SPF" record={domainReport.spf} />
              <DNSBlock title="DMARC" record={domainReport.dmarc} />
              <DNSBlock title="DKIM" record={domainReport.dkim} />
              <div className="md:col-span-3 rounded-md border border-line bg-elevated/40 px-3 py-2">
                <div className="eyebrow mb-1">MX</div>
                <p className="text-[10.5px] text-muted">{domainReport.mx.length ? domainReport.mx.join(', ') : 'MX-записи не найдены или DNS недоступен.'}</p>
              </div>
            </div>
          ) : null}
          <p className="mt-3 text-[10px] leading-relaxed text-faint">
            Для доменов, которыми вы не управляете, отсутствие записи не является ошибкой приложения. DKIM невозможно
            доказать перебором селекторов; используйте Authentication-Results тестового письма.
          </p>
        </CardContent>
      </Card>
    </div>
  )
}

function HealthCard({ health, checking, onCheck, timezone }: { health: AccountHealthDetail; checking: boolean; onCheck: () => void; timezone: string }) {
  const score = health.score
  const tone = score === null ? 'text-faint' : score >= 70 ? 'text-success' : score >= 40 ? 'text-warning' : 'text-danger'
  return (
    <Card>
      <CardHeader>
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <CardTitle className="truncate">{health.email}</CardTitle>
            <Badge variant={health.data_state === 'insufficient' ? 'default' : 'outline'}>{health.data_state === 'insufficient' ? 'недостаточно данных' : 'рассчитано'}</Badge>
          </div>
          <p className="mt-0.5 text-[10px] text-faint">{health.domain} · {health.checked_at ? formatDateTime(health.checked_at, timezone) : '—'}</p>
        </div>
        <Button size="sm" variant="secondary" loading={checking} onClick={onCheck}><RefreshCw className="h-3 w-3" /> Проверить DNS</Button>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="flex items-center gap-4">
          <div className="relative grid h-20 w-20 place-items-center">
            <svg viewBox="0 0 80 80" className="absolute inset-0 -rotate-90">
              <circle cx="40" cy="40" r="34" fill="none" stroke="rgb(var(--line))" strokeWidth="6" />
              <circle cx="40" cy="40" r="34" fill="none" stroke={score === null ? 'rgb(var(--faint))' : score >= 70 ? 'rgb(var(--success))' : score >= 40 ? 'rgb(var(--warning))' : 'rgb(var(--danger))'} strokeWidth="6" strokeDasharray={`${((score ?? 0) / 100) * 213.6} 213.6`} strokeLinecap="round" />
            </svg>
            <span className={cn('numeric text-[22px] font-medium', tone)}>{score ?? '—'}</span>
          </div>
          <div className="flex-1">
            <div className="mb-1 flex justify-between text-[10px] text-faint"><span>Внутренний Health Score</span><span>0–100</span></div>
            <Progress value={score ?? 0} />
            <p className="mt-2 text-[9.5px] leading-relaxed text-faint">{health.disclaimer}</p>
          </div>
        </div>
        <div className="space-y-1.5">
          {health.factors.map((factor) => (
            <div key={factor.label} className="flex items-start gap-2 rounded-md border border-line px-2.5 py-1.5">
              <span className={cn('numeric mt-0.5 w-8 shrink-0 text-right text-[10px] font-semibold', factor.delta > 0 ? 'text-success' : factor.delta < 0 ? 'text-danger' : 'text-faint')}>{factor.delta > 0 ? '+' : ''}{factor.delta}</span>
              <div className="min-w-0">
                <div className="text-[10.5px] font-medium">{factor.label}</div>
                <div className="text-[9.5px] leading-relaxed text-faint">{factor.detail}</div>
              </div>
            </div>
          ))}
        </div>
        {health.dns ? (
          <div className="grid grid-cols-3 gap-2">
            <DNSMini label="SPF" record={health.dns.spf} />
            <DNSMini label="DMARC" record={health.dns.dmarc} />
            <DNSMini label="DKIM" record={health.dns.dkim} />
          </div>
        ) : null}
      </CardContent>
    </Card>
  )
}

function DNSBlock({ title, record }: { title: string; record: { status: string; value: string; note: string; name: string } }) {
  return (
    <div className="rounded-md border border-line px-3 py-2.5">
      <div className="flex items-center gap-2">
        <span className="text-[11px] font-semibold">{title}</span>
        <Badge variant={record.status === 'found' ? 'success' : record.status === 'unknown' ? 'warning' : 'danger'}>{record.status}</Badge>
      </div>
      <p className="mt-1 break-all font-mono text-[9px] text-faint">{record.name}</p>
      <p className="mt-1 line-clamp-2 text-[10px] text-muted">{record.note}</p>
    </div>
  )
}

function DNSMini({ label, record }: { label: string; record: { status: string } }) {
  return (
    <div className="rounded-md border border-line px-2 py-1.5">
      <div className="text-[9px] font-semibold uppercase tracking-wide text-faint">{label}</div>
      <div className="mt-1 flex items-center gap-1 text-[10px]">
        {record.status === 'found' ? <CheckCircle2 className="h-3 w-3 text-success" /> : <AlertTriangle className="h-3 w-3 text-warning" />}
        {record.status}
      </div>
    </div>
  )
}
