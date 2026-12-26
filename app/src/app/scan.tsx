import { CameraView, useCameraPermissions } from 'expo-camera';
import { router } from 'expo-router';
import { useRef, useState } from 'react';
import { Linking, StyleSheet, View } from 'react-native';
import { haptics } from '@/components/haptics';
import { Button, Empty, Notice, Screen, Txt } from '@/components/ui';
import { parseFieldLink } from '@/lib/address';
import { t } from '@/strings';
import { radius, space } from '@/theme';

export default function Scan() {
  const [permission, ask] = useCameraPermissions();
  const [wrong, setWrong] = useState(false);
  const done = useRef(false);

  if (permission === null) {
    return <Screen id="scan"><Empty text="" loading /></Screen>;
  }
  if (!permission.granted) {
    return (
      <Screen id="scan">
        <Notice tone="brand" text={t.scan.why} />
        <Button
          title={permission.canAskAgain ? t.scan.allow : t.scan.settings} kind="primary" testID="scan.allow"
          onPress={() => (permission.canAskAgain ? ask() : Linking.openSettings())}
        />
        <Button title={t.scan.type} onPress={() => router.replace('/join')} />
      </Screen>
    );
  }
  return (
    <Screen id="scan" scroll={false}>
      <View style={styles.camera}>
        <CameraView
          style={StyleSheet.absoluteFill} barcodeScannerSettings={{ barcodeTypes: ['qr'] }}
          onBarcodeScanned={({ data }) => {
            if (done.current) {
              return;
            }
            const link = parseFieldLink(data);
            if (link === null) {
              setWrong(true);
              return;
            }
            done.current = true;
            haptics.good();
            router.replace({
              pathname: '/join',
              params: { host: link.host, code: link.code, setup: link.setup, field: link.fieldId, name: link.name, cert: link.cert },
            });
          }}
        />
      </View>
      <Txt tone={wrong ? 'warn' : 'muted'} style={{ textAlign: 'center' }}>{wrong ? t.scan.wrong : t.scan.hint}</Txt>
      <Button title={t.scan.type} onPress={() => router.replace('/join')} />
    </Screen>
  );
}

const styles = StyleSheet.create({
  camera: { flex: 1, minHeight: 200, borderRadius: radius.l, overflow: 'hidden', marginBottom: space.s, backgroundColor: '#000000' },
});
