import { describe, expect, it } from 'vitest';
import type { ExternalSubtitle } from '@/api/library';
import {
  isPlayableEmbeddedSubtitle,
  pickDefaultEmbeddedSubtitle,
  pickDefaultExternalSubtitle,
} from '@/lib/player/externalSubtitle';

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
      pickDefaultExternalSubtitle(
        [sub(0, { language: 'ja' }), sub(1, { language: 'zh' })],
        'zh-Hans'
      )?.index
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

  it('prefers the user subtitle language over the default flag and locale', () => {
    const subs = [
      sub(0, { language: 'zh' }),
      sub(1, { language: 'ja', default: true }),
      sub(2, { language: 'en' }),
    ];
    expect(pickDefaultExternalSubtitle(subs, 'zh', ['en'])?.index).toBe(2);
  });

  it('tries user subtitle languages in order', () => {
    const subs = [sub(0, { language: 'zh' }), sub(1, { language: 'en' })];
    expect(pickDefaultExternalSubtitle(subs, 'zh', ['fr', 'en'])?.index).toBe(1);
  });

  it('falls back to the default flag when no user language matches', () => {
    const subs = [sub(0, { language: 'zh' }), sub(1, { language: 'ja', default: true })];
    expect(pickDefaultExternalSubtitle(subs, 'zh', ['fr'])?.index).toBe(1);
  });

  it('normalizes ISO 639-2 codes when matching user languages', () => {
    const subs = [sub(0, { language: 'eng' }), sub(1, { language: 'ja' })];
    expect(pickDefaultExternalSubtitle(subs, 'ja', ['en'])?.index).toBe(0);
    expect(pickDefaultExternalSubtitle(subs, 'ja', ['eng'])?.index).toBe(0);
  });
});

describe('pickDefaultEmbeddedSubtitle', () => {
  const track = (id: number, language?: string, isDefault = false) => ({
    id,
    language,
    default: isDefault,
  });

  it('returns undefined when there are no embedded tracks', () => {
    expect(pickDefaultEmbeddedSubtitle([], { locale: 'zh' })).toBeUndefined();
  });

  it('prefers the user subtitle language over the default flag', () => {
    const tracks = [track(1, 'en', true), track(2, 'ja'), track(3, 'zh')];
    expect(
      pickDefaultEmbeddedSubtitle(tracks, { preferredSubtitleLangs: ['zh'], locale: 'en' })?.id
    ).toBe(3);
  });

  it('prefers the default flag over the locale', () => {
    const tracks = [track(1, 'en'), track(2, 'ja', true), track(3, 'zh')];
    expect(pickDefaultEmbeddedSubtitle(tracks, { locale: 'zh' })?.id).toBe(2);
  });

  it('prefers the locale over list order, then falls back to the first track', () => {
    const tracks = [track(1, 'en'), track(3, 'zh-CN')];
    expect(pickDefaultEmbeddedSubtitle(tracks, { locale: 'zh' })?.id).toBe(3);
    expect(pickDefaultEmbeddedSubtitle(tracks, { locale: 'fr' })?.id).toBe(1);
  });
});

describe('isPlayableEmbeddedSubtitle', () => {
  it('lists tracks liberika marks playable, including SubRip, WebVTT and PGS', () => {
    expect(
      isPlayableEmbeddedSubtitle({
        type: 'subtitle',
        codec: 'subrip',
        subtitleSupported: true,
      })
    ).toBe(true);
    expect(
      isPlayableEmbeddedSubtitle({
        type: 'subtitle',
        codec: 'webvtt',
        subtitleSupported: true,
      })
    ).toBe(true);
    expect(
      isPlayableEmbeddedSubtitle({
        type: 'subtitle',
        codec: 'hdmv_pgs_subtitle',
        subtitleSupported: true,
      })
    ).toBe(true);
  });

  it('hides a track liberika cannot render even when the codec looks familiar', () => {
    expect(
      isPlayableEmbeddedSubtitle({
        type: 'subtitle',
        codec: 'ass',
        subtitleSupported: false,
      })
    ).toBe(false);
  });

  it('falls back to codec names when subtitleSupported is missing', () => {
    expect(isPlayableEmbeddedSubtitle({ type: 'subtitle', codec: 'ASS' })).toBe(true);
    expect(isPlayableEmbeddedSubtitle({ type: 'subtitle', codec: 'srt' })).toBe(true);
    expect(isPlayableEmbeddedSubtitle({ type: 'subtitle', codec: 'webvtt' })).toBe(true);
    expect(isPlayableEmbeddedSubtitle({ type: 'subtitle', codec: 'pgssub' })).toBe(true);
    expect(isPlayableEmbeddedSubtitle({ type: 'subtitle', codec: 'dvd_subtitle' })).toBe(false);
    expect(isPlayableEmbeddedSubtitle({ type: 'audio', codec: 'aac', subtitleSupported: true })).toBe(
      false
    );
  });
});
