// The view that shows the field's own pages on Android, where react-native-webview takes no certificate of a field's own.
// Null elsewhere: on iPhone trustInPages tells the usual web view.

import { requireNativeView } from 'expo';
import type { ComponentType } from 'react';
import { Platform, type ViewProps } from 'react-native';

interface FieldPageProps extends ViewProps {
  host: string;
  certificate: string; // Its hash, or '' for a field without accounts.
  path: string;
  onFailed: () => void;
}

export const FieldPage: ComponentType<FieldPageProps> | null =
  Platform.OS === 'android' ? requireNativeView<FieldPageProps>('FieldLink') : null;
