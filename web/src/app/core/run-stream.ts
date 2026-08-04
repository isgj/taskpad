import { Service } from '@angular/core';

import { LogEntry, Run } from './models';

export interface RunStreamHandlers {
  snapshot(run: Run): void;
  log(entry: LogEntry): void;
  status(run: Run): void;
  truncated(reason: string): void;
  connection(connected: boolean): void;
}

export interface RunConnection {
  close(): void;
  readonly lastEventId: string;
}

@Service()
export class RunStream {
  connect(runId: string, handlers: RunStreamHandlers, afterId = ''): RunConnection {
    const query = afterId ? `?lastEventId=${encodeURIComponent(afterId)}` : '';
    const source = new EventSource(`/api/v1/runs/${encodeURIComponent(runId)}/events${query}`);
    let lastEventId = afterId;

    const listen = <T>(eventType: string, callback: (value: T) => void): void => {
      source.addEventListener(eventType, (event: Event) => {
        const message = event as MessageEvent<string>;
        if (message.lastEventId) {
          lastEventId = message.lastEventId;
        }
        try {
          callback(JSON.parse(message.data) as T);
        } catch {
          handlers.connection(false);
        }
      });
    };

    listen<Run>('snapshot', handlers.snapshot);
    listen<LogEntry>('log', handlers.log);
    listen<Run>('status', handlers.status);
    listen<{ reason?: string }>('truncated', (event) =>
      handlers.truncated(event.reason ?? 'Some retained output is no longer available'),
    );
    source.onopen = () => handlers.connection(true);
    source.onerror = () => handlers.connection(false);

    return {
      close: () => source.close(),
      get lastEventId(): string {
        return lastEventId;
      },
    };
  }
}
