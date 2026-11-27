import * as React from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CalendarDays, ChevronLeft, ChevronRight, Check, Clock3, Plus, Send } from 'lucide-react'
import { toast } from 'sonner'
import { del, get, post, put, qs } from '@/lib/api'
import { cn } from '@/lib/cn'
import { formatTime } from '@/lib/format'
import { useApp } from '@/app/AppProvider'
import {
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
  PageHeader,
  Skeleton,
  Textarea,
} from '@/components/ui'

type SchedulerItem = { id: number; campaign: string; subject: string; to_email: string; scheduled_at: string; status: string; kind: string }
type TaskItem = { id: number; title: string; notes: string; due_at: string; status: string }

export function SchedulerPage() {
  const { timezone } = useApp()
  const queryClient = useQueryClient()
  const [cursor, setCursor] = React.useState(() => { const now = new Date(); return new Date(now.getFullYear(), now.getMonth(), 1) })
  const [taskOpen, setTaskOpen] = React.useState(false)
  const [selectedDay, setSelectedDay] = React.useState<string | null>(null)
  const from = dateKeyLocal(cursor)
  const toDate = new Date(cursor.getFullYear(), cursor.getMonth() + 1, 1)
  const to = dateKeyLocal(toDate)
  const query = useQuery({
    queryKey: ['scheduler', from, to],
    queryFn: () => get<{ outbound: SchedulerItem[]; tasks: TaskItem[] }>(`/api/scheduler${qs({ from, to })}`),
    refetchInterval: 60_000,
  })
  const complete = useMutation({
    mutationFn: (id: number) => put(`/api/tasks/${id}`, { status: 'done' }),
    onSuccess: () => { toast.success('Задача выполнена'); void queryClient.invalidateQueries({ queryKey: ['scheduler'] }) },
  })
  const remove = useMutation({
    mutationFn: (id: number) => del(`/api/tasks/${id}`),
    onSuccess: () => { void queryClient.invalidateQueries({ queryKey: ['scheduler'] }) },
  })

  const outbound = query.data?.outbound ?? []
  const tasks = query.data?.tasks ?? []
  const grid = React.useMemo(() => buildMonth(cursor), [cursor])
  const selectedOutbound = outbound.filter((item) => dayKey(item.scheduled_at, timezone) === selectedDay)
  const selectedTasks = tasks.filter((item) => item.due_at && dayKey(item.due_at, timezone) === selectedDay)

  return (
    <div className="animate-fade-up">
      <PageHeader
        title="Планировщик"
        description="Календарь отправлений, повторных писем и ручных задач. Лимиты и рабочие окна соблюдаются при отправке."
        actions={<Button size="sm" variant="primary" onClick={() => setTaskOpen(true)}><Plus className="h-3.5 w-3.5" /> Новая задача</Button>}
      />

      <div className="grid gap-4 xl:grid-cols-[1fr_340px]">
        <Card className="overflow-hidden">
          <div className="flex items-center justify-between border-b border-line px-4 py-2.5">
            <div className="flex items-center gap-2">
              <CalendarDays className="h-4 w-4 text-faint" />
              <h2 className="text-[13px] font-semibold">{new Intl.DateTimeFormat('ru-RU', { month: 'long', year: 'numeric' }).format(cursor)}</h2>
            </div>
            <div className="flex items-center gap-1">
              <Button size="icon-sm" variant="ghost" onClick={() => setCursor(new Date(cursor.getFullYear(), cursor.getMonth() - 1, 1))} aria-label="Предыдущий месяц"><ChevronLeft className="h-3.5 w-3.5" /></Button>
              <Button size="sm" variant="ghost" onClick={() => { const now = new Date(); setCursor(new Date(now.getFullYear(), now.getMonth(), 1)) }}>Сегодня</Button>
              <Button size="icon-sm" variant="ghost" onClick={() => setCursor(new Date(cursor.getFullYear(), cursor.getMonth() + 1, 1))} aria-label="Следующий месяц"><ChevronRight className="h-3.5 w-3.5" /></Button>
            </div>
          </div>
          <div className="grid grid-cols-7 border-b border-line bg-elevated/40 text-center text-[9px] font-bold uppercase tracking-wide text-faint">
            {['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'].map((label) => <div key={label} className="py-2">{label}</div>)}
          </div>
          {query.isLoading ? <div className="p-3"><Skeleton className="h-[420px]" /></div> : (
            <div className="grid grid-cols-7">
              {grid.map((day) => {
                const key = dateKeyLocal(day)
                const dayOutbound = outbound.filter((item) => dayKey(item.scheduled_at, timezone) === key)
                const dayTasks = tasks.filter((item) => item.due_at && dayKey(item.due_at, timezone) === key)
                const isCurrentMonth = day.getMonth() === cursor.getMonth()
                const isToday = key === dateKeyLocal(new Date())
                return (
                  <button
                    key={key}
                    onClick={() => setSelectedDay(key)}
                    className={cn('min-h-[92px] border-b border-r border-line/60 p-1.5 text-left transition-colors hover:bg-elevated/40', !isCurrentMonth && 'bg-canvas/40 text-faint', selectedDay === key && 'bg-elevated')}
                  >
                    <div className={cn('mb-1 flex h-5 w-5 items-center justify-center rounded-full text-[10px]', isToday ? 'bg-accent font-bold text-accent-ink' : 'text-muted')}>{day.getDate()}</div>
                    <div className="space-y-0.5">
                      {dayOutbound.slice(0, 2).map((item) => <div key={`o-${item.id}`} className="truncate rounded bg-accent/10 px-1 py-0.5 text-[8.5px] text-accent">{formatTime(item.scheduled_at, timezone)} {item.subject}</div>)}
                      {dayTasks.slice(0, 2).map((item) => <div key={`t-${item.id}`} className="truncate rounded bg-elevated px-1 py-0.5 text-[8.5px] text-muted">• {item.title}</div>)}
                      {dayOutbound.length + dayTasks.length > 4 ? <div className="text-[8px] text-faint">+{dayOutbound.length + dayTasks.length - 4}</div> : null}
                    </div>
                  </button>
                )
              })}
            </div>
          )}
        </Card>

        <Card className="h-fit overflow-hidden">
          <div className="border-b border-line px-3 py-2.5">
            <div className="text-[12px] font-semibold">
              {selectedDay
                ? new Date(`${selectedDay}T12:00:00`).toLocaleDateString('ru-RU', { day: '2-digit', month: 'long', year: 'numeric' })
                : 'Выберите день'}
            </div>
            <div className="text-[9.5px] text-faint">{selectedDay ? 'Письма и задачи на этот день' : 'Нажмите на дату в календаре'}</div>
          </div>
          <div className="max-h-[540px] overflow-y-auto">
            {!selectedDay ? (
              <EmptyState className="py-8" icon={<CalendarDays className="h-4 w-4" />} title="День не выбран" />
            ) : selectedOutbound.length + selectedTasks.length === 0 ? (
              <EmptyState className="py-8" icon={<Clock3 className="h-4 w-4" />} title="Ничего не запланировано" />
            ) : (
              <>
                {selectedOutbound.map((item) => (
                  <div key={`o-${item.id}`} className="flex items-start gap-2 border-b border-line/60 px-3 py-2.5">
                    <Send className="mt-0.5 h-3.5 w-3.5 text-accent" />
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-[10.5px] font-semibold">{item.subject || '(без темы)'}</div>
                      <div className="truncate text-[9.5px] text-faint">{formatTime(item.scheduled_at, timezone)} · {item.to_email}</div>
                      {item.campaign ? <Badge>{item.campaign}</Badge> : null}
                    </div>
                  </div>
                ))}
                {selectedTasks.map((task) => (
                  <div key={`t-${task.id}`} className="flex items-start gap-2 border-b border-line/60 px-3 py-2.5">
                    <button onClick={() => complete.mutate(task.id)} className="mt-0.5 grid h-4 w-4 place-items-center rounded border border-line hover:border-success" aria-label="Выполнить"><Check className="h-2.5 w-2.5 text-success" /></button>
                    <div className="min-w-0 flex-1">
                      <div className="text-[10.5px] font-semibold">{task.title}</div>
                      <div className="text-[9.5px] text-faint">{task.notes}</div>
                    </div>
                    <button className="text-[9px] text-danger hover:underline" onClick={() => remove.mutate(task.id)}>удалить</button>
                  </div>
                ))}
              </>
            )}
          </div>
        </Card>
      </div>

      <TaskDialog open={taskOpen} onClose={() => setTaskOpen(false)} onCreated={() => { setTaskOpen(false); void queryClient.invalidateQueries({ queryKey: ['scheduler'] }) }} />
    </div>
  )
}

function TaskDialog({ open, onClose, onCreated }: { open: boolean; onClose: () => void; onCreated: () => void }) {
  const [title, setTitle] = React.useState('')
  const [notes, setNotes] = React.useState('')
  const [dueAt, setDueAt] = React.useState('')
  const [saving, setSaving] = React.useState(false)
  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()}>
      <DialogContent size="sm">
        <DialogHeader><DialogTitle>Новая задача</DialogTitle><DialogDescription>Задача появится в планировщике и напоминаниях.</DialogDescription></DialogHeader>
        <DialogBody className="space-y-3">
          <Field label="Название *"><Input value={title} onChange={(event) => setTitle(event.target.value)} autoFocus /></Field>
          <Field label="Дата и время"><Input type="datetime-local" value={dueAt} onChange={(event) => setDueAt(event.target.value)} /></Field>
          <Field label="Заметки"><Textarea value={notes} onChange={(event) => setNotes(event.target.value)} rows={3} /></Field>
        </DialogBody>
        <DialogFooter><Button variant="ghost" onClick={onClose}>Отмена</Button><Button variant="primary" loading={saving} onClick={async () => {
          if (!title.trim()) { toast.error('Укажите название'); return }
          setSaving(true)
          try {
            await post('/api/tasks', { title, notes, due_at: dueAt ? new Date(dueAt).toISOString() : '' })
            toast.success('Задача создана'); onCreated()
          } catch (error) { toast.error(error instanceof Error ? error.message : 'Не удалось создать') } finally { setSaving(false) }
        }}>Создать</Button></DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function buildMonth(cursor: Date) {
  const first = new Date(cursor.getFullYear(), cursor.getMonth(), 1)
  const startOffset = (first.getDay() + 6) % 7
  const start = new Date(first)
  start.setDate(first.getDate() - startOffset)
  const days: Date[] = []
  for (let i = 0; i < 42; i++) {
    const day = new Date(start)
    day.setDate(start.getDate() + i)
    days.push(day)
  }
  return days
}

function dateKeyLocal(date: Date) {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

function dayKey(value: string, timeZone: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return date.toLocaleDateString('en-CA', { timeZone })
}
