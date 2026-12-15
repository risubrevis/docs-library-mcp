<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  CircleCheck,
  CircleX,
  ClipboardPaste,
  FileUp,
  ListTree,
  Plus,
  Trash2,
  TriangleAlert,
} from 'lucide-vue-next'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import DropZone from '@/components/DropZone.vue'
import ImportEntryCard from '@/components/ImportEntryCard.vue'
import UiBanner from '@/components/ui/UiBanner.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiPanel from '@/components/ui/UiPanel.vue'
import UiTextarea from '@/components/ui/UiTextarea.vue'
import type { ImportMode } from '@/api/types'
import { PASTE_DELIMITER, pluralize, useImport } from '@/composables/useImport'
import { useToast } from '@/composables/useToast'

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
  reverify,
  removeEntry,
  clearEntries,
} = useImport()

const toast = useToast()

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
const clearConfirmOpen = ref(false)

const verifyingActive = computed(
  () => entries.value.some((entry) => entry.status === 'verifying'),
)
const importingActive = computed(
  () => entries.value.some((entry) => entry.status === 'importing'),
)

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
  if (readyCount.value > 0) {
    toast.info(`${pluralize(readyCount.value, 'document')} ready to import`)
  }
}

async function handleImport(): Promise<void> {
  notice.value = null
  // The import targets exactly the entries that are ready when the action
  // starts, so the toast reports on that frozen set.
  const targetIds = new Set(
    entries.value
      .filter((entry) => entry.status === 'ready')
      .map((entry) => entry.id),
  )
  await importReady(mode.value)
  const targets = entries.value.filter((entry) => targetIds.has(entry.id))
  if (targets.length === 0) {
    return
  }
  const failedTargets = targets.filter((entry) => entry.status === 'failed').length
  if (failedTargets === 0) {
    toast.success(`Imported ${pluralize(targets.length, 'document')}`)
  } else {
    toast.error(`Import failed for ${pluralize(failedTargets, 'document')}`)
  }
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
  <section class="mx-auto flex w-full max-w-6xl flex-col gap-4 px-8 py-6">
    <header>
      <h1 class="text-lg font-semibold text-fg">
        Bulk import
      </h1>
      <p class="text-[13px] text-muted">
        Add markdown documents, verify each one against a dry-run preview,
        then import the verified batch in one pass.
      </p>
    </header>

    <UiBanner
      v-if="error"
      tone="danger"
    >
      {{ error }}
    </UiBanner>

    <UiPanel padded>
      <template #header>
        Add documents
      </template>
      <div class="flex flex-col gap-4">
        <DropZone
          :disabled="isBusy"
          @select="handleFilesSelected"
        />
        <div class="flex flex-col gap-2">
          <div class="flex items-center gap-2">
            <ClipboardPaste class="size-4 shrink-0 text-muted" />
            <p class="text-[13px] font-medium text-fg">
              Paste markdown
            </p>
          </div>
          <UiTextarea
            v-model="pastedContent"
            mono
            :spellcheck="false"
            :rows="4"
            placeholder="Paste a markdown document with YAML front matter (a name field is required)..."
          />
          <div class="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
            <p class="text-[12px] text-muted">
              Separate multiple documents with a
              <code class="rounded bg-surface-2 px-1 py-0.5 font-mono text-[11px] text-muted">
                {{ PASTE_DELIMITER }}
              </code>
              line.
            </p>
            <UiButton
              variant="secondary"
              :disabled="isBusy || pastedContent.trim() === ''"
              @click="handlePasteAdd"
            >
              <Plus class="size-4" />
              Add to list
            </UiButton>
          </div>
        </div>
      </div>
    </UiPanel>

    <UiBanner
      v-if="notice"
      tone="info"
      dismissible
      @dismiss="notice = null"
    >
      {{ notice }}
    </UiBanner>

    <section
      v-if="entries.length > 0"
      class="flex flex-col gap-4"
    >
      <div class="flex items-center justify-between">
        <h2 class="text-[13px] font-medium text-fg">
          Documents ({{ entries.length }})
        </h2>
        <UiButton
          variant="outline"
          size="sm"
          :disabled="isBusy"
          @click="clearConfirmOpen = true"
        >
          <Trash2 class="size-3.5" />
          Clear list
        </UiButton>
      </div>

      <ImportEntryCard
        v-for="entry in entries"
        :key="entry.id"
        :entry="entry"
        :busy="isBusy"
        @remove="removeEntry(entry.id)"
        @reverify="reverify"
      />

      <section class="flex flex-col gap-3">
        <h2 class="text-[13px] font-semibold text-fg">
          Import mode
        </h2>
        <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
          <label
            v-for="item in importModes"
            :key="item.value"
            class="flex cursor-pointer gap-3 rounded-lg border p-3 transition-colors has-[:focus-visible]:ring-1 has-[:focus-visible]:ring-accent/60"
            :class="mode === item.value
              ? 'border-accent bg-accent-soft'
              : 'border-border bg-surface hover:bg-hover'"
          >
            <input
              v-model="mode"
              type="radio"
              name="import-mode"
              :value="item.value"
              class="sr-only"
            >
            <span class="min-w-0">
              <span class="block text-sm font-medium text-fg">{{ item.label }}</span>
              <span class="mt-1 block text-[12px] text-muted">{{ item.description }}</span>
            </span>
          </label>
        </div>
        <p
          v-if="mode === 'replace'"
          class="flex items-start gap-1.5 text-[11px] text-warn-text"
        >
          <TriangleAlert class="mt-0.5 size-3.5 shrink-0" />
          Existing libraries with a matching id will be deleted before the
          import runs.
        </p>
      </section>

      <div class="sticky bottom-4 z-10 flex items-center justify-between gap-4 rounded-lg border border-border bg-surface p-4 shadow-lg">
        <div class="flex min-w-0 flex-col gap-0.5">
          <div
            v-if="importedCount + failedCount > 0"
            class="flex flex-wrap items-center gap-x-4 gap-y-1 text-[13px] text-muted"
          >
            <span class="flex items-center gap-1.5 text-accent">
              <CircleCheck class="size-4" />
              {{ importedCount }} imported
            </span>
            <span
              v-if="failedCount > 0"
              class="flex items-center gap-1.5 text-danger"
            >
              <CircleX class="size-4" />
              {{ failedCount }} failed
            </span>
          </div>
          <p
            v-if="importBlockReason"
            class="text-[11px] text-warn-text"
          >
            {{ importBlockReason }}
          </p>
        </div>
        <div class="flex shrink-0 items-center gap-2">
          <UiButton
            variant="outline"
            size="sm"
            :loading="verifyingActive"
            :disabled="pendingCount === 0 || isBusy"
            @click="handleVerify"
          >
            <ListTree class="size-4" />
            Verify {{ pendingCount }} pending
          </UiButton>
          <UiButton
            variant="primary"
            size="sm"
            :loading="importingActive"
            :disabled="importBlockReason !== null"
            @click="handleImport"
          >
            <FileUp class="size-4" />
            Import {{ pluralize(readyCount, 'document') }}
          </UiButton>
        </div>
      </div>
    </section>

    <ConfirmDialog
      v-model="clearConfirmOpen"
      danger
      title="Clear pending list?"
      :message="`Remove all ${entries.length} documents from the batch? Verified documents are discarded too.`"
      @confirm="clearEntries"
    />
  </section>
</template>
