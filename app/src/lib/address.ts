// Where a field is: the address a person types, and the code a field shows for the phone's camera.

import { isCertificate } from './certificate';

export const usualAddress = '10.0.100.5:8080';
const usualPort = '8080';

export interface FieldLink {
  host: string;
  code: string;
  // The code of the field's computer that lets the first account be made.
  setup: string;
  fieldId: string;
  name: string;
  // What the field proves itself with, or '' from a Galaxia that does not say.
  cert: string;
}

// Turns what a person typed into host:port, or returns null if it cannot be an address.
export function parseAddress(text: string): string | null {
  const bare = text.trim().replace(/^https?:\/\//i, '').replace(/[/?#].*$/, '').toLowerCase();
  const match = /^([a-z0-9](?:[a-z0-9.-]*[a-z0-9])?)(?::(\d{1,5}))?$/.exec(bare);
  if (match === null) {
    return null;
  }
  const [, host, port = usualPort] = match;
  if (host.includes('..') || Number(port) < 1 || Number(port) > 65535) {
    return null;
  }
  // Four numbers must be an IP address; a slip such as 10.0.100.500 would only time out.
  if (/^[\d.]+$/.test(host)) {
    const parts = host.split('.');
    if (parts.length !== 4 || parts.some((part) => part === '' || Number(part) > 255)) {
      return null;
    }
  }
  return `${host}:${port}`;
}

// Reads the code of a field, galaxia://join?host=…&code=…&field=…&name=…, or a plain web address.
export function parseFieldLink(text: string): FieldLink | null {
  const link = /^galaxia:\/\/\/?join\/?\?(.*)$/i.exec(text.trim());
  if (link === null) {
    const host = /^https?:\/\//i.test(text.trim()) ? parseAddress(text) : null;
    return host === null ? null : { host, code: '', setup: '', fieldId: '', name: '', cert: '' };
  }
  const values = new Map<string, string>();
  for (const pair of link[1].split('&')) {
    const [key, value = ''] = pair.split('=');
    try {
      values.set(key, decodeURIComponent(value.replace(/\+/g, ' ')));
    } catch {
      return null;
    }
  }
  const host = parseAddress(values.get('host') ?? '');
  const cert = values.get('cert') ?? '';
  // Half a certificate is not taken for none, which would be believed without it.
  if (host === null || (cert !== '' && !isCertificate(cert))) {
    return null;
  }
  return {
    host,
    cert,
    code: normalizeCode(values.get('code') ?? ''),
    setup: normalizeCode(values.get('setup') ?? ''),
    fieldId: values.get('field') ?? '',
    name: (values.get('name') ?? '').slice(0, 60),
  };
}

export function normalizeCode(code: string): string {
  return code.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 8);
}
