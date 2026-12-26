import qrcode from 'qrcode-generator';
import { useMemo } from 'react';
import { View } from 'react-native';
import Svg, { Path } from 'react-native-svg';

const margin = 4; // Cameras need four modules of white around the code.

export function QrCode({ text, size }: { text: string; size: number }) {
  const { path, side } = useMemo(() => {
    const code = qrcode(0, 'M');
    code.addData(text);
    code.make();
    const modules = code.getModuleCount();
    let drawn = '';
    for (let row = 0; row < modules; row++) {
      for (let column = 0; column < modules; column++) {
        if (code.isDark(row, column)) {
          drawn += `M${column + margin} ${row + margin}h1v1h-1z`;
        }
      }
    }
    return { path: drawn, side: modules + 2 * margin };
  }, [text]);
  return (
    <View accessible accessibilityRole="image" accessibilityLabel="QR code" style={{ backgroundColor: '#ffffff', borderRadius: 8, overflow: 'hidden' }}>
      <Svg width={size} height={size} viewBox={`0 0 ${side} ${side}`}>
        <Path d={path} fill="#000000" />
      </Svg>
    </View>
  );
}
