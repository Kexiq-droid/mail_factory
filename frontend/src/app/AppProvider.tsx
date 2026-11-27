import * as React from 'react'
import { QueryClient, QueryClientProvider, useQuery, useQueryClient } from '@tanstack/react-query'
import { Toaster } from 'sonner'
import { get, post, setCsrfToken } from '@/lib/api'
import type { Bootstrap } from '@/lib/types'
import { Button, Spinner, TooltipProvider } from '@/components/ui'

type Theme = 'light' | 'dark' | 'system'

interface AppContextValue {
  bootstrap: Bootstrap
  theme: Theme
  setTheme: (theme: Theme) => void
  timezone: string
  refreshBootstrap: () => Promise<unknown>
  connection: 'connecting' | 'online' | 'offline'
  queuePaused: boolean
}

const AppContext = React.createContext<AppContextValue | null>(null)

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 15_000,
      refetchOnWindowFocus: false,
      retry: (failureCount, error) => {
        if (error instanceof Error && 'status' in error) {
          const status = (error as { status?: number }).status
          if (status && status < 500) return false
        }
        return failureCount < 1
      },
    },
  },
})

function applyTheme(theme: Theme) {
  const dark =
    theme === 'dark' || (theme === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.classList.toggle('dark', dark)
  document.documentElement.style.colorScheme = dark ? 'dark' : 'light'
}

export function AppProvider({ children }: { children: React.ReactNode }) {
  return (
    <QueryClientProvider client={queryClient}>
      <AppProviderInner>{children}</AppProviderInner>
    </QueryClientProvider>
  )
}

function AppProviderInner({ children }: { children: React.ReactNode }) {
  const [unauthorized, setUnauthorized] = React.useState(false)
  const [theme, setThemeState] = React.useState<Theme>(() => {
    const stored = localStorage.getItem('mailpilot.theme')
    return stored === 'light' || stored === 'dark' || stored === 'system' ? stored : 'system'
  })
  const [connection, setConnection] = React.useState<'connecting' | 'online' | 'offline'>('connecting')
  const [queuePaused, setQueuePaused] = React.useState(false)
  const queryClient = useQueryClient()

  const bootstrapQuery = useQuery({
    queryKey: ['bootstrap'],
    queryFn: () => get<Bootstrap>('/api/bootstrap'),
    retry: false,
    staleTime: Infinity,
  })

  React.useEffect(() => {
    if (bootstrapQuery.data) setCsrfToken(bootstrapQuery.data.csrf_token)
  }, [bootstrapQuery.data])

  React.useEffect(() => {
    const onUnauthorized = () => setUnauthorized(true)
    window.addEventListener('mailpilot:unauthorized', onUnauthorized)
    return () => window.removeEventListener('mailpilot:unauthorized', onUnauthorized)
  }, [])

  React.useEffect(() => {
    applyTheme(theme)
    localStorage.setItem('mailpilot.theme', theme)
    const media = window.matchMedia('(prefers-color-scheme: dark)')
    const listener = () => theme === 'system' && applyTheme('system')
    media.addEventListener('change', listener)
    return () => media.removeEventListener('change', listener)
  }, [theme])

  const setTheme = React.useCallback((next: Theme) => setThemeState(next), [])

  // Persistent notification stream with graceful reconnection. EventSource
  // reconnects automatically; custom events are delivered by type.
  React.useEffect(() => {
    if (!bootstrapQuery.data) return
    let source: EventSource | null = null
    let closed = false
    let retry: number | undefined
    const connect = () => {
      if (closed) return
      setConnection('connecting')
      source = new EventSource('/api/events')
      source.onopen = () => {
        setConnection('online')
        queryClient.invalidateQueries()
      }
      source.onerror = () => {
        setConnection('offline')
        source?.close()
        retry = window.setTimeout(connect, 4000)
      }
      for (const eventType of ['contacts', 'companies', 'accounts', 'templates', 'campaigns', 'queue', 'notifications', 'presence', 'meta', 'suppression', 'settings']) {
        source.addEventListener(eventType, () => {
          queryClient.invalidateQueries({ queryKey: [eventType] })
          queryClient.invalidateQueries({ queryKey: ['dashboard'] })
          queryClient.invalidateQueries({ queryKey: ['options'] })
        })
      }
    }
    connect()
    return () => {
      closed = true
      if (retry) window.clearTimeout(retry)
      source?.close()
    }
  }, [bootstrapQuery.data, queryClient])

  // Heartbeat drives the safe "browser closed" sending pause on the server.
  React.useEffect(() => {
    if (!bootstrapQuery.data) return
    let tabId = sessionStorage.getItem('mailpilot.tab_id')
    if (!tabId) {
      tabId = crypto.randomUUID()
      sessionStorage.setItem('mailpilot.tab_id', tabId)
    }
    let stopped = false
    const beat = async () => {
      if (stopped) return
      try {
        const result = await post<{ queue?: { paused?: boolean; resume_required?: boolean } }>('/api/presence/heartbeat', {
          tab_id: tabId,
        })
        if (result.queue) setQueuePaused(Boolean(result.queue.paused || result.queue.resume_required))
      } catch {
        // The SSE stream and next beat will recover.
      }
    }
    void beat()
    const interval = window.setInterval(beat, 20_000)
    const visibility = () => document.visibilityState === 'visible' && void beat()
    document.addEventListener('visibilitychange', visibility)
    return () => {
      stopped = true
      window.clearInterval(interval)
      document.removeEventListener('visibilitychange', visibility)
    }
  }, [bootstrapQuery.data])

  if (unauthorized || (bootstrapQuery.error && !bootstrapQuery.isLoading)) {
    return <SessionExpired />
  }
  if (bootstrapQuery.isLoading) {
    return (
      <div className="grid h-screen place-items-center bg-canvas">
        <div className="flex flex-col items-center gap-3">
          <LogoMark className="h-9 w-9" />
          <div className="flex items-center gap-2 text-[12px] text-muted">
            <Spinner className="h-3.5 w-3.5" /> Запуск MailPilot…
          </div>
        </div>
      </div>
    )
  }
  if (!bootstrapQuery.data) return <SessionExpired />

  return (
    <TooltipProvider delayDuration={300}>
      <AppContext.Provider
        value={{
          bootstrap: bootstrapQuery.data,
          theme,
          setTheme,
          timezone: bootstrapQuery.data.settings['profile.timezone'] || 'Europe/Moscow',
          refreshBootstrap: () => bootstrapQuery.refetch(),
          connection,
          queuePaused,
        }}
      >
        {children}
        <Toaster
          position="bottom-right"
          toastOptions={{
            className: '!border !border-line !bg-surface !text-ink !shadow-pop !rounded-lg !text-[12px]',
          }}
        />
      </AppContext.Provider>
    </TooltipProvider>
  )
}

export function useApp(): AppContextValue {
  const value = React.useContext(AppContext)
  if (!value) throw new Error('useApp must be used inside AppProvider')
  return value
}

function LogoMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" fill="none" className={className} aria-hidden>
      <rect x="1" y="1" width="30" height="30" rx="8" fill="rgb(var(--ink))" />
      <path d="M8 10.5 23.5 7l-4.8 17-3.9-6.1L8 10.5Z" fill="rgb(var(--canvas))" />
      <path d="m15 17.4 4-5.1" stroke="rgb(var(--accent))" strokeWidth="1.8" strokeLinecap="round" />
    </svg>
  )
}

function SessionExpired() {
  return (
    <div className="grid min-h-screen place-items-center bg-canvas px-6">
      <div className="w-full max-w-md rounded-xl border border-line bg-surface p-8 shadow-card">
        <LogoMark className="h-10 w-10" />
        <h1 className="mt-5 text-[19px] font-semibold tracking-[-0.03em]">Сессия завершена</h1>
        <p className="mt-2 text-[13px] leading-relaxed text-muted">
          Это локальное приложение. Ссылка запуска одноразовая и действует ограниченное время. Закройте эту
          вкладку и откройте MailPilot заново — сессия будет создана автоматически.
        </p>
        <Button className="mt-5" variant="primary" onClick={() => window.location.reload()}>
          Повторить
        </Button>
      </div>
    </div>
  )
}

export function useTheme() {
  return useApp()
}
