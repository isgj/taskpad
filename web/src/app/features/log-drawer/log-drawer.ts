import { DatePipe } from '@angular/common';
import {
  Component,
  ElementRef,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatCheckboxModule } from '@angular/material/checkbox';
import { MatDividerModule } from '@angular/material/divider';
import { MatIconModule } from '@angular/material/icon';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { MatTooltipModule } from '@angular/material/tooltip';

import { LogEntry, Run } from '../../core/models';
import { ProfileStore } from '../../core/profile-store';
import { RunConnection, RunStream } from '../../core/run-stream';
import { AnsiParser } from './ansi';
import { MAX_DISPLAYED_LOG_LINES, RenderedLogBuffer, RenderedLogEntry } from './log-buffer';

@Component({
  selector: 'app-log-drawer',
  imports: [
    DatePipe,
    MatButtonModule,
    MatCheckboxModule,
    MatDividerModule,
    MatIconModule,
    MatProgressSpinnerModule,
    MatTooltipModule,
  ],
  templateUrl: './log-drawer.html',
  styleUrl: './log-drawer.scss',
})
export class LogDrawer {
  readonly runId = input.required<string>();
  readonly closed = output<void>();

  private readonly stream = inject(RunStream);
  private readonly store = inject(ProfileStore);
  private readonly viewport = viewChild<ElementRef<HTMLDivElement>>('logViewport');
  private readonly ansiParsers: Record<LogEntry['stream'], AnsiParser> = {
    stdout: new AnsiParser(),
    stderr: new AnsiParser(),
  };
  private connection: RunConnection | null = null;
  private readonly logBuffer = new RenderedLogBuffer();
  private replayCursor = '';
  private scrollFrame: number | null = null;

  protected readonly run = signal<Run | null>(null);
  protected readonly entries = signal<RenderedLogEntry[]>([]);
  protected readonly hiddenLineCount = signal(0);
  protected readonly maxDisplayedLines = MAX_DISPLAYED_LOG_LINES;
  protected readonly notices = signal<string[]>([]);
  protected readonly connected = signal(false);
  protected readonly paused = signal(false);
  protected readonly autoscroll = signal(true);
  protected readonly showStderr = signal(true);
  protected readonly visibleEntries = computed(() =>
    this.showStderr()
      ? this.entries()
      : this.entries().filter((entry) => entry.stream !== 'stderr'),
  );
  protected readonly canceling = computed(() => this.store.isRunCanceling(this.runId()));
  protected readonly statusLabel = computed(() => formatStatus(this.run()?.status));

  constructor() {
    effect((onCleanup) => {
      this.runId();
      this.resetLogBuffer();
      this.notices.set([]);
      this.run.set(null);
      this.replayCursor = '';
      this.paused.set(false);
      this.resetAnsiParsers();
      this.openConnection();
      onCleanup(() => {
        this.cancelScheduledScroll();
        this.closeConnection();
      });
    });
    effect((onCleanup) => {
      const viewport = this.viewport()?.nativeElement;
      if (!viewport || typeof ResizeObserver === 'undefined') {
        return;
      }
      const observer = new ResizeObserver(() => this.scrollToBottom());
      observer.observe(viewport);
      onCleanup(() => observer.disconnect());
    });
  }

  protected pause(): void {
    if (this.connection) {
      this.replayCursor = this.connection.lastEventId;
    }
    this.closeConnection();
    this.paused.set(true);
  }

  protected resume(): void {
    this.paused.set(false);
    this.openConnection();
  }

  protected clear(): void {
    this.resetLogBuffer();
    this.notices.set([]);
  }

  protected setAutoscroll(enabled: boolean): void {
    this.autoscroll.set(enabled);
    if (enabled) {
      this.scrollToBottom();
    } else {
      this.cancelScheduledScroll();
    }
  }

  protected setShowStderr(visible: boolean): void {
    this.showStderr.set(visible);
    this.scrollToBottom();
  }

  protected async cancel(): Promise<void> {
    await this.store.cancelRun(this.runId());
  }

  private openConnection(): void {
    this.closeConnection();
    this.connection = this.stream.connect(
      this.runId(),
      {
        snapshot: (run) => this.updateRun(run),
        log: (entry) => {
          const snapshot = this.logBuffer.append({
            ...entry,
            segments: this.ansiParsers[entry.stream].parse(entry.text),
          });
          this.entries.set(snapshot.entries);
          this.hiddenLineCount.set(snapshot.hiddenLineCount);
          this.scrollToBottom();
        },
        status: (run) => this.updateRun(run),
        truncated: (reason) => this.notices.update((notices) => [...notices, reason]),
        connection: (connected) => this.connected.set(connected),
      },
      this.replayCursor,
    );
  }

  private closeConnection(): void {
    if (this.connection) {
      this.replayCursor = this.connection.lastEventId;
      this.connection.close();
      this.connection = null;
    }
    this.connected.set(false);
  }

  private updateRun(run: Run): void {
    this.run.set(run);
    this.store.recordRunStatus(run);
    if (run.status !== 'running') {
      this.closeConnection();
    }
    this.scrollToBottom();
  }

  private scrollToBottom(): void {
    if (!this.autoscroll()) {
      return;
    }
    this.cancelScheduledScroll();
    this.scrollFrame = requestAnimationFrame(() => {
      this.scrollFrame = null;
      const viewport = this.viewport()?.nativeElement;
      if (viewport) {
        viewport.scrollTop = viewport.scrollHeight;
      }
    });
  }

  private cancelScheduledScroll(): void {
    if (this.scrollFrame !== null) {
      cancelAnimationFrame(this.scrollFrame);
      this.scrollFrame = null;
    }
  }

  private resetAnsiParsers(): void {
    this.ansiParsers.stdout.reset();
    this.ansiParsers.stderr.reset();
  }

  private resetLogBuffer(): void {
    const snapshot = this.logBuffer.clear();
    this.entries.set(snapshot.entries);
    this.hiddenLineCount.set(snapshot.hiddenLineCount);
  }
}

function formatStatus(status: Run['status'] | undefined): string {
  if (!status) {
    return 'Connecting';
  }
  return status.replace('_', ' ');
}
