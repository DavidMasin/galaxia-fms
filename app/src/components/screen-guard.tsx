import { Component, type ReactNode } from 'react';
import { ScrollView } from 'react-native';
import { t } from '@/strings';
import { space, useColors } from '@/theme';
import { Button, Notice } from './ui';

interface Props { children: ReactNode; quiet?: boolean }

// Keeps a mistake in one screen from closing the whole app: that screen says so, and the stop bar and the other tabs go
// on working. A quiet one, for a line that nobody would miss, just leaves its place empty.
export class ScreenGuard extends Component<Props, { error: Error | null }> {
  state: { error: Error | null } = { error: null };

  static getDerivedStateFromError(error: unknown) {
    return { error: error instanceof Error ? error : new Error(String(error)) };
  }

  render() {
    const { error } = this.state;
    if (error === null) {
      return this.props.children;
    }
    return this.props.quiet ? null : <Broken error={error} onRetry={() => this.setState({ error: null })} />;
  }
}

function Broken({ error, onRetry }: { error: Error; onRetry: () => void }) {
  const colors = useColors();
  return (
    <ScrollView
      testID="screen.broken" style={{ flex: 1, backgroundColor: colors.bg }} contentContainerStyle={{ padding: space.l }}
      contentInsetAdjustmentBehavior="automatic"
    >
      <Notice title={t.broken.title} text={t.broken.text(error.message)}>
        <Button small title={t.tryAgain} onPress={onRetry} style={{ alignSelf: 'flex-start' }} testID="screen.broken.again" />
      </Notice>
    </ScrollView>
  );
}

// For the screenLayout of a stack, which puts it around each of its screens.
export const guardedScreen = ({ children }: { children: ReactNode }) => <ScreenGuard>{children}</ScreenGuard>;
