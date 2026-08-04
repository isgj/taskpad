import { AnsiParser, AnsiSegment } from './ansi';

describe('AnsiParser', () => {
  it('parses standard styles and resets them', () => {
    const parser = new AnsiParser();

    expect(parser.parse('\u001b[1;31merror\u001b[0m plain')).toEqual([
      segment('error', { foreground: 'var(--ansi-red)', bold: true }),
      segment(' plain'),
    ]);
  });

  it('supports indexed and true-color foregrounds and backgrounds', () => {
    const parser = new AnsiParser();

    expect(
      parser.parse('\u001b[38;5;22;48;5;196mindexed\u001b[0m\u001b[38;2;12;34;56mtrue\u001b[0m'),
    ).toEqual([
      segment('indexed', { foreground: 'rgb(0 95 0)', background: 'rgb(255 0 0)' }),
      segment('true', { foreground: 'rgb(12 34 56)' }),
    ]);
  });

  it('preserves active styles across streamed chunks', () => {
    const parser = new AnsiParser();

    expect(parser.parse('\u001b[31mfirst')).toEqual([
      segment('first', { foreground: 'var(--ansi-red)' }),
    ]);
    expect(parser.parse(' second\u001b[0m plain')).toEqual([
      segment(' second', { foreground: 'var(--ansi-red)' }),
      segment(' plain'),
    ]);
  });

  it('buffers control sequences split across streamed chunks', () => {
    const parser = new AnsiParser();

    expect(parser.parse('\u001b[38;2;12;')).toEqual([]);
    expect(parser.parse('34;56mtrue color')).toEqual([
      segment('true color', { foreground: 'rgb(12 34 56)' }),
    ]);
  });

  it('removes terminal metadata without losing following content', () => {
    const parser = new AnsiParser();

    expect(
      parser
        .parse('before\u001b]8;;https://example.com\u001b\\link\u001b]8;;\u001b\\ after')
        .map((current) => current.text),
    ).toEqual(['beforelink after']);
  });

  it('clears active styles and pending input when reset', () => {
    const parser = new AnsiParser();

    parser.parse('\u001b[31mred\u001b[');
    parser.reset();

    expect(parser.parse('plain')).toEqual([segment('plain')]);
  });
});

function segment(text: string, overrides: Partial<Omit<AnsiSegment, 'text'>> = {}): AnsiSegment {
  return {
    text,
    foreground: null,
    background: null,
    bold: false,
    dim: false,
    italic: false,
    hidden: false,
    textDecoration: null,
    ...overrides,
  };
}
