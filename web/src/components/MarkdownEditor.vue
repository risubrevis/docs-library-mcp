<script setup lang="ts">
import { ref } from 'vue'
import { Bold, Code, Heading2, Italic, Link, List } from 'lucide-vue-next'
import MarkdownView from './MarkdownView.vue'
import UiIconButton from './ui/UiIconButton.vue'

defineProps<{
  label: string
}>()

const content = defineModel<string>({ required: true })

type ViewMode = 'write' | 'split' | 'preview'

const mode = ref<ViewMode>('split')
const textareaEl = ref<HTMLTextAreaElement | null>(null)

const viewModes: Array<{ value: ViewMode; label: string }> = [
  { value: 'write', label: 'Write' },
  { value: 'split', label: 'Split' },
  { value: 'preview', label: 'Preview' },
]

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

// Formatting works straight on the textarea selection. The DOM is patched
// before the model update so the v-model reactivity pass sees an identical
// value and the caret survives, exactly like the Tab handler above.
function patchTextarea(next: string, caretStart: number, caretEnd = caretStart): void {
  const target = textareaEl.value
  if (target === null) {
    return
  }
  target.value = next
  content.value = next
  target.setSelectionRange(caretStart, caretEnd)
  target.focus()
}

function applyWrap(prefix: string, suffix: string): void {
  const target = textareaEl.value
  if (target === null) {
    return
  }
  const { selectionEnd, selectionStart, value } = target
  const selected = value.slice(selectionStart, selectionEnd)
  const next =
    `${value.slice(0, selectionStart)}${prefix}${selected}${suffix}${value.slice(selectionEnd)}`
  // Collapsed selections place the caret between the markers so the next
  // keystrokes land inside the wrap; real selections end after the suffix.
  const innerEnd = selectionStart + prefix.length + selected.length
  const caret = selected === '' ? innerEnd : innerEnd + suffix.length
  patchTextarea(next, caret)
}

function applyLinePrefix(prefix: string): void {
  const target = textareaEl.value
  if (target === null) {
    return
  }
  const { selectionEnd, selectionStart, value } = target
  const lineStart = selectionStart === 0 ? 0 : value.lastIndexOf('\n', selectionStart - 1) + 1
  if (value.slice(lineStart, lineStart + prefix.length) === prefix) {
    return
  }
  const next = `${value.slice(0, lineStart)}${prefix}${value.slice(lineStart)}`
  patchTextarea(next, selectionStart + prefix.length, selectionEnd + prefix.length)
}

function applyCode(): void {
  const target = textareaEl.value
  if (target === null) {
    return
  }
  // Inline backticks for single-line text, a fenced block for empty or
  // multiline selections.
  const selected = target.value.slice(target.selectionStart, target.selectionEnd)
  if (selected.includes('\n')) {
    applyWrap('```\n', '\n```')
  } else {
    applyWrap('`', '`')
  }
}

function applyLink(): void {
  const target = textareaEl.value
  if (target === null) {
    return
  }
  const { selectionEnd, selectionStart, value } = target
  const selected = value.slice(selectionStart, selectionEnd)
  const label = selected === '' ? 'text' : selected
  const next = `${value.slice(0, selectionStart)}[${label}](url)${value.slice(selectionEnd)}`
  const urlStart = selectionStart + label.length + 3
  patchTextarea(next, urlStart, urlStart + 3)
}
</script>

<template>
  <div>
    <span class="mb-1 block text-[13px] font-medium text-muted">{{ label }}</span>
    <div class="overflow-hidden rounded-lg border border-border bg-surface focus-within:border-accent">
      <div class="flex items-center justify-between gap-2 border-b border-border bg-surface-2 px-2 py-1.5">
        <div class="flex items-center gap-0.5">
          <UiIconButton
            label="Bold"
            size="sm"
            @mousedown.prevent
            @click="applyWrap('**', '**')"
          >
            <Bold class="size-3.5" />
          </UiIconButton>
          <UiIconButton
            label="Italic"
            size="sm"
            @mousedown.prevent
            @click="applyWrap('*', '*')"
          >
            <Italic class="size-3.5" />
          </UiIconButton>
          <UiIconButton
            label="Heading"
            size="sm"
            @mousedown.prevent
            @click="applyLinePrefix('## ')"
          >
            <Heading2 class="size-3.5" />
          </UiIconButton>
          <UiIconButton
            label="List"
            size="sm"
            @mousedown.prevent
            @click="applyLinePrefix('- ')"
          >
            <List class="size-3.5" />
          </UiIconButton>
          <UiIconButton
            label="Code"
            size="sm"
            @mousedown.prevent
            @click="applyCode"
          >
            <Code class="size-3.5" />
          </UiIconButton>
          <UiIconButton
            label="Link"
            size="sm"
            @mousedown.prevent
            @click="applyLink"
          >
            <Link class="size-3.5" />
          </UiIconButton>
        </div>
        <div class="flex shrink-0 items-center gap-2">
          <span class="text-[11px] text-faint">{{ content.length }} chars</span>
          <div
            class="inline-flex rounded-md border border-border bg-surface p-0.5"
            role="group"
            aria-label="Editor view mode"
          >
            <button
              v-for="item in viewModes"
              :key="item.value"
              type="button"
              class="rounded px-2 py-0.5 text-[12px] transition-colors"
              :class="mode === item.value ? 'bg-surface text-fg shadow-sm' : 'text-muted hover:text-fg'"
              :aria-pressed="mode === item.value"
              @click="mode = item.value"
            >
              {{ item.label }}
            </button>
          </div>
        </div>
      </div>
      <div
        class="grid grid-cols-1"
        :class="mode === 'split' ? 'lg:grid-cols-2 divide-x divide-border' : ''"
      >
        <div
          v-show="mode !== 'preview'"
          class="min-w-0"
        >
          <textarea
            ref="textareaEl"
            v-model="content"
            :aria-label="label"
            class="block h-[24rem] w-full resize-none bg-transparent p-3 font-mono text-[13px] leading-relaxed text-fg placeholder:text-faint focus:outline-none"
            spellcheck="false"
            @keydown="handleKeydown"
          />
        </div>
        <div
          v-if="mode !== 'write'"
          class="markdown-preview min-h-[14rem] h-[24rem] overflow-y-auto p-3"
          :class="mode === 'split' ? 'hidden lg:block min-w-0' : ''"
        >
          <!-- The read-only view carries the shared markdown styling, so both
              preview panes and the search playground render one unified look. -->
          <MarkdownView :text="content" />
        </div>
      </div>
    </div>
  </div>
</template>
