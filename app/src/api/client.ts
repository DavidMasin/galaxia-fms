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
  private guard: SameField | null = null;
  // Breaks off each request with a token that is on its way.
  private underWay = new Set<() => void>();

  constructor(readonly host: string, readonly token: string | null) {}

  get url(): string {
    return `http://${this.host}`;
  }

  get sameField(): SameField | null {
    return this.guard;
  }

  set sameField(guard: SameField | null) {
    this.guard = guard;
    if (guard !== null) {
      guard.onBreak = () => this.underWay.forEach((breakOff) => breakOff());
    }
  }

  private async mayTell(isStop = false): Promise<void> {
    if (this.token !== null && this.guard !== null && !(await this.guard.mayTell(isStop))) {
      throw new FieldError(0, t.errors.otherField);
    }
  }

  // Sends one request and reads its answer. After timeoutMs it fails in any case, also if the phone's network does not
  // let go of the request: a stop has to end in an answer or in NOT STOPPED.
  private async send<T>(
    path: string, init: RequestInit, timeoutMs: number, isStop: boolean, read: (response: Response) => Promise<T>,
  ): Promise<T> {
    const abort = new AbortController();
    let end: () => void = () => undefined;
    const ended = new Promise<never>((_, reject) => {
      end = () => {
        reject(new Error('ended'));
        abort.abort();
      };
    });
    const timer = setTimeout(end, timeoutMs);
    let brokenOff = false;
    const breakOff = () => {
      brokenOff = true;
      end();
    };
    const exchange = async () => {
      await this.mayTell(isStop);
      if (abort.signal.aborted) {
        throw new Error('ended');
      }
      // A stop goes on after a break, as the field may still get it.
      if (!isStop && this.token !== null) {
        this.underWay.add(breakOff);
      }
      return read(await fetch(this.url + path, { ...init, signal: abort.signal, credentials: 'omit' }));
    };
    try {
      return await Promise.race([exchange(), ended]);
    } catch (error) {
      if (error instanceof FieldError) {
        throw error;
      }
      if (!brokenOff) {
        this.underWay.delete(breakOff);
        this.guard?.unsure();
      }
      throw new FieldError(0, t.errors.noAnswer);
    } finally {
      clearTimeout(timer);
      this.underWay.delete(breakOff);
    }
  }

  // Another field that got this address does not know the token either, and its word must not end this sign-in.
  private async refused(): Promise<void> {
    if (this.token !== null && (this.guard === null || await this.guard.confirm().catch(() => false))) {
      this.onSignedOut();
    }
  }

  private headers(): Record<string, string> {
    return this.token === null ? {} : { Authorization: `Bearer ${this.token}` };
  }

  async request<T = void>(path: string, options: RequestOptions = {}): Promise<T> {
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

    const { response, text } = await this.send(
      path, { method: options.method ?? (body === undefined ? 'GET' : 'POST'), headers, body }, options.timeoutMs ?? 8000,
      options.isStop === true, async (response) => ({ response, text: await response.text() }),
    );

    let answer: unknown;
    try {
      answer = text === '' ? undefined : parseAnswer(text);
    } catch {
      answer = undefined;
    }
    if (!response.ok) {
      if (response.status === 401) {
        this.refused();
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
  picture(path: string): Promise<string> {
    return this.send(path, { headers: this.headers() }, 8000, false, async (response) => {
      if (!response.ok) {
        if (response.status === 401) {
          this.refused();
        }
        throw new FieldError(response.status, errorText(response.status, await response.json().catch(() => undefined)));
      }
      return asDataUrl(await response.blob());
    });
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
