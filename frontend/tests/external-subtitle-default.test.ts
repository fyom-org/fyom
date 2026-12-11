import { describe, expect, it } from 'vitest';
import type { ExternalSubtitle } from '@/api/library';
import { pickDefaultExternalSubtitle } from '@/lib/player/externalSubtitle';

function sub(index: number, overrides: Partial<ExternalSubtitle> = {}): ExternalSubtitle {
  return { index, file_name: `Episode.S01E01.${index}.ass`, format: 'ass', ...overrides };
}

describe('pickDefaultExternalSubtitle', () => {
  it('returns undefined when there are no external subtitles', () => {
    expect(pickDefaultExternalSubtitle([], 'zh')).toBeUndefined();
  });

  it('prefers the default-flagged subtitle over a language match', () => {
    const subs = [sub(0, { language: 'zh' }), sub(1, { language: 'en', default: true })];
    expect(pickDefaultExternalSubtitle(subs, 'zh')?.index).toBe(1);
  });

  it('prefers a language match over list order', () => {
    const subs = [sub(0, { language: 'ja' }), sub(1, { language: 'zh' })];
    expect(pickDefaultExternalSubtitle(subs, 'zh')?.index).toBe(1);
  });

  it('matches language primary subtags in both directions', () => {
    expect(
      pickDefaultExternalSubtitle([sub(0, { language: 'ja' }), sub(1, { language: 'zh' })], 'zh-Hans')
        ?.index
    ).toBe(1);
    expect(
      pickDefaultExternalSubtitle([sub(0, { language: 'en-US' }), sub(1, { language: 'ja' })], 'en')
        ?.index
    ).toBe(0);
  });

  it('falls back to the first subtitle when nothing matches', () => {
    const subs = [sub(0, { language: 'ja' }), sub(1, { language: 'zh' })];
    expect(pickDefaultExternalSubtitle(subs, 'fr')?.index).toBe(0);
    expect(pickDefaultExternalSubtitle(subs, '')?.index).toBe(0);
  });

  it('skips subtitles without a language when matching', () => {
    const subs = [sub(0), sub(1, { language: 'zh' })];
    expect(pickDefaultExternalSubtitle(subs, 'zh')?.index).toBe(1);
  });
});
