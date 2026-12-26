import { router } from 'expo-router';
import { MatchList } from '@/components/match-list';
import { Screen } from '@/components/ui';

export default function Matches() {
  return (
    <Screen id="matches">
      <MatchList onChoose={(match) => router.push({ pathname: '/event/match/[id]', params: { id: match.id } })} />
    </Screen>
  );
}
