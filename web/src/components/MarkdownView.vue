<script setup lang="ts">
import { computed } from 'vue'
import { renderMarkdown } from '@/utils/markdown'

const props = defineProps<{
  text: string
}>()

const html = computed(() => renderMarkdown(props.text))
</script>

<template>
  <!-- renderMarkdown sanitizes untrusted markup with DOMPurify before it
      reaches v-html: scripts, event handlers, and unsafe URL schemes are
      removed, and fenced code is highlighted. -->
  <!-- eslint-disable vue/no-v-html -->
  <div
    class="markdown-view text-sm leading-relaxed text-zinc-700"
    v-html="html"
  />
  <!-- eslint-enable vue/no-v-html -->
</template>

<style scoped>
/* Scoped SFC styles are compiled as a separate CSS module, so the Tailwind
   v4 theme must be referenced before @apply can resolve utilities here. */
@reference "../assets/main.css";

.markdown-view :deep(p),
.markdown-view :deep(ul),
.markdown-view :deep(ol),
.markdown-view :deep(pre),
.markdown-view :deep(blockquote),
.markdown-view :deep(table),
.markdown-view :deep(hr) {
  @apply my-3;
}

.markdown-view > :deep(*:first-child) {
  @apply mt-0;
}

.markdown-view > :deep(*:last-child) {
  @apply mb-0;
}

.markdown-view :deep(h1) {
  @apply mb-2 mt-5 text-[1.05rem] font-semibold tracking-tight text-zinc-900;
}

.markdown-view :deep(h2) {
  @apply mb-2 mt-5 text-base font-semibold text-zinc-900;
}

.markdown-view :deep(h3),
.markdown-view :deep(h4),
.markdown-view :deep(h5),
.markdown-view :deep(h6) {
  @apply mb-1.5 mt-4 text-sm font-semibold text-zinc-900;
}

.markdown-view :deep(strong) {
  @apply font-semibold text-zinc-900;
}

.markdown-view :deep(a) {
  @apply font-medium text-teal-700 underline decoration-teal-300 decoration-1 underline-offset-2 transition-colors hover:text-teal-800;
}

.markdown-view :deep(code) {
  @apply rounded bg-zinc-100 px-1 py-0.5 font-mono text-[0.85em] text-teal-700;
}

.markdown-view :deep(pre) {
  @apply overflow-x-auto rounded-md bg-zinc-950 p-3 font-mono text-xs leading-relaxed text-zinc-100;
}

.markdown-view :deep(pre code) {
  @apply bg-transparent p-0 text-xs text-zinc-100;
}

.markdown-view :deep(ul) {
  @apply list-disc space-y-1 pl-5;
}

.markdown-view :deep(ol) {
  @apply list-decimal space-y-1 pl-5;
}

.markdown-view :deep(blockquote) {
  @apply border-l-2 border-teal-600 pl-3 italic text-zinc-500;
}

.markdown-view :deep(hr) {
  @apply border-t border-zinc-200;
}

.markdown-view :deep(table) {
  @apply w-full border-collapse text-xs;
}

.markdown-view :deep(th) {
  @apply border border-zinc-200 bg-zinc-50 px-2 py-1 text-left font-semibold text-zinc-900;
}

.markdown-view :deep(td) {
  @apply border border-zinc-200 px-2 py-1 align-top;
}
</style>
