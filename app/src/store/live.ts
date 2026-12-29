// Everything about the match, as the field's computer sends it over one websocket, and whether it still does.

import { AppState } from 'react-native';
import type { FieldClient, FieldSocket } from '@/api/client';
import { parseAnswer } from '@/api/lists';
import type { LiveMessages } from '@/api/types';

export type LiveKey = keyof LiveMessages;

// Without a word from the field for this long, the app says so.
const silentAfterMs = 2000;
const pingEveryMs = 700;
// Short: the first thing somebody does whose Wi-Fi is back is look at this app.
const longestWaitMs = 2000;
// How often something is asked so that a connection for requests stays open too. A stop then does not have to wait for a
// new one, which can take seconds with HTTPS on a bad Wi-Fi. iOS closes one that is idle for a while.
const keepWarmEveryMs = 15000;

export class LiveField {
  private data: Partial<LiveMessages> = {};
  private listeners = new Set<() => void>();
  private socket: FieldSocket | null = null;
  private lastHeard = 0;
  private openedAt = 0;
  private wait = 300;
  private warmedAt = 0;
  private reconnect: ReturnType<typeof setTimeout> | null = null;
  private pulse: ReturnType<typeof setInterval> | null = null;
  private appState: { remove: () => void } | null = null;
  private running = false;
  online = false;
  // Whether anything has arrived since the app was opened: until then there is nothing old to show.
  everOnline = false;

  constructor(private client: FieldClient) {}

  start(): void {
    this.running = true;
    this.appState = AppState.addEventListener('change', (state) => {
      if (state === 'active') {
        this.wait = 300;
        this.connect();
      } else if (state === 'background') {
        this.close();
      }
    });
    this.pulse = setInterval(() => this.beat(), pingEveryMs);
    this.connect();
  }

  stop(): void {
    this.running = false;
    this.appState?.remove();
    if (this.pulse !== null) {
      clearInterval(this.pulse);
    }
    this.close();
    this.listeners.clear();
  }

  subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  };

  get<K extends LiveKey>(key: K): LiveMessages[K] | undefined {
    return this.data[key];
  }

  private beat(): void {
    if (this.socket?.readyState === 1) {
      this.socket.send('{"type":"ping"}');
    }
    // Only a word from the field makes it online. A socket that is still being opened says nothing about that.
    if (Date.now() - this.lastHeard >= silentAfterMs) {
      this.setOnline(false);
    }
    if (this.online && this.socket !== null && Date.now() - this.warmedAt >= keepWarmEveryMs) {
      this.warmedAt = Date.now();
      this.client.get('/api/v1/field').catch(() => undefined);
    }
    // A phone that changed networks keeps a dead socket open for minutes.
    if (this.socket !== null && Date.now() - Math.max(this.lastHeard, this.openedAt) > 3 * silentAfterMs) {
      this.close();
      this.later();
    }
  }

  private setOnline(online: boolean): void {
    if (online !== this.online) {
      if (!online) {
        this.client.sameField?.unsure();
      }
      this.online = online;
      this.everOnline ||= online;
      this.notify();
    }
  }

  private notify(): void {
    this.listeners.forEach((listener) => listener());
  }

  private close(): void {
    if (this.reconnect !== null) {
      clearTimeout(this.reconnect);
      this.reconnect = null;
    }
    const socket = this.socket;
    this.socket = null;
    socket?.close();
  }

  private later(): void {
    if (!this.running || this.reconnect !== null) {
      return;
    }
    this.reconnect = setTimeout(() => {
      this.reconnect = null;
      this.connect();
    }, this.wait);
    this.wait = Math.min(longestWaitMs, this.wait * 2);
  }

  private async connect(): Promise<void> {
    if (!this.running || AppState.currentState === 'background') {
      return;
    }
    this.close();
    // Before each connection, so that a token never goes to another field that got this address.
    const allowed = await (this.client.sameField?.confirm() ?? Promise.resolve(true)).catch(() => false);
    if (!this.running || this.socket !== null) {
      return;
    }
    if (!allowed) {
      this.later();
      return;
    }
    const socket = this.client.socket('/api/v1/app/live');
    this.socket = socket;
    this.openedAt = Date.now();
    socket.onmessage = (event) => {
      if (this.socket !== socket) {
        return;
      }
      this.lastHeard = Date.now();
      this.client.sameField?.heard();
      this.wait = 300;
      this.receive(event.data);
    };
    socket.onclose = () => {
      if (this.socket === socket) {
        this.socket = null;
        this.client.sameField?.unsure();
        this.later();
      }
    };
  }

  private receive(text: unknown): void {
    let message: { type: string; data: unknown };
    try {
      message = parseAnswer(String(text)) as { type: string; data: unknown };
    } catch {
      return;
    }
    this.setOnline(true);
    if (message.type === 'ping' || message.type === 'pong') {
      return;
    }
    // With no fault the list is null, which is an answer, unlike having heard nothing yet.
    const data = message.type === 'deviceFaults' ? (message.data ?? []) : message.data;
    this.data = { ...this.data, [message.type]: data };
    this.notify();
  }
}
