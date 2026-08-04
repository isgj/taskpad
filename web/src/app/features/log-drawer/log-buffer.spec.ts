import { AnsiSegment } from './ansi';
import { RenderedLogBuffer } from './log-buffer';

describe('RenderedLogBuffer', () => {
  it('keeps only the newest lines across streamed entries', () => {
    const buffer = new RenderedLogBuffer(3);

    buffer.append(entry('one\ntwo\n'));
    const snapshot = buffer.append(entry('three\nfour\n'));

    expect(snapshot.entries.map((current) => current.text).join('')).toBe('two\nthree\nfour\n');
    expect(snapshot.hiddenLineCount).toBe(1);
  });

  it('trims within styled segments without losing their classes', () => {
    const buffer = new RenderedLogBuffer(2);

    const snapshot = buffer.append({
      stream: 'stdout',
      text: 'red one\nred two\nplain three\n',
      segments: [segment('red one\nred two\n', 'var(--ansi-red)'), segment('plain three\n')],
    });

    expect(snapshot.entries[0].segments).toEqual([
      segment('red two\n', 'var(--ansi-red)'),
      segment('plain three\n'),
    ]);
  });

  it('resets the entries and hidden line count when cleared', () => {
    const buffer = new RenderedLogBuffer(1);
    buffer.append(entry('one\ntwo\n'));

    expect(buffer.clear()).toEqual({ entries: [], hiddenLineCount: 0 });
  });

  it('limits carriage-return progress output as logical lines', () => {
    const buffer = new RenderedLogBuffer(2);

    const snapshot = buffer.append(entry('10%\r20%\r30%\r'));

    expect(snapshot.entries[0].text).toBe('20%\r30%\r');
    expect(snapshot.hiddenLineCount).toBe(1);
  });
});

function entry(text: string) {
  return {
    stream: 'stdout' as const,
    text,
    segments: [segment(text)],
  };
}

function segment(text: string, foreground: string | null = null): AnsiSegment {
  return {
    text,
    foreground,
    background: null,
    bold: false,
    dim: false,
    italic: false,
    hidden: false,
    textDecoration: null,
  };
}
