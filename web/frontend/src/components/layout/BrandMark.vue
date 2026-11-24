<template>
  <RouterLink class="brand-mark" to="/overview" :aria-label="$t('app.name')">
    <svg class="brand-mark__icon" width="32" height="32" viewBox="0 0 32 32" fill="none" aria-hidden="true">
      <rect class="brand-mark__box" width="32" height="32" rx="7" />
      <path
        d="M6.5 19.5l6 5.3L26 8"
        transform="translate(1.6 1.6) scale(.9)"
        stroke="#ffd54f"
        stroke-width="3.5"
        stroke-linecap="round"
        stroke-linejoin="round"
      />
    </svg>
    <span class="brand-mark__text">Tict<span class="brand-mark__accent">i</span>ck-Hi</span>
  </RouterLink>
</template>

<script setup lang="ts">
import { RouterLink } from "vue-router";
</script>

<style scoped>
.brand-mark__text {
  font-weight: 750;
  letter-spacing: -0.02em;
  white-space: nowrap;
}

.brand-mark__text .brand-mark__accent {
  background: linear-gradient(to bottom, #f0b51b 0 31%, currentColor 31%);
  background-clip: text;
  -webkit-text-fill-color: transparent;
}
</style>
