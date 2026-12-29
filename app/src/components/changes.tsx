import type { PanelConnection } from '@/store/use-panel';
import { describeChange, type PanelSection } from '@/lib/scoring';
import { t } from '@/strings';
import { Button, List, Row, Section, Txt } from './ui';

const shownChanges = 6;

// The latest changes to what a panel shows, newest first, each with a button that undoes it.
export function Changes({ panel, sections }: { panel: PanelConnection; sections: PanelSection[] }) {
  const { game, changes, clock, committed } = panel;
  if (game === undefined) {
    return null;
  }
  const listed = changes.filter(({ change }) => sections.some((section) => (
    section.allianceId === (change.alliance ?? '') && section.elements.some((element) => element.id === change.element)
  ))).slice(-shownChanges).reverse();
  if (listed.length === 0) {
    return null;
  }
  const open = !committed && (clock.state === 'running' || clock.state === 'post');
  return (
    <Section title={t.score.latest}>
      <List>
        {listed.map(({ change, undone }) => (
          <Row
            key={change.seq} title={describeChange(game, change, panel.teamAt)}
            right={undone ? <Txt variant="small" tone="muted">{t.score.undone}</Txt> : (
              <Button small icon="undo" title={t.score.undo} disabled={!open} onPress={() => panel.send('undo', { seq: change.seq })} />
            )}
          />
        ))}
      </List>
    </Section>
  );
}
