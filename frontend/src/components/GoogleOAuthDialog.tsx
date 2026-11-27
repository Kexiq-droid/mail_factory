import * as React from 'react'
import { ExternalLink, KeyRound, ShieldAlert } from 'lucide-react'
import { toast } from 'sonner'
import { post, put } from '@/lib/api'
import type { OAuthGoogleConfig } from '@/lib/types'
import { useApp } from '@/app/AppProvider'
import {
  Badge,
  Button,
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
} from '@/components/ui'

export function GoogleOAuthDialog({
  open,
  onClose,
  config,
  onConfigured,
}: {
  open: boolean
  onClose: () => void
  config?: OAuthGoogleConfig
  onConfigured: () => void
}) {
  const { timezone } = useApp()
  const [clientID, setClientID] = React.useState('')
  const [clientSecret, setClientSecret] = React.useState('')
  const [email, setEmail] = React.useState('')
  const [displayName, setDisplayName] = React.useState('')
  const [accountTimezone, setAccountTimezone] = React.useState(timezone)
  const [dailyLimit, setDailyLimit] = React.useState('100')
  const [hourlyLimit, setHourlyLimit] = React.useState('20')
  const [saving, setSaving] = React.useState(false)

  React.useEffect(() => {
    if (!open) return
    setClientID(config?.client_id ?? '')
    setClientSecret('')
    setAccountTimezone(timezone)
    setEmail('')
    setDisplayName('')
    setDailyLimit('100')
    setHourlyLimit('20')
  }, [open, config?.client_id, timezone])

  const start = async () => {
    if (!email.trim()) {
      toast.error('Укажите email Google-аккаунта')
      return
    }
    if (!config?.configured && (!clientID.trim() || !clientSecret.trim())) {
      toast.error('Укажите OAuth Client ID и Client Secret')
      return
    }
    setSaving(true)
    try {
      if (!config?.configured || clientID.trim() !== (config?.client_id ?? '') || clientSecret.trim()) {
        await put('/api/oauth/google/config', {
          client_id: clientID.trim(),
          client_secret: clientSecret.trim(),
        })
        onConfigured()
      }
      const result = await post<{ auth_url: string }>('/api/oauth/google/start', {
        email: email.trim(),
        display_name: displayName.trim(),
        signature: '',
        daily_limit: Number(dailyLimit),
        hourly_limit: Number(hourlyLimit),
        work_days: [1, 2, 3, 4, 5],
        work_start: '09:00',
        work_end: '18:00',
        timezone: accountTimezone,
        warmup_enabled: false,
      })
      window.location.assign(result.auth_url)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось начать Google OAuth')
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()}>
      <DialogContent size="lg">
        <DialogHeader>
          <DialogTitle>Google OAuth</DialogTitle>
          <DialogDescription>
            Desktop OAuth с PKCE S256 и loopback redirect. Токены хранятся зашифрованными; пароль Google не используется.
          </DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-4">
          <div className="rounded-md border border-line bg-elevated/50 px-3 py-2.5 text-[10.5px] leading-relaxed text-muted">
            <div className="flex items-center gap-1.5 font-semibold text-ink"><KeyRound className="h-3.5 w-3.5 text-faint" /> OAuth Client</div>
            В Google Cloud Console создайте OAuth Client типа <strong>Desktop app</strong>. Redirect URI приложения:
            <span className="mt-1 block break-all font-mono text-[9.5px] text-faint">{config?.redirect_uri ?? '—'}</span>
            <div className="mt-1">Для публичного продукта Google может потребовать верификацию приложения. Используется scope <span className="font-mono">https://mail.google.com/</span>, необходимый для IMAP/SMTP XOAUTH2.</div>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <Field label="Client ID *" className="col-span-2">
              <Input value={clientID} onChange={(event) => setClientID(event.target.value)} placeholder="1234567890-…apps.googleusercontent.com" />
            </Field>
            <Field label={config?.has_secret ? 'Новый Client Secret' : 'Client Secret *'} hint={config?.has_secret ? 'Оставьте пустым, чтобы не менять' : 'Хранится зашифрованным'}>
              <Input value={clientSecret} onChange={(event) => setClientSecret(event.target.value)} type="password" autoComplete="new-password" />
            </Field>
            <Field label="Статус">
              <div className="flex h-8 items-center">
                <Badge variant={config?.configured ? 'success' : 'warning'}>{config?.configured ? 'клиент настроен' : 'не настроен'}</Badge>
              </div>
            </Field>
          </div>

          <div className="border-t border-line pt-3">
            <div className="mb-2 text-[12px] font-semibold">Аккаунт</div>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Google email *">
                <Input type="email" value={email} onChange={(event) => setEmail(event.target.value)} placeholder="you@gmail.com" />
              </Field>
              <Field label="Имя отправителя">
                <Input value={displayName} onChange={(event) => setDisplayName(event.target.value)} placeholder="Иван Петров" />
              </Field>
              <Field label="Часовой пояс">
                <NativeSelect value={accountTimezone} onChange={(event) => setAccountTimezone(event.target.value)}>
                  {['Europe/Moscow', 'Europe/Kaliningrad', 'Asia/Yekaterinburg', 'Asia/Novosibirsk', 'Asia/Krasnoyarsk', 'Asia/Irkutsk', 'Asia/Yakutsk', 'Asia/Vladivostok', 'Europe/Berlin', 'Asia/Dubai'].map((zone) => <option key={zone} value={zone}>{zone}</option>)}
                </NativeSelect>
              </Field>
              <div className="grid grid-cols-2 gap-2">
                <Field label="Лимит/день"><Input type="number" min={1} max={500} value={dailyLimit} onChange={(event) => setDailyLimit(event.target.value)} /></Field>
                <Field label="Лимит/час"><Input type="number" min={1} max={500} value={hourlyLimit} onChange={(event) => setHourlyLimit(event.target.value)} /></Field>
              </div>
            </div>
          </div>

          <div className="flex items-start gap-2 rounded-md border border-warning/25 bg-warning/[0.06] px-3 py-2 text-[10px] leading-relaxed text-warning">
            <ShieldAlert className="mt-0.5 h-3.5 w-3.5 shrink-0" />
            После возврата из Google аккаунт появится в списке как непроверенный. Выполните «Проверить»; тестовое письмо требует отдельного подтверждения. Без Google-credentials этот сценарий не может быть проверен live.
          </div>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>Отмена</Button>
          <Button variant="primary" loading={saving} onClick={() => void start()}>
            Перейти в Google <ExternalLink className="h-3.5 w-3.5" />
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
