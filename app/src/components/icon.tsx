import { SymbolView, type SymbolViewProps } from 'expo-symbols';
import { type StyleProp, useWindowDimensions, type ViewStyle } from 'react-native';

// Each icon's SF Symbol, and the Material one that stands in for it in the browser.
const names = {
  field: ['sportscourt', 'stadium'],
  match: ['stopwatch', 'timer'],
  score: ['plusminus.circle', 'scoreboard'],
  event: ['calendar', 'calendar_month'],
  more: ['ellipsis.circle', 'more_horiz'],
  stop: ['xmark.octagon.fill', 'dangerous'],
  check: ['checkmark.circle.fill', 'check_circle'],
  circle: ['circle', 'radio_button_unchecked'],
  chart: ['waveform.path.ecg', 'show_chart'],
  shield: ['lock.shield', 'shield_lock'],
  cross: ['xmark.circle.fill', 'cancel'],
  close: ['xmark', 'close'],
  warning: ['exclamationmark.triangle.fill', 'warning'],
  bell: ['bell', 'notifications'],
  info: ['info.circle', 'info'],
  chevron: ['chevron.right', 'chevron_right'],
  plus: ['plus', 'add'],
  minus: ['minus', 'remove'],
  up: ['chevron.up', 'keyboard_arrow_up'],
  down: ['chevron.down', 'keyboard_arrow_down'],
  battery: ['battery.75percent', 'battery_5_bar'],
  computer: ['laptopcomputer', 'laptop_windows'],
  radio: ['wifi', 'wifi'],
  noWifi: ['wifi.slash', 'wifi_off'],
  robot: ['gearshape.2', 'smart_toy'],
  scan: ['qrcode.viewfinder', 'qr_code_scanner'],
  person: ['person.crop.circle', 'account_circle'],
  people: ['person.2', 'group'],
  invite: ['person.badge.plus', 'person_add'],
  key: ['key', 'key'],
  devices: ['cpu', 'memory'],
  network: ['network', 'lan'],
  save: ['externaldrive.badge.checkmark', 'save'],
  automation: ['point.3.connected.trianglepath.dotted', 'account_tree'],
  camera: ['video', 'videocam'],
  display: ['display', 'tv'],
  mode: ['switch.2', 'toggle_on'],
  timer: ['timer', 'timer'],
  log: ['list.bullet.rectangle', 'receipt_long'],
  web: ['safari', 'public'],
  swap: ['arrow.left.arrow.right', 'swap_horiz'],
  trophy: ['trophy', 'trophy'],
  list: ['list.number', 'format_list_numbered'],
  queue: ['person.line.dotted.person', 'groups'],
  teams: ['person.3', 'groups'],
  lamp: ['lightbulb', 'lightbulb'],
  flag: ['flag', 'flag'],
  undo: ['arrow.uturn.backward', 'undo'],
  play: ['play.fill', 'play_arrow'],
  film: ['film', 'movie'],
  settings: ['gearshape', 'settings'],
  search: ['magnifyingglass', 'search'],
  show: ['eye', 'visibility'],
  hide: ['eye.slash', 'visibility_off'],
} as const satisfies Record<string, readonly [string, string]>;

export type IconName = keyof typeof names;

// Icons grow with the text beside them, but not so far that they push it away.
export const useIconScale = () => Math.min(1.8, Math.max(1, useWindowDimensions().fontScale));

export function Icon({ name, size = 22, color, style }: {
  name: IconName; size?: number; color: string; style?: StyleProp<ViewStyle>;
}) {
  const [ios, web] = names[name];
  const scale = useIconScale();
  const symbol = { ios, android: web, web } as SymbolViewProps['name'];
  return (
    <SymbolView
      name={symbol} size={size * scale} tintColor={color} style={style} accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
    />
  );
}
