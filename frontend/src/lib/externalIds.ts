// External database IDs (NFO <uniqueid>) rendered as outbound links
// on the detail page. The API exposes unique_ids as a type -> value
// map; parsing here also tolerates the raw JSON string / array forms
// so the helper stays robust against payload shape changes.

export interface ExternalIdLink {
  provider: string;
  label: string;
  value: string;
  url?: string;
}

type ProviderRule = (id: string, mediaType: string) => string | undefined;

const PROVIDERS: Record<string, { label: string; url?: ProviderRule }> = {
  imdb: {
    label: 'IMDb',
    url: (id) => `https://www.imdb.com/title/${id}/`,
  },
  tmdb: {
    label: 'TMDB',
    url: (id, mediaType) =>
      `https://www.themoviedb.org/${mediaType === 'movie' ? 'movie' : 'tv'}/${id}`,
  },
  tvdb: {
    label: 'TVDB',
    url: (id, mediaType) => {
      // TVDB movie/series pages use numeric IDs. Legacy NFO <id> values
      // sometimes carry an IMDb tt-id; don't turn that into a broken
      // TVDB link.
      if (!/^\d+$/.test(id)) return undefined;
      return mediaType === 'movie'
        ? `https://thetvdb.com/?tab=movie&id=${id}`
        : `https://thetvdb.com/?tab=series&id=${id}`;
    },
  },
};

const PROVIDER_ORDER = ['imdb', 'tmdb', 'tvdb'];

export function parseUniqueIds(raw: unknown): Record<string, string> {
  let value: unknown = raw;
  if (typeof value === 'string') {
    try {
      value = JSON.parse(value) as unknown;
    } catch {
      return {};
    }
  }
  if (Array.isArray(value)) {
    const map: Record<string, string> = {};
    for (const entry of value) {
      if (entry && typeof entry === 'object') {
        const record = entry as { type?: unknown; value?: unknown };
        if (typeof record.type === 'string' && typeof record.value === 'string') {
          map[record.type] = record.value;
        }
      }
    }
    return map;
  }
  if (value && typeof value === 'object') {
    const map: Record<string, string> = {};
    for (const [type, id] of Object.entries(value as Record<string, unknown>)) {
      if (typeof id === 'string' && id !== '') map[type] = id;
    }
    return map;
  }
  return {};
}

export function externalIdLinks(raw: unknown, mediaType?: string): ExternalIdLink[] {
  const ids = parseUniqueIds(raw);
  const type = mediaType ?? '';
  const links: ExternalIdLink[] = [];
  for (const provider of PROVIDER_ORDER) {
    const id = ids[provider];
    if (!id) continue;
    const rule = PROVIDERS[provider];
    const url = rule.url?.(id, type);
    if (provider === 'tvdb' && !url) {
      delete ids[provider];
      continue;
    }
    links.push({
      provider,
      label: rule.label,
      value: id,
      url,
    });
    delete ids[provider];
  }
  for (const provider of Object.keys(ids).sort()) {
    links.push({ provider, label: provider, value: ids[provider] });
  }
  return links;
}
