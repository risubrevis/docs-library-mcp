<script setup lang="ts">
import MarkdownView from './MarkdownView.vue'

defineProps<{
  label: string
}>()

const content = defineModel<string>({ required: true })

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
        >
          <!-- The read-only view carries the shared markdown styling, so both
              preview panes and the search playground render one unified look. -->
          <MarkdownView :text="content" />
        </div>
      </div>
    </div>
  </div>
</template>
