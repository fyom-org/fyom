/**
 * externalIdLinks: NFO <uniqueid> values rendered as outbound links.
 * Covers the API map shape, raw JSON/array fallbacks, provider URL
 * templates (movie vs series), and unknown-provider plain chips.
 */
import { describe, it, expect } from 'vitest';
import { externalIdLinks, parseUniqueIds } from '@/lib/externalIds';

describe('parseUniqueIds', () => {
  it('accepts the API map shape', () => {
    expect(parseUniqueIds({ imdb: 'tt1', tmdb: '42' })).toEqual({ imdb: 'tt1', tmdb: '42' });
  });

  it('accepts a raw JSON string', () => {
    expect(parseUniqueIds('{"imdb":"tt1"}')).toEqual({ imdb: 'tt1' });
  });

  it('accepts the NFO array shape', () => {
    expect(parseUniqueIds([{ type: 'imdb', value: 'tt1' }])).toEqual({ imdb: 'tt1' });
  });

  it('drops empty and non-string values', () => {
    expect(parseUniqueIds({ imdb: '', tmdb: 42, tvdb: '7' })).toEqual({
      tvdb: '7',
    });
    expect(parseUniqueIds('not json')).toEqual({});
    expect(parseUniqueIds(undefined)).toEqual({});
    expect(parseUniqueIds(null)).toEqual({});
  });
});

describe('externalIdLinks', () => {
  it('builds IMDb links', () => {
    const [link] = externalIdLinks({ imdb: 'tt0816692' }, 'movie');
    expect(link.url).toBe('https://www.imdb.com/title/tt0816692/');
    expect(link.label).toBe('IMDb');
  });

  it('builds TMDB movie vs tv links by media type', () => {
    expect(externalIdLinks({ tmdb: '550' }, 'movie')[0].url).toBe(
      'https://www.themoviedb.org/movie/550'
    );
    expect(externalIdLinks({ tmdb: '1396' }, 'show')[0].url).toBe(
      'https://www.themoviedb.org/tv/1396'
    );
    expect(externalIdLinks({ tmdb: '1396' }, 'episode')[0].url).toBe(
      'https://www.themoviedb.org/tv/1396'
    );
  });

  it('builds TVDB series vs movie links', () => {
    expect(externalIdLinks({ tvdb: '81189' }, 'show')[0].url).toBe(
      'https://thetvdb.com/?tab=series&id=81189'
    );
    expect(externalIdLinks({ tvdb: '81189' }, 'movie')[0].url).toBe(
      'https://thetvdb.com/?tab=movie&id=81189'
    );
  });

  it('hides legacy IMDb-shaped TVDB values instead of linking them', () => {
    const links = externalIdLinks({ imdb: 'tt0347246', tvdb: 'tt0347246' }, 'movie');
    expect(links.map((link) => link.provider)).toEqual(['imdb']);
  });

  it('orders known providers first, unknown providers plain without url', () => {
    const links = externalIdLinks({ zeta: 'z1', tmdb: '42', imdb: 'tt1', alpha: 'a1' }, 'movie');
    expect(links.map((l) => l.provider)).toEqual(['imdb', 'tmdb', 'alpha', 'zeta']);
    expect(links[2].url).toBeUndefined();
    expect(links[2].label).toBe('alpha');
    expect(links[2].value).toBe('a1');
  });

  it('empty input yields no links', () => {
    expect(externalIdLinks(undefined, 'movie')).toEqual([]);
    expect(externalIdLinks({}, 'movie')).toEqual([]);
  });
});
