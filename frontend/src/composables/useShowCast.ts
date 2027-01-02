import { ref } from 'vue';

export const SHOW_CAST_KEY = 'fyom-show-cast';

const showCast = ref(true);

function readShowCast(): boolean {
  try {
    return window.localStorage.getItem(SHOW_CAST_KEY) !== 'false';
  } catch {
    return true;
  }
}

export function useShowCast() {
  showCast.value = readShowCast();

  function setShowCast(value: boolean) {
    showCast.value = value;
    try {
      window.localStorage.setItem(SHOW_CAST_KEY, value ? 'true' : 'false');
    } catch {
      // Storage may be unavailable; the in-memory choice still applies.
    }
  }

  return { showCast, setShowCast };
}
