import { TabStack } from '@/components/tab-stack';
import { t } from '@/strings';

export const unstable_settings = { initialRouteName: 'index' };

export default function Layout() {
  return <TabStack titles={t.titles.field} />;
}
