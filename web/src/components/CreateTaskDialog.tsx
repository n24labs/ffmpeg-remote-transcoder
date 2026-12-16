import { useEffect, useState } from 'react'
import { Dialog } from '@base-ui/react/dialog'
import { Select } from '@base-ui/react/select'
import { Checkbox } from '@base-ui/react/checkbox'
import { parentDir } from '../format'
import type { CreateTaskPayload, Meta, TemplateInfo } from '../types'
import { FileBrowser } from './FileBrowser'
import { Button } from './ui'

type Props = {
  open: boolean
  onOpenChange: (open: boolean) => void
  meta: Meta | null
  onCreate: (payload: CreateTaskPayload) => Promise<void>
}

type View = 'form' | 'browse-input' | 'browse-output'

function defaultOutputDir(template: TemplateInfo | undefined, inputPath: string): string {
  if (!template || !inputPath.trim()) return ''
  return template.type === 'folder' ? inputPath.trim() : parentDir(inputPath.trim())
}

const inputClass =
  'w-full rounded-md border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-sm text-zinc-100 outline-none placeholder:text-zinc-600 focus:border-emerald-500'

function FolderIcon() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" className="h-4 w-4">
      <path d="M3 7.5A1.5 1.5 0 0 1 4.5 6h5l2 2h8A1.5 1.5 0 0 1 21 9.5v8a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 17.5v-10Z" />
    </svg>
  )
}

function FileIcon() {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" className="h-4 w-4">
      <path d="M6 3h8l4 4v14H6V3Z" />
      <path d="M14 3v4h4" />
    </svg>
  )
}

export function CreateTaskDialog({ open, onOpenChange, meta, onCreate }: Props) {
  const templates = meta?.templates ?? []
  const folderTemplates = templates.filter((t) => t.type === 'folder')
  const fileTemplates = templates.filter((t) => t.type === 'file')

  const [templateName, setTemplateName] = useState('')
  const [inputPath, setInputPath] = useState('')
  const [outputDir, setOutputDir] = useState('')
  const [outputTouched, setOutputTouched] = useState(false)
  const [upload, setUpload] = useState(true)
  const [view, setView] = useState<View>('form')
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const selected = templates.find((t) => t.name === templateName)
  const isFolder = selected?.type === 'folder'

  useEffect(() => {
    if (!open) return
    setTemplateName(templates[0]?.name ?? '')
    setInputPath('')
    setOutputDir('')
    setOutputTouched(false)
    setUpload(true)
    setView('form')
    setError(null)
    setSubmitting(false)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open])

  const handleTemplateChange = (value: string | null) => {
    const name = value ?? ''
    setTemplateName(name)
    const next = templates.find((t) => t.name === name)
    if (!outputTouched) setOutputDir(defaultOutputDir(next, inputPath))
  }

  const handleInputChange = (value: string) => {
    setInputPath(value)
    if (!outputTouched) setOutputDir(defaultOutputDir(selected, value))
  }

  const handleOutputChange = (value: string) => {
    setOutputDir(value)
    setOutputTouched(true)
  }

  const handleSubmit = async () => {
    if (!selected) {
      setError('Select a template first')
      return
    }
    if (!inputPath.trim() || !outputDir.trim()) {
      setError('Input path and output directory are required')
      return
    }
    setSubmitting(true)
    setError(null)
    try {
      await onCreate({
        template: selected.name,
        inputPath: inputPath.trim(),
        outputDir: outputDir.trim(),
        upload: upload && Boolean(meta?.uploadEnabled),
      })
      onOpenChange(false)
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setSubmitting(false)
    }
  }

  const title =
    view === 'browse-input'
      ? selected?.type === 'folder'
        ? 'Select Input Folder'
        : 'Select Input File'
      : view === 'browse-output'
        ? 'Select Output Folder'
        : 'Create Task'

  const modeTone = isFolder
    ? {
        box: 'border-violet-500/30 bg-violet-950/30',
        icon: 'border-violet-500/40 bg-violet-500/10 text-violet-300',
        title: 'text-violet-100',
        desc: 'text-violet-200/70',
        chip: 'border-violet-500/30 bg-violet-500/10 text-violet-200/80',
      }
    : {
        box: 'border-sky-500/30 bg-sky-950/30',
        icon: 'border-sky-500/40 bg-sky-500/10 text-sky-300',
        title: 'text-sky-100',
        desc: 'text-sky-200/70',
        chip: 'border-sky-500/30 bg-sky-500/10 text-sky-200/80',
      }

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Backdrop className="fixed inset-0 z-40 bg-black/70 backdrop-blur-sm" />
        <Dialog.Popup className="fixed left-1/2 top-1/2 z-50 max-h-[90vh] w-[min(92vw,680px)] -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-xl border border-zinc-800 bg-zinc-900 p-5 shadow-2xl shadow-black/60 outline-none">
          <Dialog.Title className="text-base font-semibold text-zinc-100">{title}</Dialog.Title>

          {view === 'form' ? (
            <div className="mt-4 space-y-4">
              <div className="space-y-1.5">
                <label className="block text-xs font-medium text-zinc-400">Template</label>
                <Select.Root value={templateName} onValueChange={handleTemplateChange}>
                  <Select.Trigger className="flex w-full cursor-pointer items-center justify-between rounded-md border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-left text-sm text-zinc-100 outline-none focus:border-emerald-500 data-popup-open:border-emerald-500">
                    <Select.Value placeholder="Select a template">
                      {() =>
                        selected ? (
                          <span className="flex items-center gap-2">
                            <span>{selected.name}</span>
                            <span
                              className={`rounded border px-1.5 py-0.5 text-[10px] font-medium uppercase leading-none ${
                                isFolder
                                  ? 'border-violet-500/40 bg-violet-500/10 text-violet-300'
                                  : 'border-sky-500/40 bg-sky-500/10 text-sky-300'
                              }`}
                            >
                              {selected.type}
                            </span>
                          </span>
                        ) : (
                          <span className="text-zinc-500">Select a template</span>
                        )
                      }
                    </Select.Value>
                    <Select.Icon className="text-zinc-500">▾</Select.Icon>
                  </Select.Trigger>
                  <Select.Portal>
                    <Select.Positioner sideOffset={6} className="z-[60]">
                      <Select.Popup className="max-h-72 min-w-[var(--anchor-width)] overflow-y-auto rounded-md border border-zinc-700 bg-zinc-900 p-1 shadow-xl shadow-black/50 outline-none">
                        <Select.List>
                          {folderTemplates.length > 0 && (
                            <Select.Group>
                              <Select.GroupLabel className="px-2.5 pb-1 pt-2 text-[10px] font-semibold uppercase tracking-wider text-violet-300/80">
                                Folder templates
                              </Select.GroupLabel>
                              {folderTemplates.map((t) => (
                                <Select.Item
                                  key={t.name}
                                  value={t.name}
                                  className="flex cursor-pointer items-center justify-between gap-3 rounded px-2.5 py-1.5 text-sm text-zinc-200 outline-none data-highlighted:bg-zinc-800 data-selected:text-emerald-300"
                                >
                                  <span className="flex items-center gap-2">
                                    <Select.ItemText>{t.name}</Select.ItemText>
                                    <span className="font-mono text-[11px] text-zinc-500">
                                      {t.outfileSuffix}
                                    </span>
                                  </span>
                                  <Select.ItemIndicator className="text-emerald-400">✓</Select.ItemIndicator>
                                </Select.Item>
                              ))}
                            </Select.Group>
                          )}
                          {folderTemplates.length > 0 && fileTemplates.length > 0 && (
                            <Select.Separator className="my-1 h-px bg-zinc-800" />
                          )}
                          {fileTemplates.length > 0 && (
                            <Select.Group>
                              <Select.GroupLabel className="px-2.5 pb-1 pt-2 text-[10px] font-semibold uppercase tracking-wider text-sky-300/80">
                                File templates
                              </Select.GroupLabel>
                              {fileTemplates.map((t) => (
                                <Select.Item
                                  key={t.name}
                                  value={t.name}
                                  className="flex cursor-pointer items-center justify-between gap-3 rounded px-2.5 py-1.5 text-sm text-zinc-200 outline-none data-highlighted:bg-zinc-800 data-selected:text-emerald-300"
                                >
                                  <span className="flex items-center gap-2">
                                    <Select.ItemText>{t.name}</Select.ItemText>
                                    <span className="font-mono text-[11px] text-zinc-500">
                                      {t.outfileSuffix}
                                    </span>
                                  </span>
                                  <Select.ItemIndicator className="text-emerald-400">✓</Select.ItemIndicator>
                                </Select.Item>
                              ))}
                            </Select.Group>
                          )}
                        </Select.List>
                      </Select.Popup>
                    </Select.Positioner>
                  </Select.Portal>
                </Select.Root>
              </div>

              {selected && (
                <div className={`flex items-start gap-3 rounded-lg border px-3.5 py-3 ${modeTone.box}`}>
                  <span
                    className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-md border ${modeTone.icon}`}
                  >
                    {isFolder ? <FolderIcon /> : <FileIcon />}
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className={`text-sm font-semibold ${modeTone.title}`}>
                        {isFolder ? 'Folder Mode' : 'File Mode'}
                      </span>
                      <span
                        className={`rounded border px-1.5 py-0.5 font-mono text-[10px] leading-none ${modeTone.chip}`}
                      >
                        output: &lt;input&gt;{selected.outfileSuffix}
                      </span>
                      {isFolder && selected.inputSuffixFilter.length > 0 && (
                        <span
                          className={`rounded border px-1.5 py-0.5 font-mono text-[10px] leading-none ${modeTone.chip}`}
                        >
                          input: {selected.inputSuffixFilter.join(' ')}
                        </span>
                      )}
                    </div>
                    <p className={`mt-1.5 text-xs leading-relaxed ${modeTone.desc}`}>
                      {isFolder
                        ? 'Processes all matching files directly inside the selected folder (non-recursive). Each matching file becomes a file job.'
                        : 'Processes the single selected file as the only file job of the task.'}
                    </p>
                  </div>
                </div>
              )}

              <div className="space-y-1.5">
                <label className="block text-xs font-medium text-zinc-400">
                  {isFolder ? 'Input folder' : 'Input file'}
                </label>
                <div className="flex gap-2">
                  <input
                    className={inputClass}
                    value={inputPath}
                    onChange={(e) => handleInputChange(e.target.value)}
                    placeholder={isFolder ? 'Folder path on server' : 'File path on server'}
                  />
                  <Button
                    variant="secondary"
                    className="shrink-0"
                    disabled={!selected}
                    onClick={() => setView('browse-input')}
                  >
                    Browse
                  </Button>
                </div>
              </div>

              <div className="space-y-1.5">
                <label className="block text-xs font-medium text-zinc-400">Output directory</label>
                <div className="flex gap-2">
                  <input
                    className={inputClass}
                    value={outputDir}
                    onChange={(e) => handleOutputChange(e.target.value)}
                    placeholder="Output directory on server"
                  />
                  <Button variant="secondary" className="shrink-0" onClick={() => setView('browse-output')}>
                    Browse
                  </Button>
                </div>
              </div>

              {meta?.uploadEnabled && (
                <label className="flex cursor-pointer items-center gap-2.5 text-sm text-zinc-300">
                  <Checkbox.Root
                    checked={upload}
                    onCheckedChange={(checked) => setUpload(checked)}
                    className="flex h-4 w-4 cursor-pointer items-center justify-center rounded border border-zinc-600 bg-zinc-950 outline-none data-checked:border-emerald-500 data-checked:bg-emerald-600 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-500"
                  >
                    <Checkbox.Indicator className="text-[10px] font-bold leading-none text-white">✓</Checkbox.Indicator>
                  </Checkbox.Root>
                  Upload after transcode
                </label>
              )}

              {error && (
                <pre className="whitespace-pre-wrap break-words rounded border border-red-900/60 bg-red-950/40 px-2.5 py-2 font-mono text-xs text-red-300">
                  {error}
                </pre>
              )}

              <div className="flex justify-end gap-2 pt-1">
                <Dialog.Close className="inline-flex cursor-pointer items-center rounded-md px-3 py-1.5 text-sm font-medium text-zinc-300 transition-colors hover:bg-zinc-800 hover:text-zinc-100">
                  Cancel
                </Dialog.Close>
                <Button variant="blue" disabled={submitting || !selected} onClick={() => void handleSubmit()}>
                  {submitting ? 'Creating...' : 'OK'}
                </Button>
              </div>
            </div>
          ) : view === 'browse-input' && selected ? (
            <div className="mt-4">
              <FileBrowser
                mode={selected.type === 'folder' ? 'folder' : 'file'}
                initialPath={inputPath || meta?.initialSelectPath || ''}
                suffixes={selected.inputSuffixFilter}
                onCancel={() => setView('form')}
                onSelect={(path) => {
                  setInputPath(path)
                  if (!outputTouched) setOutputDir(defaultOutputDir(selected, path))
                  setView('form')
                }}
              />
            </div>
          ) : view === 'browse-output' ? (
            <div className="mt-4">
              <FileBrowser
                mode="folder"
                initialPath={outputDir || inputPath || meta?.initialSelectPath || ''}
                suffixes={[]}
                onCancel={() => setView('form')}
                onSelect={(path) => {
                  handleOutputChange(path)
                  setView('form')
                }}
              />
            </div>
          ) : null}
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
