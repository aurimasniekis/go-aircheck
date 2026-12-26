import { SettingsPage } from '@aurimasniekis/ts-x-ui/settings'
import { createFileRoute } from '@tanstack/react-router'
import { ProviderList } from '@/shared/provider-list'

export const Route = createFileRoute('/_app/settings/providers')({
  component: () => (
    <SettingsPage title="Broadcast providers" description="Where radio and television come from. New channels are only listed: you decide which are collected.">
      <ProviderList family="broadcast" />
    </SettingsPage>
  ),
})
