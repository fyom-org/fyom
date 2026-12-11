// Grouping for the admin media list: shows carry their episodes,
// everything else stands alone. Extracted from MediaView.vue so the
// grouping rules are unit-testable without mounting the page.

export interface AdminMediaLike {
  id: string;
  type?: string;
  parent_id?: string;
}

export type AdminMediaGroup<T> = T & {
  episodeCount: number;
  episodes: T[];
};

export function groupAdminMediaItems<T extends AdminMediaLike>(
  items: T[],
  typeFilter: string,
): Array<AdminMediaGroup<T>> {
  if (typeFilter === 'episode') {
    return items.map((i) => ({ ...i, episodeCount: 0, episodes: [] }));
  }

  const shows = new Map<string, AdminMediaGroup<T>>();
  const standalone: Array<AdminMediaGroup<T>> = [];

  for (const item of items) {
    if (item.type === 'show') {
      shows.set(item.id, {
        ...item,
        episodeCount: 0,
        episodes: [],
      });
    }
  }

  for (const item of items) {
    if (item.type === 'episode' && item.parent_id && shows.has(item.parent_id)) {
      const show = shows.get(item.parent_id)!;
      show.episodes.push(item);
      show.episodeCount = show.episodes.length;
    } else if (item.type !== 'show') {
      standalone.push({
        ...item,
        episodeCount: 0,
        episodes: [],
      });
    }
  }

  return [...shows.values(), ...standalone];
}
