// Talks to one field's computer. The token goes only into the Authorization header, and never into a log.

import { Platform } from 'react-native';
import { SameField } from '@/lib/same-field';
import type { StopAnswer, StopKind } from '@/lib/stop';
import { stopTimeoutMs } from '@/lib/stop';
import { t } from '@/strings';
import { parseAnswer } from './lists';

export class FieldError extends Error {
  // status is 0 when nothing answered.
  constructor(readonly status: number, message: string) {
    super(message);
  }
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

  constructor(readonly host: string, readonly token: string | null) {}

  get url(): string {
    return `http://${this.host}`;
  }

  private async mayTell(isStop = false): Promise<void> {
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

    const abort = new AbortController();
    const timer = setTimeout(() => abort.abort(), options.timeoutMs ?? 8000);
    let response: Response;
    let text: string;
    try {
      response = await fetch(this.url + path, {
        method: options.method ?? (body === undefined ? 'GET' : 'POST'), headers, body, signal: abort.signal,
        credentials: 'omit',
      });
      text = await response.text();
    } catch {
      this.sameField?.unsure();
      throw new FieldError(0, t.errors.noAnswer);
    } finally {
      clearTimeout(timer);
    }

    let answer: unknown;
    try {
      answer = text === '' ? undefined : parseAnswer(text);
    } catch {
      answer = undefined;
    }
    if (!response.ok) {
      if (response.status === 401 && this.token !== null) {
        this.onSignedOut();
      }
      throw new FieldError(response.status, errorText(response.status, answer));
    }
    if (answer === undefined && text !== '') {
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
    const abort = new AbortController();
    const timer = setTimeout(() => abort.abort(), 8000);
    try {
      const response = await fetch(this.url + path, { headers: this.headers(), signal: abort.signal, credentials: 'omit' });
      if (!response.ok) {
        if (response.status === 401 && this.token !== null) {
          this.onSignedOut();
        }
        throw new FieldError(response.status, errorText(response.status, await response.json().catch(() => undefined)));
      }
      return await asDataUrl(await response.blob());
    } catch (error) {
      if (error instanceof FieldError) {
        throw error;
      }
      this.sameField?.unsure();
      throw new FieldError(0, t.errors.noAnswer);
    } finally {
      clearTimeout(timer);
    }
  }

  // One of Match Play's commands. onMatch is the match the person was looking at; the field refuses the command if
  // another one is on by now.
  match(command: string, data?: unknown, onMatch?: number): Promise<{ state: string; matchId: number }> {
    return this.post(`/api/v1/match/${command}`, { data, onMatch });
  }

  stop(target: string, kind: StopKind): Promise<StopAnswer> {
    return this.request('/api/v1/stop', { method: 'POST', body: { target, kind }, timeoutMs: stopTimeoutMs, isStop: true });
  }

  socket(path: string): WebSocket {
    if (Platform.OS === 'web') {
      return new WebSocket(`ws://${this.host}${path}`);
    }
    const Socket = WebSocket as unknown as SocketConstructor;
    return new Socket(`ws://${this.host}${path}`, undefined, { headers: this.headers() });
  }
}

function asDataUrl(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result));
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
