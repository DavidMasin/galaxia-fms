// How the app knows a field's certificate: its SHA-256, as base64url without padding.

export const isCertificate = (text: string) => /^[A-Za-z0-9_-]{43}$/.test(text);

const digits = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_';

// The start of it as people compare it with what the FMS shows on Setup, Accounts: "1A2B 3C4D 5E6F 7081".
export function checkCode(certificate: string): string {
  let bits = '';
  for (const digit of certificate.slice(0, 11)) {
    bits += digits.indexOf(digit).toString(2).padStart(6, '0');
  }
  return [0, 16, 32, 48]
    .map((start) => parseInt(bits.slice(start, start + 16), 2).toString(16).toUpperCase().padStart(4, '0')).join(' ');
}
