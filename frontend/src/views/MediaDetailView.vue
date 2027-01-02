<template>
  <main v-if="item" class="detail-view media-detail">
    <div class="backdrop" aria-hidden="true">
      <img
        v-if="!backdropFailed && backdropUrl"
        :src="backdropUrl"
        alt=""
        @error="backdropFailed = true"
      />

      <div class="backdrop-overlay"></div>

      <div v-if="hasProgress" class="backdrop-progress">
        <div
          class="backdrop-progress-fill"
          :style="{ transform: `scaleX(${progressPercent / 100})` }"
        ></div>
      </div>
    </div>

    <div class="content">
      <router-link :to="backTarget" class="back-link">
        {{ backLabel }}
      </router-link>

      <div v-if="error" class="error-banner" role="alert">
        <span>{{ error }}</span>
        <button type="button" class="error-action" @click="reloadCurrentMedia">
          {{ $t('library.retry') }}
        </button>
      </div>

      <section class="hero-section">
        <div class="poster-wrap">
          <img
            v-if="posterUrl && !posterFailed"
            class="poster"
            :src="posterUrl"
            :alt="$t('library.poster', { title: item.title })"
            @error="posterFailed = true"
          />

          <div v-else class="poster-fallback" aria-hidden="true">
            {{ posterInitial }}
          </div>
        </div>

        <div class="meta">
          <img
            v-if="logoUrl && !logoFailed"
            class="logo-image"
            :src="logoUrl"
            :alt="$t('library.logo', { title: item.title })"
            @error="logoFailed = true"
          />

          <h1 class="title" :class="{ 'with-logo': logoUrl && !logoFailed }">
            {{ item.title }}
          </h1>

          <p v-if="item.tagline" class="tagline">
            {{ item.tagline }}
          </p>

          <div class="facts">
            <span v-if="item.year">{{ item.year }}</span>

            <span v-if="item.type === 'episode' && item.aired">{{
              formatDateForLocale(item.aired, item.aired)
            }}</span>

            <span v-if="item.mpaa" class="mpaa-badge">
              {{ item.mpaa }}
            </span>

            <span v-if="isFiniteNumber(item.rating)"> ★ {{ formatRating(item.rating) }} </span>

            <span v-if="isFiniteNumber(item.user_rating)" class="user-rating" title="User rating">
              ☆ {{ formatRating(item.user_rating) }}
            </span>

            <span v-if="item.duration">
              {{ formatDuration(item.duration) }}
            </span>

            <span class="type-badge">
              {{ typeLabel }}
            </span>
          </div>

          <div v-if="metadataChips.length > 0" class="movie-meta-row">
            <span
              v-for="chip in metadataChips"
              :key="chip.label + chip.value"
              class="meta-chip"
              :title="chip.label"
            >
              {{ chip.value }}
            </span>
          </div>

          <div v-if="dateChips.length > 0" class="movie-dates">
            <span v-for="chip in dateChips" :key="chip.label" class="date-chip">
              {{ chip.label }}: {{ chip.value }}
            </span>
          </div>

          <div v-if="externalLinks.length > 0" class="movie-meta-row external-ids">
            <component
              :is="link.url ? 'a' : 'span'"
              v-for="link in externalLinks"
              :key="link.provider"
              class="meta-chip external-id-chip"
              :href="link.url"
              :target="link.url ? '_blank' : undefined"
              :rel="link.url ? 'noopener noreferrer' : undefined"
              :title="link.value"
            >
              {{ link.label }} {{ link.value }}
            </component>
          </div>

          <div v-if="canPlayItem || canPlayShow" class="action-row">
            <router-link :to="`/play/${playTargetId}`" class="play-btn">
              <span class="play-text">{{ playLabel }}</span>
            </router-link>
            <button
              v-if="canExternal"
              :disabled="externalBusy"
              type="button"
              class="status-btn ext-toggle-btn"
              :class="{ active: showExternalPicker }"
              @click="toggleExternalPicker"
            >
              {{ $t('player.externalPlay') }}
            </button>
          </div>
          <p v-if="codecUnsupported && canPlayItem" class="codec-hint">
            {{ $t('player.codecUnsupportedHint') }}
          </p>

          <section
            v-if="versionOptions.length > 0"
            class="versions-section"
            aria-label="Media versions"
          >
            <button
              v-for="version in versionOptions"
              :key="version.id"
              type="button"
              class="status-btn version-btn"
              :class="{ active: selectedVersionId === version.id }"
              aria-label="Version"
              @click="selectVersion(version)"
            >
              {{ versionLabel(version) }}
            </button>
          </section>
          <section
            v-if="showExternalPicker && !userStore.isGuest"
            class="versions-section"
            aria-label="External players"
          >
            <button
              v-for="player in externalPlayers"
              :key="player.id"
              type="button"
              class="status-btn version-btn"
              :class="{ active: preferredPlayerId === player.id }"
              :disabled="externalBusy"
              @click="launchExternal(player.id)"
            >
              {{ player.name }}
            </button>
          </section>

          <p v-if="hasProgress && canPlayItem" class="resume-info">
            {{ resumeLabel }}
          </p>

          <section v-if="!userStore.isGuest" class="status-row" aria-label="Media status">
            <span class="status-label">
              {{ userStatus === STATUS_NONE ? $t('library.markAs') : $t('library.status') }}
            </span>
            <button
              v-for="status in statusOptions"
              :key="status.value"
              type="button"
              class="status-btn"
              :class="[status.className, { active: userStatus === status.value }]"
              :aria-pressed="userStatus === status.value"
              :disabled="statusSaving"
              @click="setStatus(status.value)"
            >
              {{ status.label }}
            </button>

            <button
              v-if="userStatus !== STATUS_NONE"
              type="button"
              class="status-btn clear-btn"
              :disabled="statusSaving"
              @click="setStatus(STATUS_NONE)"
            >
              {{ $t('library.clear') }}
            </button>
          </section>

          <p v-if="statusError" class="status-error" role="alert">
            {{ statusError }}
          </p>
        </div>
      </section>

      <section v-if="overviewDisplay.body" class="overview-section">
        <p v-if="overviewDisplay.lead" class="overview-lead">
          {{ overviewDisplay.lead }}
        </p>

        <p class="overview" :class="{ collapsed: !overviewExpanded && overviewNeedsExpand }">
          {{ overviewDisplay.body }}
        </p>

        <button
          v-if="overviewNeedsExpand"
          type="button"
          class="expand-btn"
          @click="overviewExpanded = !overviewExpanded"
        >
          {{ overviewExpanded ? $t('library.showLess') : $t('library.showMore') }}
        </button>
      </section>

      <section v-if="detailRows.length > 0" class="details-section">
        <h3 class="section-subtitle">{{ $t('library.details') }}</h3>

        <dl class="detail-rows">
          <div v-for="row in detailRows" :key="row.label" class="detail-row">
            <dt class="detail-label">{{ row.label }}</dt>
            <dd class="detail-values">
              <span v-for="(value, index) in row.values" :key="value + index" class="genre-tag">
                {{ value }}
              </span>
            </dd>
          </div>
        </dl>
      </section>

      <section v-if="item.type === 'episode'" class="episode-detail-section">
        <div v-if="prevEpisode || nextEpisode" class="episode-nav">
          <router-link v-if="prevEpisode" :to="`/media/${prevEpisode.id}`" class="episode-nav-btn">
            <span class="episode-nav-label">← {{ $t('library.previousEpisode') }}</span>
            <span class="episode-nav-title">{{ episodeNavText(prevEpisode) }}</span>
          </router-link>
          <span v-else class="episode-nav-btn is-disabled" aria-disabled="true">
            <span class="episode-nav-label">← {{ $t('library.previousEpisode') }}</span>
          </span>

          <h2 v-if="episodeCode" class="episode-detail-number">
            {{ episodeCode }}
          </h2>
          <span v-else />

          <router-link
            v-if="nextEpisode"
            :to="`/media/${nextEpisode.id}`"
            class="episode-nav-btn next"
          >
            <span class="episode-nav-label">{{ $t('library.nextEpisode') }} →</span>
            <span class="episode-nav-title">{{ episodeNavText(nextEpisode) }}</span>
          </router-link>
          <span v-else class="episode-nav-btn next is-disabled" aria-disabled="true">
            <span class="episode-nav-label">{{ $t('library.nextEpisode') }} →</span>
          </span>
        </div>

        <div v-if="episodeCode && !(prevEpisode || nextEpisode)" class="episode-detail-meta">
          <h2 v-if="episodeCode" class="episode-detail-number">
            {{ episodeCode }}
          </h2>
        </div>
      </section>

      <section v-if="showCast && visibleActors.length > 0" class="cast-section">
        <div class="section-header">
          <h3 class="section-subtitle">{{ $t('library.cast') }}</h3>
        </div>

        <div class="cast-list">
          <article
            v-for="actor in visibleActors"
            :key="actor.name + actor.role"
            class="cast-member"
          >
            <div class="cast-avatar" aria-hidden="true">
              <span>{{ getInitial(actor.name) }}</span>
              <img
                v-if="actor.thumb && !failedThumbs.has(thumbKey(actor))"
                :src="actor.thumb"
                alt=""
                loading="lazy"
                referrerpolicy="no-referrer"
                class="cast-avatar-img"
                @error="markThumbFailed(actor)"
              />
            </div>

            <div class="cast-info">
              <span class="cast-name">{{ actor.name }}</span>
              <span v-if="actor.role" class="cast-role">{{ actor.role }}</span>
            </div>
          </article>
        </div>
      </section>

      <section v-if="visibleGuestStars.length > 0" class="guest-stars">
        <div class="section-header">
          <h3 class="section-subtitle">{{ $t('library.guestStars') }}</h3>
        </div>

        <div class="cast-grid">
          <article
            v-for="guest in visibleGuestStars"
            :key="guest.name + guest.role"
            class="cast-card"
          >
            <div class="cast-avatar large" aria-hidden="true">
              <span>{{ getInitial(guest.name) }}</span>
              <img
                v-if="guest.thumb && !failedThumbs.has(thumbKey(guest))"
                :src="guest.thumb"
                alt=""
                loading="lazy"
                referrerpolicy="no-referrer"
                class="cast-avatar-img"
                @error="markThumbFailed(guest)"
              />
            </div>

            <div class="cast-name">{{ guest.name }}</div>
            <div v-if="guest.role" class="cast-role">{{ guest.role }}</div>
          </article>
        </div>
      </section>
      <section
        v-if="item.set_name || item.collection_number || item.set_overview"
        class="collection-section"
      >
        <h3 class="section-subtitle">{{ $t('library.collection') }}</h3>

        <div class="collection-info">
          <span v-if="item.set_name" class="collection-name">
            {{ item.set_name }}
          </span>

          <span v-if="item.collection_number" class="collection-number">
            {{ $t('library.tmdbCollectionId') }}{{ item.collection_number }}
          </span>
        </div>

        <p v-if="item.set_overview" class="collection-overview">
          {{ item.set_overview }}
        </p>
      </section>

      <EpisodeList v-if="item.type === 'show'" :show-id="item.id" class="episode-list" />
    </div>
  </main>

  <main v-else-if="loading" class="state-view">
    <div class="state-card">{{ $t('library.loadingMedia') }}</div>
  </main>

  <main v-else class="state-view">
    <div class="state-card">
      <h1>{{ $t('library.mediaNotFound') }}</h1>
      <p>{{ error || $t('library.mediaNotFoundDetail') }}</p>

      <div class="state-actions">
        <button type="button" class="state-btn" @click="reloadCurrentMedia">
          {{ $t('library.retry') }}
        </button>

        <router-link to="/library" class="state-link">
          {{ $t('library.backToLibrary') }}
        </router-link>
      </div>
    </div>
  </main>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { useI18n } from 'vue-i18n';
import {
  getContinueWatching,
  getEpisodes,
  getExternalPlayers,
  getMediaDetail,
  getMediaProgressSilent,
  playExternalMedia,
  setMediaStatus,
} from '@/api/library';
import type { ExternalPlayerInfo, MediaRatingItem } from '@/api/library';
import EpisodeList from '@/components/EpisodeList.vue';
import {
  defaultVersionID,
  findAdjacentEpisodes,
  formatEpisodeCode,
  resolveSeriesPlayTarget,
} from '@/lib/episodeNavigation';
import { externalIdLinks } from '@/lib/externalIds';
import { resolveOverviewDisplay } from '@/lib/overviewDisplay';
import { getSafeApiErrorMessage, isRecord } from '@/lib/api/errors';
import { resolveResourceUrl } from '@/lib/runtime/resource';
import { isDesktopMode } from '@/lib/runtime/env';
import { probeCodecSupport } from '@/lib/player/codecSupport';
import { useLocaleFormat } from '@/composables/useLocaleFormat';
import { useShowCast } from '@/composables/useShowCast';
import { useUserStore } from '@/stores/user';

const userStore = useUserStore();
const { showCast } = useShowCast();

interface CastMember {
  name: string;
  role?: string;
  thumb?: string;
}

interface MediaVersionItem {
  id: string;
  label: string;
  is_default?: boolean;
  video_width?: number;
  video_height?: number;
  video_codec?: string;
  audio_codec?: string;
  audio_channels?: number;
  subtitle_languages?: string[];
  stream_url?: string;
}

interface MediaItem {
  id: string;
  title: string;
  type: 'movie' | 'show' | 'episode' | string;
  year?: number;
  poster_url?: string;
  backdrop_url?: string;
  logo_url?: string;
  tagline?: string;
  overview?: string;
  outline?: string;
  rating?: number;
  user_rating?: number;
  duration?: number;
  video_codec?: string;
  audio_codec?: string;
  video_width?: number;
  video_height?: number;
  audio_channels?: number;
  mpaa?: string;
  custom_rating?: string;
  original_title?: string;
  language?: string;
  country_code?: string;
  release_date?: string;
  premiered?: string;
  end_date?: string;
  date_added?: string;
  playcount?: number;
  genres?: string[];
  ratings?: MediaRatingItem[];
  directors?: string[];
  credits?: string[];
  studios?: string[];
  countries?: string[];
  tags?: string[];
  versions?: MediaVersionItem[];
  actors?: CastMember[];
  guest_stars?: CastMember[];
  user_status?: MediaStatus;
  show_id?: string;
  season?: number;
  episode?: number;
  aired?: string;
  unique_ids?: Record<string, string>;
  set_name?: string;
  collection_number?: string | number;
  set_overview?: string;
}

interface ProgressState {
  position: number;
  duration: number;
  finished: boolean;
}

interface MetadataChip {
  label: string;
  value: string;
}

interface DateChip {
  label: string;
  value: string | number;
}

type MediaStatus = 'none' | 'want_to_watch' | 'watching' | 'watched' | 'dropped';

interface StatusOption {
  value: MediaStatus;
  label: string;
  className: string;
}

const STATUS_NONE: MediaStatus = 'none';
const STATUS_WANT: MediaStatus = 'want_to_watch';
const STATUS_WATCHING: MediaStatus = 'watching';
const STATUS_WATCHED: MediaStatus = 'watched';
const STATUS_DROPPED: MediaStatus = 'dropped';

const route = useRoute();
const { t } = useI18n();
// Phase 8: locale-aware duration formatting. Previously this view hand-rolled
// "1h 23m" strings which were English-only even when the UI was Japanese/Chinese.
// Phase 11: extended to also format date chips and play counts locale-aware.
const {
  formatDuration: formatDurationLocale,
  formatDate: formatDateForLocale,
  formatNumber,
} = useLocaleFormat();

const item = ref<MediaItem | null>(null);
const progress = ref<ProgressState | null>(null);

const loading = ref(true);
const error = ref('');
const statusError = ref('');
const statusSaving = ref(false);

const backdropFailed = ref(false);
const posterFailed = ref(false);
const logoFailed = ref(false);
const overviewExpanded = ref(false);
const siblingEpisodes = ref<MediaItem[]>([]);
const seriesEpisodes = ref<MediaItem[]>([]);
const seriesContinue = ref<MediaItem[]>([]);
const failedThumbs = ref<Set<string>>(new Set());

function thumbKey(actor: CastMember): string {
  return `${actor.name}|${actor.thumb ?? ''}`;
}

function markThumbFailed(actor: CastMember): void {
  failedThumbs.value = new Set(failedThumbs.value).add(thumbKey(actor));
}

const userStatus = ref(STATUS_NONE);
const selectedVersionId = ref('');
const externalPlayers = ref([] as ExternalPlayerInfo[]);
const showExternalPicker = ref(false);
const externalBusy = ref(false);
const preferredPlayerId = ref(localStorage.getItem('fyom-external-player') || '');
const versionOptions = computed(() => {
  const versions = item.value?.versions ?? [];
  return versions.length > 1 ? versions : [];
});
function versionLabel(version: MediaVersionItem): string {
  const parts: string[] = [version.label];
  if (version.video_width) {
    if (version.video_height) {
      parts.push(`${version.video_width}x${version.video_height}`);
    }
  }
  if (version.video_codec) {
    parts.push(version.video_codec.toUpperCase());
  }
  if (version.is_default) {
    parts.push(t('player.subtitleDefault'));
  }
  return parts.filter(Boolean).join(' · ');
}
// The play link binds item.id, so selecting a version retargets it;
// the backend canonicalizes progress and status to the default version.
function selectVersion(version: MediaVersionItem): void {
  selectedVersionId.value = version.id;
  if (item.value) {
    item.value.id = version.id;
  }
  void refreshCodecHint();
}

async function toggleExternalPicker(): Promise<void> {
  if (showExternalPicker.value) {
    showExternalPicker.value = false;
    return;
  }
  if (externalPlayers.value.length === 0) {
    try {
      const players = await getExternalPlayers();
      externalPlayers.value = players.filter(function (player) {
        return player.found;
      });
      if (externalPlayers.value.length === 0) {
        statusError.value = t('player.noExternalPlayer');
      }
    } catch {
      externalPlayers.value = [];
    }
  }
  showExternalPicker.value = true;
}

async function launchExternal(playerId: string): Promise<void> {
  if (externalBusy.value) return;
  if (userStore.isGuest) return;
  if (!item.value) return;
  externalBusy.value = true;
  try {
    await playExternalMedia(playTargetId.value, playerId);
    localStorage.setItem('fyom-external-player', playerId);
    preferredPlayerId.value = playerId;
    statusError.value = '';
  } catch (err) {
    statusError.value = getSafeApiErrorMessage(err, 'api_error.playback_launch_failed');
  } finally {
    externalBusy.value = false;
  }
}

let fetchGeneration = 0;

const statusOptions = computed<StatusOption[]>(() => [
  {
    value: STATUS_WANT,
    label: t('library.wantToWatch'),
    className: 'want',
  },
  {
    value: STATUS_WATCHING,
    label: t('library.watching'),
    className: 'watching',
  },
  {
    value: STATUS_WATCHED,
    label: t('library.watched'),
    className: 'watched',
  },
  {
    value: STATUS_DROPPED,
    label: t('library.dropped'),
    className: 'dropped',
  },
]);

const posterUrl = computed(() => resolveResourceUrl(item.value?.poster_url));
const backdropUrl = computed(() => resolveResourceUrl(item.value?.backdrop_url));
const logoUrl = computed(() => resolveResourceUrl(item.value?.logo_url));

const posterInitial = computed(() => getInitial(item.value?.title || 'F'));

const canPlayItem = computed(() => {
  return item.value?.type !== 'show';
});
const seriesPlayTargetId = computed(() => {
  if (item.value?.type !== 'show') return '';
  return resolveSeriesPlayTarget(item.value.id, seriesEpisodes.value, seriesContinue.value);
});
const seriesTargetInProgress = computed(() => {
  if (!seriesPlayTargetId.value) return false;
  return seriesContinue.value.some((entry) => entry.id === seriesPlayTargetId.value);
});
const canPlayShow = computed(() => {
  return item.value?.type === 'show' && seriesPlayTargetId.value !== '';
});
const playTargetId = computed(() => {
  if (canPlayShow.value) return seriesPlayTargetId.value;
  return item.value?.id ?? '';
});
const canExternal = computed(() => {
  if (!isDesktopMode()) {
    return false;
  }
  return canPlayItem.value || canPlayShow.value;
});
const codecUnsupported = ref(false);
let codecProbeRun = 0;
async function refreshCodecHint(): Promise<void> {
  const current = item.value;
  if (!current || !canPlayItem.value) {
    codecUnsupported.value = false;
    return;
  }
  const run = ++codecProbeRun;
  const version = current.versions?.find((v) => v.id === selectedVersionId.value);
  const result = await probeCodecSupport({
    videoCodec: version?.video_codec ?? current.video_codec,
    audioCodec: version?.audio_codec ?? current.audio_codec,
    width: version?.video_width ?? current.video_width,
    height: version?.video_height ?? current.video_height,
    audioChannels: version?.audio_channels ?? current.audio_channels,
  });
  if (run !== codecProbeRun) return;
  codecUnsupported.value = result.video === 'unsupported' || result.audio === 'unsupported';
}

const typeLabel = computed(() => {
  switch (item.value?.type) {
    case 'movie':
      return t('library.movie');
    case 'show':
      return t('library.show');
    case 'episode':
      return t('library.episode');
    default:
      return item.value?.type || t('library.media');
  }
});

const backTarget = computed(() => {
  if (item.value?.type === 'episode' && item.value.show_id) {
    return `/media/${item.value.show_id}`;
  }

  return '/library';
});

const backLabel = computed(() => {
  if (item.value?.type === 'episode' && item.value.show_id) {
    return t('library.backToShow');
  }

  return t('library.backToLibrary');
});

const metadataChips = computed<MetadataChip[]>(() => {
  const media = item.value;
  if (!media) return [];

  const chips: MetadataChip[] = [];

  if (media.original_title) {
    chips.push({
      label: t('library.originalTitle'),
      value: media.original_title,
    });
  }

  if (media.language) {
    chips.push({
      label: t('library.language'),
      value: media.language,
    });
  }

  if (media.country_code) {
    chips.push({
      label: t('library.countryCode'),
      value: media.country_code,
    });
  }

  if (media.custom_rating) {
    chips.push({
      label: t('library.customRating'),
      value: media.custom_rating,
    });
  }
  // MPAA is shown once, as the badge in the facts row above.

  return chips;
});

interface DetailRow {
  label: string;
  values: string[];
}

const detailRows = computed<DetailRow[]>(() => {
  const media = item.value;
  if (!media) return [];

  const rows: DetailRow[] = [];
  const add = (label: string, values?: string[]): void => {
    if (values && values.length > 0) rows.push({ label, values });
  };

  add(t('library.genres'), media.genres);
  if (media.ratings && media.ratings.length > 0) {
    rows.push({
      label: t('library.ratings'),
      values: media.ratings.map(
        (rating) =>
          `${rating.name} ${formatRating(rating.value)}${rating.max ? `/${formatRating(rating.max)}` : ''}${rating.votes ? ` (${formatNumber(rating.votes)})` : ''}`
      ),
    });
  }
  add(t('library.directors'), media.directors);
  add(t('library.writers'), media.credits);
  add(t('library.studios'), media.studios);
  add(t('library.countries'), media.countries);
  add(t('library.tags'), media.tags);

  return rows;
});

const dateChips = computed<DateChip[]>(() => {
  const media = item.value;
  if (!media) return [];

  const chips: DateChip[] = [];

  // Premiered is the fallback premiere/air date when the NFO has no
  // releasedate; episodes use their aired date in the facts row instead.
  const releaseDate =
    media.release_date || (media.type !== 'episode' ? media.premiered : undefined);
  if (releaseDate) {
    chips.push({
      label: t('library.released'),
      value: formatDateForLocale(releaseDate, releaseDate),
    });
  }

  if (media.end_date) {
    chips.push({
      label: t('library.end'),
      value: formatDateForLocale(media.end_date, media.end_date),
    });
  }

  if (media.date_added) {
    chips.push({
      label: t('library.added'),
      value: formatDateForLocale(media.date_added, media.date_added),
    });
  }

  if (media.playcount && media.playcount > 0) {
    chips.push({
      label: t('library.played'),
      value: t('library.playedCount', { n: formatNumber(media.playcount) }),
    });
  }

  return chips;
});

const visibleActors = computed(() => {
  return Array.isArray(item.value?.actors) ? item.value.actors.slice(0, 8) : [];
});

const visibleGuestStars = computed(() => {
  return Array.isArray(item.value?.guest_stars) ? item.value.guest_stars.slice(0, 12) : [];
});

const overviewDisplay = computed(() =>
  resolveOverviewDisplay(item.value?.overview, item.value?.outline)
);

const overviewNeedsExpand = computed(() => {
  return overviewDisplay.value.body.length > 280;
});

const externalLinks = computed(() =>
  item.value ? externalIdLinks(item.value.unique_ids, item.value.type) : []
);

const hasProgress = computed(() => {
  return Boolean(
    progress.value &&
    progress.value.position > 0 &&
    progress.value.duration > 0 &&
    !progress.value.finished
  );
});

const progressPercent = computed(() => {
  if (!progress.value?.duration) return 0;

  return Math.min((progress.value.position / progress.value.duration) * 100, 100);
});

const resumeLabel = computed(() => {
  if (!hasProgress.value || !progress.value) return '';

  const position = formatDuration(progress.value.position);
  const duration = formatDuration(progress.value.duration);

  return t('library.resumeFrom', { position, duration });
});

const playLabel = computed(() => {
  if (canPlayShow.value && seriesTargetInProgress.value) return t('library.resume');
  if (progress.value?.finished) return t('library.playAgain');
  if (hasProgress.value) return t('library.resume');
  return t('library.play');
});

const episodeCode = computed(() => (item.value ? formatEpisodeCode(item.value) : ''));

const adjacentEpisodes = computed(() => {
  const media = item.value;
  if (!media || media.type !== 'episode') return {};
  // getEpisodes lists the default version of each group, so anchor the
  // lookup on that row even while a non-default version is selected.
  return findAdjacentEpisodes(siblingEpisodes.value, defaultVersionID(media.id, media.versions));
});
const prevEpisode = computed(() => adjacentEpisodes.value.prev);
const nextEpisode = computed(() => adjacentEpisodes.value.next);

function episodeNavText(episode: MediaItem): string {
  const code = formatEpisodeCode(episode);
  return code ? `${code} · ${episode.title}` : episode.title;
}

watch(
  () => route.params.id,
  () => {
    void reloadCurrentMedia();
  },
  {
    immediate: true,
  }
);

async function reloadCurrentMedia(): Promise<void> {
  const id = route.params.id;

  if (typeof id !== 'string' || !id) {
    item.value = null;
    error.value = t('library.invalidMediaId');
    loading.value = false;
    return;
  }

  if (typeof window !== 'undefined') {
    window.scrollTo({
      top: 0,
      behavior: 'auto',
    });
  }

  await fetchMediaDetail(id);
}

async function fetchMediaDetail(id: string): Promise<void> {
  const generation = ++fetchGeneration;

  loading.value = true;
  error.value = '';
  statusError.value = '';
  item.value = null;
  siblingEpisodes.value = [];
  seriesEpisodes.value = [];
  seriesContinue.value = [];
  failedThumbs.value = new Set();
  progress.value = null;
  userStatus.value = STATUS_NONE;
  overviewExpanded.value = false;
  backdropFailed.value = false;
  posterFailed.value = false;
  logoFailed.value = false;

  try {
    const detail = await getMediaDetail(id);

    if (generation !== fetchGeneration) return;

    const normalizedItem = normalizeMediaItem(detail);

    item.value = normalizedItem;
    selectedVersionId.value =
      normalizedItem.versions?.find((version) => version.is_default)?.id || normalizedItem.id;
    userStatus.value = normalizeStatus(normalizedItem.user_status);
    void refreshCodecHint();

    if (normalizedItem.type !== 'show') {
      await fetchProgressSafely(id, generation);
    }
    if (normalizedItem.type === 'episode' && normalizedItem.show_id) {
      void fetchSiblingEpisodes(normalizedItem.show_id, generation);
    }
    if (normalizedItem.type === 'show') {
      void fetchSeriesPlayData(normalizedItem.id, generation);
    }
  } catch (unknownError) {
    if (generation !== fetchGeneration) return;

    console.error('[fyom] fetch media detail failed:', unknownError);
    error.value = getSafeApiErrorMessage(unknownError, 'library.loadFailedDetail');
    item.value = null;
  } finally {
    if (generation === fetchGeneration) {
      loading.value = false;
    }
  }
}

async function fetchSiblingEpisodes(showId: string, generation: number): Promise<void> {
  try {
    const episodes = await getEpisodes(showId);
    if (generation !== fetchGeneration) return;
    siblingEpisodes.value = episodes;
  } catch {
    // Prev/next navigation is best-effort: a failed list hides it.
    if (generation === fetchGeneration) siblingEpisodes.value = [];
  }
}

async function fetchSeriesPlayData(showId: string, generation: number): Promise<void> {
  const [epRes, contRes] = await Promise.allSettled([
    getEpisodes(showId),
    getContinueWatching({ showId, limit: 100 }),
  ]);
  if (generation !== fetchGeneration) return;
  seriesEpisodes.value = epRes.status === 'fulfilled' ? epRes.value : [];
  seriesContinue.value = contRes.status === 'fulfilled' ? contRes.value.items : [];
}

async function fetchProgressSafely(id: string, generation: number): Promise<void> {
  if (!readPersistedToken()) {
    progress.value = null;
    return;
  }

  // Progress is optional: getMediaProgressSilent maps 401/403/404 to
  // null without touching the session, and other failures land here.
  try {
    const nextProgress = await getMediaProgressSilent(id);

    if (generation !== fetchGeneration) return;

    progress.value = nextProgress;
  } catch {
    if (generation !== fetchGeneration) return;

    progress.value = null;
  }
}

async function setStatus(status: MediaStatus): Promise<void> {
  if (!item.value || statusSaving.value || userStatus.value === status || userStore.isGuest) return;

  const previousStatus = userStatus.value;

  statusSaving.value = true;
  statusError.value = '';
  userStatus.value = status;

  try {
    await setMediaStatus(item.value.id, status);

    if (item.value) {
      item.value.user_status = status;
    }
  } catch (unknownError) {
    console.error('[fyom] update media status failed:', unknownError);
    userStatus.value = previousStatus;

    if (item.value) {
      item.value.user_status = previousStatus;
    }

    statusError.value = getSafeApiErrorMessage(unknownError, 'library.statusUpdateFailed');
  } finally {
    statusSaving.value = false;
  }
}

function normalizeMediaItem(value: unknown): MediaItem {
  if (isRecord(value) && isRecord(value.data)) {
    return value.data as unknown as MediaItem;
  }

  return value as MediaItem;
}

function normalizeStatus(status: unknown): MediaStatus {
  switch (status) {
    case STATUS_WANT:
    case STATUS_WATCHING:
    case STATUS_WATCHED:
    case STATUS_DROPPED:
    case STATUS_NONE:
      return status;
    default:
      return STATUS_NONE;
  }
}

function formatDuration(seconds: number): string {
  // Delegate to the locale-aware composable. The original returned English-only
  // "1h 23m"; the composable renders "1時間23分" / "1小时23分" / "1h 23m" per
  // the active locale. Empty-string contract for non-positive values is preserved.
  return formatDurationLocale(seconds);
}

function formatRating(value: number): string {
  return value.toFixed(1);
}

function getInitial(value: string): string {
  const trimmed = value.trim();

  if (!trimmed) return '?';

  return trimmed.slice(0, 1).toUpperCase();
}

function readPersistedToken(): string | null {
  if (typeof window === 'undefined') return null;

  return window.localStorage.getItem('token');
}

function isFiniteNumber(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value);
}
</script>

<style scoped>
.detail-view {
  min-height: 100vh;
  color: #e0e0e0;
  background: #0f0f1a;
}

.backdrop {
  position: fixed;
  inset: 0 0 auto;
  z-index: 0;
  height: 100vh;
  overflow: hidden;
  background:
    radial-gradient(circle at top left, rgb(108 99 255 / 14%), transparent 30rem), #1a1a2e;
}

.backdrop img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  filter: blur(5px) brightness(0.32) saturate(1.08);
  transform: scale(1.03);
}

.backdrop-overlay {
  position: absolute;
  inset: 0;
  background:
    linear-gradient(to bottom, rgb(15 15 26 / 20%) 0%, rgb(15 15 26 / 82%) 58%, #0f0f1a 100%),
    linear-gradient(
      to right,
      rgb(15 15 26 / 82%) 0%,
      rgb(15 15 26 / 22%) 52%,
      rgb(15 15 26 / 88%) 100%
    );
}

.backdrop-progress {
  position: absolute;
  right: 0;
  bottom: 0;
  left: 0;
  height: 4px;
  background: rgb(255 255 255 / 10%);
}

.backdrop-progress-fill {
  width: 100%;
  height: 100%;
  background: linear-gradient(90deg, #6c63ff, #2196f3);
  transform-origin: left;
  transition: transform 0.25s ease;
}

.content {
  position: relative;
  z-index: 1;
  width: 100%;
  max-width: 1080px;
  box-sizing: border-box;
  margin: 0 auto;
  padding: 72px 24px 48px;
}

.back-link {
  display: inline-flex;
  align-items: center;
  margin-bottom: 18px;
  color: #aaaacc;
  font-size: 14px;
  text-decoration: none;
  transition: color 0.15s ease;
}

.back-link::before {
  content: '←';
  margin-right: 6px;
}

.back-link:hover {
  color: #fff;
}

.error-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 18px;
  padding: 12px 14px;
  color: #ffb3b3;
  background: #2a1a1a;
  border: 1px solid #5a2a2a;
  border-radius: 10px;
  font-size: 13px;
}

.error-action {
  flex: 0 0 auto;
  padding: 6px 12px;
  color: #fff;
  background: #5a2a2a;
  border: 1px solid #7a3a3a;
  border-radius: 7px;
  cursor: pointer;
  font-size: 12px;
  font-weight: 700;
}

.error-action:hover {
  background: #6a3030;
}

.hero-section {
  display: grid;
  grid-template-columns: 190px minmax(0, 1fr);
  gap: 28px;
  align-items: start;
}

.poster-wrap {
  width: 190px;
}

.poster,
.poster-fallback {
  width: 190px;
  aspect-ratio: 2 / 3;
  border-radius: 12px;
  box-shadow: 0 18px 46px rgb(0 0 0 / 55%);
}

.poster {
  display: block;
  object-fit: cover;
}

.poster-fallback {
  display: grid;
  place-items: center;
  color: #777799;
  background: linear-gradient(135deg, rgb(108 99 255 / 20%), rgb(33 150 243 / 10%)), #1a1a2e;
  border: 1px solid rgb(255 255 255 / 7%);
  font-size: 56px;
  font-weight: 900;
}

.meta {
  min-width: 0;
}

.logo-image {
  display: block;
  max-width: min(360px, 100%);
  max-height: 110px;
  margin-bottom: 14px;
  object-fit: contain;
  object-position: left center;
}

.title {
  margin: 0 0 12px;
  color: #f3f3ff;
  font-size: clamp(2rem, 5vw, 4rem);
  font-weight: 900;
  letter-spacing: -0.055em;
  line-height: 0.98;
}

.title.with-logo {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

.tagline {
  max-width: 760px;
  margin: 0 0 14px;
  color: #9f99ff;
  font-size: 15px;
  font-style: italic;
  line-height: 1.55;
}

.facts {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 16px;
  margin-bottom: 16px;
  color: #aaaacc;
  font-size: 14px;
}

.type-badge,
.mpaa-badge {
  display: inline-flex;
  align-items: center;
  min-height: 22px;
  box-sizing: border-box;
  padding: 2px 9px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
}

.type-badge {
  color: #ccccee;
  background: #2a2a3e;
  text-transform: capitalize;
}

.mpaa-badge {
  color: #aaaacc;
  border: 1px solid #3a3a5e;
}

.user-rating {
  color: #ffaa00;
}

.movie-meta-row,
.movie-dates {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;
}

.movie-meta-row {
  margin-top: 10px;
}

.external-ids {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

a.external-id-chip {
  text-decoration: none;
}

a.external-id-chip:hover {
  background: rgb(255 255 255 / 10%);
}

.movie-dates {
  margin-top: 8px;
}
.meta-chip,
.date-chip,
.genre-tag {
  display: inline-flex;
  align-items: center;
  color: #9999bb;
  background: rgb(26 26 46 / 70%);
  border: 1px solid #2a2a3e;
  border-radius: 999px;
  font-size: 12px;
}

.meta-chip,
.genre-tag {
  padding: 4px 10px;
}

.detail-rows {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0;
}

.detail-row {
  display: grid;
  grid-template-columns: 110px 1fr;
  gap: 12px;
  align-items: start;
}

.detail-label {
  color: #777799;
  font-size: 12px;
  font-weight: 700;
  letter-spacing: 0.04em;
  padding-top: 5px;
  text-transform: uppercase;
}

.detail-values {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin: 0;
}

@media (max-width: 640px) {
  .detail-row {
    grid-template-columns: 84px 1fr;
  }
}

.date-chip {
  padding: 3px 9px;
  color: #777799;
}

.action-row {
  margin-top: 20px;
}

.play-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 48px;
  padding: 13px 34px;
  color: #fff;
  background: #6c63ff;
  border-radius: 12px;
  box-shadow: 0 10px 32px rgb(108 99 255 / 35%);
  font-size: 17px;
  font-weight: 900;
  letter-spacing: 0.01em;
  text-decoration: none;
  transition:
    background-color 0.15s ease,
    box-shadow 0.15s ease,
    transform 0.15s ease;
}

.play-btn::before {
  content: '▶';
  margin-right: 10px;
  font-size: 13px;
}

.play-btn:hover {
  background: #5a52e0;
  box-shadow: 0 12px 38px rgb(108 99 255 / 45%);
  transform: translateY(-1px);
}

.resume-info {
  margin: 9px 0 0;
  color: #9f99ff;
  font-size: 13px;
  font-weight: 600;
}
.codec-hint {
  margin: 9px 0 0;
  color: #d29922;
  font-size: 13px;
  font-weight: 600;
}

.status-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-top: 16px;
}

.status-label {
  color: #666688;
  font-size: 12px;
  font-weight: 700;
}

.status-btn {
  min-height: 32px;
  padding: 6px 13px;
  color: #8888aa;
  background: #1a1a2e;
  border: 1px solid #2a2a3e;
  border-radius: 8px;
  cursor: pointer;
  font-size: 12px;
  font-weight: 700;
  transition:
    color 0.15s ease,
    background-color 0.15s ease,
    border-color 0.15s ease,
    opacity 0.15s ease;
}

.status-btn:hover:not(:disabled) {
  color: #ccccee;
  border-color: #3a3a5e;
}

.status-btn:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

.status-btn.active {
  color: #fff;
}

.status-btn.active.want {
  background: #1565c0;
  border-color: #2196f3;
}

.status-btn.active.watching {
  background: #5a52e0;
  border-color: #6c63ff;
}

.status-btn.active.watched {
  background: #2e7d32;
  border-color: #4caf50;
}

.status-btn.active.dropped {
  background: #c62828;
  border-color: #ff6b6b;
}

.versions-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-width: 560px;
  margin-top: 16px;
}

.version-btn {
  display: flex;
  align-items: center;
  width: 100%;
  min-height: 40px;
  padding: 9px 14px;
  text-align: left;
  font-size: 13px;
}

.ext-toggle-btn {
  margin-left: 8px;
}

.version-btn.active {
  color: #fff;
  background: #5a52e0;
  border-color: #6c63ff;
}

.clear-btn {
  color: #666688;
}

.clear-btn:hover:not(:disabled) {
  color: #ff8f8f;
  border-color: #ff6b6b;
}

.status-error {
  margin: 8px 0 0;
  color: #ff8f8f;
  font-size: 12px;
}

.overview-lead {
  margin: 0 0 8px;
  color: #8888aa;
  font-size: 13px;
  line-height: 1.6;
  white-space: pre-wrap;
  overflow-wrap: break-word;
}

.overview-section,
.details-section,
.cast-section,
.guest-stars,
.collection-section,
.episode-detail-section,
.episode-list {
  margin-top: 28px;
}

.overview {
  max-width: 760px;
  margin: 0;
  color: #b5b5d6;
  font-size: 15px;
  line-height: 1.75;
  /* NFO plot/outline carry real paragraph breaks (blank lines, full-width
     indents); default whitespace collapsing swallows them into one block. */
  white-space: pre-wrap;
  overflow-wrap: break-word;
}

.overview.collapsed {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 4;
  line-clamp: 4;
}

.expand-btn {
  margin-top: 6px;
  padding: 4px 0;
  color: #8f89ff;
  background: transparent;
  border: 0;
  cursor: pointer;
  font-size: 13px;
  font-weight: 700;
}

.expand-btn:hover {
  color: #b4b0ff;
}

.section-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.section-subtitle {
  margin: 0 0 13px;
  color: #8888aa;
  font-size: 13px;
  font-weight: 900;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

.cast-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
  gap: 12px;
}

.cast-member {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  padding: 10px;
  background: rgb(26 26 46 / 55%);
  border: 1px solid rgb(255 255 255 / 5%);
  border-radius: 12px;
}

.cast-avatar {
  position: relative;
  width: 38px;
  height: 38px;
  flex: 0 0 auto;
  display: grid;
  place-items: center;
  overflow: hidden;
  color: #aaaacc;
  background: #2a2a3e;
  border-radius: 999px;
  font-size: 14px;
  font-weight: 900;
}

.cast-avatar-img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.cast-avatar.large {
  width: 48px;
  height: 48px;
  font-size: 17px;
}

.cast-info {
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.cast-name {
  color: #ddddef;
  font-size: 13px;
  font-weight: 700;
  overflow-wrap: anywhere;
}

.cast-role {
  margin-top: 2px;
  color: #666688;
  font-size: 11px;
  line-height: 1.35;
}

.cast-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(112px, 1fr));
  gap: 12px;
}

.cast-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  min-height: 118px;
  gap: 7px;
  padding: 12px;
  text-align: center;
  background: rgb(26 26 46 / 55%);
  border: 1px solid rgb(255 255 255 / 5%);
  border-radius: 12px;
}

.episode-detail-section {
  padding: 16px;
  background: rgb(26 26 46 / 45%);
  border: 1px solid rgb(255 255 255 / 6%);
  border-radius: 14px;
}

.episode-nav {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 12px;
}

.episode-nav-btn {
  flex: 1 1 0;
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 2px;
  padding: 8px 12px;
  background: rgb(255 255 255 / 3%);
  border: 1px solid rgb(255 255 255 / 8%);
  border-radius: 10px;
  color: #ccccee;
  text-decoration: none;
  transition: background 0.15s ease;
}

.episode-nav-btn.next {
  align-items: flex-end;
  text-align: right;
}

.episode-nav-btn:hover {
  background: rgb(255 255 255 / 7%);
}

.episode-nav-btn.is-disabled {
  opacity: 0.35;
  pointer-events: none;
}

.episode-nav-label {
  color: #8888aa;
  font-size: 11px;
  letter-spacing: 0.04em;
  text-transform: uppercase;
}

.episode-nav-title {
  max-width: 100%;
  overflow: hidden;
  font-size: 13px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.episode-nav .episode-detail-number {
  flex-shrink: 0;
}

.episode-detail-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 16px;
  color: #8888aa;
  font-size: 13px;
}

.episode-detail-number {
  margin: 0;
  color: #ccccee;
  background: #2a2a3e;
  border-radius: 999px;
  padding: 4px 10px;
  font-size: 12px;
  font-weight: 900;
}

.collection-info {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
  margin-bottom: 8px;
}

.collection-name {
  color: #ccccee;
  font-size: 15px;
  font-weight: 800;
}

.collection-number {
  color: #666688;
  font-size: 12px;
}

.collection-overview {
  max-width: 760px;
  margin: 0;
  color: #9999bb;
  font-size: 14px;
  line-height: 1.7;
  white-space: pre-wrap;
  overflow-wrap: break-word;
}

.state-view {
  min-height: 100vh;
  display: grid;
  place-items: center;
  box-sizing: border-box;
  padding: 24px;
  color: #e0e0e0;
  background: #0f0f1a;
}

.state-card {
  width: 100%;
  max-width: 440px;
  padding: 28px;
  text-align: center;
  background: #1a1a2e;
  border: 1px solid rgb(255 255 255 / 6%);
  border-radius: 16px;
  box-shadow: 0 18px 48px rgb(0 0 0 / 35%);
}

.state-card h1 {
  margin: 0 0 8px;
  color: #f3f3ff;
  font-size: 22px;
}

.state-card p {
  margin: 0;
  color: #8888aa;
  font-size: 14px;
  line-height: 1.55;
}

.state-actions {
  display: flex;
  justify-content: center;
  gap: 10px;
  margin-top: 18px;
}

.state-btn,
.state-link {
  min-height: 38px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 9px 14px;
  border-radius: 8px;
  font-size: 13px;
  font-weight: 800;
}

.state-btn {
  color: #fff;
  background: #6c63ff;
  border: 0;
  cursor: pointer;
}

.state-link {
  color: #ccccee;
  background: #2a2a3e;
  text-decoration: none;
}

.state-btn:hover {
  background: #5a52e0;
}

.state-link:hover {
  color: #fff;
}

@media (max-width: 760px) {
  .content {
    padding: 44px 16px 36px;
  }

  .hero-section {
    grid-template-columns: 1fr;
    gap: 20px;
  }

  .poster-wrap {
    width: 138px;
  }

  .poster,
  .poster-fallback {
    width: 138px;
    border-radius: 10px;
  }

  .poster-fallback {
    font-size: 42px;
  }

  .title {
    font-size: clamp(2rem, 11vw, 3rem);
  }

  .facts {
    gap: 8px 12px;
  }

  .play-btn {
    width: 100%;
  }

  .status-row {
    align-items: stretch;
  }

  .status-label {
    flex-basis: 100%;
  }

  .status-btn {
    flex: 1 1 auto;
  }

  .cast-list,
  .cast-grid {
    grid-template-columns: 1fr;
  }

  .error-banner {
    align-items: flex-start;
    flex-direction: column;
  }

  .error-action {
    width: 100%;
  }
}

@media (max-width: 480px) {
  .state-actions {
    flex-direction: column;
  }

  .state-btn,
  .state-link {
    width: 100%;
    box-sizing: border-box;
  }
}

@media (prefers-reduced-motion: reduce) {
  .backdrop-progress-fill,
  .back-link,
  .episode-nav-btn,
  .error-action,
  .play-btn,
  .status-btn {
    transition: none;
  }

  .play-btn:hover {
    transform: none;
  }
}
</style>
