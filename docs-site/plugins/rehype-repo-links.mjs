/**
 * Makes the relative links in the repository's Markdown work on the site.
 *
 * The site pulls a handful of files from the repository through symlinks
 * (README and docs/*). Those files link to each other, and to
 * source files, with paths relative to their real location. Rspress
 * resolves them correctly, but its route table is built from the symlink
 * paths, so it reports the site links as dead and leaves every unresolved
 * URL untouched. This plugin runs after Rspress's link plugin and points
 * each remaining relative URL somewhere that exists:
 *
 * - a document the site publishes  -> its route on the site
 *   A translation under `docs/zh` or `docs/ja` gets the route of its
 *   English source in that language, so translated pages link to each other.
 * - anything else in the repo     -> the file on GitHub, `main` branch
 *
 * Relative URLs that Rspress already resolved are absolute by now, so
 * they are left alone.
 *
 * The published files are reached through symlinks, so a link is resolved
 * from the real location of the file that holds it: a translation under
 * `docs/zh` or `docs/ja` keeps the relative links of its English source,
 * which only make sense from the source's own directory.
 */
import fs from 'node:fs';
import path from 'node:path';
import { visit } from 'unist-util-visit';

const REPO_URL = 'https://github.com/fyom-org/fyom';
const BRANCH = 'main';
// The site lives in `<repo>/docs-site`; the documents it publishes live in the repo.
const REPO_ROOT = path.resolve(process.cwd(), '..');

// Real path of a published document (relative to the repo) -> route on the site.
const PAGES = new Map([
  ['README.md', '/intro'],
  ['docs/CHANGELOG.md', '/changelog'],
  ['docs/ARCHITECTURE.md', '/docs/ARCHITECTURE'],
  ['docs/ROADMAP.md', '/docs/ROADMAP'],
  ['docs/desktop-config.md', '/docs/desktop-config'],
  ['docs/i18n.md', '/docs/i18n'],
  ['docs/security-library-access.md', '/docs/security-library-access'],
  ['docs/static_asset_serving.md', '/docs/static_asset_serving'],
  ['docs/external-player-fallback.md', '/docs/external-player-fallback'],
  ['docs/mobile-client.md', '/docs/mobile-client'],
  ['docs/playwright_test.md', '/docs/playwright_test'],
]);
// Directory of a translation (relative to docs/) -> locale prefix on the site.
const TRANSLATIONS = new Map([
  ['zh', '/zh'],
  ['ja', '/ja'],
]);

/** English source of a published translation and its locale prefix; `[rel, '']` for anything else. */
const sourceOf = (rel) => {
  const parts = rel.split(path.sep);
  const prefix = TRANSLATIONS.get(parts[0] === 'docs' ? parts[1] : parts[0]);
  if (!prefix) return [rel, ''];
  // Translations share one directory per language, so a file name alone does not say
  // whether its source sits in the repository root or in docs/; the page list does.
  const name = parts.slice(parts[0] === 'docs' ? 2 : 1).join(path.sep);
  return [PAGES.has(`docs/${name}`) ? `docs/${name}` : name, prefix];
};

/** A URL Rspress left unresolved: not absolute, not a site route, not a fragment. */
export const isRepoRelativeUrl = (url) =>
  typeof url === 'string' && url !== '' && !/^(?:[a-z][a-z0-9+.-]*:|\/|#)/i.test(url);

const splitSuffix = (url) => {
  const [, target, suffix = ''] = url.match(/^([^?#]*)([?#].*)?$/);
  return [target, suffix];
};

/**
 * @param {{ base: string }} options `base` of the site, as Rspress prefixes the links it resolved itself.
 */
export default function rehypeRepoLinks({ base }) {
  return (tree, file) => {
    // A translation keeps the relative links of its English source, which are
    // written for the source's location, so links are resolved from there.
    const realFile = fs.realpathSync(file.path);
    const [sourceFile, locale] = sourceOf(path.relative(REPO_ROOT, realFile));
    const realDir = path.dirname(path.join(REPO_ROOT, sourceFile));
    // In the HTML tree, links are `a[href]` and images are `img[src]`.
    const isLink = (node) => node.type === 'element' && (node.tagName === 'a' || node.tagName === 'img');
    const attrName = (node) => (node.tagName === 'img' ? 'src' : 'href');
    // Rspress's own link plugin resolves a document link before this plugin runs, to the
    // route of the English page; a translation needs it in its own language instead.
    const published = new Set([...PAGES.values()].map((route) => base + route.slice(1)));

    visit(tree, isLink, (node) => {
      const name = attrName(node);
      const attr = node.properties[name];
      if (locale) {
        const [target, suffix] = splitSuffix(attr);
        if (published.has(target)) {
          node.properties = { ...node.properties, [name]: locale + target + suffix };
          return;
        }
      }
      if (!isRepoRelativeUrl(attr)) return;

      const [target, suffix] = splitSuffix(decodeURI(attr));
      const realTarget = path.resolve(realDir, target);
      const rel = path.relative(REPO_ROOT, realTarget);
      const kind = fs.existsSync(realTarget) && fs.statSync(realTarget).isDirectory() ? 'tree' : 'blob';
      const onGitHub = `${REPO_URL}/${kind}/${BRANCH}/${rel
        .split(path.sep)
        .map(encodeURIComponent)
        .join('/')}`;

      const route = PAGES.get(sourceOf(rel)[0]);
      node.properties = { ...node.properties, [name]: route ? locale + route + suffix : onGitHub };
    });
  };
}
