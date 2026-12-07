<script setup lang="ts">
import { ref } from 'vue'
import {
  CircleCheck,
  CircleX,
  ClipboardPaste,
  FileUp,
  Info,
  ListTree,
  Plus,
  Trash2,
  TriangleAlert,
} from 'lucide-vue-next'
import DropZone from '@/components/DropZone.vue'
import ImportEntryCard from '@/components/ImportEntryCard.vue'
import type { ImportMode } from '@/api/types'
import { PASTE_DELIMITER, pluralize, useImport } from '@/composables/useImport'

const {
  entries,
  pendingCount,
  readyCount,
  importedCount,
  failedCount,
  isBusy,
  importBlockReason,
  error,
  addDocuments,
  addPasted,
  verifyPending,
  importReady,
  removeEntry,
  clearEntries,
} = useImport()

const importModes: Array<{ value: ImportMode; label: string; description: string }> = [
  {
    value: 'create',
    label: 'Create',
    description:
      'Create a new library. The import fails when a library with the same id already exists.',
  },
  {
    value: 'upsert',
    label: 'Upsert',
    description:
      'Update an existing library to match the document, or create it when the id is missing.',
  },
  {
    value: 'replace',
    label: 'Replace',
    description:
      'Delete an existing library first, then import the document from scratch.',
  },
]

const mode = ref<ImportMode>('create')
const notice = ref<string | null>(null)
const pastedContent = ref('')

const markdownExtensions = ['.md', '.markdown']

async function handleFilesSelected(files: File[]): Promise<void> {
  notice.value = null
  const documents: { filename: string; content: string }[] = []
  let skipped = 0
  let unreadable = 0
  for (const file of files) {
    if (!isMarkdownFile(file.name)) {
      skipped += 1
      continue
    }
    try {
      documents.push({ filename: file.name, content: await readTextFile(file) })
    } catch {
      unreadable += 1
    }
  }
  const added = addDocuments(documents)

  const parts: string[] = []
  if (added > 0) {
    parts.push(`Added ${pluralize(added, 'document')} to the batch.`)
  }
  if (skipped > 0) {
    parts.push(`Skipped ${pluralize(skipped, 'non-markdown file')}.`)
  }
  if (unreadable > 0) {
    parts.push(`Could not read ${pluralize(unreadable, 'file')}.`)
  }
  notice.value = parts.length > 0 ? parts.join(' ') : null
}

function handlePasteAdd(): void {
  const added = addPasted(pastedContent.value)
  if (added === 0) {
    notice.value = 'Nothing to add — paste markdown containing at least one document.'
    return
  }
  notice.value = `Added ${pluralize(added, 'document')} to the batch.`
  pastedContent.value = ''
}

async function handleVerify(): Promise<void> {
  notice.value = null
  await verifyPending()
}

async function handleImport(): Promise<void> {
  notice.value = null
  await importReady(mode.value)
}

function isMarkdownFile(filename: string): boolean {
  const lower = filename.toLowerCase()
  return markdownExtensions.some((extension) => lower.endsWith(extension))
}

function readTextFile(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      if (typeof reader.result === 'string') {
        resolve(reader.result)
      } else {
        reject(new Error(`The content of ${file.name} could not be read.`))
      }
    }
    reader.onerror = () =>
      reject(
        reader.error ?? new Error(`The content of ${file.name} could not be read.`),
      )
    reader.readAsText(file)
  })
}
</script>

<template>
  <section class="flex flex-col gap-5">
    <header>
      <h1 class="text-lg font-semibold text-zinc-900">
        Bulk import
      </h1>
      <p class="mt-1 text-sm text-zinc-500">
        Add markdown documents, verify each one against a dry-run preview, then
        import the verified batch in one pass.
      </p>
    </header>

    <div
      v-if="error"
      class="flex items-start gap-2 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700"
    >
      <CircleX class="mt-0.5 h-4 w-4 shrink-0" />
      {{ error }}
    </div>

    <DropZone
      :disabled="isBusy"
      @select="handleFilesSelected"
    />

    <section class="rounded-lg border border-zinc-200 bg-white p-4">
      <div class="flex items-center gap-2">
        <ClipboardPaste class="h-4 w-4 text-zinc-500" />
        <h2 class="text-sm font-semibold text-zinc-900">
          Paste markdown
        </h2>
      </div>
      <textarea
        v-model="pastedContent"
        rows="6"
        class="mt-3 w-full resize-y rounded-md border border-zinc-300 bg-white px-3 py-2 font-mono text-sm text-zinc-800 placeholder:text-zinc-400 focus:border-teal-500 focus:outline-none focus:ring-1 focus:ring-teal-500"
        placeholder="Paste a markdown document with YAML front matter (a name field is required)..."
        spellcheck="false"
      />
      <div class="mt-2 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <p class="text-xs text-zinc-500">
          Separate multiple documents with a
          <code class="rounded bg-zinc-100 px-1 py-0.5 font-mono text-[11px]">
            {{ PASTE_DELIMITER }}
          </code>
          line.
        </p>
        <button
          type="button"
          class="inline-flex shrink-0 items-center justify-center gap-1.5 rounded-md border border-zinc-300 bg-white px-3 py-1.5 text-sm font-medium text-zinc-700 transition-colors hover:bg-zinc-50 disabled:cursor-not-allowed disabled:opacity-50"
          :disabled="isBusy || pastedContent.trim() === ''"
          @click="handlePasteAdd"
        >
          <Plus class="h-4 w-4" />
          Add to list
        </button>
      </div>
    </section>

    <p
      v-if="notice"
      class="flex items-start gap-2 rounded-lg border border-zinc-200 bg-white px-3 py-2 text-sm text-zinc-600"
    >
      <Info class="mt-0.5 h-4 w-4 shrink-0 text-teal-600" />
      {{ notice }}
    </p>

    <section
      v-if="entries.length > 0"
      class="flex flex-col gap-4"
    >
      <div class="flex items-center justify-between">
        <h2 class="text-sm font-semibold text-zinc-900">
          Documents ({{ entries.length }})
        </h2>
        <button
          type="button"
          class="inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-medium text-zinc-500 transition-colors hover:bg-zinc-100 hover:text-red-600 disabled:cursor-not-allowed disabled:opacity-50"
          :disabled="isBusy"
          @click="clearEntries"
        >
          <Trash2 class="h-3.5 w-3.5" />
          Clear list
        </button>
      </div>

      <ImportEntryCard
        v-for="entry in entries"
        :key="entry.id"
        :entry="entry"
        @remove="removeEntry(entry.id)"
      />

      <section class="rounded-lg border border-zinc-200 bg-white p-4">
        <h2 class="text-sm font-semibold text-zinc-900">
          Import mode
        </h2>
        <div class="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-3">
          <label
            v-for="item in importModes"
            :key="item.value"
            class="cursor-pointer rounded-lg border p-3 transition-colors"
            :class="mode === item.value
              ? 'border-teal-500 bg-teal-50'
              : 'border-zinc-200 hover:border-zinc-300'"
          >
            <span class="flex items-center gap-2">
              <input
                v-model="mode"
                type="radio"
                name="import-mode"
                :value="item.value"
                class="h-4 w-4 accent-teal-600"
              >
              <span class="text-sm font-medium text-zinc-900">{{ item.label }}</span>
            </span>
            <span class="mt-1 block text-xs text-zinc-500">{{ item.description }}</span>
          </label>
        </div>
        <p
          v-if="mode === 'replace'"
          class="mt-3 flex items-start gap-1.5 text-xs text-amber-700"
        >
          <TriangleAlert class="mt-0.5 h-3.5 w-3.5 shrink-0" />
          Existing libraries with a matching id will be deleted before the
          import runs.
        </p>
      </section>

      <div class="flex flex-col items-start gap-2 sm:flex-row sm:items-center">
        <button
          type="button"
          class="inline-flex items-center justify-center gap-1.5 rounded-md border border-zinc-300 bg-white px-3 py-1.5 text-sm font-medium text-zinc-700 transition-colors hover:bg-zinc-50 disabled:cursor-not-allowed disabled:opacity-50"
          :disabled="pendingCount === 0 || isBusy"
          @click="handleVerify"
        >
          <ListTree class="h-4 w-4" />
          Verify {{ pendingCount }} pending
        </button>
        <button
          type="button"
          class="inline-flex items-center justify-center gap-1.5 rounded-md bg-teal-600 px-3 py-1.5 text-sm font-medium text-white transition-colors hover:bg-teal-700 disabled:cursor-not-allowed disabled:opacity-50"
          :disabled="importBlockReason !== null"
          @click="handleImport"
        >
          <FileUp class="h-4 w-4" />
          Import {{ pluralize(readyCount, 'document') }}
        </button>
        <p
          v-if="importBlockReason"
          class="text-xs text-zinc-500"
        >
          {{ importBlockReason }}
        </p>
      </div>

      <div
        v-if="importedCount + failedCount > 0"
        class="flex flex-wrap items-center gap-x-5 gap-y-1.5 rounded-lg border border-zinc-200 bg-white px-4 py-2.5 text-sm"
      >
        <span class="flex items-center gap-1.5 font-medium text-teal-700">
          <CircleCheck class="h-4 w-4" />
          {{ importedCount }} imported
        </span>
        <span
          v-if="failedCount > 0"
          class="flex items-center gap-1.5 font-medium text-red-700"
        >
          <CircleX class="h-4 w-4" />
          {{ failedCount }} failed
        </span>
      </div>
    </section>
  </section>
</template>
