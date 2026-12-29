// HTTPS and websockets to a field that proves itself with its own certificate; the native half is in ios/. React
// Native's own fetch and WebSocket only accept certificates of the well-known authorities.

import { type NativeModule, requireOptionalNativeModule } from 'expo';

export interface SocketMessage { id: number; event: 'open' | 'message' | 'close'; text?: string }

declare class FieldLinkModule extends NativeModule<{ socket: (message: SocketMessage) => void }> {
  // The hash of the certificate a computer shows. Nothing is sent to it.
  askCertificate(host: string, timeoutMs: number): Promise<string>;
  // Looks for computers that announce this service: the address of each, and whether iOS forbids the app to look.
  look(service: string, timeoutMs: number): Promise<{ fields: string[]; denied: boolean }>;
  // The phone's own address on its Wi-Fi, or '' when it is on none.
  ownAddress(): string;
  hasVpn(): boolean;
  // text is base64 for a picture.
  request(
    host: string, certificate: string, method: string, path: string, headers: Record<string, string>,
    body: string | null, timeoutMs: number,
  ): Promise<{ status: number; type: string; text: string }>;
  openSocket(id: number, host: string, certificate: string, path: string, headers: Record<string, string>): void;
  send(id: number, text: string): void;
  closeSocket(id: number): void;
  trustInPages(host: string, certificate: string): Promise<void>;
}

// Null in a browser, which is only used to develop the app.
export const fieldLink = requireOptionalNativeModule<FieldLinkModule>('FieldLink');

// A request was refused because another certificate was shown than the field's.
export const otherCertificateCode = 'ERR_OTHER_CERTIFICATE';
