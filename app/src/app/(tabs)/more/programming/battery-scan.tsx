// Reads the code on a battery's label. Only a battery the field knows counts; no address in a code is ever opened.

import { CameraView, useCameraPermissions } from 'expo-camera';
import { router, Stack } from 'expo-router';
import { useRef, useState } from 'react';
import { Linking, StyleSheet, View } from 'react-native';
import { haptics } from '@/components/haptics';
import { Button, Empty, Notice, Screen, Txt } from '@/components/ui';
import { loadBatteries, scannedBattery } from '@/lib/robot-tools';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { r } from '@/strings/app-robot';
import { radius, space } from '@/theme';

export default function BatteryScan() {
  const [permission, ask] = useCameraPermissions();
  const [wrong, setWrong] = useState(false);
  const done = useRef(false);
  const { data, error, reload } = useRequest(loadBatteries, 'batteries-scan');
  const title = <Stack.Screen options={{ title: r.batteries.scan }} />;
  if (permission === null || data == null) {
    return <Screen id="batteryScan">{title}<Empty text={r.batteries.older} loading={data === undefined || permission === null} error={data === undefined ? error : null} onRetry={reload} /></Screen>;
  }
  if (!permission.granted) {
    return (
      <Screen id="batteryScan">
        {title}
        <Notice tone="brand" text={r.batteries.scanWhy} />
        <Button
          title={permission.canAskAgain ? t.scan.allow : t.scan.settings} kind="primary" testID="batteryScan.allow"
          onPress={() => (permission.canAskAgain ? ask() : Linking.openSettings())}
        />
      </Screen>
    );
  }
  return (
    <Screen id="batteryScan" scroll={false}>
      {title}
      <View style={styles.camera}>
        <CameraView
          style={StyleSheet.absoluteFill} barcodeScannerSettings={{ barcodeTypes: ['qr'] }}
          onBarcodeScanned={({ data: text }) => {
            if (done.current) {
              return;
            }
            const battery = scannedBattery(text, data.batteries);
            if (battery === null) {
              setWrong(true);
              return;
            }
            done.current = true;
            haptics.good();
            router.dismissTo({ pathname: '/more/programming/batteries', params: { scanned: battery.id } });
          }}
        />
      </View>
      <Txt tone={wrong ? 'warn' : 'muted'} style={{ textAlign: 'center' }} testID="batteryScan.hint">{wrong ? r.batteries.scanWrong : r.batteries.scanHint}</Txt>
    </Screen>
  );
}

const styles = StyleSheet.create({
  camera: { flex: 1, minHeight: 200, borderRadius: radius.l, overflow: 'hidden', marginBottom: space.s, backgroundColor: '#000000' },
});
