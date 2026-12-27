// Why nothing answers at a field's address, from what the phone can see for itself.

export type Why = 'older' | 'noWifi' | 'denied' | 'vpn' | 'otherNetwork' | 'silent' | 'silentWithVpn';

export interface Seen {
  host: string;
  // The phone's own address on its Wi-Fi: '' on none, null when it cannot be told.
  own: string | null;
  // iOS says that the app may not use the local network.
  denied: boolean;
  vpn: boolean;
  // Something answers there, but without HTTPS.
  older: boolean;
}

export function whyNoAnswer({ host, own, denied, vpn, older }: Seen): Why {
  if (older) {
    return 'older';
  }
  if (own === '') {
    return 'noWifi';
  }
  if (denied) {
    return 'denied';
  }
  const near = own === null || sameNetwork(own, host);
  if (vpn) {
    // It may take what is meant for the field. On the field's own network that is only the less likely reason.
    return near ? 'silentWithVpn' : 'vpn';
  }
  return near ? 'silent' : 'otherNetwork';
}

const ipAddress = /^(\d+\.\d+\.\d+)\.\d+(:\d+)?$/;

// A field's network is a /24. A name says nothing about where it is, so it counts as the same.
function sameNetwork(own: string, host: string): boolean {
  const [ownStart, hostStart] = [own, host].map((address) => ipAddress.exec(address)?.[1]);
  return ownStart === undefined || hostStart === undefined || ownStart === hostStart || hostStart.startsWith('127.');
}
