<template>
  <router-link v-slot="{ navigate }" :to="`/media/${item.id}`" custom>
    <div
      :class="['media-card', { compact, 'list-layout': list }]"
      role="link"
      tabindex="0"
      @click="navigate"
      @mouseenter="onHover"
      @mouseleave="onLeave"
    >
      <div :class="['poster-wrap', { landscape }]">
        <img v-if="artworkUrl" :src="artworkUrl" :alt="displayTitle" loading="lazy" />
        <div v-else class="poster-fallback">{{ displayTitle?.[0] ?? '?' }}</div>
        <span v-if="libraryName" class="library-tag">{{ libraryName }}</span>
        <div v-if="hovered" class="hover-overlay">
          <button class="play-icon" @click.stop="play">▶</button>
        </div>
        <div v-if="item.position && item.duration && item.position > 0" class="progress-bar">
          <div
            class="progress-fill"
            :style="{ transform: `scaleX(${progressPercent / 100})` }"
          ></div>
        </div>
      </div>
      <div class="info">
        <span class="title">{{ displayTitle }}</span>
        <div class="meta-row">
          <span v-if="episodeLabel" class="episode-label">{{ episodeLabel }}</span>
          <template v-else>
            <span v-if="item.year" class="year">{{ item.year }}</span>
            <span v-if="item.type" class="type-badge">{{ typeLabel }}</span>
          </template>
        </div>
        <div v-if="statusLabel" class="status-line">
          <span :class="['status-badge', `status-${item.user_status}`]">
            <span class="status-dot" aria-hidden="true"></span>
            <span class="status-text">{{ statusLabel }}</span>
          </span>
        </div>
      </div>
    </div>
  </router-link>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue';
import { useRouter } from 'vue-router';
import { useI18n } from 'vue-i18n';
import { resolveResourceUrl } from '@/lib/runtime/resource';
import { formatEpisodeCode } from '@/lib/episodeNavigation';

const { t } = useI18n();

const props = defineProps<{
  item: {
    id: string;
    title: string;
    year?: number;
    type?: string;
    poster_url?: string;
    position?: number;
    duration?: number;
    user_status?: string;
    backdrop_url?: string;
    season?: number;
    episode?: number;
    show_title?: string;
  };
  libraryName?: string;
  landscape?: boolean;
  compact?: boolean;
  list?: boolean;
}>();

const router = useRouter();
const hovered = ref(false);

// Landscape cards prefer the backdrop and fall back to the poster for
// movies without one. Poster cards always use the poster.
const artworkUrl = computed(() =>
  resolveResourceUrl(
    props.landscape ? props.item.backdrop_url || props.item.poster_url : props.item.poster_url
  )
);

const onHover = () => {
  hovered.value = true;
};
const onLeave = () => {
  hovered.value = false;
};
const play = () => {
  router.push(`/play/${props.item.id}`);
};
const progressPercent = computed(() => {
  if (!props.item.position || !props.item.duration) return 0;
  return Math.min((props.item.position / props.item.duration) * 100, 100);
});

// Continue Watching shows the parent show's title with the episode code
// and episode title beneath it; other rows keep the media title.
const displayTitle = computed(() =>
  props.item.type === 'episode' && props.item.show_title ? props.item.show_title : props.item.title
);
const episodeLabel = computed(() => {
  if (props.item.type !== 'episode' || !props.item.show_title) return '';
  return [formatEpisodeCode(props.item), props.item.title].filter(Boolean).join(' · ');
});

const typeLabel = computed(() => {
  switch (props.item.type) {
    case 'movie':
      return t('library.movie');
    case 'show':
      return t('library.show');
    case 'episode':
      return t('library.episode');
    default:
      return props.item.type || '';
  }
});

const statusLabel = computed(() => {
  switch (props.item.user_status) {
    case 'watching':
      return t('library.watching');
    case 'want_to_watch':
      return t('library.wantToWatch');
    case 'watched':
      return t('library.watched');
    case 'dropped':
      return t('library.dropped');
    default:
      return '';
  }
});
</script>

<style scoped>
.media-card {
  cursor: pointer;
  position: relative;
}

@media (hover: none) {
  .media-card:hover .poster-wrap img {
    transform: none;
  }
}

.poster-wrap {
  aspect-ratio: 2 / 3;
  border-radius: var(--radius-md);
  overflow: hidden;
  background: var(--color-surface-hover);
  position: relative;
  transition: box-shadow 0.2s ease;
}

.poster-wrap.landscape {
  aspect-ratio: 16 / 9;
}

.poster-wrap img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
  transition: transform 0.3s ease;
}

.poster-fallback {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 3rem;
  color: #555577;
}

.library-tag {
  position: absolute;
  top: var(--spacing-sm);
  right: var(--spacing-sm);
  background: rgba(0, 0, 0, 0.7);
  color: #8888aa;
  font-size: var(--font-size-sm);
  padding: 2px 6px;
  border-radius: 3px;
  text-transform: uppercase;
  letter-spacing: 0.5px;
  z-index: 2;
}

.hover-overlay {
  position: absolute;
  inset: 0;
  background: rgba(0, 0, 0, 0.6);
  display: flex;
  align-items: center;
  justify-content: center;
  opacity: 0;
  transition: opacity 0.2s;
  border-radius: 8px;
}

@media (hover: hover) {
  .media-card:hover .hover-overlay {
    opacity: 1;
  }
  .media-card:hover .poster-wrap {
    box-shadow: var(--shadow-md);
  }
  .media-card:hover .poster-wrap img {
    transform: scale(1.06);
  }
}

.play-icon {
  width: var(--touch-target);
  height: var(--touch-target);
  border-radius: 50%;
  background: rgba(108, 99, 255, 0.9);
  color: #fff;
  border: none;
  font-size: 1.5rem;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  position: relative;
}

.play-icon::before,
.play-icon::after {
  display: none;
}

.progress-bar {
  position: absolute;
  bottom: 0;
  left: 0;
  right: 0;
  height: 3px;
  background: rgba(255, 255, 255, 0.2);
  border-radius: 0 0 8px 8px;
}

.progress-fill {
  height: 100%;
  background: var(--color-primary);
  transition: transform 0.3s;
  transform-origin: left;
  width: 100%;
}

.info {
  margin-top: var(--spacing-sm);
}

.title {
  font-size: var(--font-size-sm);
  color: var(--color-text);
  display: block;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.meta-row {
  display: flex;
  align-items: center;
  gap: var(--spacing-sm);
  margin-top: 2px;
}

.year,
.episode-label {
  font-size: var(--font-size-sm);
  color: #777799;
}

.episode-label {
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.type-badge {
  font-size: var(--font-size-sm);
  background: #2a2a3e;
  padding: 1px 6px;
  border-radius: 3px;
  text-transform: capitalize;
  color: #777799;
}

.status-line {
  display: flex;
  margin-top: 5px;
}

.status-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  padding: 2px 7px 2px 6px;
  border: 1px solid rgb(0 0 0 / 18%);
  border-radius: 999px;
  color: #000;
  font-size: 11px;
  font-weight: 600;
  line-height: 1.4;
  white-space: nowrap;
}

.status-dot {
  flex: 0 0 auto;
  width: 6px;
  height: 6px;
  background: currentColor;
  border-radius: 50%;
  opacity: 0.9;
}

.status-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

.status-watching {
  background: #6c63ff;
}

.status-want_to_watch {
  background: #2196f3;
}

.status-watched {
  background: #4caf50;
}

.status-dropped {
  background: #ff6b6b;
}

.media-card.list-layout {
  display: flex;
  flex-direction: row;
  gap: 12px;
  align-items: center;
  padding: 8px;
  border-radius: 8px;
}

.media-card.list-layout:hover {
  background: #1a1a2e;
}

.media-card.list-layout .poster-wrap {
  flex: 0 0 80px;
  width: 80px;
  height: 120px;
}

.media-card.list-layout .info {
  flex: 1;
  min-width: 0;
  margin-top: 0;
}

.media-card.list-layout .title {
  font-size: var(--font-size-md);
}

.media-card.compact .info {
  margin-top: 4px;
}

.media-card.compact .title {
  font-size: 12px;
}

.media-card.compact .meta-row {
  gap: 4px;
}

.media-card.compact .year,
.media-card.compact .episode-label,
.media-card.compact .type-badge {
  font-size: 11px;
}

.media-card.compact .type-badge {
  padding: 1px 4px;
}

.media-card.compact .status-line {
  margin-top: 3px;
}

.media-card.compact .status-badge {
  gap: 4px;
  padding: 1px 5px 1px 4px;
  font-size: 10px;
}

.media-card.compact .status-dot {
  width: 5px;
  height: 5px;
}
</style>
