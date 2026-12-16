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

export function CreateTaskDialog({ open, onOpenChange, meta, onCreate }: Props) {
  const templates = meta?.templates ?? []
  const [templateName, setTemplateName] = useState('')
  const [inputPath, setInputPath] = useState('')
  const [outputDir, setOutputDir] = useState('')
  const [outputTouched, setOutputTouched] = useState(false)
  const [upload, setUpload] = useState(true)
  const [view, setView] = useState<View>('form')
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const selected = templates.find((t) => t.name === templateName)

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
                    <Select.Value placeholder="Select a template" />
                    <Select.Icon className="text-zinc-500">▾</Select.Icon>
                  </Select.Trigger>
                  <Select.Portal>
                    <Select.Positioner sideOffset={6} className="z-[60]">
                      <Select.Popup className="max-h-64 min-w-[var(--anchor-width)] overflow-y-auto rounded-md border border-zinc-700 bg-zinc-900 p-1 shadow-xl shadow-black/50 outline-none">
                        <Select.List>
                          {templates.map((t) => (
                            <Select.Item
                              key={t.name}
                              value={t.name}
                              className="flex cursor-pointer items-center justify-between gap-3 rounded px-2.5 py-1.5 text-sm text-zinc-200 outline-none data-highlighted:bg-zinc-800 data-selected:text-emerald-300"
                            >
                              <span className="flex items-center gap-2">
                                <Select.ItemText>{t.name}</Select.ItemText>
                                <span className="text-[11px] text-zinc-500">
                                  {t.type} · {t.outfileSuffix}
                                </span>
                              </span>
                              <Select.ItemIndicator className="text-emerald-400">✓</Select.ItemIndicator>
                            </Select.Item>
                          ))}
                        </Select.List>
                      </Select.Popup>
                    </Select.Positioner>
                  </Select.Portal>
                </Select.Root>
              </div>

              <div className="space-y-1.5">
                <label className="block text-xs font-medium text-zinc-400">
                  {selected?.type === 'folder' ? 'Input folder' : 'Input file'}
                </label>
                <div className="flex gap-2">
                  <input
                    className={inputClass}
                    value={inputPath}
                    onChange={(e) => handleInputChange(e.target.value)}
                    placeholder={selected?.type === 'folder' ? 'Folder path on server' : 'File path on server'}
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
                initialPath={inputPath}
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
                initialPath={outputDir || inputPath}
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
