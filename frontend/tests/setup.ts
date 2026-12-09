// Node >= 26 ships a built-in Web Storage implementation: global
// `localStorage`/`sessionStorage` accessors that return `undefined`
// unless --localstorage-file is provided (and emit an
// ExperimentalWarning). Under Vitest's jsdom environment `window` is
// the global object itself, so jsdom's own Storage never gets
// installed (the keys already exist on globalThis) and both stores
// stay undefined — breaking every test that touches localStorage.
// Install a minimal in-memory Storage when the global is missing.
// On Node < 26 (or any environment with working jsdom storage) this
// is a no-op.
function createMemoryStorage(): Storage {
  const data = new Map<string, string>();
  const storage = {
    get length(): number {
      return data.size;
    },
    clear(): void {
      data.clear();
    },
    getItem(key: string): string | null {
      const value = data.get(String(key));
      return value === undefined ? null : value;
    },
    key(index: number): string | null {
      return Array.from(data.keys())[index] ?? null;
    },
    removeItem(key: string): void {
      data.delete(String(key));
    },
    setItem(key: string, value: string): void {
      data.set(String(key), String(value));
    },
  };
  return storage as Storage;
}

for (const key of ['localStorage', 'sessionStorage'] as const) {
  let current: unknown;
  try {
    current = (globalThis as Record<string, unknown>)[key];
  } catch {
    current = undefined;
  }
  if (!current) {
    try {
      Object.defineProperty(globalThis, key, {
        value: createMemoryStorage(),
        configurable: true,
        enumerable: true,
        writable: true,
      });
    } catch {
      // Non-configurable in some runtimes; nothing sensible to do.
    }
  }
}
