/**
 * findAdjacentEpisodes: prev/next resolution for the episode page.
 * Covers middle/first/last positions, cross-season adjacency, unsorted
 * input, missing numbers, and a current episode absent from the list.
 */
import { describe, it, expect } from 'vitest';
import {
  defaultVersionID,
  findAdjacentEpisodes,
  formatEpisodeCode,
  resolveSeriesPlayTarget,
  sortEpisodes,
} from '@/lib/episodeNavigation';

function ep(id: string, season?: number | null, episode?: number | null) {
  return { id, season, episode };
}

describe('defaultVersionID', () => {
  it('anchors navigation on the default version', () => {
    const versions = [
      { id: 'v-1080p' },
      { id: 'v-2160p', is_default: true },
      { id: 'v-720p' },
    ];
    expect(defaultVersionID('v-1080p', versions)).toBe('v-2160p');
    expect(defaultVersionID('v-2160p', versions)).toBe('v-2160p');
  });

  it('falls back to the item id without versions or a default', () => {
    expect(defaultVersionID('ep-1', undefined)).toBe('ep-1');
    expect(defaultVersionID('ep-1', [])).toBe('ep-1');
    expect(defaultVersionID('ep-1', [{ id: 'v-1' }])).toBe('ep-1');
  });
});

describe('findAdjacentEpisodes', () => {
  const eps = [ep('s1e1', 1, 1), ep('s1e2', 1, 2), ep('s2e1', 2, 1)];

  it('resolves middle neighbours', () => {
    const { prev, next } = findAdjacentEpisodes(eps, 's1e2');
    expect(prev?.id).toBe('s1e1');
    expect(next?.id).toBe('s2e1');
  });

  it('first episode has no prev', () => {
    const { prev, next } = findAdjacentEpisodes(eps, 's1e1');
    expect(prev).toBeUndefined();
    expect(next?.id).toBe('s1e2');
  });

  it('last episode has no next', () => {
    const { prev, next } = findAdjacentEpisodes(eps, 's2e1');
    expect(prev?.id).toBe('s1e2');
    expect(next).toBeUndefined();
  });

  it('crossing a season boundary links last of season to first of next', () => {
    const { next } = findAdjacentEpisodes(eps, 's1e2');
    expect(next?.id).toBe('s2e1');
  });

  it('sorts unsorted input by season then episode', () => {
    const shuffled = [ep('s2e1', 2, 1), ep('s1e2', 1, 2), ep('s1e1', 1, 1)];
    expect(sortEpisodes(shuffled).map((e) => e.id)).toEqual(['s1e1', 's1e2', 's2e1']);
    const { prev, next } = findAdjacentEpisodes(shuffled, 's1e2');
    expect(prev?.id).toBe('s1e1');
    expect(next?.id).toBe('s2e1');
  });

  it('missing numbers sort first, matching server ASC ordering', () => {
    const list = [ep('s1e1', 1, 1), ep('special', null, null), ep('s0e1', 0, 1)];
    expect(sortEpisodes(list).map((e) => e.id)).toEqual(['special', 's0e1', 's1e1']);
  });

  it('returns empty adjacency when current episode is absent', () => {
    expect(findAdjacentEpisodes(eps, 'missing')).toEqual({});
    expect(findAdjacentEpisodes([], 's1e1')).toEqual({});
  });

  it('single-episode list has no neighbours', () => {
    expect(findAdjacentEpisodes([ep('only', 1, 1)], 'only')).toEqual({
      prev: undefined,
      next: undefined,
    });
  });
});

describe('formatEpisodeCode', () => {
  it('formats season and episode with zero padding', () => {
    expect(formatEpisodeCode(ep('x', 2, 3))).toBe('S02 E03');
    expect(formatEpisodeCode(ep('x', 12, 105))).toBe('S12 E105');
  });

  it('omits missing parts', () => {
    expect(formatEpisodeCode(ep('x', 1, null))).toBe('S01');
    expect(formatEpisodeCode(ep('x', null, 4))).toBe('E04');
    expect(formatEpisodeCode(ep('x'))).toBe('');
  });
});

describe('resolveSeriesPlayTarget', () => {
  const mk = (id: string, season: number, episode: number, user_status?: string) => ({
    id,
    season,
    episode,
    user_status,
    show_id: 'show1',
  });
  const cont = (id: string, show_id: string) => ({ id, show_id });

  const eps = [
    mk('s1e2', 1, 2),
    mk('sp1', 0, 1),
    mk('s1e1', 1, 1, 'watched'),
    mk('s1e3', 1, 3),
    mk('s2e1', 2, 1),
  ];

  it('prefers the in-progress episode for this show', () => {
    expect(resolveSeriesPlayTarget('show1', eps, [cont('s1e3', 'show1')])).toBe('s1e3');
  });

  it('ignores in-progress entries from other shows, then picks next after watched', () => {
    expect(resolveSeriesPlayTarget('show1', eps, [cont('s1e3', 'other')])).toBe('s1e2');
  });

  it('falls back to S1E1 skipping specials when nothing is watched', () => {
    const fresh = [mk('s1e2', 1, 2), mk('sp1', 0, 1), mk('s1e1', 1, 1)];
    expect(resolveSeriesPlayTarget('show1', fresh, [])).toBe('s1e1');
  });

  it('replays from S1E1 when everything is watched', () => {
    const all = [
      mk('sp1', 0, 1, 'watched'),
      mk('s1e1', 1, 1, 'watched'),
      mk('s1e2', 1, 2, 'watched'),
    ];
    expect(resolveSeriesPlayTarget('show1', all, [])).toBe('s1e1');
  });

  it('uses the first special when only specials exist', () => {
    expect(resolveSeriesPlayTarget('show1', [mk('sp2', 0, 2), mk('sp1', 0, 1)], [])).toBe('sp1');
  });

  it('returns empty for a show without episodes and ignores stale continue entries', () => {
    expect(resolveSeriesPlayTarget('show1', [], [])).toBe('');
    expect(resolveSeriesPlayTarget('show1', eps, [cont('gone', 'show1')])).toBe('s1e2');
  });
});
