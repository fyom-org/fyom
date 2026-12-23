// Adjacent-episode lookup for the episode detail page.
//
// Episodes come from getEpisodes(showId), already ordered by season,
// then episode on the server; sorting again here keeps the navigation
// correct regardless of the response order. Missing numbers sort first
// (SQLite ASC puts NULLs first), matching the server ordering.

export interface EpisodeRef {
  id: string;
  season?: number | null;
  episode?: number | null;
}

export interface VersionRef {
  id: string;
  is_default?: boolean;
}

// Episodes are listed by their default version ID. Anchor prev/next
// navigation on that row even while a non-default version is selected.
export function defaultVersionID(itemID: string, versions?: readonly VersionRef[]): string {
  return versions?.find((version) => version.is_default)?.id || itemID;
}

export interface AdjacentEpisodes<T> {
  prev?: T;
  next?: T;
}

function numberKey(value: number | null | undefined): number {
  return value ?? -1;
}

export function sortEpisodes<T extends EpisodeRef>(episodes: readonly T[]): T[] {
  return [...episodes].sort(
    (a, b) =>
      numberKey(a.season) - numberKey(b.season) || numberKey(a.episode) - numberKey(b.episode)
  );
}

export function findAdjacentEpisodes<T extends EpisodeRef>(
  episodes: readonly T[],
  currentId: string
): AdjacentEpisodes<T> {
  const sorted = sortEpisodes(episodes);
  const index = sorted.findIndex((episode) => episode.id === currentId);
  if (index < 0) return {};
  return { prev: sorted[index - 1], next: sorted[index + 1] };
}

export function formatEpisodeCode(episode: EpisodeRef): string {
  const parts: string[] = [];
  if (episode.season !== undefined && episode.season !== null) {
    parts.push(`S${String(episode.season).padStart(2, '0')}`);
  }
  if (episode.episode !== undefined && episode.episode !== null) {
    parts.push(`E${String(episode.episode).padStart(2, '0')}`);
  }
  return parts.join(' ');
}

export interface SeriesEpisodeRef extends EpisodeRef {
  user_status?: string;
  show_id?: string;
}

// Pick the episode to play from a series detail page (mirrors the
// desktop native player's resolveShowPlayTarget): the newest
// in-progress episode for the show, else the next episode after
// the last watched one, else S1E1 (first regular-season episode;
// specials only when no regular episode exists). Returns '' when
// the show has no episodes.
export function resolveSeriesPlayTarget<T extends SeriesEpisodeRef>(
  showId: string,
  episodes: readonly T[],
  continueItems: readonly T[]
): string {
  if (episodes.length === 0) return '';
  const sorted = sortEpisodes(episodes);
  const inShow = new Set(sorted.map((episode) => episode.id));
  for (const entry of continueItems) {
    if (entry.show_id === showId && inShow.has(entry.id)) return entry.id;
  }
  for (let i = sorted.length - 1; i >= 0; i--) {
    if (sorted[i].user_status === 'watched') {
      if (i + 1 < sorted.length) return sorted[i + 1].id;
      break;
    }
  }
  for (const episode of sorted) {
    if (numberKey(episode.season) >= 1) return episode.id;
  }
  return sorted[0].id;
}
