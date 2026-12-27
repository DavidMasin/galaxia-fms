// The building blocks of every screen: flat panels, rows and buttons in Galaxia's colours.

import { type ComponentRef, type ReactNode, type Ref, useCallback, useEffect, useRef, useState } from 'react';
import {
  ActivityIndicator, Animated, Easing, Pressable, RefreshControl, ScrollView, type StyleProp, StyleSheet, Text,
  TextInput, type TextInputProps, type TextStyle, useWindowDimensions, View, type ViewStyle,
} from 'react-native';
import { messageOf } from '@/api/client';
import { afterTyping, typingEnded } from '@/lib/after-typing';
import { useSession } from '@/store/session';
import { t } from '@/strings';
import { type Colors, radius, readableWidth, space, target, useColors, wideFrom } from '@/theme';
import { haptics } from './haptics';
import { Icon, type IconName } from './icon';

export type Tone = 'normal' | 'brand' | 'good' | 'warn' | 'bad' | 'muted';

export function toneColor(colors: Colors, tone: Tone): string {
  switch (tone) {
    case 'brand':
      return colors.brandText;
    case 'good':
      return colors.green;
    case 'warn':
      return colors.amber;
    case 'bad':
      return colors.red;
    case 'muted':
      return colors.muted;
    default:
      return colors.text;
  }
}

const variants = {
  title: { fontSize: 22, lineHeight: 28, fontWeight: '700' },
  heading: { fontSize: 17, lineHeight: 22, fontWeight: '600' },
  body: { fontSize: 17, lineHeight: 23 },
  small: { fontSize: 15, lineHeight: 20 },
  tiny: { fontSize: 13, lineHeight: 18 },
} satisfies Record<string, TextStyle>;

export function Txt({ variant = 'body', tone = 'normal', style, children, ...rest }: {
  variant?: keyof typeof variants;
  tone?: Tone;
  style?: StyleProp<TextStyle>;
  children: ReactNode;
  numberOfLines?: number;
  maxFontSizeMultiplier?: number;
  testID?: string;
  accessibilityRole?: 'header' | 'text' | 'alert';
  accessibilityLabel?: string;
  accessibilityLiveRegion?: 'polite' | 'assertive';
}) {
  const colors = useColors();
  return <Text {...rest} style={[variants[variant], { color: toneColor(colors, tone) }, style]}>{children}</Text>;
}

// Big digits: the clock, a score. They do not grow without end with the phone's text size, or they would not fit.
export function Figure({ size, children, color, style, testID, label, maxGrowth = 1.2 }: {
  size: number; maxGrowth?: number; children: ReactNode; color?: string; style?: StyleProp<TextStyle>; testID?: string; label?: string;
}) {
  const colors = useColors();
  return (
    <Text
      testID={testID} accessibilityLabel={label} maxFontSizeMultiplier={maxGrowth} numberOfLines={1} adjustsFontSizeToFit
      style={[
        { fontFamily: 'Rubik', fontWeight: '600', fontVariant: ['tabular-nums'] },
        { fontSize: size, lineHeight: size * 1.15, color: color ?? colors.text }, style,
      ]}
    >
      {children}
    </Text>
  );
}

export function useWide(): boolean {
  return useWindowDimensions().width >= wideFrom;
}

// The frame of a screen. Its content keeps to a width that reads well on an iPad.
export function Screen({ id, children, onRefresh, scroll = true, wide = false, padded = true, top }: {
  id: string; children: ReactNode; onRefresh?: () => Promise<unknown>; scroll?: boolean; wide?: boolean;
  padded?: boolean;
  // Another value puts the screen back to its top.
  top?: string;
}) {
  const colors = useColors();
  const { live } = useSession();
  const [refreshing, setRefreshing] = useState(false);
  const refresh = useCallback(async () => {
    setRefreshing(true);
    await onRefresh?.().catch(() => undefined);
    setRefreshing(false);
  }, [onRefresh]);
  const content = [
    padded && styles.content, { maxWidth: wide ? 1100 : readableWidth, width: '100%', alignSelf: 'center' } as const,
  ];
  if (!scroll) {
    return (
      <View testID={`screen.${id}`} style={[styles.fill, { backgroundColor: colors.bg }]}>
        <View style={[styles.fill, content]}>{children}</View>
      </View>
    );
  }
  return (
    <ScrollView
      key={top} testID={`screen.${id}`} style={{ backgroundColor: colors.bg }} contentContainerStyle={content}
      contentInsetAdjustmentBehavior="automatic" keyboardShouldPersistTaps="handled" keyboardDismissMode="interactive"
      // With the stop bar shown, the bar and the screen above it make room for the keyboard themselves.
      automaticallyAdjustKeyboardInsets={live === null}
      refreshControl={onRefresh && (
        <RefreshControl refreshing={refreshing} onRefresh={refresh} tintColor={colors.muted} />
      )}
    >
      {children}
    </ScrollView>
  );
}

export function Section({ title, note, action, children }: {
  title?: string; note?: string; action?: ReactNode; children?: ReactNode;
}) {
  return (
    <View style={{ gap: space.s }}>
      {(title !== undefined || action !== undefined) && (
        <View style={styles.sectionHead}>
          {title !== undefined && (
            <Txt variant="heading" accessibilityRole="header" style={{ flex: 1 }}>{title}</Txt>
          )}
          {action}
        </View>
      )}
      {children}
      {note !== undefined && <Txt variant="tiny" tone="muted" style={{ paddingHorizontal: space.xs }}>{note}</Txt>}
    </View>
  );
}

export function Panel({ children, style, testID, tint }: {
  children: ReactNode; style?: StyleProp<ViewStyle>; testID?: string; tint?: string;
}) {
  const colors = useColors();
  return (
    <View
      testID={testID}
      style={[
        styles.panel, { backgroundColor: colors.panel, borderColor: colors.line }, style,
        tint !== undefined && { borderLeftColor: tint, borderLeftWidth: 4 },
      ]}
    >
      {children}
    </View>
  );
}

// Rows under one another in one panel, with a line between them.
export function List({ children, testID }: { children: ReactNode; testID?: string }) {
  const colors = useColors();
  const rows = (Array.isArray(children) ? children.flat() : [children]).filter(Boolean);
  if (rows.length === 0) {
    return null;
  }
  return (
    <Panel style={{ padding: 0, gap: 0, overflow: 'hidden' }} testID={testID}>
      {rows.map((row, index) => (
        <View
          key={(row as { key?: string | null }).key ?? index}
          style={index > 0 && { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.line }}
        >
          {row}
        </View>
      ))}
    </Panel>
  );
}

export function Row({ title, detail, value, valueTone = 'muted', icon, iconTone = 'muted', iconColor, onPress, right, testID, chevron }: {
  title: string; detail?: string; value?: string; valueTone?: Tone; icon?: IconName; iconTone?: Tone; iconColor?: string;
  onPress?: () => void; right?: ReactNode; testID?: string; chevron?: boolean;
}) {
  const colors = useColors();
  const content = (
    <>
      {icon !== undefined && <Icon name={icon} color={iconColor ?? toneColor(colors, iconTone)} />}
      <View style={{ flex: 1, gap: 2 }}>
        <Txt>{title}</Txt>
        {detail !== undefined && detail !== '' && <Txt variant="small" tone="muted">{detail}</Txt>}
      </View>
      {value !== undefined && value !== '' && (
        <Txt variant="small" tone={valueTone} style={styles.rowValue}>{value}</Txt>
      )}
      {right}
      {(chevron ?? (onPress !== undefined && right === undefined)) && (
        <Icon name="chevron" size={14} color={colors.faint} />
      )}
    </>
  );
  if (onPress === undefined) {
    return <View testID={testID} style={styles.row}>{content}</View>;
  }
  return (
    <Pressable
      testID={testID} accessibilityRole="button" onPress={onPress}
      accessibilityLabel={[title, detail, value].filter(Boolean).join(', ')}
      style={({ pressed }) => [styles.row, pressed && { backgroundColor: colors.panel2 }]}
    >
      {content}
    </Pressable>
  );
}

export type ButtonKind = 'primary' | 'plain' | 'danger';

export function Button({ title, onPress, kind = 'plain', icon, disabled, busy, testID, style, small, label }: {
  title: string; onPress: () => void; kind?: ButtonKind; icon?: IconName; disabled?: boolean; busy?: boolean;
  testID?: string; style?: StyleProp<ViewStyle>; small?: boolean; label?: string;
}) {
  const colors = useColors();
  const off = disabled || busy;
  // The press waits for the end of the typing, and by then the screen has given the button another function.
  const latest = useRef({ off, onPress });
  latest.current = { off, onPress };
  const text = disabled ? colors.faint : kind === 'primary' ? '#ffffff' : kind === 'danger' ? colors.red : colors.text;
  return (
    <Pressable
      testID={testID} accessibilityRole="button" accessibilityState={{ disabled: off, busy }} disabled={off}
      accessibilityLabel={label ?? title}
      onPress={() => {
        haptics.press();
        afterTyping(() => !latest.current.off && latest.current.onPress());
      }}
      style={({ pressed }) => [
        styles.button, small && styles.smallButton,
        disabled ? { backgroundColor: 'transparent', borderColor: colors.line } : kind === 'primary'
          ? { backgroundColor: colors.brandFill, borderColor: colors.brandFill }
          : { backgroundColor: colors.panel, borderColor: colors.line2 },
        pressed && { opacity: 0.7 }, busy && { opacity: 0.6 }, style,
      ]}
    >
      {busy ? <ActivityIndicator color={text} size="small" /> : icon !== undefined && <Icon name={icon} color={text} size={18} />}
      <Text style={[small ? variants.small : variants.body, { fontWeight: '600', color: text, textAlign: 'center', flexShrink: 1 }]}>
        {title}
      </Text>
    </Pressable>
  );
}

const holdMs = 1000;

// A button for what must not happen by a touch in passing: it acts after being held for a second. VoiceOver, which
// cannot hold, asks for a second press instead.
export function HoldButton({ title, holdTitle, onDone, disabled, busy, tone = 'brand', testID }: {
  title: string; holdTitle: string; onDone: () => void; disabled?: boolean; busy?: boolean; tone?: 'brand' | 'bad';
  testID?: string;
}) {
  const colors = useColors();
  const progress = useRef(new Animated.Value(0)).current;
  const [holding, setHolding] = useState(false);
  const [armed, setArmed] = useState(false);
  const off = disabled || busy;
  useEffect(() => {
    if (!armed) {
      return undefined;
    }
    const timer = setTimeout(() => setArmed(false), 5000);
    return () => clearTimeout(timer);
  }, [armed]);

  const begin = () => {
    setHolding(true);
    haptics.press();
    Animated.timing(progress, {
      toValue: 1, duration: holdMs, easing: Easing.linear, useNativeDriver: false,
    }).start(({ finished }) => {
      if (finished) {
        haptics.heavy();
        onDone();
        progress.setValue(0);
        setHolding(false);
      }
    });
  };
  const end = () => {
    setHolding(false);
    progress.stopAnimation();
    progress.setValue(0);
  };
  const fill = tone === 'bad' ? colors.stop : colors.brandFill;
  return (
    <Pressable
      testID={testID} accessibilityRole="button" accessibilityState={{ disabled: off, busy }} disabled={off}
      accessibilityLabel={armed ? `${title}. Press again to confirm.` : title}
      accessibilityActions={[{ name: 'activate' }]}
      onAccessibilityAction={() => {
        if (armed) {
          setArmed(false);
          onDone();
        } else {
          setArmed(true);
        }
      }}
      onPressIn={begin} onPressOut={end}
      style={[styles.hold, disabled ? { borderColor: colors.line } : { backgroundColor: colors.panel, borderColor: fill }]}
    >
      <Animated.View
        style={[
          StyleSheet.absoluteFill,
          { backgroundColor: fill, width: progress.interpolate({ inputRange: [0, 1], outputRange: ['0%', '100%'] }) },
        ]}
      />
      {busy
        ? <ActivityIndicator color={colors.text} />
        : (
          <>
            <Text style={[variants.heading, { textAlign: 'center', color: disabled ? colors.faint : holding ? '#ffffff' : tone === 'bad' ? colors.red : colors.brandText }]}>
              {title}
            </Text>
            <Text style={[variants.tiny, { textAlign: 'center', color: disabled ? colors.faint : holding ? '#ffffff' : colors.muted }]}>{holdTitle}</Text>
          </>
        )}
    </Pressable>
  );
}

export function Pill({ text, tone = 'muted', testID }: { text: string; tone?: Tone; testID?: string }) {
  const colors = useColors();
  return (
    <View testID={testID} style={[styles.pill, { borderColor: toneColor(colors, tone) }]}>
      <Txt variant="tiny" tone={tone} style={{ fontWeight: '600' }}>{text}</Txt>
    </View>
  );
}

export function Notice({ text, title, tone = 'bad', testID, children }: {
  text: string; title?: string; tone?: Tone; testID?: string; children?: ReactNode;
}) {
  const colors = useColors();
  const icon: IconName = tone === 'good' ? 'check' : tone === 'bad' || tone === 'warn' ? 'warning' : 'info';
  return (
    <Panel testID={testID} style={styles.notice}>
      <Icon name={icon} color={toneColor(colors, tone)} style={{ marginTop: 1 }} />
      <View style={{ flex: 1, gap: space.s }} accessibilityLiveRegion="polite">
        {title !== undefined && <Txt variant="heading">{title}</Txt>}
        <Txt variant="small">{text}</Txt>
        {children}
      </View>
    </Panel>
  );
}

// What a screen shows instead of a list with nothing in it.
export function Empty({ text, loading, error, onRetry, testID }: {
  text: string; loading?: boolean; error?: string | null; onRetry?: () => void; testID?: string;
}) {
  const colors = useColors();
  if (error) {
    return (
      <Notice text={error} testID={testID}>
        {onRetry && <Button title={t.tryAgain} onPress={onRetry} small style={{ alignSelf: 'flex-start' }} />}
      </Notice>
    );
  }
  return (
    <View testID={testID} style={styles.empty}>
      {loading ? <ActivityIndicator color={colors.muted} /> : <Txt tone="muted" style={{ textAlign: 'center' }}>{text}</Txt>}
    </View>
  );
}

// A password can be looked at while it is typed: nobody can read a mistake in dots, and a new one is typed only once.
export function Field({ label, hint, error, testID, inputRef, secureTextEntry, ...input }: TextInputProps & {
  label: string; hint?: string; error?: string; inputRef?: Ref<ComponentRef<typeof TextInput>>;
}) {
  const colors = useColors();
  const [visible, setVisible] = useState(false);
  const [focused, setFocused] = useState(false);
  const latest = useRef(input);
  latest.current = input;
  return (
    <View style={{ gap: 6 }}>
      <Txt variant="small" style={{ fontWeight: '600' }}>{label}</Txt>
      <View>
        <TextInput
          {...input} ref={inputRef} testID={testID} accessibilityLabel={label} placeholderTextColor={colors.faint}
          secureTextEntry={secureTextEntry && !visible}
          {...(secureTextEntry && { autoCapitalize: 'none', autoCorrect: false, spellCheck: false })}
          onFocus={() => setFocused(true)}
          onEndEditing={(event) => {
            // What is on the screen counts, also if the app missed a letter of it.
            const { text } = event.nativeEvent;
            if (text !== undefined && text !== latest.current.value) {
              latest.current.onChangeText?.(text);
            }
            setTimeout(() => latest.current.onEndEditing?.(event), 0);
          }}
          onBlur={() => {
            setFocused(false);
            typingEnded();
          }}
          onSubmitEditing={input.onSubmitEditing && ((event) => afterTyping(() => latest.current.onSubmitEditing?.(event)))}
          style={[
            variants.body, styles.input,
            { color: colors.text, backgroundColor: colors.panel, borderColor: error ? colors.red : focused ? colors.brand : colors.line2 },
            input.multiline && { minHeight: 88, textAlignVertical: 'top' },
            secureTextEntry && { paddingRight: target.normal + space.s },
          ]}
        />
        {secureTextEntry && (
          <Pressable
            testID={testID && `${testID}.show`} accessibilityRole="button" onPress={() => setVisible(!visible)}
            accessibilityLabel={visible ? t.hidePassword : t.showPassword} style={styles.show}
          >
            <Icon name={visible ? 'hide' : 'show'} color={colors.muted} />
          </Pressable>
        )}
      </View>
      {(error ?? hint) !== undefined && (
        <Txt variant="tiny" tone={error ? 'bad' : 'muted'}>{error ?? hint ?? ''}</Txt>
      )}
    </View>
  );
}

export interface Choice<T extends string> { id: T; name: string }

// A few choices beside one another; they wrap when the text is large.
export function Choices<T extends string>({ choices, selected, onSelect, testID, disabled, label }: {
  choices: Choice<T>[]; selected: T | undefined; onSelect: (id: T) => void; testID?: string; disabled?: boolean;
  label?: string;
}) {
  const colors = useColors();
  return (
    <View style={styles.choices} accessibilityRole="radiogroup" accessibilityLabel={label} testID={testID}>
      {choices.map((choice) => {
        const on = choice.id === selected;
        return (
          <Pressable
            key={choice.id} testID={testID && `${testID}.${choice.id}`} accessibilityRole="radio" disabled={disabled}
            accessibilityState={{ checked: on, disabled }} accessibilityLabel={choice.name}
            onPress={() => {
              haptics.press();
              onSelect(choice.id);
            }}
            style={({ pressed }) => [
              styles.choice,
              on
                ? { backgroundColor: colors.brandFill, borderColor: colors.brandFill }
                : { backgroundColor: colors.panel, borderColor: colors.line2 },
              pressed && { opacity: 0.7 }, disabled && { opacity: 0.45 },
            ]}
          >
            <Text maxFontSizeMultiplier={1.6} style={[variants.small, { fontWeight: '600', color: on ? '#ffffff' : colors.text }]}>{choice.name}</Text>
          </Pressable>
        );
      })}
    </View>
  );
}

// Runs something the field is asked to do, and keeps what it said when it would not.
export function useAction() {
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const run = useCallback(async (name: string, action: () => Promise<unknown>): Promise<boolean> => {
    setBusy(name);
    setError(null);
    try {
      await action();
      return true;
    } catch (failure) {
      if (mounted.current) {
        setError(messageOf(failure));
      }
      haptics.bad();
      return false;
    } finally {
      if (mounted.current) {
        setBusy(null);
      }
    }
  }, []);
  return { busy, error, run, clear: useCallback(() => setError(null), []) };
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
  content: { padding: space.l, gap: space.xl, paddingBottom: space.xxl },
  sectionHead: { flexDirection: 'row', alignItems: 'center', gap: space.s, paddingHorizontal: space.xs },
  panel: { borderRadius: radius.m, borderWidth: StyleSheet.hairlineWidth, padding: space.l, gap: space.m },
  row: {
    minHeight: 52, flexDirection: 'row', alignItems: 'center', gap: space.m, paddingHorizontal: space.l,
    paddingVertical: space.m,
  },
  rowValue: { flexShrink: 1, maxWidth: '50%', textAlign: 'right', fontVariant: ['tabular-nums'] },
  button: {
    minHeight: 50, borderRadius: radius.m, borderWidth: 1, paddingHorizontal: space.l, paddingVertical: space.s,
    flexDirection: 'row', alignItems: 'center', justifyContent: 'center', gap: space.s,
  },
  smallButton: { minHeight: target.normal, paddingHorizontal: space.m },
  hold: {
    minHeight: 64, borderRadius: radius.m, borderWidth: 2, alignItems: 'center', justifyContent: 'center',
    overflow: 'hidden', padding: space.s,
  },
  pill: { borderRadius: 999, borderWidth: 1, paddingHorizontal: 10, paddingVertical: 2, alignSelf: 'center' },
  notice: { flexDirection: 'row', gap: space.m },
  empty: { paddingVertical: space.xxl, paddingHorizontal: space.l, alignItems: 'center' },
  input: { borderWidth: 1, borderRadius: radius.s, minHeight: 48, paddingHorizontal: space.m, paddingVertical: space.s },
  show: {
    position: 'absolute', right: 0, top: 0, bottom: 0, minWidth: target.normal, alignItems: 'center', justifyContent: 'center',
  },
  choices: { flexDirection: 'row', flexWrap: 'wrap', gap: space.s },
  choice: {
    minHeight: target.normal, borderRadius: radius.s, borderWidth: 1, paddingHorizontal: space.m,
    alignItems: 'center', justifyContent: 'center',
  },
});
