import { ref } from 'vue';

export const LIBRARY_DENSITY_KEY = 'fyom-library-density';
export type LibraryDensity = 'comfortable' | 'compact';

const density = ref<LibraryDensity>('comfortable');

function readDensity(): LibraryDensity {
  try {
    return window.localStorage.getItem(LIBRARY_DENSITY_KEY) === 'compact'
      ? 'compact'
      : 'comfortable';
  } catch {
    return 'comfortable';
  }
}

export function useLibraryDensity() {
  density.value = readDensity();

  function setDensity(value: LibraryDensity) {
    density.value = value;
    try {
      window.localStorage.setItem(LIBRARY_DENSITY_KEY, value);
    } catch {
      // Storage may be unavailable; the in-memory choice still applies.
    }
  }

  return { density, setDensity };
}
