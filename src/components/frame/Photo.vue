<template>
  <div ref="root" class="p-outer-super">
    <div
      class="p-outer fill-block"
      :class="{
        selected: data.flag & constants.FLAG_SELECTED,
        placeholder: data.flag & constants.FLAG_PLACEHOLDER,
        leaving: data.flag & constants.FLAG_LEAVING,
        error: data.flag & constants.FLAG_LOAD_FAIL,
        [`p-outer--${data.key}`]: true,
      }"
    >
      <div
        class="select"
        v-once
        v-if="!(data.flag & constants.FLAG_PLACEHOLDER)"
        @pointerdown.passive="emit('select', $event)"
      >
        <CheckCircleIcon :size="22" />
      </div>

      <div class="flag top-right">
        <RawIcon class="raw" v-if="isRaw" :size="28" />
        <div class="video" v-if="data.flag & constants.FLAG_IS_VIDEO">
          <span class="time" v-if="data.video_duration">{{ videoDuration }}</span>
          <VideoIcon :size="22" />
        </div>
        <div
          class="livephoto"
          v-else-if="data.liveid"
          @mouseenter.passive="playVideo"
          @mouseleave.passive="stopVideo"
          @touchstart.passive="touchVideo"
        >
          <LivePhotoIcon size="22px" :spin="liveState.waiting" :playing="liveState.playing" />
        </div>
        <div class="pano" v-else-if="data.pano === 2">
          <PanoramaSphereIcon :size="22" />
        </div>
      </div>

      <div class="flag bottom-right">
        <StarIcon :size="22" v-if="data.flag & constants.FLAG_IS_FAVORITE" />
        <LocalIcon :size="22" v-if="data.flag & constants.FLAG_IS_LOCAL" />
      </div>

      <div class="flag bottom-left">
        <RatingBadge v-if="data.rating" :rating="data.rating" :size="14" />
        <span class="shared-by" v-if="showOwnerName && sharedBy">{{ sharedBy }}</span>
        <span class="basename" v-if="showBasename">{{ data.basename }}</span>
      </div>

      <div
        class="img-outer fill-block"
        :class="{ 'memories-livephoto': data.liveid }"
        @contextmenu="contextmenu"
        @pointerdown.passive="emit('pointerdown', $event)"
        @touchstart.passive="emit('touchstart', $event)"
        @touchmove="emit('touchmove', $event)"
        @touchend.passive="emit('touchend', $event)"
        @touchcancel.passive="emit('touchend', $event)"
      >
        <XImg
          v-if="src"
          ref="ximg"
          draggable="false"
          class="ximg fill-block no-user-select"
          :class="[`memories-thumb-${data.key}`]"
          :src="src"
          :key="data.fileid"
          @load="load"
          @error="error"
        />
        <video
          ref="video"
          v-if="videoUrl"
          :src="videoUrl"
          preload="none"
          muted
          playsinline
          disableRemotePlayback
        ></video>
        <div class="overlay overlay-top top-left fill-block"></div>
        <div class="overlay overlay-bottom top-left fill-block" v-if="hasBottomText"></div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, useTemplateRef, watch } from 'vue';

import { RenewingTimeout } from '@services/utils/renewing-timeout';
import { constants } from '@services/constants';
import { config } from '@services/user-config';
import { t } from '@services/l10n';
import { useRouteIs } from '@services/route-is';
import * as utils from '@services/utils/common';

import LivePhotoIcon from '@components/icons/LivePhoto.vue';
import CheckCircleIcon from 'vue-material-design-icons/CheckCircle.vue';
import StarIcon from 'vue-material-design-icons/Star.vue';
import VideoIcon from 'vue-material-design-icons/PlayCircleOutline.vue';
import PanoramaSphereIcon from 'vue-material-design-icons/PanoramaSphereOutline.vue';
import LocalIcon from 'vue-material-design-icons/CloudOff.vue';
import RawIcon from 'vue-material-design-icons/Raw.vue';

import type { IDay, IPhoto } from '@typings';
import XImg from '@components/frame/XImg.vue';
import RatingBadge from '@components/RatingBadge.vue';

import errorsvg from '@assets/error.svg';

defineOptions({
  name: 'Photo',
});

const props = defineProps<{
  data: IPhoto;
  day: IDay;
}>();

const emit = defineEmits<{
  select: [e: PointerEvent];
  pointerdown: [e: PointerEvent];
  touchstart: [e: TouchEvent];
  touchmove: [e: TouchEvent];
  touchend: [e: TouchEvent];
}>();
const root = useTemplateRef<HTMLDivElement>('root');
const routeIs = useRouteIs();
const ximg = useTemplateRef<InstanceType<typeof XImg> & { $el: HTMLImageElement }>('ximg');
const video = useTemplateRef<HTMLVideoElement>('video');

const liveState = reactive({
  playing: false,
  waiting: false,
  requested: false,
});
const livePlayTimer = new RenewingTimeout();
const faceSrc = ref<string | null>(null);

watch(
  () => props.data,
  (newData: IPhoto, oldData: IPhoto) => {
    // Copy flags relevant to this component
    if (oldData && newData) {
      newData.flag |= oldData.flag & (constants.FLAG_SELECTED | constants.FLAG_LOAD_FAIL);
    }
  },
);

onMounted(() => {
  faceSrc.value = null;

  // Expose the IPhoto on the DOM element directly
  Object.defineProperty(root.value, '__photo', { get: () => props.data });

  // Setup video hooks
  if (video.value) {
    utils.setupLivePhotoHooks(video.value, liveState);
  }
});

/** Clear timers */
onBeforeUnmount(() => {
  livePlayTimer.clear();

  // Clean up blob url if face rect was created
  if (faceSrc.value) {
    URL.revokeObjectURL(faceSrc.value);
  }
});

const videoDuration = computed((): string | null => {
  if (props.data.video_duration) {
    return utils.getDurationStr(props.data.video_duration);
  }
  return null;
});

const videoUrl = computed((): string | null => {
  if (props.data.liveid) {
    return utils.getLivePhotoVideoUrl(props.data, true);
  }
  return null;
});

const src = computed((): string | null => {
  props.data.etag; // dependency
  props.data.indexed_at; // dependency

  if (props.data.flag & constants.FLAG_PLACEHOLDER) {
    return null;
  } else if (props.data.flag & constants.FLAG_LOAD_FAIL) {
    return errorsvg;
  } else if (faceSrc.value) {
    return faceSrc.value;
  } else {
    return url();
  }
});

const isRaw = computed((): boolean => {
  return !!props.data.stackraw || props.data.mimetype === constants.MIME_RAW;
});

const showOwnerName = computed((): boolean => {
  if (routeIs.Base && !config.show_owner_name_timeline) {
    return false;
  }
  return true;
});

const showBasename = computed((): boolean => {
  if (!props.data.basename) return false;
  if (props.data.trashInfo) return true;
  return config.show_photo_basename;
});

const sharedBy = computed((): string | null => {
  if (props.data.shared_by == '[unknown]') {
    return t('memories', 'Shared');
  } else if (props.data.shared_by) {
    return props.data.shared_by;
  }
  return null;
});

const hasBottomText = computed((): boolean => {
  return (showOwnerName.value && !!sharedBy.value) || showBasename.value || !!props.data.rating;
});

/** Get url of the photo */
function url() {
  let base: 256 | 1024 = 256;

  // Check if displayed size is larger than the image
  if (props.data.dispH! > base * 0.9 && props.data.dispW! > base * 0.9) {
    // Get a bigger image
    // 1. No trickery here, just get one size bigger. This is to
    //    ensure that the images can be cached even after reflow.
    // 2. Nextcloud only allows 4**x sized images, so 512 would end up
    //    as 1024 anyway; native previews are exact, so ask for it directly.
    base = 1024;
  }

  return utils.getPreviewUrl({
    photo: props.data,
    msize: base,
  });
}

/** Set src with overlay face rect */
async function addFaceRect() {
  if (!props.data.facerect || faceSrc.value) return;

  const img = ximg.value?.$el;
  if (!img) return;

  // This is a hack to check if img is actually loaded.
  //   XImg loads an empty image, which may sometimes show up here
  //   If the size is less than 5px it is probably this dummy image
  //   Either way, the user cannot see anything if the image is this small
  //   so there's no point in trying to draw the face rect
  if (!img || img.naturalWidth < 5) return;

  const canvas = document.createElement('canvas');
  const context = canvas.getContext('2d');
  if (!context) return; // failed to create canvas

  canvas.width = img.naturalWidth;
  canvas.height = img.naturalHeight;
  context.drawImage(img, 0, 0);
  context.strokeStyle = '#00ff00';
  context.lineWidth = 2;
  context.strokeRect(
    props.data.facerect.x * img.naturalWidth,
    props.data.facerect.y * img.naturalHeight,
    props.data.facerect.w * img.naturalWidth,
    props.data.facerect.h * img.naturalHeight,
  );

  canvas.toBlob(
    (blob) => {
      if (!blob) return;
      faceSrc.value = URL.createObjectURL(blob);
    },
    'image/jpeg',
    0.95,
  );
}

/** Post load tasks */
function load() {
  addFaceRect();
}

/** Error in loading image */
function error(e: Error) {
  props.data.flag |= constants.FLAG_LOAD_FAIL;
}

function contextmenu(e: Event) {
  e.preventDefault();
  e.stopPropagation();
}

/** Start preview video */
function playVideo() {
  if (props.data.flag & constants.FLAG_SELECTED) return;
  liveState.waiting = true;

  // Quickly moving over the icon causes unnecessary
  // transcoding requests which are expensive
  livePlayTimer.set(
    async () => {
      if (!video.value || props.data.flag & constants.FLAG_SELECTED) return;

      try {
        liveState.requested = true;
        video.value.currentTime = 0;
        video.value.loop = true;
        await video.value.play();
      } catch (e) {
        // ignore, pause was probably called too soon
      } finally {
        liveState.waiting = false;
      }
    },
    liveState.requested ? 0 : 300, // delay only the first play
  );
}

/** Stop preview video */
function stopVideo() {
  video.value?.pause();
  livePlayTimer.clear();
  liveState.waiting = false;
}

/** Start/stop preview video for touchscreens */
function touchVideo() {
  if (liveState.playing) stopVideo();
  else playVideo();
}
</script>

<style lang="scss" scoped>
/* Container and selection */
.p-outer {
  background-clip: content-box;
  padding: 2px;
  --icon-dist: 8px;

  transition:
    opacity 0.2s ease-in,
    transform 0.2s ease-in,
    background-color 0s ease-in;

  // Delay background-color transition when de-selecting.
  // No delay during selection (overridden below).
  // Delay duration must match padding transition.
  transition-delay: 0s, 0s, 0.15s;

  @media (max-width: 768px) {
    padding: 1px;
    --icon-dist: 4px;
  }

  &.leaving {
    transform: scale(0.9);
    opacity: 0;
  }

  &.selected {
    background-color: var(--color-primary-select-light);
    transition-delay: 0s, 0s, 0s;
  }
}

// Distance of icon from border
$icon-half-size: 6px;
$icon-size: $icon-half-size * 2;

// Selection icon
// Not the same as any other flag because it does not
// translate when selected, and changes color
.select {
  position: absolute;
  top: calc(var(--icon-dist) - 1px);
  left: calc(var(--icon-dist) - 1px);
  z-index: 100;
  display: none;
  opacity: 0.7;

  @mixin visible {
    display: flex;
    opacity: 1;
  }

  @media (hover: hover) and (pointer: fine) {
    .p-outer:hover > & {
      @include visible;
    }
  }

  & {
    filter: invert(1) brightness(100);
  }

  .p-outer.selected > & {
    @include visible;
    filter: invert(0);
    background: radial-gradient(circle, white 50%, transparent 50%);
    color: var(--color-primary);
  }

  .check-circle-icon {
    cursor: pointer;
  }
}

// Flags to show on timeline
.flag {
  position: absolute;
  z-index: 100;
  pointer-events: none;
  transition: transform 0.15s ease;
  color: white;
  display: flex;

  &.top-right {
    top: var(--icon-dist);
    right: var(--icon-dist);
    .p-outer.selected > & {
      transform: translate(-$icon-size, $icon-size);
    }
  }

  &.bottom-left {
    bottom: var(--icon-dist);
    left: var(--icon-dist);
    flex-direction: column;
    align-items: flex-start;
    max-width: calc(100% - var(--icon-dist) * 2);
    .p-outer.selected > & {
      transform: translate($icon-size, -$icon-size);
      max-width: calc(100% - var(--icon-dist) * 2 - ($icon-size * 2));
    }
  }

  &.bottom-right {
    bottom: var(--icon-dist);
    right: var(--icon-dist);
    .p-outer.selected > & {
      transform: translate(-$icon-size, -$icon-size);
    }
  }

  > .shared-by,
  > .basename {
    font-size: 0.75em;
    line-height: 1.1em;
    font-weight: 400;
    margin: 2px;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  > .video {
    display: flex;
    line-height: 22px; // force text height to match

    > .time {
      font-size: 0.75em;
      font-weight: bold;
      margin-right: 3px;
    }
  }

  > .livephoto {
    pointer-events: auto; // hover to play
  }
  > .raw {
    height: 22px; // force height to match
  }
}

// Actual image
div.img-outer {
  position: relative;
  box-sizing: border-box;
  padding: 0;
  cursor: pointer;

  transition: padding 0.15s ease;
  .p-outer.selected > & {
    padding: calc(var(--icon-dist) + $icon-half-size);
  }

  .p-outer.placeholder > & {
    background-color: var(--color-background-dark);
    background-clip: content-box, padding-box;
  }

  > .ximg {
    background-clip: content-box;
    object-fit: cover;
    z-index: 1;
    background-color: var(--color-background-dark);

    -webkit-tap-highlight-color: transparent;
    -webkit-touch-callout: none;
    pointer-events: none;
    transition:
      border-radius 0.1s ease-in,
      transform 0.3s ease-in-out;

    .p-outer.placeholder > & {
      display: none;
    }
    .p-outer.error & {
      object-fit: contain;
    }
  }

  > video {
    pointer-events: none;
    object-fit: cover;
    z-index: 2;
  }

  > .overlay {
    pointer-events: none;
    z-index: 3;
    transition: border-radius 0.1s ease-in;
  }

  > .overlay-top {
    display: none;
    background: linear-gradient(180deg, rgba(0, 0, 0, 0.2) 0%, transparent 30%);

    @media (hover: hover) and (pointer: fine) {
      .p-outer:not(.selected):hover > & {
        display: block;
      }
    }
  }

  > .overlay-bottom {
    display: block;
    background: linear-gradient(0deg, rgba(0, 0, 0, 0.5) 0%, transparent 30%);
  }

  > * {
    @media (max-width: 768px) {
      .selected > & {
        border-radius: $icon-size;
        border-top-left-radius: 0;
      }
    }
  }
}
</style>
