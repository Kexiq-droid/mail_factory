import { Navigate, Route, Routes } from 'react-router-dom'
import { AppShell } from '@/components/layout/AppShell'
import { DashboardPage } from '@/pages/DashboardPage'
import { ContactsPage } from '@/pages/ContactsPage'
import { CompaniesPage } from '@/pages/CompaniesPage'
import { AccountsPage } from '@/pages/AccountsPage'
import { TemplatesPage, TemplateEditorPage } from '@/pages/TemplatesPage'
import { SettingsPage } from '@/pages/SettingsPage'
import { NotificationsPage } from '@/pages/NotificationsPage'
import { AuditPage } from '@/pages/AuditPage'
import { CampaignsPage } from '@/pages/CampaignsPage'
import { WorkflowsPage } from '@/pages/WorkflowsPage'
import { MailPage } from '@/pages/MailPage'
import { DeliverabilityPage } from '@/pages/DeliverabilityPage'
import { AnalyticsPage } from '@/pages/AnalyticsPage'
import { AIPage } from '@/pages/AIPage'
import { SchedulerPage } from '@/pages/SchedulerPage'
import { useApp } from '@/app/AppProvider'
import { OnboardingPage } from '@/pages/OnboardingPage'

export function App() {
  const { bootstrap } = useApp()
  if (bootstrap.settings['onboarding.completed'] !== 'true') {
    return <OnboardingPage />
  }
  return (
    <Routes>
      <Route element={<AppShell />}>
        <Route index element={<DashboardPage />} />
        <Route path="contacts" element={<ContactsPage />} />
        <Route path="companies" element={<CompaniesPage />} />
        <Route path="accounts" element={<AccountsPage />} />
        <Route path="templates" element={<TemplatesPage />} />
        <Route path="templates/:id" element={<TemplateEditorPage />} />
        <Route path="campaigns" element={<CampaignsPage />} />
        <Route path="workflows" element={<WorkflowsPage />} />
        <Route path="mail" element={<MailPage />} />
        <Route path="deliverability" element={<DeliverabilityPage />} />
        <Route path="scheduler" element={<SchedulerPage />} />
        <Route path="analytics" element={<AnalyticsPage />} />
        <Route path="ai" element={<AIPage />} />
        <Route path="notifications" element={<NotificationsPage />} />
        <Route path="audit" element={<AuditPage />} />
        <Route path="settings" element={<SettingsPage />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  )
}
