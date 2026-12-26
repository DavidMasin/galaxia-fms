// Talks to one field's computer. The token goes only into the Authorization header, and never into a log.
//
// On a phone this is HTTPS, and only with the certificate the field was joined with: passwords and tokens go no other
// way. Plain HTTP is left for asking an address what is there, and for a field without accounts, where there is neither.

import { Platform } from 'react-native';
import { fieldLink, otherCertificateCode } from '@modules/field-link';
import { SameField } from '@/lib/same-field';
import type { StopAnswer, StopKind } from '@/lib/stop';
import { stopTimeoutMs } from '@/lib/stop';
import { t } from '@/strings';
import { parseAnswer } from './lists';

export class FieldError extends Error {
  // status is 0 when nothing answered.
  constructor(readonly status: number, message: string, readonly otherCertificate = false) {
    super(message);
  }
}

interface Answer { status: number; type: string; text: string }

// What the app uses of a websocket, whichever kind it is.
export interface FieldSocket {
  readonly readyState: number;
  onopen: (() => void) | null;
  onmessage: ((event: { data?: unknown }) => void) | null;
  onclose: (() => void) | null;
  send: (text: string) => void;
  close: () => void;
}

interface RequestOptions {
  method?: string;
  body?: unknown;
  form?: Record<string, string>;
  timeoutMs?: number;
  isStop?: boolean;
}

// React Native's websocket takes headers as a third argument, which the browser's does not have.
type SocketConstructor = new (
  url: string, protocols?: string[], options?: { headers: Record<string, string> },
) => WebSocket;

export class FieldClient {
  onSignedOut: () => void = () => undefined;
  // Without one, as while signing in, the client is for one request to an address that was just asked.
  sameField: SameField | null = null;

  // cert is the hash of the field's certificate, or '' to talk to it without one.
  constructor(readonly host: string, readonly token: string | null, readonly cert: string) {}

  get url(): string {
    return `${this.cert === '' ? 'http' : 'https'}://${this.host}`;
  }

  // Only what is no secret goes without encryption. The browser is only used to develop the app.
  private checkSecret(secret: boolean): void {
    if (secret && this.cert === '' && Platform.OS !== 'web') {
      throw new FieldError(0, t.errors.notEncrypted);
    }
  }

  // Sends a request and reads the whole answer; a picture's text is base64.
  private async exchange(
    path: string, method: string, headers: Record<string, string>, body: string | undefined, timeoutMs: number,
  ): Promise<Answer> {
    // Passwords and invitations only ever go to these paths.
    this.checkSecret(this.token !== null || path.startsWith('/api/v1/auth/'));
    if (this.cert !== '' && fieldLink !== null) {
      try {
        return await fieldLink.request(this.host, this.cert, method, path, headers, body ?? null, timeoutMs);
      } catch (error) {
        this.sameField?.unsure();
        const other = (error as { code?: string } | null)?.code === otherCertificateCode;
        throw new FieldError(0, other ? t.errors.otherCertificate : t.errors.noAnswer, other);
      }
    }
    const abort = new AbortController();
    const timer = setTimeout(() => abort.abort(), timeoutMs);
    try {
      const response = await fetch(this.url + path, {
        method, headers, body, signal: abort.signal, credentials: 'omit',
      });
      const type = response.headers.get('Content-Type') ?? '';
      const text = type.startsWith('image/') ? await asBase64(await response.blob()) : await response.text();
      return { status: response.status, type, text };
    } catch {
      this.sameField?.unsure();
      throw new FieldError(0, t.errors.noAnswer);
    } finally {
      clearTimeout(timer);
    }
  }

  // Throws what the field says is wrong.
  private check({ status, text }: Answer): unknown {
    let answer: unknown;
    try {
      answer = text === '' ? undefined : parseAnswer(text);
    } catch {
      answer = undefined;
    }
    if (status < 200 || status > 299) {
      if (status === 401 && this.token !== null) {
        this.onSignedOut();
      }
      throw new FieldError(status, errorText(status, answer));
    }
    return answer;
  }

  private async mayTell(isStop = false): Promise<void> {
    if (isStop && this.cert !== '') {
      return; // Only the field itself has this certificate, so a stop need not wait for another question.
    }
    if (this.token !== null && this.sameField !== null && !(await this.sameField.mayTell(isStop))) {
      throw new FieldError(0, t.errors.otherField);
    }
  }

  private headers(): Record<string, string> {
    return this.token === null ? {} : { Authorization: `Bearer ${this.token}` };
  }

  async request<T = void>(path: string, options: RequestOptions = {}): Promise<T> {
    await this.mayTell(options.isStop);
    const headers: Record<string, string> = { Accept: 'application/json', ...this.headers() };
    let body: string | undefined;
    if (options.form) {
      headers['Content-Type'] = 'application/x-www-form-urlencoded';
      body = Object.entries(options.form)
        .map(([key, value]) => `${encodeURIComponent(key)}=${encodeURIComponent(value)}`).join('&');
    } else if (options.body !== undefined) {
      headers['Content-Type'] = 'application/json';
      body = JSON.stringify(options.body);
    }

    const response = await this.exchange(
      path, options.method ?? (body === undefined ? 'GET' : 'POST'), headers, body, options.timeoutMs ?? 8000,
    );
    const answer = this.check(response);
    if (answer === undefined && response.text !== '') {
      throw new FieldError(response.status, t.errors.notGalaxia);
    }
    return answer as T;
  }

  get<T>(path: string, timeoutMs?: number): Promise<T> {
    return this.request<T>(path, { timeoutMs });
  }

  post<T = void>(path: string, body: unknown = {}): Promise<T> {
    return this.request<T>(path, { method: 'POST', body });
  }

  // A picture as something an Image shows. It is loaded here and not by the Image, so that the field's words about why
  // there is none can be shown, and the picture before stays until the next one is there.
  async picture(path: string): Promise<string> {
    await this.mayTell();
    const response = await this.exchange(path, 'GET', this.headers(), undefined, 8000);
    if (response.status !== 200 || !response.type.startsWith('image/')) {
      this.check(response);
      throw new FieldError(response.status, t.errors.notGalaxia);
    }
    return `data:${response.type};base64,${response.text}`;
  }

  // One of Match Play's commands. onMatch is the match the person was looking at; the field refuses the command if
  // another one is on by now.
  match(command: string, data?: unknown, onMatch?: number): Promise<{ state: string; matchId: number }> {
    return this.post(`/api/v1/match/${command}`, { data, onMatch });
  }

  stop(target: string, kind: StopKind): Promise<StopAnswer> {
    return this.request('/api/v1/stop', { method: 'POST', body: { target, kind }, timeoutMs: stopTimeoutMs, isStop: true });
  }

  socket(path: string): FieldSocket {
    if (Platform.OS === 'web') {
      return new WebSocket(`ws://${this.host}${path}`) as FieldSocket;
    }
    this.checkSecret(this.token !== null);
    if (this.cert !== '' && fieldLink !== null) {
      return new PinnedSocket(this.host, this.cert, path, this.headers());
    }
    const Socket = WebSocket as unknown as SocketConstructor;
    return new Socket(`ws://${this.host}${path}`, undefined, { headers: this.headers() }) as FieldSocket;
  }
}

let lastSocket = 0;

// A websocket to a field with its own certificate. Its events are those of a WebSocket.
class PinnedSocket implements FieldSocket {
  readyState = 0;
  onopen: (() => void) | null = null;
  onmessage: ((event: { data?: unknown }) => void) | null = null;
  onclose: (() => void) | null = null;
  private id = ++lastSocket;
  private listener: { remove: () => void };

  constructor(host: string, cert: string, path: string, headers: Record<string, string>) {
    this.listener = fieldLink!.addListener('socket', (message) => {
      if (message.id !== this.id) {
        return;
      }
      if (message.event === 'open') {
        this.readyState = 1;
        this.onopen?.();
      } else if (message.event === 'message') {
        this.onmessage?.({ data: message.text });
      } else {
        this.end();
      }
    });
    fieldLink!.openSocket(this.id, host, cert, path, headers);
  }

  send(text: string): void {
    fieldLink!.send(this.id, text);
  }

  close(): void {
    if (this.readyState < 2) {
      fieldLink!.closeSocket(this.id);
      this.readyState = 2;
      // As with any websocket, whoever closes it is still in the middle of something when it does.
      setTimeout(() => this.end(), 0);
    }
  }

  private end(): void {
    if (this.readyState !== 3) {
      this.readyState = 3;
      this.listener.remove();
      this.onclose?.();
    }
  }
}

function asBase64(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result).replace(/^[^,]*,/, ''));
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(blob);
  });
}

function errorText(status: number, answer: unknown): string {
  const error = (answer as { error?: unknown } | undefined)?.error;
  if (typeof error === 'string' && error !== '') {
    return error[0].toUpperCase() + error.slice(1) + (/[.!?]$/.test(error) ? '' : '.');
  }
  switch (status) {
    case 401:
      return t.errors.signInAgain;
    case 403:
      return t.errors.notAllowed;
    case 404:
      return t.errors.notThere;
    case 429:
      return t.errors.tooMany;
    case 502:
      return t.errors.fieldAppOff;
    default:
      return t.errors.status(status);
  }
}

export function messageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
