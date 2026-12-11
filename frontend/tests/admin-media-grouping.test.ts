import { describe, it, expect } from 'vitest';
import { groupAdminMediaItems, type AdminMediaLike } from '@/lib/adminMediaGrouping';

interface Item extends AdminMediaLike {
  type: 'movie' | 'show' | 'episode';
  title: string;
}

function item(partial: Partial<Item> & { id: string }): Item {
  return { type: 'movie', title: partial.id, ...partial } as Item;
}

describe('groupAdminMediaItems', () => {
  it('groups episodes under their show and keeps movies standalone', () => {
    const show = item({ id: 'show-1', type: 'show' });
    const ep1 = item({ id: 'ep-1', type: 'episode', parent_id: 'show-1' });
    const ep2 = item({ id: 'ep-2', type: 'episode', parent_id: 'show-1' });
    const movie = item({ id: 'movie-1', type: 'movie' });

    const groups = groupAdminMediaItems([ep1, movie, show, ep2], '');

    expect(groups.map((g) => g.id)).toEqual(['show-1', 'movie-1']);
    expect(groups[0].episodeCount).toBe(2);
    expect(groups[0].episodes.map((e) => e.id)).toEqual(['ep-1', 'ep-2']);
    expect(groups[1].episodeCount).toBe(0);
    expect(groups[1].episodes).toEqual([]);
  });

  it('treats episodes with unknown parents as standalone', () => {
    const orphan = item({ id: 'ep-orphan', type: 'episode', parent_id: 'missing-show' });
    const noParent = item({ id: 'ep-noparent', type: 'episode' });

    const groups = groupAdminMediaItems([orphan, noParent], '');

    expect(groups.map((g) => g.id)).toEqual(['ep-orphan', 'ep-noparent']);
    for (const g of groups) {
      expect(g.episodeCount).toBe(0);
      expect(g.episodes).toEqual([]);
    }
  });

  it('passes episodes through ungrouped in episode filter mode', () => {
    const show = item({ id: 'show-1', type: 'show' });
    const ep = item({ id: 'ep-1', type: 'episode', parent_id: 'show-1' });

    const groups = groupAdminMediaItems([show, ep], 'episode');

    expect(groups.map((g) => g.id)).toEqual(['show-1', 'ep-1']);
    for (const g of groups) {
      expect(g.episodeCount).toBe(0);
      expect(g.episodes).toEqual([]);
    }
  });

  it('returns an empty list for empty input', () => {
    expect(groupAdminMediaItems([], '')).toEqual([]);
  });
});
