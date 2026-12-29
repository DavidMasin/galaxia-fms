// The client of the demo field. It takes the place of FieldClient and has no way to a network: whatever a screen asks for
// is answered here, on the phone.

import { askDemo, DemoField, demoSaved, Refusal } from '@/lib/demo';
import { sentence } from '@/lib/words';
import { FieldClient, FieldError, type FieldSocket } from './client';

// Long enough that a button shows that it was pressed.
const answerAfterMs = 60;

export class DemoClient extends FieldClient {
  readonly demo = new DemoField();

  constructor() {
    super(demoSaved.host, null, '');
  }

  async request<T = void>(path: string, options: { method?: string; body?: unknown; form?: Record<string, string> } = {}): Promise<T> {
    await new Promise((resolve) => setTimeout(resolve, answerAfterMs));
    const body = options.form ?? options.body;
    try {
      return askDemo(this.demo, options.method ?? (body === undefined ? 'GET' : 'POST'), path, body) as T;
    } catch (error) {
      throw error instanceof Refusal ? new FieldError(error.status, sentence(error.message)) : error;
    }
  }

  async picture(): Promise<string> {
    return `data:image/jpeg;base64,${this.demo.recorded.picture}`;
  }

  socket(path: string): FieldSocket {
    return path.startsWith('/api/v1/app/live') ? new LiveSocket(this.demo) : new PanelSocket(this.demo);
  }
}

class DemoSocket implements FieldSocket {
  readyState = 0;
  onopen: (() => void) | null = null;
  onmessage: ((event: { data?: unknown }) => void) | null = null;
  onclose: (() => void) | null = null;
  protected end: () => void = () => undefined;

  constructor() {
    setTimeout(() => {
      if (this.readyState === 0) {
        this.readyState = 1;
        this.onopen?.();
        this.begin();
      }
    }, 0);
  }

  protected begin(): void {}

  protected say = (type: string, data?: unknown) => {
    if (this.readyState === 1) {
      this.onmessage?.({ data: JSON.stringify({ type, data }) });
    }
  };

  send(_text: string): void {}

  close(): void {
    if (this.readyState < 2) {
      this.readyState = 3;
      this.end();
      setTimeout(() => this.onclose?.(), 0);
    }
  }
}

// Says each thing again only when it has changed, as the FMS does.
class LiveSocket extends DemoSocket {
  private said = new Map<string, string>();

  constructor(private field: DemoField) {
    super();
  }

  protected begin(): void {
    const update = () => {
      for (const [type, data] of Object.entries(this.field.messages())) {
        const text = JSON.stringify(data);
        if (this.said.get(type) !== text) {
          this.said.set(type, text);
          this.say(type, data);
        }
      }
    };
    this.end = this.field.listen(update);
    update();
  }

  send(): void {
    this.say('pong');
  }
}

class PanelSocket extends DemoSocket {
  private receive: (type: string, data: unknown) => void = () => undefined;

  constructor(private field: DemoField) {
    super();
  }

  protected begin(): void {
    const { receive, close } = this.field.panel(this.say);
    this.receive = receive;
    this.end = close;
  }

  send(text: string): void {
    const { type, data } = JSON.parse(text) as { type: string; data: unknown };
    this.receive(type, data);
  }
}
