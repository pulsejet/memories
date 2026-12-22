<template>
  <div class="rating-stars" role="group" :aria-label="t('memories', 'Rating')">
    <button
      v-for="star of 5"
      :key="star"
      type="button"
      :disabled="disabled"
      :aria-label="n('memories', '{n} star', '{n} stars', star, { n: star })"
      :aria-pressed="star === rating"
      @click="emit('update:rating', star === rating ? 0 : star)"
    >
      <StarIcon v-if="star <= rating" :size="22" />
      <StarOutlineIcon v-else :size="22" />
    </button>
  </div>
</template>

<script setup lang="ts">
import { t, n } from '@services/l10n';

import StarIcon from 'vue-material-design-icons/Star.vue';
import StarOutlineIcon from 'vue-material-design-icons/StarOutline.vue';

defineProps<{
  /** Current rating, 0 if unrated */
  rating: number;
  disabled?: boolean;
}>();

const emit = defineEmits<{
  /** Clicking the current rating again clears it (0) */
  (e: 'update:rating', rating: number): void;
}>();
</script>

<style scoped lang="scss">
.rating-stars {
  display: flex;

  button {
    min-height: unset;
    margin: 0;
    padding: 2px;
    border: none;
    background: none;
    color: inherit;

    &:disabled {
      cursor: default;
      opacity: 1;
    }
  }

  .star-icon {
    color: var(--color-favorite);
  }
}
</style>
