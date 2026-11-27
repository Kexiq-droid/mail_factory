import * as React from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Activity,
  AtSign,
  BarChart3,
  Bell,
  Building2,
  CalendarClock,
  ChevronRight,
  Command,
  FileText,
  LayoutDashboard,
  Mail,
  Monitor,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  Send,
  Settings,
  ScrollText,
  Sparkles,
  Sun,
  Users,
  Workflow,
} from 'lucide-react'
import { Command as CommandMenu } from 'cmdk'
import { get, post, qs } from '@/lib/api'
import type { NotificationItem } from '@/lib/types'
import { cn } from '@/lib/cn'
import { relativeTime } from '@/lib/format'
import { useApp } from '@/app/AppProvider'
import {
  Avatar,
  Badge,
  Button,
  Dialog,
  DialogContent,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
  Kbd,
  Tooltip,
} from '@/components/ui'
import { toast } from 'sonner'

type NavItem = { to: string; label: string; icon: React.ComponentType<{ className?: string }>; end?: boolean }

const navigation: { label: string; items: NavItem[] }[] = [
  {
    label: 'Работа',
    items: [
      { to: '/', label: 'Главная', icon: LayoutDashboard, end: true },
      { to: '/contacts', label: 'Контакты', icon: Users },
      { to: '/companies', label: 'Компании', icon: Building2 },
      { to: '/campaigns', label: 'Кампании', icon: Send },
      { to: '/workflows', label: 'Сценарии', icon: Workflow },
      { to: '/mail', label: 'Почта', icon: Mail },
      { to: '/templates', label: 'Шаблоны', icon: FileText },
      { to: '/accounts', label: 'Аккаунты', icon: AtSign },
    ],
  },
  {
    label: 'Контроль',
    items: [
      { to: '/deliverability', label: 'Доставляемость', icon: Activity },
      { to: '/scheduler', label: 'Планировщик', icon: CalendarClock },
      { to: '/analytics', label: 'Аналитика', icon: BarChart3 },
      { to: '/ai', label: 'ИИ-ассистент', icon: Sparkles },
      { to: '/notifications', label: 'Уведомления', icon: Bell },
      { to: '/audit', label: 'Журнал', icon: ScrollText },
    ],
  },
]

const titles: Record<string, string> = Object.fromEntries(
  navigation
    .flatMap((group) => group.items)
    .map((item) => [item.to, item.label])
    .concat([['/settings', 'Настройки']]),
)

function Logo({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" fill="none" className={className} aria-hidden>
      <rect x="1" y="1" width="30" height="30" rx="8" fill="rgb(var(--ink))" />
      <path d="M8 10.5 23.5 7l-4.8 17-3.9-6.1L8 10.5Z" fill="rgb(var(--canvas))" />
      <path d="m15 17.4 4-5.1" stroke="rgb(var(--accent))" strokeWidth="1.8" strokeLinecap="round" />
    </svg>
  )
}

export function AppShell() {
  const [collapsed, setCollapsed] = React.useState(() => localStorage.getItem('mailpilot.sidebar') === 'collapsed')
  const [commandOpen, setCommandOpen] = React.useState(false)
  const { queuePaused, connection, bootstrap, refreshBootstrap } = useApp()
  const location = useLocation()
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  React.useEffect(() => {
    const handler = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        setCommandOpen((open) => !open)
      }
      if (event.key === 'Escape') setCommandOpen(false)
    }
    window.addEventListener('keydown', handler)
    return () => window.removeEventListener('keydown', handler)
  }, [])

  const toggleCollapsed = () => {
    setCollapsed((value) => {
      localStorage.setItem('mailpilot.sidebar', value ? 'expanded' : 'collapsed')
      return !value
    })
  }

  const resume = async () => {
    try {
      await post('/api/sending/resume')
      toast.success('Отправка возобновлена')
      await queryClient.invalidateQueries()
      await refreshBootstrap()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : 'Не удалось возобновить отправку')
    }
  }

  const currentTitle = titles[location.pathname] ?? (location.pathname.startsWith('/contacts/') ? 'Контакты' : 'MailPilot')
  const pausedSetting = bootstrap.settings['sending.resume_required'] === 'true'

  return (
    <div className="flex h-screen overflow-hidden bg-canvas text-ink">
      <aside
        className={cn(
          'relative z-20 flex shrink-0 flex-col border-r border-line bg-surface transition-[width] duration-200',
          collapsed ? 'w-[62px]' : 'w-[224px]',
        )}
      >
        <div className={cn('flex h-[52px] items-center border-b border-line', collapsed ? 'justify-center px-2' : 'px-3.5')}>
          <NavLink to="/" className="flex min-w-0 items-center gap-2.5" aria-label="MailPilot — главная">
            <Logo className="h-[26px] w-[26px] shrink-0" />
            {!collapsed ? (
              <div className="min-w-0">
                <div className="truncate text-[13.5px] font-bold tracking-[-0.03em]">MailPilot</div>
                <div className="eyebrow mt-0.5">local workspace</div>
              </div>
            ) : null}
          </NavLink>
        </div>

        <nav className={cn('flex-1 overflow-y-auto py-3', collapsed ? 'px-1.5' : 'px-2')}>
          {navigation.map((group) => (
            <div key={group.label} className="mb-4">
              {!collapsed ? <div className="eyebrow mb-1.5 px-2">{group.label}</div> : null}
              <div className="space-y-0.5">
                {group.items.map((item) => (
                  <SidebarLink key={item.to} item={item} collapsed={collapsed} unread={item.to === '/notifications'} />
                ))}
              </div>
            </div>
          ))}
        </nav>

        <div className={cn('border-t border-line p-2', collapsed && 'flex flex-col items-center')}>
          {!collapsed ? (
            <div className="mb-2 rounded-md border border-line bg-elevated p-2.5">
              <div className="flex items-center justify-between">
                <span className="eyebrow">Фоновые задачи</span>
                <ConnectionDot status={connection} />
              </div>
              <div className="mt-1.5 flex items-center justify-between text-[11px]">
                <span className="text-muted">Очередь</span>
                <span className="font-semibold text-success">готова</span>
              </div>
            </div>
          ) : (
            <Tooltip content="Фоновые задачи">
              <button className="mb-2 grid h-8 w-8 place-items-center rounded-md border border-line bg-elevated" aria-label="Статус фоновых задач">
                <ConnectionDot status={connection} />
              </button>
            </Tooltip>
          )}
          <NavLink
            to="/settings"
            className={({ isActive }) =>
              cn(
                'flex h-8 items-center gap-2 rounded-md text-[12.5px] font-medium transition-colors',
                collapsed ? 'w-8 justify-center' : 'px-2',
                isActive ? 'bg-elevated text-ink' : 'text-muted hover:bg-elevated hover:text-ink',
              )
            }
            title="Настройки"
          >
            <Settings className="h-4 w-4" />
            {!collapsed ? 'Настройки' : null}
          </NavLink>
          <button
            onClick={toggleCollapsed}
            className={cn(
              'mt-1 flex h-8 items-center gap-2 rounded-md text-[12px] text-faint transition-colors hover:bg-elevated hover:text-ink',
              collapsed ? 'w-8 justify-center' : 'px-2',
            )}
            aria-label={collapsed ? 'Развернуть меню' : 'Свернуть меню'}
            title={collapsed ? 'Развернуть меню' : 'Свернуть меню'}
          >
            {collapsed ? <PanelLeftOpen className="h-4 w-4" /> : <PanelLeftClose className="h-4 w-4" />}
            {!collapsed ? 'Свернуть' : null}
          </button>
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-[52px] shrink-0 items-center gap-3 border-b border-line bg-canvas/95 px-4 backdrop-blur">
          <div className="flex min-w-0 items-center gap-2">
            <span className="hidden text-[12px] text-faint sm:inline">Workspace</span>
            <ChevronRight className="hidden h-3 w-3 text-faint sm:inline" />
            <span className="truncate text-[13px] font-semibold tracking-[-0.01em]">{currentTitle}</span>
            {bootstrap.demo ? <Badge variant="warning">демо</Badge> : null}
          </div>
          <div className="flex flex-1 justify-center px-2">
            <button
              onClick={() => setCommandOpen(true)}
              className="group flex h-7 w-full max-w-[420px] items-center gap-2 rounded-md border border-line bg-surface px-2.5 text-[12px] text-faint shadow-[0_1px_0_rgb(0_0_0/0.02)] transition-colors hover:border-faint/40 hover:text-muted"
            >
              <Search className="h-3.5 w-3.5" />
              <span className="flex-1 text-left">Поиск или команда…</span>
              <Kbd>Ctrl K</Kbd>
            </button>
          </div>
          <div className="flex items-center gap-1">
            <Tooltip content={connectionLabel(connection)}>
              <span className="flex h-7 items-center gap-1.5 rounded-md px-1.5 text-[10.5px] text-faint">
                <ConnectionDot status={connection} />
                <span className="hidden lg:inline">{connectionLabel(connection)}</span>
              </span>
            </Tooltip>
            <NotificationsMenu />
            <ThemeMenu />
          </div>
        </header>

        {queuePaused || pausedSetting ? (
          <div className="flex items-center justify-between gap-3 border-b border-warning/25 bg-warning/[0.07] px-4 py-1.5 text-[11.5px] text-warning">
            <span>Отправка приостановлена: браузер был закрыт или пауза включена вручную.</span>
            <Button size="sm" variant="secondary" onClick={() => void resume()}>
              Возобновить
            </Button>
          </div>
        ) : null}

        <main className="min-h-0 flex-1 overflow-y-auto scroll-area">
          <div className="mx-auto w-full max-w-[1500px] px-5 py-4 lg:px-7">
            <Outlet />
          </div>
        </main>
      </div>

      <CommandPalette open={commandOpen} onOpenChange={setCommandOpen} navigate={navigate} />
    </div>
  )
}

function SidebarLink({ item, collapsed, unread }: { item: NavItem; collapsed: boolean; unread?: boolean }) {
  const Icon = item.icon
  return (
    <NavLink
      to={item.to}
      end={item.end}
      title={collapsed ? item.label : undefined}
      className={({ isActive }) =>
        cn(
          'group relative flex h-8 items-center gap-2 rounded-md text-[12.5px] font-medium transition-colors',
          collapsed ? 'justify-center px-0' : 'px-2',
          isActive ? 'bg-elevated text-ink' : 'text-muted hover:bg-elevated/70 hover:text-ink',
        )
      }
    >
      {({ isActive }) => (
        <>
          {isActive ? <span className="absolute left-0 top-1/2 h-3.5 w-[2px] -translate-y-1/2 rounded-r bg-accent" /> : null}
          <Icon className={cn('h-4 w-4 shrink-0', isActive ? 'text-ink' : 'text-faint group-hover:text-muted')} />
          {!collapsed ? <span className="truncate">{item.label}</span> : null}
          {!collapsed && unread ? <UnreadDot /> : null}
        </>
      )}
    </NavLink>
  )
}

function UnreadDot() {
  const query = useQuery({
    queryKey: ['notifications'],
    queryFn: () => get<{ items: NotificationItem[]; unread: number }>('/api/notifications?limit=20'),
    refetchInterval: 30_000,
  })
  if (!query.data?.unread) return null
  return <span className="ml-auto h-1.5 w-1.5 rounded-full bg-accent" />
}

function ConnectionDot({ status }: { status: 'connecting' | 'online' | 'offline' }) {
  return (
    <span
      className={cn(
        'inline-block h-1.5 w-1.5 rounded-full',
        status === 'online' ? 'bg-success' : status === 'connecting' ? 'bg-warning animate-pulse' : 'bg-danger',
      )}
      aria-label={connectionLabel(status)}
    />
  )
}

function connectionLabel(status: 'connecting' | 'online' | 'offline') {
  return status === 'online' ? 'онлайн' : status === 'connecting' ? 'подключение' : 'офлайн'
}

function NotificationsMenu() {
  const queryClient = useQueryClient()
  const query = useQuery({
    queryKey: ['notifications'],
    queryFn: () => get<{ items: NotificationItem[]; unread: number }>('/api/notifications?limit=12'),
    refetchInterval: 30_000,
  })
  const markAll = async () => {
    await post('/api/notifications/read', { all: true })
    await queryClient.invalidateQueries({ queryKey: ['notifications'] })
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          className="relative flex h-8 w-8 items-center justify-center rounded-md text-muted transition-colors hover:bg-elevated hover:text-ink"
          aria-label="Уведомления"
        >
          <Bell className="h-4 w-4" />
          {query.data?.unread ? (
            <span className="absolute right-1.5 top-1.5 flex h-3.5 min-w-3.5 items-center justify-center rounded-full bg-accent px-0.5 text-[8px] font-bold text-accent-ink">
              {query.data.unread > 9 ? '9+' : query.data.unread}
            </span>
          ) : null}
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-[340px] p-0">
        <div className="flex items-center justify-between border-b border-line px-3 py-2">
          <span className="text-[12px] font-semibold">Уведомления</span>
          <button className="text-[10.5px] font-semibold text-accent hover:underline" onClick={() => void markAll()}>
            Прочитать все
          </button>
        </div>
        <div className="max-h-[320px] overflow-y-auto">
          {query.data?.items.length ? (
            query.data.items.map((item) => (
              <div key={item.id} className="flex gap-2.5 border-b border-line/70 px-3 py-2.5 last:border-0">
                <span className={cn('mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full', item.is_read ? 'bg-line' : 'bg-accent')} />
                <div className="min-w-0">
                  <p className="truncate text-[12px] font-semibold">{item.title}</p>
                  {item.body ? <p className="mt-0.5 line-clamp-2 text-[11px] text-muted">{item.body}</p> : null}
                  <p className="mt-1 text-[10px] text-faint">{relativeTime(item.created_at)}</p>
                </div>
              </div>
            ))
          ) : (
            <p className="px-3 py-8 text-center text-[11.5px] text-faint">Пока нет уведомлений</p>
          )}
        </div>
        <div className="border-t border-line p-1.5">
          <NavLink to="/notifications" className="block rounded-md px-2 py-1.5 text-center text-[11.5px] font-semibold text-muted hover:bg-elevated hover:text-ink">
            Центр уведомлений
          </NavLink>
        </div>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function ThemeMenu() {
  const { theme, setTheme } = useApp()
  const icon = theme === 'dark' ? <Moon className="h-4 w-4" /> : theme === 'light' ? <Sun className="h-4 w-4" /> : <Monitor className="h-4 w-4" />
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button className="flex h-8 w-8 items-center justify-center rounded-md text-muted transition-colors hover:bg-elevated hover:text-ink" aria-label="Тема оформления">
          {icon}
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem onSelect={() => setTheme('light')}>
          <Sun className="h-3.5 w-3.5" /> Светлая {theme === 'light' ? <span className="ml-auto text-accent">•</span> : null}
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={() => setTheme('dark')}>
          <Moon className="h-3.5 w-3.5" /> Тёмная {theme === 'dark' ? <span className="ml-auto text-accent">•</span> : null}
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={() => setTheme('system')}>
          <Monitor className="h-3.5 w-3.5" /> Системная {theme === 'system' ? <span className="ml-auto text-accent">•</span> : null}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function CommandPalette({
  open,
  onOpenChange,
  navigate,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  navigate: ReturnType<typeof useNavigate>
}) {  const [query, setQuery] = React.useState('')
  const deferred = React.useDeferredValue(query)
  const contacts = useQuery({
    queryKey: ['command-contacts', deferred],
    queryFn: () => get<{ items: { id: number; full_name: string; email: string; company?: { name: string } }[] }>(`/api/contacts${qs({ q: deferred, page_size: 5 })}`),
    enabled: open && deferred.trim().length > 1,
  })
  const run = (action: () => void) => {
    onOpenChange(false)
    setQuery('')
    action()
  }
  const flat = navigation.flatMap((group) => group.items)
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="!top-[18%] !translate-y-0 overflow-hidden p-0" size="lg" aria-describedby={undefined}>
        <CommandMenu className="flex max-h-[70vh] flex-col bg-surface">
          <div className="flex items-center gap-2 border-b border-line px-3">
            <Search className="h-4 w-4 text-faint" />
            <CommandMenu.Input
              autoFocus
              value={query}
              onValueChange={setQuery}
              placeholder="Перейти на страницу, найти контакт или выполнить действие…"
              className="h-11 flex-1 bg-transparent text-[13px] text-ink outline-none placeholder:text-faint"
            />
            <Kbd>Esc</Kbd>
          </div>
          <CommandMenu.List className="overflow-y-auto p-2">
            <CommandMenu.Empty className="px-3 py-8 text-center text-[12px] text-faint">Ничего не найдено</CommandMenu.Empty>
            {deferred.trim().length > 1 ? (
              <CommandMenu.Group heading="Контакты" className="[&_[cmdk-group-heading]]:eyebrow [&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1.5">
                {contacts.data?.items.map((contact) => (
                  <CommandMenu.Item
                    key={contact.id}
                    value={`${contact.full_name} ${contact.email} ${contact.company?.name ?? ''}`}
                    onSelect={() => run(() => navigate(`/contacts?contact=${contact.id}`))}
                    className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-2 text-[12.5px] aria-selected:bg-elevated"
                  >
                    <Avatar name={contact.full_name} email={contact.email} className="h-6 w-6" />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate font-semibold">{contact.full_name || contact.email}</span>
                      <span className="block truncate text-[10.5px] text-faint">
                        {contact.email}
                        {contact.company ? ` · ${contact.company.name}` : ''}
                      </span>
                    </span>
                  </CommandMenu.Item>
                ))}
              </CommandMenu.Group>
            ) : null}
            <CommandMenu.Group heading="Навигация" className="[&_[cmdk-group-heading]]:eyebrow [&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1.5">
              {flat.map((item) => {
                const Icon = item.icon
                return (
                  <CommandMenu.Item
                    key={item.to}
                    value={`${item.label} ${item.to}`}
                    onSelect={() => run(() => navigate(item.to))}
                    className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-2 text-[12.5px] aria-selected:bg-elevated"
                  >
                    <Icon className="h-4 w-4 text-faint" />
                    {item.label}
                    <ChevronRight className="ml-auto h-3 w-3 text-faint" />
                  </CommandMenu.Item>
                )
              })}
            </CommandMenu.Group>
            <CommandMenu.Group heading="Действия" className="[&_[cmdk-group-heading]]:eyebrow [&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1.5">
              <CommandMenu.Item
                value="новый контакт создать"
                onSelect={() => run(() => navigate('/contacts?new=1'))}
                className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-2 text-[12.5px] aria-selected:bg-elevated"
              >
                <Users className="h-4 w-4 text-faint" /> Создать контакт
              </CommandMenu.Item>
              <CommandMenu.Item
                value="новая кампания создать"
                onSelect={() => run(() => navigate('/campaigns?new=1'))}
                className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-2 text-[12.5px] aria-selected:bg-elevated"
              >
                <Send className="h-4 w-4 text-faint" /> Создать кампанию
              </CommandMenu.Item>
              <CommandMenu.Item
                value="новый шаблон создать"
                onSelect={() => run(() => navigate('/templates?new=1'))}
                className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-2 text-[12.5px] aria-selected:bg-elevated"
              >
                <FileText className="h-4 w-4 text-faint" /> Создать шаблон
              </CommandMenu.Item>
              <CommandMenu.Item
                value="настройки открыть"
                onSelect={() => run(() => navigate('/settings'))}
                className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-2 text-[12.5px] aria-selected:bg-elevated"
              >
                <Settings className="h-4 w-4 text-faint" /> Настройки
              </CommandMenu.Item>
            </CommandMenu.Group>
          </CommandMenu.List>
          <div className="flex items-center gap-3 border-t border-line px-3 py-1.5 text-[10px] text-faint">
            <span className="flex items-center gap-1">
              <Kbd>↑</Kbd><Kbd>↓</Kbd> навигация
            </span>
            <span className="flex items-center gap-1">
              <Kbd>↵</Kbd> выбрать
            </span>
            <span className="ml-auto flex items-center gap-1">
              <Command className="h-3 w-3" /> MailPilot
            </span>
          </div>
        </CommandMenu>
      </DialogContent>
    </Dialog>
  )
}
