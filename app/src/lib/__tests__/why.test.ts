import { whyNoAnswer } from '../why';

const seen = { host: '10.0.100.5:8080', own: '10.0.100.73', denied: false, vpn: false, older: false };

test('a phone on the field\'s Wi-Fi can only say that nothing answers', () => {
  expect(whyNoAnswer(seen)).toBe('silent');
  expect(whyNoAnswer({ ...seen, own: null })).toBe('silent');
  expect(whyNoAnswer({ ...seen, own: '192.168.1.4', host: 'galaxiafms.local:8080' })).toBe('silent');
});

test('says what is wrong with the phone\'s network', () => {
  expect(whyNoAnswer({ ...seen, own: '' })).toBe('noWifi');
  expect(whyNoAnswer({ ...seen, own: '10.10.3.4' })).toBe('otherNetwork');
  expect(whyNoAnswer({ ...seen, denied: true })).toBe('denied');
  expect(whyNoAnswer({ ...seen, own: '10.10.3.4', vpn: true })).toBe('vpn');
  expect(whyNoAnswer({ ...seen, vpn: true })).toBe('silentWithVpn');
});

test('without Wi-Fi the permission is not what is missing', () => {
  expect(whyNoAnswer({ ...seen, own: '', denied: true })).toBe('noWifi');
});

test('an older Galaxia answers, so the network is well', () => {
  expect(whyNoAnswer({ ...seen, own: '10.10.3.4', denied: true, older: true })).toBe('older');
});
