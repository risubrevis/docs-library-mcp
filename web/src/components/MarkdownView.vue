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
  <div
    class="markdown-view"
    v-html="html"
  />
</template>

<style scoped>
/* Scoped SFC styles are compiled as a separate CSS module, so the Tailwind
   v4 theme must be referenced before @apply can resolve utilities here. */
@reference "../assets/main.css";

.markdown-view {
  @apply text-sm leading-relaxed text-fg/90;
}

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
  @apply mb-2 mt-5 text-[1.05rem] font-semibold tracking-tight text-fg;
}

.markdown-view :deep(h2) {
  @apply mb-2 mt-5 text-base font-semibold text-fg;
}

.markdown-view :deep(h3),
.markdown-view :deep(h4),
.markdown-view :deep(h5),
.markdown-view :deep(h6) {
  @apply mb-1.5 mt-4 text-sm font-semibold text-fg;
}

.markdown-view :deep(strong) {
  @apply font-semibold text-fg;
}

.markdown-view :deep(a) {
  @apply font-medium text-accent-text underline decoration-accent/40 decoration-1 underline-offset-2 transition-colors hover:decoration-accent;
}

.markdown-view :deep(code) {
  @apply rounded bg-accent-soft px-1 py-0.5 font-mono text-[0.85em] text-accent-text;
}

.markdown-view :deep(pre) {
  @apply overflow-x-auto rounded-md bg-code-bg p-3 font-mono text-xs leading-relaxed text-code-fg;
}

/* The pre-code rule also neutralizes the light `.hljs` background shipped by
   github.css so the dark code surface keeps its own contrast. */
.markdown-view :deep(pre code) {
  @apply bg-transparent p-0 text-xs text-code-fg;
}

.markdown-view :deep(ul) {
  @apply list-disc space-y-1 pl-5;
}

.markdown-view :deep(ol) {
  @apply list-decimal space-y-1 pl-5;
}

.markdown-view :deep(blockquote) {
  @apply border-l-2 border-accent pl-3 italic text-muted;
}

.markdown-view :deep(hr) {
  @apply border-t border-border;
}

.markdown-view :deep(table) {
  @apply w-full border-collapse text-xs;
}

.markdown-view :deep(th) {
  @apply border border-border bg-surface-2 px-2 py-1 text-left font-semibold text-fg;
}

.markdown-view :deep(td) {
  @apply border border-border px-2 py-1 align-top;
}
</style>
