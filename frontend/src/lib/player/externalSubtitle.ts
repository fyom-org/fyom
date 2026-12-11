import type { ExternalSubtitle } from '@/api/library';

/**
 * Pick the external subtitle to load by default when playback opens.
 *
 * External sidecars always outrank embedded tracks (liberika preselects
 * the first embedded ASS track on open, and the caller applies this pick
 * over it), so only external subtitles are considered here. Priority:
 *
 * 1. a subtitle flagged `default` in its file name;
 * 2. the first subtitle whose language primary subtag matches the
 *    preferred (UI) language primary subtag;
 * 3. the first subtitle in list order.
 */
export function pickDefaultExternalSubtitle(
  subs: ExternalSubtitle[],
  preferredLanguage: string
): ExternalSubtitle | undefined {
  if (subs.length === 0) return undefined;

  const flagged = subs.find((sub) => sub.default);
  if (flagged) return flagged;

  const preferred = primarySubtag(preferredLanguage);
  if (preferred) {
    const matched = subs.find((sub) => primarySubtag(sub.language ?? '') === preferred);
    if (matched) return matched;
  }

  return subs[0];
}

function primarySubtag(tag: string): string {
  return tag.trim().toLowerCase().split(/[-_]/)[0] ?? '';
}
