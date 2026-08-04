import { LogEntry } from '../../core/models';
import { AnsiSegment } from './ansi';

export const MAX_DISPLAYED_LOG_LINES = 2000;

export interface RenderedLogEntry extends LogEntry {
  segments: AnsiSegment[];
}

export interface LogBufferSnapshot {
  entries: RenderedLogEntry[];
  hiddenLineCount: number;
}

export class RenderedLogBuffer {
  private entries: RenderedLogEntry[] = [];
  private retainedLineBreaks = 0;
  private hiddenLineCount = 0;

  constructor(private readonly maxLines = MAX_DISPLAYED_LOG_LINES) {
    if (maxLines < 1) {
      throw new Error('Log line limit must be at least 1');
    }
  }

  append(entry: RenderedLogEntry): LogBufferSnapshot {
    this.entries = [...this.entries, entry];
    this.retainedLineBreaks += countLineBreaks(entry.text);
    if (this.retainedLineBreaks > this.maxLines) {
      const overflow = this.retainedLineBreaks - this.maxLines;
      this.entries = trimLeadingLines(this.entries, overflow);
      this.retainedLineBreaks = this.maxLines;
      this.hiddenLineCount += overflow;
    }
    return this.snapshot();
  }

  clear(): LogBufferSnapshot {
    this.entries = [];
    this.retainedLineBreaks = 0;
    this.hiddenLineCount = 0;
    return this.snapshot();
  }

  private snapshot(): LogBufferSnapshot {
    return { entries: this.entries, hiddenLineCount: this.hiddenLineCount };
  }
}

function trimLeadingLines(entries: RenderedLogEntry[], lineCount: number): RenderedLogEntry[] {
  let remaining = lineCount;
  for (let entryIndex = 0; entryIndex < entries.length; entryIndex++) {
    const entry = entries[entryIndex];
    const entryLineBreaks = countLineBreaks(entry.text);
    if (entryLineBreaks < remaining) {
      remaining -= entryLineBreaks;
      continue;
    }

    const segments = trimSegments(entry.segments, remaining);
    const remainingEntries = entries.slice(entryIndex + 1);
    if (segments.length === 0) {
      return remainingEntries;
    }
    return [
      { ...entry, text: segments.map((segment) => segment.text).join(''), segments },
      ...remainingEntries,
    ];
  }
  return [];
}

function trimSegments(segments: AnsiSegment[], lineCount: number): AnsiSegment[] {
  let remaining = lineCount;
  for (let segmentIndex = 0; segmentIndex < segments.length; segmentIndex++) {
    const segment = segments[segmentIndex];
    const offset = offsetAfterLineBreaks(segment.text, remaining);
    const consumed = countLineBreaks(segment.text.slice(0, offset));
    remaining -= consumed;
    if (remaining > 0) {
      continue;
    }

    const text = segment.text.slice(offset);
    const remainingSegments = segments.slice(segmentIndex + 1);
    return text ? [{ ...segment, text }, ...remainingSegments] : remainingSegments;
  }
  return [];
}

function offsetAfterLineBreaks(text: string, lineCount: number): number {
  if (lineCount === 0) {
    return 0;
  }
  let offset = 0;
  let found = 0;
  while (offset < text.length) {
    const character = text[offset++];
    if (character !== '\n' && character !== '\r') {
      continue;
    }
    if (character === '\r' && text[offset] === '\n') {
      offset++;
    }
    found++;
    if (found === lineCount) {
      return offset;
    }
  }
  return text.length;
}

function countLineBreaks(text: string): number {
  let count = 0;
  for (let index = 0; index < text.length; index++) {
    switch (text[index]) {
      case '\r':
        count++;
        if (text[index + 1] === '\n') {
          index++;
        }
        break;
      case '\n':
        count++;
        break;
    }
  }
  return count;
}
