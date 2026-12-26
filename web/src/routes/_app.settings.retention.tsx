import { RetentionPage, retentionRules } from '@aurimasniekis/ts-x-ui/storage'
import { createFileRoute } from '@tanstack/react-router'

const rules = [
  ...retentionRules,
  { name: 'observations_days', label: 'Radio observations', description: 'Every answer of a station. The playbacks made from them stay.', suggestedDays: 365 },
  { name: 'schedule_changes_days', label: 'Schedule changes', description: 'How television schedules changed. The schedules stay.', suggestedDays: 365 },
]

export const Route = createFileRoute('/_app/settings/retention')({ component: () => <RetentionPage rules={rules} /> })
