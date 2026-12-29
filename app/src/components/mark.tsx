import { Image } from 'expo-image';
import { useColorScheme } from 'react-native';

export function Mark({ size }: { size: number }) {
  const dark = useColorScheme() !== 'light';
  return (
    <Image
      source={dark ? require('@assets/icons/mark-on-dark.png') : require('@assets/icons/mark-on-light.png')}
      style={{ width: size, height: size }} accessibilityLabel="Galaxia FMS"
    />
  );
}
