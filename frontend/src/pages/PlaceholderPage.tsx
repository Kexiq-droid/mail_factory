import { Card, EmptyState, PageHeader } from '@/components/ui'
import { Construction } from 'lucide-react'

export function PlaceholderPage({ title, description }: { title: string; description: string }) {
  return (
    <div className="animate-fade-up">
      <PageHeader title={title} description={description} />
      <Card>
        <EmptyState
          icon={<Construction className="h-4 w-4" />}
          title="Раздел готовится"
          description="Этот экран ещё не подключён к рабочей бизнес-логике. Мы не показываем здесь демонстрационные значения."
        />
      </Card>
    </div>
  )
}
