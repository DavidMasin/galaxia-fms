import { Choices, Section } from '@/components/ui';
import { moment } from '@/lib/access';
import { t } from '@/strings';

// For how long somebody or something may do what is chosen. The field works out the time by its own clock.
export function HowLong({ endsAt, note, disabled, selected, onSelect, testID }: {
  endsAt?: string | null; note: string; disabled?: boolean; selected?: string; onSelect: (ends: string) => void; testID: string;
}) {
  return (
    <Section title={t.ends.title} note={note}>
      <Choices
        label={t.ends.title} disabled={disabled} testID={testID} selected={selected ?? (endsAt ? 'now' : '')}
        choices={[
          { id: '', name: t.ends.never }, ...(endsAt ? [{ id: 'now', name: t.ends.until(moment(endsAt)) }] : []),
          { id: 'tonight', name: t.ends.tonight }, { id: 'week', name: t.ends.week },
        ]}
        onSelect={(next) => next !== 'now' && onSelect(next)}
      />
    </Section>
  );
}
