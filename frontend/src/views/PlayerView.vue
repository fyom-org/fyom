<template>
  <main class="player-view">
    <section v-if="error" class="error-state" role="alert">
      <h1>{{ $t('player.unableToPlay') }}</h1>
      <p>{{ error }}</p>
      <p v-for="hint in capabilityHints" :key="hint" class="capability-hint">{{ hint }}</p>

      <div class="error-actions">
        <button type="button" class="error-btn" @click="reloadCurrentMedia">
          {{ $t('player.retry') }}
        </button>
        <button
          v-if="isDesktop && !userStore.isGuest"
          type="button"
          :disabled="externalBusy"
          class="error-btn"
          :aria-label="$t('player.externalPlay')"
          :title="$t('player.externalPlay')"
          @click="launchExternalFromPlayer"
        >
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M8 5v14l11-7z" fill="currentColor" stroke="none" />
          </svg>
          {{ $t('player.externalPlay') }}
        </button>
        <button
          v-if="!isDesktop"
          type="button"
          class="error-btn"
          :aria-label="$t('player.copyStreamUrl')"
          :title="$t('player.copyStreamUrl')"
          @click="copyStreamUrl"
        >
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M8 5v14l11-7z" fill="currentColor" stroke="none" />
          </svg>
          {{ $t('player.copyStreamUrl') }}
        </button>
        <button
          v-if="!isDesktop"
          type="button"
          class="error-btn"
          :aria-label="$t('player.downloadOriginal')"
          :title="$t('player.downloadOriginal')"
          @click="downloadOriginal"
        >
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M8 5v14l11-7z" fill="currentColor" stroke="none" />
          </svg>
          {{ $t('player.downloadOriginal') }}
        </button>

        <router-link v-if="mediaId" :to="`/media/${mediaId}`" class="error-link">
          {{ $t('player.backToDetails') }}
        </router-link>

        <router-link to="/library" class="error-link">
          {{ $t('player.backToLibrary') }}
        </router-link>
      </div>
    </section>

    <section
      v-else
      ref="playerShellEl"
      class="browser-player"
      :aria-label="$t('player.browserPlayback')"
    >
      <div
        class="stage"
        :class="{ 'controls-hidden': !controlsVisible }"
        tabindex="0"
        @pointermove="pokeControls"
      >
        <canvas
          :key="canvasKey"
          ref="canvasEl"
          class="video-canvas"
          @click="onStageClick"
          @dblclick="onStageDoubleClick"
          @pointerdown="onCanvasPointerDown"
          @pointermove="onCanvasPointerMove"
          @pointerup="onCanvasPointerUp"
          @pointercancel="onCanvasPointerUp"
        ></canvas>

        <div
          v-if="brightness < 1"
          class="brightness-overlay"
          :style="{ opacity: 1 - brightness }"
        />

        <div v-if="gestureIndicator" class="gesture-chip" aria-live="polite">
          <span v-if="gestureIndicator.kind === 'brightness'">{{ $t('player.brightness') }}</span>
          <span v-else-if="gestureIndicator.kind === 'volume'">{{ $t('player.volume') }}</span>
          <span v-else-if="gestureIndicator.kind === 'seek'">{{ $t('player.seek') }}</span>
          <span>{{ gestureIndicator.text }}</span>
        </div>

        <div class="top-bar">
          <router-link
            v-if="mediaId"
            :to="`/media/${mediaId}`"
            class="icon-btn topbar-btn"
            :aria-label="$t('player.backToDetails')"
            :title="$t('player.backToDetails')"
          >
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 5l-7 7 7 7" /></svg>
          </router-link>
          <span class="media-title">{{ mediaTitle || $t('player.browserPlayback') }}</span>
          <span v-if="mediaInfo?.decoder" class="decoder-chip">{{ mediaInfo.decoder }}</span>
        </div>
        <button
          v-if="ready && !playing && !loading"
          type="button"
          class="center-play"
          :aria-label="$t('player.play')"
          :title="$t('player.play')"
          @click="togglePlayback"
        >
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M8 5v14l11-7z" fill="currentColor" stroke="none" />
          </svg>
        </button>

        <div v-if="loading" class="canvas-overlay">
          <span class="spinner" aria-hidden="true"></span>
          <span>{{ $t('player.loadingMedia') }}</span>
        </div>

        <div v-if="statusMessage && !loading" class="status-chip" aria-live="polite">
          {{ statusMessage }}
        </div>

        <div class="bottom-bar">
          <div
            ref="seekBarEl"
            class="seek-bar"
            :class="{ disabled: !ready }"
            role="slider"
            tabindex="0"
            :aria-label="$t('player.seek')"
            aria-valuemin="0"
            :aria-valuemax="Math.round(duration)"
            :aria-valuenow="Math.round(displayTime)"
            :aria-valuetext="`${formatTime(displayTime)} / ${formatTime(duration)}`"
            @pointerdown="onSeekPointerDown"
            @pointermove="onSeekPointerMove"
            @pointerup="onSeekPointerUp"
            @pointercancel="onSeekPointerUp"
            @keydown="onSeekKeydown"
          >
            <div class="seek-track">
              <div class="seek-buffered" :style="{ width: `${bufferedPercent}%` }"></div>
              <div class="seek-progress" :style="{ width: `${progressPercent}%` }">
                <span class="seek-knob"></span>
              </div>
            </div>
            <div v-if="scrubbing" class="seek-tooltip" :style="{ left: `${progressPercent}%` }">
              {{ formatTime(displayTime) }}
            </div>
          </div>

          <div class="controls-row" :aria-label="$t('player.controls')">
            <div class="control-group">
              <button
                v-if="showEpisodeNav"
                type="button"
                class="icon-btn"
                :disabled="!prevEpisode || !ready || busy"
                :aria-label="$t('library.previousEpisode')"
                :title="$t('library.previousEpisode')"
                @click="prevEpisode && goToEpisode(prevEpisode.id)"
              >
                <svg viewBox="0 0 24 24" aria-hidden="true">
                  <rect
                    x="4"
                    y="5"
                    width="3"
                    height="14"
                    rx="1"
                    fill="currentColor"
                    stroke="none"
                  />
                  <path d="M20 5v14L9.5 12z" fill="currentColor" stroke="none" />
                </svg>
              </button>

              <button
                type="button"
                class="icon-btn"
                :disabled="!ready || busy"
                :aria-label="playing ? $t('player.pause') : $t('player.play')"
                :title="playing ? $t('player.pause') : $t('player.play')"
                @click="togglePlayback"
              >
                <svg v-if="playing" viewBox="0 0 24 24" aria-hidden="true">
                  <rect
                    x="6"
                    y="5"
                    width="4"
                    height="14"
                    rx="1"
                    fill="currentColor"
                    stroke="none"
                  />
                  <rect
                    x="14"
                    y="5"
                    width="4"
                    height="14"
                    rx="1"
                    fill="currentColor"
                    stroke="none"
                  />
                </svg>
                <svg v-else viewBox="0 0 24 24" aria-hidden="true">
                  <path d="M8 5v14l11-7z" fill="currentColor" stroke="none" />
                </svg>
              </button>

              <button
                v-if="showEpisodeNav"
                type="button"
                class="icon-btn"
                :disabled="!nextEpisode || !ready || busy"
                :aria-label="$t('library.nextEpisode')"
                :title="$t('library.nextEpisode')"
                @click="nextEpisode && goToEpisode(nextEpisode.id)"
              >
                <svg viewBox="0 0 24 24" aria-hidden="true">
                  <path d="M4 5v14l10.5-7z" fill="currentColor" stroke="none" />
                  <rect
                    x="17"
                    y="5"
                    width="3"
                    height="14"
                    rx="1"
                    fill="currentColor"
                    stroke="none"
                  />
                </svg>
              </button>

              <button
                type="button"
                class="icon-btn"
                :disabled="!ready || busy"
                :aria-label="$t('player.seekBackward')"
                :title="$t('player.seekBackward')"
                @click="skipBy(-10)"
              >
                <svg viewBox="0 0 24 24" aria-hidden="true">
                  <path d="M4 4v5h5" />
                  <path d="M4.6 9a8 8 0 1 1-.4 5" />
                  <text
                    x="12"
                    y="15.5"
                    text-anchor="middle"
                    font-size="7"
                    font-weight="600"
                    fill="currentColor"
                    stroke="none"
                  >
                    10
                  </text>
                </svg>
              </button>

              <button
                type="button"
                class="icon-btn"
                :disabled="!ready || busy"
                :aria-label="$t('player.seekForward')"
                :title="$t('player.seekForward')"
                @click="skipBy(10)"
              >
                <svg viewBox="0 0 24 24" aria-hidden="true">
                  <path d="M20 4v5h-5" />
                  <path d="M19.4 9a8 8 0 1 0 .4 5" />
                  <text
                    x="12"
                    y="15.5"
                    text-anchor="middle"
                    font-size="7"
                    font-weight="600"
                    fill="currentColor"
                    stroke="none"
                  >
                    10
                  </text>
                </svg>
              </button>

              <span class="time-readout"
                >{{ formatTime(displayTime) }} / {{ formatTime(duration) }}</span
              >

              <div class="volume-group">
                <button
                  type="button"
                  class="icon-btn"
                  :disabled="!ready"
                  :aria-label="$t('player.mute')"
                  :title="$t('player.mute')"
                  @click="toggleMute"
                >
                  <svg v-if="volume > 0" viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M4 9v6h4l5 4V5L8 9H4z" fill="currentColor" stroke="none" />
                    <path d="M16 8.5a5 5 0 0 1 0 7" />
                    <path d="M18.5 6a8.5 8.5 0 0 1 0 12" />
                  </svg>
                  <svg v-else viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M4 9v6h4l5 4V5L8 9H4z" fill="currentColor" stroke="none" />
                    <path d="M16 9.5l5 5M21 9.5l-5 5" />
                  </svg>
                </button>
                <input
                  class="volume-slider"
                  type="range"
                  min="0"
                  max="1"
                  step="0.01"
                  :value="volume"
                  :aria-label="$t('player.volume')"
                  :disabled="!ready"
                  @input="setVolumeFromInput"
                />
              </div>
            </div>

            <div class="control-group">
              <label v-if="chapters.length > 0" class="pill-control" :title="$t('player.chapters')">
                <span class="sr-only">{{ $t('player.chapters') }}</span>
                <select
                  class="pill-select"
                  :value="currentChapterIndex"
                  :disabled="!ready || busy"
                  @change="seekToChapter"
                >
                  <option v-for="(chapter, index) in chapters" :key="index" :value="index">
                    {{ chapter.title || formatTime(chapter.start) }}
                  </option>
                </select>
              </label>

              <label class="pill-control" :title="$t('player.speed')">
                <span class="sr-only">{{ $t('player.speed') }}</span>
                <select
                  class="pill-select"
                  :value="rate"
                  :disabled="!ready || busy"
                  @change="setRateFromInput"
                >
                  <option v-for="option in RATE_OPTIONS" :key="option" :value="option">
                    {{ option }}×
                  </option>
                </select>
              </label>

              <label
                v-if="audioTracks.length > 1"
                class="pill-control"
                :title="$t('player.audioTracks')"
              >
                <span class="sr-only">{{ $t('player.audioTracks') }}</span>
                <select
                  class="pill-select"
                  :value="selectedAudioValue"
                  :disabled="!ready || busy"
                  @change="selectAudioFromInput"
                >
                  <option v-for="track in audioTracks" :key="track.id" :value="String(track.id)">
                    {{ formatTrackLabel(track) }}
                  </option>
                </select>
              </label>

              <label
                v-if="subtitleTracks.length > 0 || externalSubtitles.length > 0"
                class="pill-control"
                :title="$t('player.subtitles')"
              >
                <span class="sr-only">{{ $t('player.subtitles') }}</span>
                <select
                  class="pill-select"
                  :value="selectedSubtitleValue"
                  :disabled="!ready || busy"
                  @change="selectSubtitleFromInput"
                >
                  <option value="off">{{ $t('player.subtitlesOff') }}</option>
                  <option
                    v-for="sub in externalSubtitles"
                    :key="`ext-${sub.index}`"
                    :value="`ext:${sub.index}`"
                  >
                    {{ formatExternalSubtitleLabel(sub) }}
                  </option>
                  <option v-for="track in subtitleTracks" :key="track.id" :value="String(track.id)">
                    {{ formatTrackLabel(track) }}
                  </option>
                </select>
              </label>

              <button
                type="button"
                class="icon-btn"
                :disabled="!ready || busy"
                :aria-label="$t('player.screenshot')"
                :title="$t('player.screenshot')"
                @click="captureScreenshot"
              >
                <svg viewBox="0 0 24 24" aria-hidden="true">
                  <rect x="3" y="7" width="18" height="13" rx="2" />
                  <path d="M8 7l1.5-2.5h5L16 7" />
                  <circle cx="12" cy="13.5" r="3.5" />
                </svg>
              </button>

              <button
                v-if="pipSupported"
                type="button"
                class="icon-btn"
                :disabled="!ready || busy"
                :aria-label="
                  pipActive ? $t('player.exitPictureInPicture') : $t('player.pictureInPicture')
                "
                :title="
                  pipActive ? $t('player.exitPictureInPicture') : $t('player.pictureInPicture')
                "
                @click="togglePictureInPicture"
              >
                <svg viewBox="0 0 24 24" aria-hidden="true">
                  <rect x="3" y="5" width="18" height="14" rx="2" />
                  <rect
                    x="12"
                    y="12"
                    width="6"
                    height="4"
                    rx="1"
                    fill="currentColor"
                    stroke="none"
                  />
                </svg>
              </button>

              <button
                type="button"
                class="icon-btn"
                :disabled="(!ready && !isFullscreen) || busy"
                :aria-label="isFullscreen ? $t('player.exitFullscreen') : $t('player.fullscreen')"
                :title="isFullscreen ? $t('player.exitFullscreen') : $t('player.fullscreen')"
                @click="toggleFullscreen"
              >
                <svg v-if="isFullscreen" viewBox="0 0 24 24" aria-hidden="true">
                  <path d="M9 4v5H4M15 4v5h5M9 20v-5H4M15 20v-5h5" />
                </svg>
                <svg v-else viewBox="0 0 24 24" aria-hidden="true">
                  <path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5" />
                </svg>
              </button>
            </div>
          </div>
        </div>
      </div>
    </section>
  </main>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';
import type {
  MediaInfo,
  Player as LiberikaPlayer,
  PlayerStats,
  Track,
} from '@fyom-org/liberika-web';
import {
  getApiErrorMessage,
  getEpisodes,
  getExternalSubtitleText,
  getExternalSubtitles,
  getMediaDetail,
  getMediaProgressSilent,
  setMediaProgress,
  playExternalMedia,
} from '@/api/library';
import type { ExternalSubtitle, MediaItem } from '@/api/library';
import { findAdjacentEpisodes } from '@/lib/episodeNavigation';
import { absoluteResourceUrl, resolveResourceUrl } from '@/lib/runtime/resource';
import {
  pickDefaultEmbeddedSubtitle,
  pickDefaultExternalSubtitle,
} from '@/lib/player/externalSubtitle';
import { pickDefaultAudioTrack } from '@/lib/player/audioTrack';
import {
  buildProgressPayload,
  progressBucket,
  resumePosition,
  shouldSaveProgress,
} from '@/lib/player/playbackProgress';
import {
  probePlaybackCapability,
  probeWebGL2InWorker,
  type MissingCapability,
} from '@/lib/player/capability';
import {
  enterFullscreen,
  exitFullscreen,
  fullscreenElement,
  lockLandscapeOnCoarsePointer,
  unlockOrientation,
} from '@/lib/player/fullscreen';
import {
  brightnessForDrag,
  exceedsTapThreshold,
  gestureSide,
  arrowKeyDown,
  arrowKeyUp,
  focusTakesArrows,
  isHorizontalSwipe,
  longPressRate,
  seekForDrag,
  volumeForDrag,
  LONG_PRESS_MS,
  type GestureSide,
} from '@/lib/player/gestures';
import { isDesktopMode } from '@/lib/runtime/env';
import { useUserStore } from '@/stores/user';

const route = useRoute();
const router = useRouter();
const { t, locale } = useI18n();
const userStore = useUserStore();

const mediaId = computed(() => {
  const id = route.params.id;
  return typeof id === 'string' ? id : '';
});

const loading = ref(true);
const error = ref('');
const capabilityHints = ref<string[]>([]);
const ready = ref(false);
const busy = ref(false);
const playing = ref(false);
const currentTime = ref(0);
const duration = ref(0);
const volume = ref(1);
const statusMessage = ref('');
const canvasEl = ref<HTMLCanvasElement | null>(null);
const canvasKey = ref(0);
const mediaInfo = ref<MediaInfo | null>(null);
const externalSubtitles = ref<ExternalSubtitle[]>([]);
const selectedExternalIndex = ref<number | null>(null);
const playerShellEl = ref<HTMLElement | null>(null);
const rate = ref(1);
const isFullscreen = ref(false);
const pipActive = ref(false);
const mediaTitle = ref('');
const streamUrl = ref('');
const streamFileName = ref('');
const siblingEpisodes = ref<MediaItem[]>([]);
const adjacentEpisodes = computed(() => {
  const id = mediaId.value;
  if (!id || siblingEpisodes.value.length === 0) return {};
  return findAdjacentEpisodes(siblingEpisodes.value, id);
});
const prevEpisode = computed(() => adjacentEpisodes.value.prev);
const nextEpisode = computed(() => adjacentEpisodes.value.next);
const showEpisodeNav = computed(() => Boolean(prevEpisode.value || nextEpisode.value));
let switchingEpisode = false;
const brightness = ref(1);
const gestureIndicator = ref<{
  kind: 'brightness' | 'volume' | 'seek' | 'speed';
  text: string;
} | null>(null);
let gestureStart: {
  id: number;
  touch: boolean;
  x: number;
  y: number;
  width: number;
  side: GestureSide;
  startVolume: number;
  startBrightness: number;
  startSeconds: number;
} | null = null;
let gestureMode: 'pending' | 'left' | 'right' | 'seek' | 'speed' | 'none' = 'none';
let gestureTimer: number | undefined;
let gestureIndicatorTimer: number | undefined;
let suppressNextClick = false;
let rateBeforeLongPress = 1;
// Arrow keys held on the stage: a tap seeks once, a hold past
// LONG_PRESS_MS boosts the rate until every arrow is let go of. The
// key's auto-repeat seeks nothing, or a hold would seek under it.
let keyHoldTimer: number | undefined;
let keyHoldBoost = false;
const heldArrowKeys = new Set<string>();
// The tap a held arrow may still be: when it was pressed, and which
// way it steps when released before the boost begins.
let arrowPressedAt = 0;
let arrowStep = 0;
const externalBusy = ref(false);
const isDesktop = isDesktopMode();
const controlsVisible = ref(true);
const bufferedUntil = ref(0);
const scrubbing = ref(false);
const scrubTime = ref(0);
const seekBarEl = ref<HTMLElement | null>(null);

let browserPlayer: LiberikaPlayer | null = null;
const externalSubtitleTexts = new Map<number, string>();
// Playback-progress tracking: the item the active player was opened
// for (the route id may already point at the next episode during a
// switch teardown), the last 10s bucket persisted, and the item whose
// finished state a teardown flush must not overwrite.
let progressItemId = '';
let lastSavedBucket = -1;
let finishedSavedForId: string | null = null;

const RATE_OPTIONS = [0.25, 0.5, 0.75, 1, 1.25, 1.5, 2, 3, 4];
const pipSupported =
  typeof document !== 'undefined' &&
  ('documentPictureInPicture' in document || 'pictureInPictureEnabled' in document);

let pipWindow: Window | null = null;
let pipVideoEl: HTMLVideoElement | null = null;
let pipStream: MediaStream | null = null;
let pipCanvasParent: HTMLElement | null = null;

let idleTimer: ReturnType<typeof setTimeout> | undefined;
let clickTimer: ReturnType<typeof setTimeout> | undefined;
let prevVolume = 1;

const audioTracks = computed(
  () => mediaInfo.value?.tracks.filter((track) => track.type === 'audio') ?? []
);
// Liberika's WASM subtitle path only accepts ASS/SSA embedded tracks
// (media.c erika_subtitle_select returns ENOSYS for any other codec).
const subtitleTracks = computed(
  () =>
    mediaInfo.value?.tracks.filter(
      (track) => track.type === 'subtitle' && ['ass', 'ssa'].includes(track.codec.toLowerCase())
    ) ?? []
);
const chapters = computed(() => mediaInfo.value?.chapters ?? []);
const currentChapterIndex = computed(() => {
  let index = 0;
  chapters.value.forEach((chapter, i) => {
    if (currentTime.value >= chapter.start) index = i;
  });
  return index;
});
const selectedAudioValue = computed(() => {
  const id = mediaInfo.value?.audioTrack;
  return typeof id === 'number' ? String(id) : 'off';
});
const selectedSubtitleValue = computed(() => {
  if (selectedExternalIndex.value !== null) return `ext:${selectedExternalIndex.value}`;
  const id = mediaInfo.value?.subtitleTrack;
  return typeof id === 'number' ? String(id) : 'off';
});
const displayTime = computed(() => (scrubbing.value ? scrubTime.value : currentTime.value));
const progressPercent = computed(() => {
  if (!duration.value || duration.value <= 0) return 0;
  return Math.min(100, Math.max(0, (displayTime.value / duration.value) * 100));
});
const bufferedPercent = computed(() => {
  if (!duration.value || duration.value <= 0) return 0;
  return Math.min(100, Math.max(0, (bufferedUntil.value / duration.value) * 100));
});

function errorMessage(err: unknown, fallback: string): string {
  if (err instanceof Error && err.message) {
    return err.message.replace(/^(Error:\s*)+/i, '');
  }
  return getApiErrorMessage(err, fallback);
}

function hintsForMissing(missing: MissingCapability[]): string[] {
  const hints: string[] = [];
  if (missing.includes('secure_context')) {
    hints.push(t('player.capabilitySecureContextHint'));
  }
  if (missing.includes('video_decoder') || missing.includes('audio_decoder')) {
    hints.push(t('player.capabilityDecoderHint'));
  }
  if (missing.includes('offscreen_canvas') || missing.includes('webgl2')) {
    hints.push(t('player.capabilityWebglHint'));
  }
  if (missing.includes('web_audio')) {
    hints.push(t('player.capabilityWebAudioHint'));
  }
  return hints;
}

function hintForDecodeError(message: string): string[] {
  return /cannot decode/i.test(message) ? [t('player.codecDecodeHint')] : [];
}

function updateMediaInfo(info: MediaInfo): void {
  mediaInfo.value = info;
  duration.value = Number.isFinite(info.duration) ? info.duration : 0;
}

function resetProgressTracking(): void {
  lastSavedBucket = -1;
  finishedSavedForId = null;
}

/**
 * Persist the current position (best-effort, mirroring the native
 * player's policy). The server derives the watching/watched status
 * from position+finished, so no separate played call is needed —
 * the old {played:true} shorthand also reset the saved position to
 * 0, which would have wiped the resume point on every play.
 */
function savePlaybackProgress(finished: boolean): void {
  const id = progressItemId || mediaId.value;
  if (!id || !browserPlayer || userStore.isGuest) return;
  if (finished) {
    if (finishedSavedForId === id) return;
    finishedSavedForId = id;
  } else if (finishedSavedForId === id) {
    return; // a teardown flush must not overwrite the finished write
  }
  const payload = buildProgressPayload(currentTime.value, duration.value, finished);
  if (payload.duration <= 0) return;
  void setMediaProgress(id, payload).catch((err) => {
    console.warn('[player] failed to save playback progress:', err);
  });
  if (!finished) lastSavedBucket = progressBucket(payload.position);
}

function onPageHideFlush(): void {
  savePlaybackProgress(false);
}

async function initializeBrowserPlayback(autoplay = false): Promise<void> {
  const id = mediaId.value;
  siblingEpisodes.value = [];
  if (!id) {
    error.value = t('player.invalidMediaId');
    loading.value = false;
    return;
  }

  loading.value = true;
  ready.value = false;
  statusMessage.value = t('player.loadingPlayer');
  rate.value = 1;
  progressItemId = id;
  resetProgressTracking();

  try {
    const item = await getMediaDetail(id);
    mediaTitle.value = typeof item.title === 'string' ? item.title : '';
    const rawStreamUrl = item['stream_url'] as string | undefined;
    streamUrl.value = rawStreamUrl ?? '';
    streamFileName.value = (item['file_name'] as string | undefined) ?? '';

    if (!rawStreamUrl) {
      error.value = t('player.noStream');
      return;
    }

    await nextTick();
    const canvas = canvasEl.value;
    if (!canvas) {
      error.value = t('player.browserPlaybackFailed');
      return;
    }

    const { AudioSession, Player } = await import('@fyom-org/liberika-web');
    const audioSession = new AudioSession();
    const player = await Player.create({ canvas, audioSession });
    browserPlayer = player;

    player.addEventListener('loaded', (event) =>
      updateMediaInfo((event as CustomEvent<MediaInfo>).detail)
    );
    player.addEventListener('timeupdate', (event) => {
      const seconds = (event as CustomEvent<number>).detail;
      if (Number.isFinite(seconds)) {
        currentTime.value = seconds;
        if (shouldSaveProgress(lastSavedBucket, seconds)) savePlaybackProgress(false);
      }
    });
    player.addEventListener('play', () => {
      playing.value = true;
      statusMessage.value = '';
      pokeControls();
    });
    player.addEventListener('pause', () => {
      playing.value = false;
      savePlaybackProgress(false);
      showControls();
    });
    player.addEventListener('ended', () => {
      playing.value = false;
      currentTime.value = duration.value;
      savePlaybackProgress(true);
      showControls();
      const next = nextEpisode.value;
      if (next) void goToEpisode(next.id);
    });
    player.addEventListener('error', (event) => {
      error.value = errorMessage((event as CustomEvent<Error>).detail, t('player.playbackFailed'));
      capabilityHints.value = hintForDecodeError(error.value);
    });
    player.addEventListener('stats', (event) => {
      const until = (event as CustomEvent<PlayerStats>).detail?.videoBufferedUntil;
      if (typeof until === 'number' && Number.isFinite(until)) bufferedUntil.value = until;
    });

    const info = await player.open(resolveResourceUrl(rawStreamUrl));
    updateMediaInfo(info);
    await loadExternalSubtitles(player);
    const chosenAudio = pickDefaultAudioTrack(audioTracks.value, {
      originLanguage: item.language,
      preferredAudioLangs: userStore.preferredAudioLangs,
      locale: locale.value,
    });
    if (chosenAudio && chosenAudio.id !== info.audioTrack) {
      try {
        await player.selectAudio(chosenAudio.id);
      } catch (err) {
        console.warn('[player] failed to apply default audio track:', err);
      }
    }
    // Resume where the viewer left off (progress written by any
    // client). Best-effort: a failed read/seek starts from the top.
    try {
      const saved = await getMediaProgressSilent(id);
      const target = resumePosition(saved);
      if (target !== null) {
        await player.seek(target);
        currentTime.value = target;
        lastSavedBucket = progressBucket(target);
      }
    } catch (err) {
      console.warn('[player] failed to resume saved position:', err);
    }
    ready.value = true;
    statusMessage.value = t('player.readyToPlay');
    if (item.type === 'episode' && item.show_id) {
      void fetchSiblingEpisodes(item.show_id, id);
    }
    if (autoplay) {
      await player.play();
    }
  } catch (err) {
    console.error('[player] failed to initialize Liberika playback:', err);
    error.value = errorMessage(err, t('player.browserPlaybackFailed'));
    capabilityHints.value = hintForDecodeError(error.value);
  } finally {
    loading.value = false;
  }
}

async function destroyBrowserPlayer(replaceCanvas: boolean): Promise<void> {
  // Flush the position for the item this player was opened for
  // before any state resets (episode switches already changed the
  // route, so progressItemId — not mediaId — names the target).
  savePlaybackProgress(false);
  const player = browserPlayer;
  browserPlayer = null;
  ready.value = false;
  playing.value = false;
  mediaInfo.value = null;
  externalSubtitles.value = [];
  selectedExternalIndex.value = null;
  externalSubtitleTexts.clear();
  currentTime.value = 0;
  duration.value = 0;
  bufferedUntil.value = 0;
  scrubbing.value = false;
  controlsVisible.value = true;
  clearIdleTimer();
  if (clickTimer) {
    clearTimeout(clickTimer);
    clickTimer = undefined;
  }
  await exitPictureInPictureMode();
  rate.value = 1;

  if (player) {
    try {
      await player.destroy();
    } catch (err) {
      console.warn('[player] failed to destroy Liberika player:', err);
    }
  }

  if (replaceCanvas) {
    canvasKey.value += 1;
  }
}

async function fetchSiblingEpisodes(showId: string, forId: string): Promise<void> {
  try {
    const episodes = await getEpisodes(showId);
    if (mediaId.value !== forId) return;
    siblingEpisodes.value = episodes;
  } catch {
    // Prev/next navigation is best-effort: a failed list hides it.
    if (mediaId.value === forId) siblingEpisodes.value = [];
  }
}

async function goToEpisode(id: string): Promise<void> {
  if (!id || id === mediaId.value || switchingEpisode) return;
  switchingEpisode = true;
  try {
    await router.replace(`/play/${id}`);
    await destroyBrowserPlayer(true);
    await initializeBrowserPlayback(true);
  } finally {
    switchingEpisode = false;
  }
}

function reloadCurrentMedia(): void {
  error.value = '';
  loading.value = true;

  void (async () => {
    await destroyBrowserPlayer(true);
    await initializeBrowserPlayback();
  })();
}

async function launchExternalFromPlayer(): Promise<void> {
  if (userStore.isGuest) return;
  if (externalBusy.value) return;
  if (!mediaId.value) return;
  externalBusy.value = true;
  try {
    await playExternalMedia(mediaId.value);
    error.value = '';
    await router.replace('/media/' + mediaId.value);
  } catch (err) {
    error.value = errorMessage(err, t('api_error.playback_launch_failed'));
  } finally {
    externalBusy.value = false;
  }
}

function copyStreamUrl(): void {
  if (!streamUrl.value) return;
  if (navigator.clipboard) {
    // Copy the absolute URL: the raw value is a same-origin relative
    // path that external players (mpv, VLC) cannot resolve.
    void navigator.clipboard.writeText(absoluteResourceUrl(streamUrl.value)).catch(function () {
      return undefined;
    });
  }
}

function downloadOriginal(): void {
  if (!streamUrl.value) return;
  const anchor = document.createElement('a');
  anchor.href = absoluteResourceUrl(streamUrl.value);
  // Name the download after the original file (falling back to the
  // title); an empty download attribute would save as "stream.<ext>".
  anchor.download = streamFileName.value || mediaTitle.value;
  anchor.click();
}

async function togglePlayback(): Promise<void> {
  if (!browserPlayer || busy.value) return;

  busy.value = true;
  try {
    if (playing.value) {
      await browserPlayer.pause();
    } else {
      await browserPlayer.play();
    }
  } catch (err) {
    error.value = errorMessage(err, t('player.playbackFailed'));
  } finally {
    busy.value = false;
  }
}

function clearIdleTimer(): void {
  if (idleTimer) {
    clearTimeout(idleTimer);
    idleTimer = undefined;
  }
}

function showControls(): void {
  clearIdleTimer();
  controlsVisible.value = true;
}

function pokeControls(): void {
  controlsVisible.value = true;
  clearIdleTimer();
  if (playing.value) {
    idleTimer = setTimeout(() => {
      if (playing.value) controlsVisible.value = false;
    }, 2600);
  }
}

function showGestureIndicator(
  kind: 'brightness' | 'volume' | 'seek' | 'speed',
  text: string
): void {
  gestureIndicator.value = { kind, text };
  clearTimeout(gestureIndicatorTimer);
}

function scheduleGestureIndicatorHide(): void {
  clearTimeout(gestureIndicatorTimer);
  gestureIndicatorTimer = window.setTimeout(() => {
    gestureIndicator.value = null;
  }, 900);
}

function onCanvasPointerDown(event: PointerEvent): void {
  // The touch drags as a finger's gesture; a mouse only holds, as its
  // drags belong to the seek bar.
  if (
    (event.pointerType !== 'touch' && event.pointerType !== 'mouse') ||
    gestureStart ||
    !canvasEl.value
  )
    return;
  if (event.pointerType === 'mouse' && event.button !== 0) return;
  // Clear any stale suppression (e.g. a cancelled gesture fired no click).
  suppressNextClick = false;
  const rect = canvasEl.value.getBoundingClientRect();
  gestureStart = {
    id: event.pointerId,
    touch: event.pointerType === 'touch',
    x: event.clientX,
    y: event.clientY,
    side: gestureSide(event.clientX, rect.left, rect.width),
    width: rect.width,
    startVolume: volume.value,
    startBrightness: brightness.value,
    startSeconds: currentTime.value,
  };
  gestureMode = 'pending';
  try {
    canvasEl.value.setPointerCapture(event.pointerId);
  } catch {
    // Capture is best-effort; moves outside the canvas just end the gesture.
  }
  clearTimeout(gestureTimer);
  gestureTimer = window.setTimeout(() => {
    void enterLongPressSpeed();
  }, LONG_PRESS_MS);
}

function onCanvasPointerMove(event: PointerEvent): void {
  if (!gestureStart || event.pointerId !== gestureStart.id) return;
  if (gestureMode === 'pending') {
    if (!exceedsTapThreshold(gestureStart.x, gestureStart.y, event.clientX, event.clientY)) return;
    // A mouse that moved is a click, not a hold: the hold ends and the
    // click on release plays or pauses.
    if (!gestureStart.touch) {
      clearTimeout(gestureTimer);
      gestureStart = null;
      gestureMode = 'none';
      return;
    }
    clearTimeout(gestureTimer);
    suppressNextClick = true;
    gestureMode =
      ready.value &&
      duration.value > 0 &&
      isHorizontalSwipe(gestureStart.x, gestureStart.y, event.clientX, event.clientY)
        ? 'seek'
        : gestureStart.side;
    if (gestureMode === 'seek') scrubbing.value = true;
  }
  if (gestureMode === 'seek') {
    scrubTime.value = seekForDrag(
      gestureStart.startSeconds,
      gestureStart.x,
      event.clientX,
      gestureStart.width,
      duration.value
    );
    const delta = scrubTime.value - gestureStart.startSeconds;
    showGestureIndicator(
      'seek',
      `${delta < 0 ? '-' : '+'}${formatTime(Math.abs(delta))} → ${formatTime(scrubTime.value)}`
    );
  } else if (gestureMode === 'left') {
    brightness.value = brightnessForDrag(
      gestureStart.startBrightness,
      gestureStart.y,
      event.clientY
    );
    showGestureIndicator('brightness', `${Math.round(brightness.value * 100)}%`);
  } else if (gestureMode === 'right') {
    applyVolume(volumeForDrag(gestureStart.startVolume, gestureStart.y, event.clientY));
    showGestureIndicator('volume', `${Math.round(volume.value * 100)}%`);
  }
}

function onCanvasPointerUp(event: PointerEvent): void {
  if (!gestureStart || event.pointerId !== gestureStart.id) return;
  clearTimeout(gestureTimer);
  const mode = gestureMode;
  gestureStart = null;
  gestureMode = 'none';
  if (mode === 'speed') {
    suppressNextClick = true;
    void applyPlaybackRate(rateBeforeLongPress);
    scheduleGestureIndicatorHide();
  } else if (mode === 'seek') {
    scrubbing.value = false;
    if (event.type !== 'pointercancel') void seekToSeconds(scrubTime.value);
    scheduleGestureIndicatorHide();
  } else if (mode === 'left' || mode === 'right') {
    scheduleGestureIndicatorHide();
  }
}

async function enterLongPressSpeed(): Promise<void> {
  if (!gestureStart || gestureMode !== 'pending' || !browserPlayer) return;
  gestureMode = 'speed';
  suppressNextClick = true;
  rateBeforeLongPress = rate.value;
  const target = longPressRate(rate.value);
  showGestureIndicator('speed', `${target}×`);
  if (target !== rate.value) await applyPlaybackRate(target);
}

function onStageClick(): void {
  if (suppressNextClick) {
    suppressNextClick = false;
    return;
  }
  if (clickTimer) return;
  clickTimer = setTimeout(() => {
    clickTimer = undefined;
    void togglePlayback();
  }, 220);
}

function onStageDoubleClick(): void {
  if (suppressNextClick) {
    suppressNextClick = false;
    clearTimeout(clickTimer);
    clickTimer = undefined;
    return;
  }
  if (clickTimer) {
    clearTimeout(clickTimer);
    clickTimer = undefined;
  }
  void toggleFullscreen();
}

async function seekToSeconds(seconds: number): Promise<void> {
  if (!browserPlayer || !Number.isFinite(seconds)) return;

  const clamped = Math.min(Math.max(0, seconds), duration.value || seconds);
  busy.value = true;
  try {
    await browserPlayer.seek(clamped);
    currentTime.value = clamped;
  } catch (err) {
    error.value = errorMessage(err, t('player.playbackFailed'));
  } finally {
    busy.value = false;
  }
}

async function skipBy(delta: number): Promise<void> {
  await seekToSeconds(currentTime.value + delta);
}

function seekTimeFromPointer(event: PointerEvent): number {
  const bar = seekBarEl.value;
  if (!bar || duration.value <= 0) return 0;

  const rect = bar.getBoundingClientRect();
  const ratio = Math.min(1, Math.max(0, (event.clientX - rect.left) / rect.width));
  return ratio * duration.value;
}

function onSeekPointerDown(event: PointerEvent): void {
  if (!ready.value) return;
  (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
  scrubbing.value = true;
  scrubTime.value = seekTimeFromPointer(event);
  pokeControls();
}

function onSeekPointerMove(event: PointerEvent): void {
  if (scrubbing.value) scrubTime.value = seekTimeFromPointer(event);
}

function onSeekPointerUp(): void {
  if (!scrubbing.value) return;
  scrubbing.value = false;
  void seekToSeconds(scrubTime.value);
}

function onSeekKeydown(event: KeyboardEvent): void {
  if (event.key === 'ArrowRight' || event.key === 'ArrowLeft') {
    event.preventDefault();
    event.stopPropagation();
    void skipBy(event.key === 'ArrowRight' ? 10 : -10);
  } else if (event.key === 'Home') {
    event.preventDefault();
    event.stopPropagation();
    void seekToSeconds(0);
  } else if (event.key === 'End') {
    event.preventDefault();
    event.stopPropagation();
    void seekToSeconds(duration.value);
  }
}

// The keys are heard at the window, so they work as soon as the page
// opens, without the stage taking the focus first. They leave the
// focused element alone when that is a control or a text field, which
// takes the arrows itself.
function onPlayerKeydown(event: KeyboardEvent): void {
  if (keyTargetTakesArrows()) return;
  if (event.key === 'ArrowRight' || event.key === 'ArrowLeft') {
    event.preventDefault();
    const held = arrowKeyDown(heldArrowKeys, event.key, event.repeat, keyHoldBoost);
    if (held === 'ignored') return;
    if (held === 'tap') {
      arrowPressedAt = performance.now();
      arrowStep = event.key === 'ArrowRight' ? 10 : -10;
    }
    if (keyHoldTimer === undefined) {
      keyHoldTimer = window.setTimeout(() => {
        keyHoldTimer = undefined;
        void enterKeyHoldSpeed();
      }, LONG_PRESS_MS);
    }
    return;
  }

  switch (event.key) {
    case ' ':
    case 'k':
      event.preventDefault();
      void togglePlayback();
      break;
    case 'ArrowUp':
      event.preventDefault();
      adjustVolumeWithHint(volume.value + 0.1);
      break;
    case 'ArrowDown':
      event.preventDefault();
      adjustVolumeWithHint(volume.value - 0.1);
      break;
    case 'f':
      void toggleFullscreen();
      break;
    case 'p':
      void togglePictureInPicture();
      break;
    case 'm':
      toggleMute();
      showVolumeIndicator();
      break;
    default:
      break;
  }
}

function onPlayerKeyUp(event: KeyboardEvent): void {
  if (event.key !== 'ArrowRight' && event.key !== 'ArrowLeft') return;
  event.preventDefault();
  if (!arrowKeyUp(heldArrowKeys, event.key)) return;
  // Released before the boost began and held for less than its delay:
  // a tap, which steps now. A hold's release steps nothing.
  const tap = !keyHoldBoost && performance.now() - arrowPressedAt < LONG_PRESS_MS;
  endKeyHoldSpeed();
  if (tap) void skipBy(arrowStep);
}

function keyTargetTakesArrows(): boolean {
  return focusTakesArrows(document.activeElement);
}

// adjustVolumeWithHint steps the volume and shows it, as a swipe on
// the right half of the canvas does.
function adjustVolumeWithHint(nextVolume: number): void {
  applyVolume(nextVolume);
  showVolumeIndicator();
}

function showVolumeIndicator(): void {
  showGestureIndicator('volume', `${Math.round(volume.value * 100)}%`);
  scheduleGestureIndicatorHide();
}

// endKeyHoldSpeed ends a held arrow's boost: a tap never boosted, a
// hold's rate returns to what it was.
function endKeyHoldSpeed(): void {
  clearTimeout(keyHoldTimer);
  keyHoldTimer = undefined;
  heldArrowKeys.clear();
  arrowPressedAt = 0;
  if (!keyHoldBoost) return;
  keyHoldBoost = false;
  void applyPlaybackRate(rateBeforeLongPress);
  scheduleGestureIndicatorHide();
}

async function enterKeyHoldSpeed(): Promise<void> {
  if (!browserPlayer || keyHoldBoost || heldArrowKeys.size === 0) return;
  keyHoldBoost = true;
  rateBeforeLongPress = rate.value;
  const target = longPressRate(rate.value);
  showGestureIndicator('speed', `${target}×`);
  if (target !== rate.value) await applyPlaybackRate(target);
}

function applyVolume(nextVolume: number): void {
  if (!browserPlayer || !Number.isFinite(nextVolume)) return;

  const clamped = Math.min(1, Math.max(0, nextVolume));
  if (clamped > 0) prevVolume = clamped;
  volume.value = clamped;
  browserPlayer.setVolume(clamped);
}

function setVolumeFromInput(event: Event): void {
  const target = event.target as HTMLInputElement;
  applyVolume(Number(target.value));
}

function toggleMute(): void {
  if (!browserPlayer) return;
  if (volume.value > 0) {
    prevVolume = volume.value;
    applyVolume(0);
  } else {
    applyVolume(prevVolume > 0 ? prevVolume : 1);
  }
}

async function selectAudioFromInput(event: Event): Promise<void> {
  const target = event.target as HTMLSelectElement;
  const id = Number(target.value);
  if (!browserPlayer || !Number.isInteger(id)) return;

  busy.value = true;
  try {
    await browserPlayer.selectAudio(id);
    mediaInfo.value = browserPlayer.info;
  } catch (err) {
    error.value = errorMessage(err, t('player.playbackFailed'));
  } finally {
    busy.value = false;
  }
}

async function selectSubtitleFromInput(event: Event) {
  const target = event.target as HTMLSelectElement;
  const value = target.value;
  if (!browserPlayer) return;

  const player = browserPlayer;
  const previousExternalIndex = selectedExternalIndex.value;
  const previousId = mediaInfo.value?.subtitleTrack ?? null;
  const wasPlaying = playing.value;

  busy.value = true;
  try {
    if (value.startsWith('ext:')) {
      const index = Number(value.slice('ext:'.length));
      if (!Number.isInteger(index)) return;
      await applyExternalSubtitle(player, index);
    } else {
      const id = value === 'off' ? null : Number(value);
      if (id !== null && !Number.isInteger(id)) return;
      selectedExternalIndex.value = null;
      await player.selectSubtitle(id);
      mediaInfo.value = player.info;
    }
  } catch (err) {
    // A failed switch can pause playback and clear the worker's active
    // subtitle before throwing. Roll back to the previous selection
    // (external script or embedded track) instead of tearing down.
    console.warn('[player] subtitle switch failed, rolling back:', err);
    try {
      if (previousExternalIndex !== null) {
        await applyExternalSubtitle(player, previousExternalIndex);
      } else {
        selectedExternalIndex.value = null;
        await player.selectSubtitle(previousId);
        mediaInfo.value = player.info;
      }
      if (wasPlaying) await player.play();
      statusMessage.value = t('player.subtitleSwitchFailed');
    } catch (rollbackErr) {
      console.error('[player] subtitle rollback failed:', rollbackErr);
      error.value = errorMessage(rollbackErr, t('player.playbackFailed'));
    }
  } finally {
    busy.value = false;
  }
}

async function applyExternalSubtitle(player: LiberikaPlayer, index: number): Promise<void> {
  let text = externalSubtitleTexts.get(index);
  if (text === undefined) {
    text = await getExternalSubtitleText(mediaId.value, index);
    externalSubtitleTexts.set(index, text);
  }
  // Liberika loads the script as the active subtitle source (ASS/SSA/SRT/VTT
  // text); re-adding a cached script restores it after an embedded track
  // was selected in between.
  await player.addSubtitle(text);
  selectedExternalIndex.value = index;
}

async function loadExternalSubtitles(player: LiberikaPlayer): Promise<void> {
  // Best-effort: external sidecars are optional, failures must not block playback.
  try {
    externalSubtitles.value = await getExternalSubtitles(mediaId.value);
  } catch (err) {
    console.warn('[player] failed to list external subtitles:', err);
    externalSubtitles.value = [];
  }
  // External sidecars always outrank embedded tracks: apply the picked
  // external subtitle even though liberika preselects the first embedded
  // ASS track on open. A failure here leaves that preselection untouched.
  const defaultSub = pickDefaultExternalSubtitle(
    externalSubtitles.value,
    locale.value,
    userStore.preferredSubtitleLangs
  );
  if (defaultSub) {
    try {
      await applyExternalSubtitle(player, defaultSub.index);
    } catch (err) {
      console.warn('[player] failed to apply default external subtitle:', err);
    }
    return;
  }
  // No external sidecar chosen: fall back to the embedded default pick
  // (user preference, default flag, locale, first ASS/SSA track).
  const embedded = pickDefaultEmbeddedSubtitle(subtitleTracks.value, {
    preferredSubtitleLangs: userStore.preferredSubtitleLangs,
    locale: locale.value,
  });
  if (embedded) {
    if (embedded.id !== mediaInfo.value?.subtitleTrack) {
      try {
        await player.selectSubtitle(embedded.id);
        mediaInfo.value = player.info;
      } catch (err) {
        console.warn('[player] failed to apply default embedded subtitle:', err);
      }
    }
  }
}
function reportControlFailure(err: unknown): void {
  console.warn('[player] control action failed:', err);
  statusMessage.value = t('player.controlFailed');
}

async function toggleFullscreen(): Promise<void> {
  const shell = playerShellEl.value;
  if (!shell) return;

  try {
    if (fullscreenElement() === shell) {
      await exitFullscreen();
    } else {
      await enterFullscreen(shell);
      // Fullscreen alone stays in the current orientation on handhelds;
      // lock landscape (best-effort: unsupported on iOS, rejected when
      // the system rotation is locked).
      await lockLandscapeOnCoarsePointer();
    }
  } catch (err) {
    reportControlFailure(err);
  }
}

function onFullscreenChange(): void {
  const wasFullscreen = isFullscreen.value;
  isFullscreen.value = fullscreenElement() === playerShellEl.value;
  if (wasFullscreen && !isFullscreen.value) unlockOrientation();
}

async function applyPlaybackRate(nextRate: number): Promise<void> {
  if (!browserPlayer || !Number.isFinite(nextRate)) return;
  try {
    await browserPlayer.setRate(nextRate);
    rate.value = nextRate;
  } catch (err) {
    reportControlFailure(err);
  }
}

async function setRateFromInput(event: Event): Promise<void> {
  const target = event.target as HTMLSelectElement;
  await applyPlaybackRate(Number(target.value));
}

async function seekToChapter(event: Event): Promise<void> {
  const target = event.target as HTMLSelectElement;
  const chapter = chapters.value[Number(target.value)];
  if (!browserPlayer || !chapter || busy.value) return;

  busy.value = true;
  try {
    await browserPlayer.seek(chapter.start);
    currentTime.value = chapter.start;
  } catch (err) {
    reportControlFailure(err);
  } finally {
    busy.value = false;
  }
}

async function captureScreenshot(): Promise<void> {
  if (!browserPlayer || busy.value) return;

  busy.value = true;
  try {
    const blob = await browserPlayer.capture();
    const safeTitle = (mediaTitle.value || mediaId.value || 'frame').replace(/[/:*?"<>|]/g, '_');
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `${safeTitle}-${Math.floor(currentTime.value)}s.png`;
    link.click();
    URL.revokeObjectURL(url);
  } catch (err) {
    reportControlFailure(err);
  } finally {
    busy.value = false;
  }
}

type DocumentPiP = {
  requestWindow: (options?: { width: number; height: number }) => Promise<Window>;
};

function getDocumentPiP(): DocumentPiP | undefined {
  const candidate = (document as Document & { documentPictureInPicture?: unknown })
    .documentPictureInPicture;
  return candidate as DocumentPiP | undefined;
}

function restoreCanvasFromPiP(): void {
  const canvas = canvasEl.value;
  if (canvas && pipCanvasParent) {
    canvas.style.cssText = '';
    pipCanvasParent.appendChild(canvas);
  }
  pipCanvasParent = null;
  pipWindow = null;
  if (!pipVideoEl) pipActive.value = false;
}

function stopVideoPiP(): void {
  if (pipStream) {
    pipStream.getTracks().forEach((track) => track.stop());
    pipStream = null;
  }
  if (pipVideoEl) {
    pipVideoEl.srcObject = null;
    pipVideoEl = null;
  }
  if (!pipWindow) pipActive.value = false;
}

async function exitPictureInPictureMode(): Promise<void> {
  try {
    if (pipWindow) {
      const win = pipWindow;
      restoreCanvasFromPiP();
      win.close();
    }
    if (document.pictureInPictureElement) {
      await document.exitPictureInPicture();
    }
  } catch (err) {
    console.warn('[player] failed to exit picture-in-picture:', err);
  } finally {
    stopVideoPiP();
    pipActive.value = false;
  }
}

async function enterDocumentPiP(canvas: HTMLCanvasElement): Promise<void> {
  const docPip = getDocumentPiP();
  if (!docPip) throw new Error('Document Picture-in-Picture unsupported');

  pipCanvasParent = canvas.parentElement;
  const width = Math.min(854, canvas.clientWidth || 854);
  const height = Math.max(180, Math.round(canvas.clientHeight || (width * 9) / 16));
  pipWindow = await docPip.requestWindow({ width, height });
  pipWindow.document.body.style.margin = '0';
  pipWindow.document.body.style.background = '#000';
  canvas.style.width = '100%';
  canvas.style.height = '100%';
  pipWindow.document.body.appendChild(canvas);
  pipActive.value = true;
  pipWindow.addEventListener('pagehide', restoreCanvasFromPiP, { once: true });
  // Clicks in the PiP document cannot unlock the opener document's
  // AudioContext through its own gesture listeners; retry resume here.
  const resumeOnGesture = () => {
    if (browserPlayer && !playing.value) {
      void browserPlayer.play().catch(() => {});
    }
  };
  pipWindow.addEventListener('pointerdown', resumeOnGesture, true);
  pipWindow.addEventListener('click', resumeOnGesture, true);
}

async function enterVideoPiP(canvas: HTMLCanvasElement): Promise<void> {
  if (typeof canvas.captureStream !== 'function') {
    throw new Error('Canvas captureStream unsupported');
  }

  const video = document.createElement('video');
  video.muted = true;
  video.playsInline = true;
  pipVideoEl = video;
  pipStream = canvas.captureStream(60);
  video.srcObject = pipStream;
  video.addEventListener('leavepictureinpicture', stopVideoPiP, { once: true });
  await video.play();
  await video.requestPictureInPicture();
  pipActive.value = true;
}

function canUseVideoPiP(): boolean {
  return (
    'pictureInPictureEnabled' in document &&
    document.pictureInPictureEnabled !== false &&
    typeof HTMLVideoElement !== 'undefined' &&
    'requestPictureInPicture' in HTMLVideoElement.prototype
  );
}

async function togglePictureInPicture(): Promise<void> {
  if (busy.value) return;

  if (pipActive.value) {
    await exitPictureInPictureMode();
    return;
  }

  const canvas = canvasEl.value;
  if (!canvas || !browserPlayer) return;

  busy.value = true;
  try {
    // Prefer video PiP: the main document stays visible, so Liberika's
    // rAF tick loop and WebAudio clock keep running. Document PiP hides
    // the opener document, which freezes rAF and can suspend the
    // AudioContext (perceived as pause), and clicks inside the PiP
    // window cannot unlock audio in the opener document.
    if (canUseVideoPiP()) {
      try {
        await enterVideoPiP(canvas);
        return;
      } catch (err) {
        console.warn('[player] video PiP failed, falling back:', err);
        stopVideoPiP();
      }
    }
    await enterDocumentPiP(canvas);
  } catch (err) {
    console.warn('[player] failed to enter picture-in-picture:', err);
    stopVideoPiP();
    restoreCanvasFromPiP();
    statusMessage.value = t('player.pictureInPictureUnsupported');
  } finally {
    busy.value = false;
  }
}

function formatTime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return '0:00';

  const totalSeconds = Math.floor(seconds);
  const hours = Math.floor(totalSeconds / 3600);
  const minutes = Math.floor((totalSeconds % 3600) / 60);
  const remainingSeconds = totalSeconds % 60;
  const mm = hours > 0 ? String(minutes).padStart(2, '0') : String(minutes);
  const ss = String(remainingSeconds).padStart(2, '0');

  return hours > 0 ? `${hours}:${mm}:${ss}` : `${mm}:${ss}`;
}

function formatTrackLabel(track: Track): string {
  const parts = [track.name, track.language, track.codec].filter(Boolean);
  return parts.length > 0 ? parts.join(' · ') : `#${track.id}`;
}

function formatExternalSubtitleLabel(sub: ExternalSubtitle): string {
  const parts = [sub.language, sub.title].filter(Boolean);
  if (sub.default) parts.push(t('player.subtitleDefault'));
  if (sub.forced) parts.push(t('player.subtitleForced'));
  if (sub.hearing_impaired) parts.push(t('player.subtitleHearingImpaired'));
  return parts.length > 0 ? parts.join(' · ') : sub.file_name;
}

onMounted(async () => {
  document.addEventListener('fullscreenchange', onFullscreenChange);
  window.addEventListener('pagehide', onPageHideFlush);
  window.addEventListener('keydown', onPlayerKeydown);
  window.addEventListener('keyup', onPlayerKeyUp);
  window.addEventListener('blur', endKeyHoldSpeed);
  const missing = [...probePlaybackCapability().missing];
  if (missing.length === 0) {
    const workerWebGL2 = await probeWebGL2InWorker();
    if (!workerWebGL2) {
      missing.push('webgl2');
    }
  }
  if (missing.length > 0) {
    error.value = t('player.capabilityMissing', { missing: missing.join(', ') });
    capabilityHints.value = hintsForMissing(missing as MissingCapability[]);
    if (!isDesktop) {
      try {
        const item = await getMediaDetail(mediaId.value);
        streamUrl.value = (item['stream_url'] as string | undefined) ?? '';
        streamFileName.value = (item['file_name'] as string | undefined) ?? '';
      } catch {
        streamUrl.value = '';
        streamFileName.value = '';
      }
    }
    return;
  }
  void initializeBrowserPlayback();
});

onBeforeUnmount(() => {
  document.removeEventListener('fullscreenchange', onFullscreenChange);
  window.removeEventListener('pagehide', onPageHideFlush);
  window.removeEventListener('keydown', onPlayerKeydown);
  window.removeEventListener('keyup', onPlayerKeyUp);
  window.removeEventListener('blur', endKeyHoldSpeed);
  clearTimeout(gestureTimer);
  clearTimeout(keyHoldTimer);
  void destroyBrowserPlayer(false);
});
</script>

<style scoped>
.player-view {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: 60vh;
  padding: 24px;
}

.error-state {
  text-align: center;
  max-width: 480px;
}

.error-state h1 {
  font-size: 20px;
  margin-bottom: 8px;
}

.error-state p {
  color: var(--text-muted, #999);
  margin-bottom: 16px;
}
.capability-hint {
  margin-top: 4px;
}

.error-actions {
  display: flex;
  gap: 12px;
  justify-content: center;
  flex-wrap: wrap;
}

.error-btn,
.error-link {
  padding: 8px 16px;
  border-radius: 8px;
  font-size: 14px;
  text-decoration: none;
  cursor: pointer;
}

.error-btn {
  background: var(--accent, #3b82f6);
  color: #fff;
  border: none;
}

.error-actions svg {
  width: 16px;
  height: 16px;
  flex: none;
}

.error-btn:disabled,
.icon-btn:disabled,
.pill-select:disabled {
  cursor: not-allowed;
  opacity: 0.45;
}

.error-link {
  background: transparent;
  color: var(--accent, #3b82f6);
  border: 1px solid var(--accent, #3b82f6);
}

.spinner {
  display: inline-block;
  width: 20px;
  height: 20px;
  border: 2px solid var(--text-muted, #999);
  border-top-color: var(--accent, #3b82f6);
  border-radius: 50%;
  animation: spin 0.8s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

.browser-player {
  width: min(1280px, 100%);
}

.browser-player:fullscreen {
  width: 100%;
  height: 100%;
  background: #000;
}

.browser-player:fullscreen .stage {
  height: 100%;
  border-radius: 0;
  box-shadow: none;
}

.stage {
  position: relative;
  overflow: hidden;
  height: min(72vh, 760px);
  background: #000;
  border-radius: 16px;
  box-shadow: 0 24px 60px rgb(0 0 0 / 45%);
  outline: none;
}

.stage:focus-visible {
  outline: 2px solid var(--accent, #3b82f6);
  outline-offset: 3px;
}

.stage.controls-hidden {
  cursor: none;
}

.stage.controls-hidden .top-bar,
.stage.controls-hidden .bottom-bar,
.stage.controls-hidden .status-chip {
  opacity: 0;
  pointer-events: none;
}

.video-canvas {
  position: absolute;
  inset: 0;
  display: block;
  width: 100%;
  height: 100%;
  /* Without this the browser claims vertical drags as scrolls and cancels
     the pointer stream after a few px, so brightness/volume swipes only
     nudge the value per stroke instead of following the finger. */
  touch-action: none;
}

.top-bar {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  z-index: 3;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 14px 16px;
  color: #fff;
  background: linear-gradient(to bottom, rgb(0 0 0 / 55%), transparent);
  pointer-events: none;
  transition: opacity 0.25s ease;
}

.top-bar a {
  pointer-events: auto;
}

.media-title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  font-size: 15px;
  font-weight: 600;
  text-overflow: ellipsis;
  text-shadow: 0 1px 8px rgb(0 0 0 / 60%);
  white-space: nowrap;
}

.decoder-chip {
  flex: 0 0 auto;
  padding: 3px 9px;
  border: 1px solid rgb(255 255 255 / 35%);
  border-radius: 999px;
  background: rgb(0 0 0 / 35%);
  backdrop-filter: blur(6px);
  font-size: 11px;
  letter-spacing: 0.04em;
  text-transform: uppercase;
}

.center-play {
  position: absolute;
  inset: 0;
  z-index: 2;
  display: grid;
  place-items: center;
  width: 76px;
  height: 76px;
  margin: auto;
  border: 1px solid rgb(255 255 255 / 35%);
  border-radius: 50%;
  background: rgb(0 0 0 / 45%);
  backdrop-filter: blur(8px);
  color: #fff;
  cursor: pointer;
  transition:
    transform 0.15s ease,
    background 0.15s ease;
}

.center-play:hover {
  background: var(--accent, #3b82f6);
  transform: scale(1.06);
}

.center-play svg {
  width: 34px;
  height: 34px;
  margin-left: 4px;
}

.icon-btn {
  display: grid;
  flex: 0 0 auto;
  place-items: center;
  width: 40px;
  height: 40px;
  padding: 0;
  border: none;
  border-radius: 50%;
  background: transparent;
  color: #fff;
  cursor: pointer;
  text-decoration: none;
  transition:
    background 0.15s ease,
    opacity 0.15s ease;
}

.icon-btn:hover {
  background: rgb(255 255 255 / 14%);
}

.icon-btn:focus-visible {
  outline: 2px solid #fff;
  outline-offset: 1px;
}

.icon-btn svg {
  width: 22px;
  height: 22px;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.8;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.topbar-btn {
  background: rgb(0 0 0 / 35%);
  backdrop-filter: blur(6px);
}

.canvas-overlay {
  position: absolute;
  inset: 0;
  z-index: 5;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
  color: #fff;
  background: rgb(0 0 0 / 55%);
}

.brightness-overlay {
  position: absolute;
  inset: 0;
  background: #000;
  pointer-events: none;
}

.gesture-chip {
  pointer-events: none;
  position: absolute;
  top: 76px;
  left: 50%;
  z-index: 4;
  display: flex;
  gap: 8px;
  align-items: center;
  padding: 6px 14px;
  border: 1px solid rgb(255 255 255 / 20%);
  border-radius: 999px;
  background: rgb(0 0 0 / 65%);
  backdrop-filter: blur(8px);
  color: #fff;
  font-size: 13px;
  transform: translateX(-50%);
}

.status-chip {
  position: absolute;
  bottom: 104px;
  left: 50%;
  z-index: 4;
  max-width: 90%;
  padding: 6px 14px;
  border: 1px solid rgb(255 255 255 / 20%);
  border-radius: 999px;
  background: rgb(0 0 0 / 65%);
  backdrop-filter: blur(8px);
  color: #fff;
  font-size: 13px;
  text-align: center;
  transform: translateX(-50%);
  transition: opacity 0.25s ease;
}

.bottom-bar {
  position: absolute;
  right: 0;
  bottom: 0;
  left: 0;
  z-index: 3;
  padding: 12px 14px 12px;
  color: #fff;
  background: linear-gradient(to top, rgb(0 0 0 / 72%), rgb(0 0 0 / 25%) 70%, transparent);
  transition: opacity 0.25s ease;
}

.seek-bar {
  position: relative;
  display: flex;
  align-items: center;
  height: 20px;
  cursor: pointer;
  touch-action: none;
}

.seek-bar:focus-visible {
  outline: none;
}

.seek-bar.disabled {
  opacity: 0.5;
  pointer-events: none;
}

.seek-track {
  position: relative;
  width: 100%;
  height: 5px;
  border-radius: 999px;
  background: rgb(255 255 255 / 22%);
  transition: height 0.15s ease;
}

.seek-bar:hover .seek-track,
.seek-bar:focus-visible .seek-track {
  height: 8px;
}

.seek-buffered {
  position: absolute;
  top: 0;
  bottom: 0;
  left: 0;
  border-radius: inherit;
  background: rgb(255 255 255 / 35%);
}

.seek-progress {
  position: relative;
  height: 100%;
  border-radius: inherit;
  background: var(--accent, #3b82f6);
}

.seek-knob {
  position: absolute;
  top: 50%;
  right: -7px;
  width: 14px;
  height: 14px;
  border-radius: 50%;
  background: #fff;
  box-shadow: 0 1px 6px rgb(0 0 0 / 50%);
  transform: translateY(-50%) scale(0);
  transition: transform 0.15s ease;
}

.seek-bar:hover .seek-knob,
.seek-bar:focus-visible .seek-knob {
  transform: translateY(-50%) scale(1);
}

.seek-tooltip {
  position: absolute;
  bottom: 24px;
  padding: 3px 8px;
  border-radius: 6px;
  background: rgb(0 0 0 / 75%);
  color: #fff;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  pointer-events: none;
  transform: translateX(-50%);
  white-space: nowrap;
}

.controls-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 12px;
  margin-top: 2px;
}

.control-group {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px;
}

.time-readout {
  margin: 0 6px;
  color: rgb(255 255 255 / 85%);
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.volume-group {
  display: flex;
  align-items: center;
}

.volume-slider {
  width: 0;
  height: 4px;
  margin: 0;
  border-radius: 999px;
  background: rgb(255 255 255 / 30%);
  opacity: 0;
  transition:
    width 0.2s ease,
    opacity 0.2s ease,
    margin 0.2s ease;
  -webkit-appearance: none;
  appearance: none;
}

.volume-group:hover .volume-slider,
.volume-group:focus-within .volume-slider {
  width: 84px;
  margin-right: 6px;
  opacity: 1;
}

.volume-slider::-webkit-slider-thumb {
  width: 12px;
  height: 12px;
  border: none;
  border-radius: 50%;
  background: #fff;
  -webkit-appearance: none;
  appearance: none;
}

.volume-slider::-moz-range-thumb {
  width: 12px;
  height: 12px;
  border: none;
  border-radius: 50%;
  background: #fff;
}

.pill-select {
  max-width: 190px;
  padding: 6px 10px;
  border: 1px solid rgb(255 255 255 / 20%);
  border-radius: 999px;
  background: rgb(255 255 255 / 12%);
  color: #fff;
  font-size: 13px;
  cursor: pointer;
}

.pill-select option {
  color: #111;
}

@media (hover: none) {
  .volume-slider {
    width: 64px;
    margin-right: 6px;
    opacity: 1;
  }
}

@media (max-width: 640px) {
  .player-view {
    padding: 12px;
  }

  .stage {
    height: 62vh;
    border-radius: 12px;
  }

  .center-play {
    width: 60px;
    height: 60px;
  }

  .time-readout {
    font-size: 12px;
  }

  .pill-select {
    max-width: 132px;
  }

  .status-chip {
    bottom: 132px;
  }
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}
</style>
