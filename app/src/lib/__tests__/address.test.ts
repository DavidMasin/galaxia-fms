import { normalizeCode, parseAddress, parseFieldLink } from '@/lib/address';
import { checkCode } from '@/lib/certificate';

test('an address gets the usual port and loses what does not belong to it', () => {
  expect(parseAddress('10.0.100.5')).toBe('10.0.100.5:8080');
  expect(parseAddress(' http://GalaxiaFMS.local:8090/match_play ')).toBe('galaxiafms.local:8090');
  expect(parseAddress('127.0.0.1:8080')).toBe('127.0.0.1:8080');
  expect(parseAddress('localhost')).toBe('localhost:8080');
});

test.each(['', '10.0.100.500', '10.0.100', '10.0.100.5:99999', 'my field', 'user@host', 'a..b'])(
  '%p is no address', (text) => {
    expect(parseAddress(text)).toBeNull();
  },
);

test('the code of a field is read whole, with or without an invitation', () => {
  expect(parseFieldLink('galaxia://join?host=10.0.100.5:8080&code=k7qm-4txb&field=ab12&name=School%20field')).toEqual(
    { host: '10.0.100.5:8080', cert: '', code: 'K7QM4TXB', setup: '', fieldId: 'ab12', name: 'School field' },
  );
  expect(parseFieldLink('galaxia://join?host=10.0.100.5')?.code).toBe('');
  expect(parseFieldLink('galaxia://join?host=10.0.100.5&setup=k7qm-4txb')?.setup).toBe('K7QM4TXB');
  expect(parseFieldLink('http://10.0.100.5:8080')?.host).toBe('10.0.100.5:8080');
});

test('a code says which certificate to expect, whole or not at all', () => {
  const cert = 'D-3Li_6Wkx1zYHZ4DDCBjc3MDNsCqfAbF04ySfryVGs';
  expect(parseFieldLink(`galaxia://join?cert=${cert}&host=10.0.100.5`)?.cert).toBe(cert);
  expect(parseFieldLink(`galaxia://join?cert=${cert.slice(1)}&host=10.0.100.5`)).toBeNull();
});

test('the check code is what the FMS shows', () => {
  expect(checkCode('D-3Li_6Wkx1zYHZ4DDCBjc3MDNsCqfAbF04ySfryVGs')).toBe('0FED CB8B FE96 931D');
});

test('other codes are refused', () => {
  expect(parseFieldLink('WIFI:S:home;T:WPA;P:secret;;')).toBeNull();
  expect(parseFieldLink('galaxia://join?code=K7QM4TXB')).toBeNull();
  expect(parseFieldLink('galaxia://join?host=%E0%A4%A')).toBeNull();
});

test('a typed code may have dashes and small letters', () => {
  expect(normalizeCode(' k7qm-4txb ')).toBe('K7QM4TXB');
});
