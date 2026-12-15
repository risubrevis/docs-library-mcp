<script setup lang="ts">
withDefaults(
  defineProps<{
    padded?: boolean
  }>(),
  {
    padded: false,
  },
)
</script>

<template>
  <div class="rounded-lg border border-border bg-surface">
    <div
      v-if="$slots.header"
      class="border-b border-border px-4 py-3 text-[13px] font-semibold text-fg"
    >
      <slot name="header" />
    </div>
    <div :class="padded ? 'p-4' : undefined">
      <slot />
    </div>
  </div>
</template>
