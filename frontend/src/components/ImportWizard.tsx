import * as React from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { AlertTriangle, CheckCircle2, FileSpreadsheet, Upload, ArrowRight, ArrowLeft, FileWarning } from 'lucide-react'
import { toast } from 'sonner'
import { api, post } from '@/lib/api'
import type { ImportReport, ImportUpload } from '@/lib/types'
import { cn } from '@/lib/cn'
import {
  Button,
  Checkbox,
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  Input,
  NativeSelect,
  Progress,
} from '@/components/ui'

const fields: { id: string; label: string }[] = [
  { id: 'ignore', label: 'Не импортировать' },
  { id: 'email', label: 'Email *' },
  { id: 'first_name', label: 'Имя' },
  { id: 'last_name', label: 'Фамилия' },
  { id: 'middle_name', label: 'Отчество' },
  { id: 'position', label: 'Должность' },
  { id: 'company_name', label: 'Компания' },
  { id: 'company_inn', label: 'ИНН компании' },
  { id: 'industry', label: 'Сфера деятельности' },
  { id: 'website', label: 'Сайт' },
  { id: 'city', label: 'Город' },
  { id: 'country', label: 'Страна' },
  { id: 'phone', label: 'Телефон' },
  { id: 'source', label: 'Источник' },
  { id: 'notes', label: 'Заметки' },
  { id: 'tags', label: 'Теги' },
]

type Stage = 'upload' | 'mapping' | 'options' | 'result'

export function ImportWizard({ open, onClose }: { open: boolean; onClose: () => void }) {
  const queryClient = useQueryClient()
  const [stage, setStage] = React.useState<Stage>('upload')
  const [file, setFile] = React.useState<File | null>(null)
  const [upload, setUpload] = React.useState<ImportUpload | null>(null)
  const [sheetName, setSheetName] = React.useState('')
  const [headerRow, setHeaderRow] = React.useState(0)
  const [mapping, setMapping] = React.useState<Record<string, string>>({})
  const [duplicateMode, setDuplicateMode] = React.useState('skip')
  const [createCustomFields, setCreateCustomFields] = React.useState(true)
  const [report, setReport] = React.useState<ImportReport | null>(null)
  const [uploading, setUploading] = React.useState(false)

  const selected = upload?.sheets.find((sheet) => sheet.name === sheetName) ?? upload?.preview

  const reset = () => {
    setStage('upload')
    setFile(null)
    setUpload(null)
    setSheetName('')
    setHeaderRow(0)
    setMapping({})
    setDuplicateMode('skip')
    setCreateCustomFields(true)
    setReport(null)
    setUploading(false)
  }

  React.useEffect(() => {
    if (!open) reset()
  }, [open])

  React.useEffect(() => {
    if (!selected) return
    setHeaderRow(selected.header_row)
    const next: Record<string, string> = {}
    for (const [field, column] of Object.entries(selected.suggested_mapping)) next[field] = column
    setMapping(next)
  }, [selected?.name, selected?.header_row])

  const doUpload = async () => {
    if (!file) {
      toast.error('Выберите файл')
      return
    }
    setUploading(true)
    try {
      const form = new FormData()
      form.append('file', file)
      const result = await api<ImportUpload>('/api/imports', { method: 'POST', body: form })
      setUpload(result)
      setSheetName(result.preview.name)
      setStage('mapping')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось прочитать файл')
    } finally {
      setUploading(false)
    }
  }

  const commit = useMutation({
    mutationFn: () =>
      post<{ report: ImportReport }>(`/api/imports/${upload?.batch_id}/commit`, {
        sheet: sheetName,
        header_row: headerRow,
        mapping: Object.fromEntries(Object.entries(mapping).filter(([, column]) => column && column !== 'ignore')),
        duplicate_mode: duplicateMode,
        create_custom_fields: createCustomFields,
      }),
    onSuccess: (data) => {
      setReport(data.report)
      setStage('result')
      void queryClient.invalidateQueries({ queryKey: ['contacts'] })
      void queryClient.invalidateQueries({ queryKey: ['options'] })
      void queryClient.invalidateQueries({ queryKey: ['companies'] })
      if (data.report.errors === 0) toast.success(`Импортировано: ${data.report.imported}, обновлено: ${data.report.updated}`)
      else toast.warning(`Импорт завершён с ошибками: ${data.report.errors}`)
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Импорт не выполнен'),
  })

  const columnToField = React.useMemo(() => {
    const out: Record<string, string> = {}
    for (const [field, column] of Object.entries(mapping)) out[column] = field
    return out
  }, [mapping])

  const customColumns = (selected?.columns ?? []).filter((column) => column && !columnToField[column] && !mappingHasColumn(mapping, column))
  const hasEmail = Object.entries(mapping).some(([field, column]) => field === 'email' && Boolean(column) && column !== 'ignore')

  const setColumnField = (column: string, field: string) => {
    setMapping((current) => {
      const next: Record<string, string> = {}
      for (const [key, value] of Object.entries(current)) {
        if (value !== column) next[key] = value
      }
      if (field !== 'ignore') next[field] = column
      return next
    })
  }

  const stepIndex = stage === 'upload' ? 0 : stage === 'mapping' ? 1 : stage === 'options' ? 2 : 3

  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()}>
      <DialogContent size="xl" aria-describedby={undefined}>
        <DialogHeader>
          <DialogTitle>Импорт контактов</DialogTitle>
          <DialogDescription>XLSX, XLS или CSV. Импорт не означает согласие на рекламную коммуникацию.</DialogDescription>
        </DialogHeader>
        <div className="border-b border-line px-5 py-2">
          <div className="flex items-center gap-2">
            <Progress value={((stepIndex + 1) / 4) * 100} className="h-1" />
            <span className="numeric shrink-0 text-[9px] text-faint">{stepIndex + 1} / 4</span>
          </div>
        </div>
        <DialogBody className="min-h-[360px]">
          {stage === 'upload' ? (
            <div className="space-y-4">
              <label className="flex cursor-pointer flex-col items-center justify-center rounded-lg border border-dashed border-line bg-elevated/40 px-6 py-10 text-center transition-colors hover:border-accent/40 hover:bg-accent/[0.02]">
                <FileSpreadsheet className="h-7 w-7 text-faint" />
                <span className="mt-3 text-[12.5px] font-semibold">{file ? file.name : 'Выберите файл или перетащите сюда'}</span>
                <span className="mt-1 text-[10.5px] text-faint">XLSX, XLS, CSV · до 25 МБ и 10 000 контактов</span>
                <input type="file" accept=".xlsx,.xls,.csv,.txt" className="hidden" onChange={(event) => setFile(event.target.files?.[0] ?? null)} />
              </label>
              <div className="rounded-md border border-line bg-elevated/40 px-3 py-2 text-[10.5px] leading-relaxed text-muted">
                Автоматически распознаются русские и английские заголовки. Неизвестные колонки можно сохранить как
                пользовательские поля. Дубликаты обрабатываются выбранным способом; точки и plus-суффиксы в email не удаляются.
              </div>
            </div>
          ) : null}

          {stage === 'mapping' && upload && selected ? (
            <div className="space-y-4">
              <div className="grid grid-cols-[1fr_130px] gap-2">
                <Field label="Лист">
                  <NativeSelect value={sheetName} onChange={(event) => setSheetName(event.target.value)}>
                    {upload.sheets.map((sheet) => <option key={sheet.name} value={sheet.name}>{sheet.name} · {sheet.total} строк</option>)}
                  </NativeSelect>
                </Field>
                <Field label="Строка заголовков">
                  <Input type="number" min={1} max={50} value={headerRow + 1} onChange={(event) => setHeaderRow(Math.max(0, Number(event.target.value) - 1))} />
                </Field>
              </div>

              {!hasEmail ? (
                <div className="flex items-center gap-2 rounded-md border border-warning/25 bg-warning/[0.06] px-3 py-2 text-[11px] text-warning">
                  <AlertTriangle className="h-3.5 w-3.5" /> Email не сопоставлен. Импорт невозможен.
                </div>
              ) : null}

              <div className="overflow-hidden rounded-md border border-line">
                <table className="w-full">
                  <thead>
                    <tr className="border-b border-line bg-elevated/50 text-left text-[9px] font-bold uppercase tracking-wide text-faint">
                      <th className="px-3 py-2">Колонка</th>
                      <th className="px-3 py-2">Поле MailPilot</th>
                      <th className="px-3 py-2">Пример</th>
                    </tr>
                  </thead>
                  <tbody>
                    {selected.columns.map((column, index) => {
                      const field = columnToField[column] ?? 'ignore'
                      return (
                        <tr key={`${column}-${index}`} className="border-b border-line/60 last:border-0">
                          <td className="px-3 py-1.5 text-[11.5px] font-medium">{column || <span className="text-faint">Колонка {index + 1}</span>}</td>
                          <td className="px-3 py-1.5">
                            <NativeSelect value={field} onChange={(event) => setColumnField(column, event.target.value)} className="w-[210px]">
                              {fields.map((item) => <option key={item.id} value={item.id}>{item.label}</option>)}
                              <option value={`custom:${column}`}>Создать поле «{column}»</option>
                            </NativeSelect>
                          </td>
                          <td className="max-w-[260px] truncate px-3 py-1.5 text-[10.5px] text-faint">
                            {selected.rows[0]?.[index] ?? '—'}
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>

              {customColumns.length ? (
                <div className="flex items-center justify-between gap-3 rounded-md border border-line bg-elevated/40 px-3 py-2">
                  <div className="text-[10.5px] text-muted">
                    Не сопоставлено колонок: {customColumns.length}. Их можно сохранить как пользовательские поля.
                  </div>
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => {
                      setMapping((current) => {
                        const next = { ...current }
                        for (const column of customColumns) next[`custom:${column}`] = column
                        return next
                      })
                    }}
                  >
                    Создать поля
                  </Button>
                </div>
              ) : null}
            </div>
          ) : null}

          {stage === 'options' && upload ? (
            <div className="space-y-5">
              <div>
                <div className="eyebrow mb-2">Дубликаты email</div>
                <div className="grid gap-2 md:grid-cols-3">
                  {[
                    ['skip', 'Пропустить', 'Существующий контакт не меняется'],
                    ['update', 'Обновить', 'Новые значения заменяют старые'],
                    ['fill_missing', 'Заполнить пустые', 'Существующие значения сохраняются'],
                  ].map(([value, title, description]) => (
                    <button
                      key={value}
                      onClick={() => setDuplicateMode(value!)}
                      className={cn('rounded-md border px-3 py-2.5 text-left', duplicateMode === value ? 'border-accent bg-accent/[0.04]' : 'border-line hover:border-faint/50')}
                    >
                      <div className="text-[11.5px] font-semibold">{title}</div>
                      <div className="mt-0.5 text-[9.5px] leading-relaxed text-faint">{description}</div>
                    </button>
                  ))}
                </div>
              </div>
              <label className="flex items-start gap-2 rounded-md border border-line px-3 py-2.5 text-[11px] text-muted">
                <Checkbox checked={createCustomFields} onCheckedChange={(checked) => setCreateCustomFields(Boolean(checked))} className="mt-0.5" />
                Создавать пользовательские поля из сопоставленных колонок
              </label>
              <div className="rounded-md border border-line bg-elevated/40 p-3 text-[10.5px] leading-relaxed text-muted">
                <div className="mb-1 font-semibold text-ink">Что произойдёт</div>
                Все контакты получат статус разрешения <strong>«Не подтверждено»</strong>. Это защищает от рассылки без
                основания. Стоп-лист и существующие разрешения не сбрасываются. Адреса с синтаксической ошибкой будут
                пропущены и попадут в отчёт.
              </div>
            </div>
          ) : null}

          {stage === 'result' && report ? (
            <div className="space-y-4">
              <div className="flex items-center gap-3 rounded-lg border border-line bg-elevated/40 p-4">
                {report.errors ? <FileWarning className="h-6 w-6 text-warning" /> : <CheckCircle2 className="h-6 w-6 text-success" />}
                <div>
                  <div className="text-[13px] font-semibold">{report.errors ? 'Импорт завершён с замечаниями' : 'Импорт завершён'}</div>
                  <div className="text-[10.5px] text-muted">Всего строк: {report.total}. Статус: {report.status}.</div>
                </div>
              </div>
              <div className="grid grid-cols-4 gap-2">
                <ResultMetric label="Создано" value={report.imported} />
                <ResultMetric label="Обновлено" value={report.updated} />
                <ResultMetric label="Пропущено" value={report.skipped} />
                <ResultMetric label="Ошибки" value={report.errors} danger={report.errors > 0} />
              </div>
              {report.suppressed > 0 ? (
                <p className="text-[10.5px] text-warning">В стоп-листе найдено адресов: {report.suppressed}. Контакты сохранены, но не будут использоваться в кампаниях.</p>
              ) : null}
              {report.error_details.length ? (
                <div className="max-h-[220px] overflow-y-auto rounded-md border border-line">
                  <table className="w-full">
                    <thead className="sticky top-0 bg-elevated"><tr className="text-left text-[9px] uppercase text-faint"><th className="px-3 py-2">Строка</th><th className="px-3 py-2">Email</th><th className="px-3 py-2">Ошибка</th></tr></thead>
                    <tbody>
                      {report.error_details.map((error, index) => (
                        <tr key={index} className="border-t border-line/60">
                          <td className="numeric px-3 py-1.5 text-[10px]">{error.row}</td>
                          <td className="px-3 py-1.5 font-mono text-[9.5px] text-muted">{error.email || '—'}</td>
                          <td className="px-3 py-1.5 text-[10px] text-danger">{error.message}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : null}
            </div>
          ) : null}
        </DialogBody>
        <DialogFooter>
          {stage === 'upload' ? (
            <>
              <Button variant="ghost" onClick={onClose}>Отмена</Button>
              <Button variant="primary" loading={uploading} onClick={() => void doUpload()}>
                <Upload className="h-3.5 w-3.5" /> Загрузить и разобрать
              </Button>
            </>
          ) : null}
          {stage === 'mapping' ? (
            <>
              <Button variant="ghost" onClick={() => setStage('upload')}><ArrowLeft className="h-3.5 w-3.5" /> Назад</Button>
              <Button variant="primary" disabled={!hasEmail} onClick={() => setStage('options')}>
                Далее <ArrowRight className="h-3.5 w-3.5" />
              </Button>
            </>
          ) : null}
          {stage === 'options' ? (
            <>
              <Button variant="ghost" onClick={() => setStage('mapping')}><ArrowLeft className="h-3.5 w-3.5" /> Назад</Button>
              <Button variant="primary" loading={commit.isPending} onClick={() => commit.mutate()}>
                <Upload className="h-3.5 w-3.5" /> Импортировать
              </Button>
            </>
          ) : null}
          {stage === 'result' ? (
            <>
              <Button variant="ghost" onClick={() => { reset(); setStage('upload') }}>Ещё файл</Button>
              <Button variant="primary" onClick={onClose}>Готово</Button>
            </>
          ) : null}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function ResultMetric({ label, value, danger }: { label: string; value: number; danger?: boolean }) {
  return (
    <div className="rounded-md border border-line px-3 py-2">
      <div className="eyebrow">{label}</div>
      <div className={cn('numeric mt-1 text-[18px] font-medium', danger ? 'text-danger' : 'text-ink')}>{value}</div>
    </div>
  )
}

function mappingHasColumn(mapping: Record<string, string>, column: string) {
  return Object.values(mapping).includes(column)
}


