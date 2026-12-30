<template>
  <span class="rating-badge" role="img" :aria-label="n('memories', '{n} star', '{n} stars', rating, { n: rating })">
    <StarIcon v-for="star of rating" :key="star" :size="size" />
  </span>
</template>

<script setup lang="ts">
import { n } from '@services/l10n';

import StarIcon from 'vue-material-design-icons/Star.vue';

withDefaults(
  defineProps<{
    rating: number;
    size?: number;
  }>(),
  { size: 16 },
);
</script>

<style scoped lang="scss">
.rating-badge {
  display: inline-flex;
}
</style>
