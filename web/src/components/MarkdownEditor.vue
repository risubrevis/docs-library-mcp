<script setup lang="ts">
import { computed } from 'vue'
import { renderMarkdown } from '@/utils/markdown'

defineProps<{
  label: string
}>()

const content = defineModel<string>({ required: true })

const previewHtml = computed(() => renderMarkdown(content.value))

// Tab inserts a two-space indent like a code editor instead of moving focus.
function handleKeydown(event: KeyboardEvent): void {
  if (event.key !== 'Tab') {
    return
  }
  event.preventDefault()
  const target = event.target as HTMLTextAreaElement
  const { selectionEnd, selectionStart, value } = target
  // Touch the DOM first so the following reactivity patch sees an identical
  // value and preserves the caret position.
  target.value = `${value.slice(0, selectionStart)}  ${value.slice(selectionEnd)}`
  content.value = target.value
  const caret = selectionStart + 2
  target.setSelectionRange(caret, caret)
}
</script>

<template>
  <div
    class="overflow-hidden rounded-lg border border-zinc-200 bg-white focus-within:border-teal-400"
  >
    <div class="grid grid-cols-1 lg:grid-cols-2">
      <div class="flex min-w-0 flex-col border-b border-zinc-200 lg:border-b-0">
        <div class="flex items-center justify-between px-3 pb-1 pt-2">
          <span class="text-[11px] font-semibold uppercase tracking-wide text-zinc-400">
            Markdown
          </span>
          <span class="text-[11px] text-zinc-400">{{ content.length }} chars</span>
        </div>
        <textarea
          v-model="content"
          :aria-label="label"
          class="h-52 w-full resize-none bg-transparent px-3 pb-3 font-mono text-[13px] leading-relaxed text-zinc-900 outline-none lg:h-72"
          spellcheck="false"
          @keydown="handleKeydown"
        />
      </div>
      <div class="flex min-w-0 flex-col lg:border-l lg:border-zinc-200">
        <span class="px-3 pb-1 pt-2 text-[11px] font-semibold uppercase tracking-wide text-zinc-400">
          Preview
        </span>
        <div
          class="markdown-preview h-52 grow overflow-y-auto px-3 pb-3 lg:h-72"
          v-html="previewHtml"
        />
      </div>
    </div>
  </div>
</template>

<style>
.markdown-preview {
  font-size: 13px;
  line-height: 1.6;
  color: #3f3f46;
}
.markdown-preview > :first-child {
  margin-top: 0;
}
.markdown-preview h1 {
  margin: 0.8em 0 0.4em;
  font-size: 1.25em;
  font-weight: 600;
  color: #18181b;
}
.markdown-preview h2 {
  margin: 0.8em 0 0.4em;
  font-size: 1.1em;
  font-weight: 600;
  color: #18181b;
}
.markdown-preview h3,
.markdown-preview h4,
.markdown-preview h5,
.markdown-preview h6 {
  margin: 0.7em 0 0.4em;
  font-size: 1em;
  font-weight: 600;
  color: #27272a;
}
.markdown-preview p {
  margin: 0.4em 0;
}
.markdown-preview ul {
  margin: 0.4em 0;
  padding-left: 1.4em;
  list-style: disc;
}
.markdown-preview ol {
  margin: 0.4em 0;
  padding-left: 1.4em;
  list-style: decimal;
}
.markdown-preview li {
  margin: 0.15em 0;
}
.markdown-preview a {
  color: #0d9488;
  text-decoration: underline;
}
.markdown-preview code {
  padding: 1px 4px;
  border-radius: 4px;
  background: #f4f4f5;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
}
.markdown-preview pre {
  margin: 0.6em 0;
  padding: 8px 10px;
  border-radius: 6px;
  background: #fafafa;
  border: 1px solid #e4e4e7;
  overflow-x: auto;
}
.markdown-preview pre code {
  padding: 0;
  background: transparent;
}
.markdown-preview blockquote {
  margin: 0.5em 0;
  padding: 0.1em 0.9em;
  border-left: 3px solid #e4e4e7;
  color: #52525b;
}
.markdown-preview table {
  margin: 0.6em 0;
  border-collapse: collapse;
  font-size: 12px;
}
.markdown-preview th,
.markdown-preview td {
  padding: 3px 8px;
  border: 1px solid #e4e4e7;
  text-align: left;
}
.markdown-preview th {
  background: #fafafa;
  font-weight: 600;
}
.markdown-preview img {
  max-width: 100%;
}
.markdown-preview hr {
  margin: 0.8em 0;
  border-color: #e4e4e7;
}
</style>
