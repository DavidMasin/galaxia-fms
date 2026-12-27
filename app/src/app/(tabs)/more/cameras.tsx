import { useFocusEffect } from 'expo-router';
import { useCallback, useState } from 'react';
import { Image, StyleSheet, View } from 'react-native';
import { messageOf } from '@/api/client';
import { Empty, Notice, Panel, Screen, Txt } from '@/components/ui';
import { ago, sentence } from '@/lib/words';
import { useClient, useMay, useSession } from '@/store/session';
import { useRequest } from '@/store/use-request';
import { t } from '@/strings';
import { radius, space, useColors } from '@/theme';

interface Camera {
  name: string; label?: string; computer?: string; live: boolean; last_seen: string; width: number; height: number;
  problem?: string; warning?: string; check?: string;
}
interface CamerasView {
  receivers: { address: string; computer?: string; cameras: Camera[] | null }[];
  total: number;
  live: number;
  recording: boolean;
  problems: string[] | null;
}

const pictureEveryMs = 1000; // A camera program keeps one picture a second.

export default function Cameras() {
  const { open } = useSession();
  // The field gives pictures of people only to its crew, and only to somebody who is signed in.
  const mayLook = useMay('field_mode') && !open;
  const { data, error, loading, reload } = useRequest<CamerasView>((client) => client.get('/api/v1/cameras'), 'cameras', 3000);
  const cameras = (data?.receivers ?? []).flatMap(
    (receiver) => (receiver.cameras ?? []).map((camera) => ({ ...camera, address: receiver.address })),
  );
  return (
    <Screen id="cameras" onRefresh={reload}>
      {data !== undefined && error !== null && <Notice text={error} />}
      {(data?.problems ?? []).map((problem) => <Notice key={problem} tone="warn" text={sentence(problem)} />)}
      {data?.recording && <Notice tone="good" text={t.cameras.isRecording} />}
      {cameras.length === 0 && (
        <Empty text={t.cameras.empty} loading={loading && data === undefined} error={data ? null : error} onRetry={reload} />
      )}
      {cameras.map((camera) => (
        <Panel key={`${camera.address}/${camera.name}`} testID={`camera.${camera.name}`}>
          <View style={styles.head}>
            <Txt variant="heading" style={{ flex: 1 }}>{camera.label || camera.name}</Txt>
            <Txt variant="small" tone={camera.live ? 'good' : 'bad'}>
              {camera.live ? t.cameras.isLive : t.cameras.off(ago(camera.last_seen))}
            </Txt>
          </View>
          {mayLook && camera.live && <Picture camera={camera} address={camera.address} />}
          <Txt variant="small" tone="muted">{camera.problem || camera.warning || camera.check || camera.computer}</Txt>
        </Panel>
      ))}
      {cameras.length > 0 && <Txt variant="tiny" tone="muted">{mayLook ? t.cameras.pictures : t.cameras.crewOnly}</Txt>}
    </Screen>
  );
}

function Picture({ camera, address }: { camera: Camera; address: string }) {
  const client = useClient();
  const colors = useColors();
  const [picture, setPicture] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const path = `/api/v1/cameras/${encodeURIComponent(address)}/${encodeURIComponent(camera.name)}/picture`;
  useFocusEffect(useCallback(() => {
    let here = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const next = async () => {
      try {
        const data = await client.picture(path);
        if (here) {
          setPicture(data);
          setError(null);
        }
      } catch (failure) {
        if (here) {
          // An old picture would be taken for what is there now.
          setPicture(null);
          setError(messageOf(failure));
        }
      }
      if (here) {
        timer = setTimeout(next, pictureEveryMs);
      }
    };
    next();
    return () => {
      here = false;
      clearTimeout(timer);
    };
  }, [client, path]));
  const shape = camera.width > 0 && camera.height > 0 ? camera.width / camera.height : 16 / 9;
  return (
    <View style={[styles.picture, { aspectRatio: shape, backgroundColor: colors.bg2 }]}>
      {picture !== null
        ? (
          <Image
            testID={`camera.${camera.name}.picture`} source={{ uri: picture }} style={StyleSheet.absoluteFill} fadeDuration={0}
            resizeMode="contain" accessibilityLabel={t.cameras.pictureOf(camera.label || camera.name)}
          />
        )
        : <Txt variant="small" tone="muted" style={{ textAlign: 'center' }}>{error ?? t.cameras.loading}</Txt>}
    </View>
  );
}

const styles = StyleSheet.create({
  head: { flexDirection: 'row', alignItems: 'center', gap: space.m },
  picture: { borderRadius: radius.s, overflow: 'hidden', alignItems: 'center', justifyContent: 'center', padding: space.l },
});
