import Constants from 'expo-constants';
import { Image } from 'expo-image';
import { useColorScheme, View } from 'react-native';
import { Figure, List, Notice, Row, Screen, Txt } from '@/components/ui';
import { useLive, useSession } from '@/store/session';
import { t } from '@/strings';
import { space } from '@/theme';

export default function About() {
  const dark = useColorScheme() !== 'light';
  const { field } = useSession();
  const game = useLive('game');
  return (
    <Screen id="about">
      <View style={{ alignItems: 'center', gap: space.s }}>
        <Image
          source={dark ? require('@assets/icons/mark-on-dark.png') : require('@assets/icons/mark-on-light.png')}
          style={{ width: 96, height: 96 }} accessibilityLabel="Galaxia FMS"
        />
        <Figure size={28}>{t.appName}</Figure>
        <Txt tone="muted">{t.about.version(Constants.expoConfig?.version ?? '')}</Txt>
      </View>
      <List>
        <Row title={t.about.field} value={field?.name} />
        <Row title={t.connect.address} value={field?.host} />
        <Row title={t.about.game} value={game?.name} />
      </List>
      <Notice tone="warn" title={t.home.stopTitle} text={t.home.stopText} />
      <Txt variant="small" tone="muted">{t.about.privacy}</Txt>
    </Screen>
  );
}
