// A question over the current screen. It covers the screen only, never the stop bar below it: Apple's own alerts
// would lie over everything.

import { createContext, type ReactNode, useCallback, useContext, useMemo, useState } from 'react';
import { Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { Button, HoldButton, Txt } from '@/components/ui';
import { t } from '@/strings';
import { radius, space, useColors } from '@/theme';

export interface Question {
  title: string;
  text?: string;
  points?: string[];
  confirm: string;
  danger?: boolean;
  // The confirmation has to be held for a second.
  hold?: string;
  onConfirm: () => void;
}

const DialogContext = createContext<(question: Question) => void>(() => undefined);

export function DialogProvider({ children }: { children: ReactNode }) {
  const colors = useColors();
  const [question, setQuestion] = useState<Question | null>(null);
  const close = useCallback(() => setQuestion(null), []);
  const ask = useMemo(() => (next: Question) => setQuestion(next), []);
  const confirm = () => {
    close();
    question?.onConfirm();
  };
  return (
    <DialogContext.Provider value={ask}>
      <View style={{ flex: 1 }}>
        {children}
        {question !== null && (
          <View style={styles.cover} accessibilityViewIsModal testID="dialog">
            <Pressable style={StyleSheet.absoluteFill} onPress={close} accessibilityLabel={t.cancel} />
            <View style={[styles.box, { backgroundColor: colors.panel, borderColor: colors.line2 }]}>
              <ScrollView style={{ flexGrow: 0 }} contentContainerStyle={{ gap: space.s }}>
                <Txt variant="title" accessibilityRole="header">{question.title}</Txt>
                {question.text !== undefined && <Txt tone="muted">{question.text}</Txt>}
                {question.points?.map((point) => <Txt key={point} tone="muted">• {point}</Txt>)}
              </ScrollView>
              {question.hold !== undefined
                ? (
                  <HoldButton
                    title={question.confirm} holdTitle={question.hold} onDone={confirm} testID="dialog.confirm"
                    tone={question.danger ? 'bad' : 'brand'}
                  />
                )
                : (
                  <Button
                    title={question.confirm} kind={question.danger ? 'danger' : 'primary'} onPress={confirm}
                    testID="dialog.confirm"
                  />
                )}
              <Button title={t.cancel} onPress={close} testID="dialog.cancel" />
            </View>
          </View>
        )}
      </View>
    </DialogContext.Provider>
  );
}

export const useAsk = () => useContext(DialogContext);

const styles = StyleSheet.create({
  cover: {
    position: 'absolute', top: 0, right: 0, bottom: 0, left: 0, backgroundColor: 'rgba(0,0,0,0.6)', justifyContent: 'center', padding: space.l,
  },
  box: {
    borderRadius: radius.l, borderWidth: 1, padding: space.xl, gap: space.m, width: '100%', maxWidth: 460,
    alignSelf: 'center', maxHeight: '100%',
  },
});
