import { ref } from 'vue';

export const LIBRARY_VIEW_KEY = 'fyom-library-view';
export type LibraryView = 'grid' | 'list';

const view = ref<LibraryView>('grid');

function readView(): LibraryView {
  try {
    return window.localStorage.getItem(LIBRARY_VIEW_KEY) === 'list' ? 'list' : 'grid';
  } catch {
    return 'grid';
  }
}

export function useLibraryView() {
  view.value = readView();

  function setView(value: LibraryView) {
    view.value = value;
    try {
      window.localStorage.setItem(LIBRARY_VIEW_KEY, value);
    } catch {
      // Storage may be unavailable; the in-memory choice still applies.
    }
  }

  return { view, setView };
}
