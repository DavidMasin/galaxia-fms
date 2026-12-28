import { router } from 'expo-router';
import { MatchList } from '@/components/match-list';
import { Screen, Txt } from '@/components/ui';
import { t } from '@/strings';

export default function Review() {
  return (
    <Screen id="review">
      <Txt tone="muted">{t.correct.choose}</Txt>
      <MatchList onlyPlayed onChoose={(match) => router.push({ pathname: '/event/correct/[id]', params: { id: match.id } })} />
    </Screen>
  );
}
