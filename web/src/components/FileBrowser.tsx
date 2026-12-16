import { useCallback, useEffect, useState } from 'react'
import { api } from '../api'
import { formatSize, parentDir } from '../format'
import type { BrowseEntry, BrowseResponse } from '../types'
import { Button } from './ui'

type Props = {
  mode: 'folder' | 'file'
  initialPath: string
  suffixes: string[]
  onSelect: (path: string) => void
  onCancel: () => void
}

export function FileBrowser({ mode, initialPath, suffixes, onSelect, onCancel }: Props) {
  const [data, setData] = useState<BrowseResponse | null>(null)
  const [pathInput, setPathInput] = useState(initialPath)
  const [selectedFile, setSelectedFile] = useState<BrowseEntry | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const load = useCallback(async (target: string): Promise<boolean> => {
    setLoading(true)
    setError(null)
    try {
      const res = await api.browse(target)
      setData(res)
      setPathInput(res.path)
      setSelectedFile(null)
      return true
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
      return false
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    let cancelled = false
    const boot = async () => {
      if (initialPath) {
        const ok = await load(initialPath)
        if (!ok && !cancelled) {
          const parent = parentDir(initialPath)
          const okParent = parent && parent !== initialPath ? await load(parent) : false
          if (!okParent && !cancelled) await load('')
        }
      } else {
        await load('')
      }
    }
    void boot()
    return () => {
      cancelled = true
    }
  }, [initialPath, load])

  const entries = (data?.entries ?? []).filter((entry) => {
    if (entry.isDir) return true
    if (mode === 'folder') return false
    if (suffixes.length === 0) return true
    return suffixes.includes((entry.ext || '').toLowerCase())
  })

  const goUp = () => {
    if (!data) return
    if (data.parent === '') {
      void load('')
    } else {
      void load(data.parent)
    }
  }

  const canSelect = mode === 'folder' ? Boolean(data?.path) : Boolean(selectedFile)
  const selectedPath = mode === 'folder' ? data?.path ?? '' : selectedFile?.path ?? ''

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center gap-2">
        <Button variant="secondary" onClick={goUp} disabled={!data || data.path === ''}>
          Up
        </Button>
        <input
          className="min-w-0 flex-1 rounded-md border border-zinc-700 bg-zinc-950 px-2.5 py-1.5 font-mono text-xs text-zinc-200 outline-none focus:border-emerald-500"
          value={pathInput}
          onChange={(e) => setPathInput(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              void load(pathInput)
            }
          }}
          placeholder="Path"
        />
        <Button variant="secondary" onClick={() => void load(pathInput)}>
          Go
        </Button>
      </div>

      <div className="h-72 overflow-y-auto rounded-md border border-zinc-800 bg-zinc-950/60">
        {loading ? (
          <div className="p-4 text-sm text-zinc-500">Loading...</div>
        ) : error ? (
          <div className="p-4 text-sm text-red-400">{error}</div>
        ) : entries.length === 0 ? (
          <div className="p-4 text-sm text-zinc-500">
            {mode === 'file' ? 'No matching files in this folder.' : 'No subfolders.'}
          </div>
        ) : (
          <ul className="divide-y divide-zinc-800/60">
            {entries.map((entry) => {
              const selected = selectedFile?.path === entry.path
              return (
                <li key={entry.path}>
                  <button
                    type="button"
                    className={`flex w-full cursor-pointer items-center justify-between gap-3 px-3 py-2 text-left text-sm transition-colors ${
                      selected ? 'bg-emerald-950/70 text-emerald-200' : 'text-zinc-200 hover:bg-zinc-800/60'
                    }`}
                    onClick={() => {
                      if (entry.isDir) {
                        void load(entry.path)
                      } else {
                        setSelectedFile(entry)
                      }
                    }}
                    onDoubleClick={() => {
                      if (!entry.isDir && mode === 'file') onSelect(entry.path)
                    }}
                  >
                    <span className="flex min-w-0 items-center gap-2">
                      <span className={entry.isDir ? 'text-amber-400/80' : 'text-zinc-500'}>
                        {entry.isDir ? '▸' : '·'}
                      </span>
                      <span className="truncate">{entry.name}</span>
                    </span>
                    {!entry.isDir && (
                      <span className="shrink-0 font-mono text-[11px] text-zinc-500">
                        {formatSize(entry.size)}
                      </span>
                    )}
                  </button>
                </li>
              )
            })}
          </ul>
        )}
      </div>

      <div className="min-h-5 truncate font-mono text-[11px] text-zinc-500" title={selectedPath}>
        {selectedPath ? `Selected: ${selectedPath}` : mode === 'file' ? 'Select a file' : 'Select the current folder'}
      </div>

      <div className="flex justify-end gap-2">
        <Button variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
        <Button variant="blue" disabled={!canSelect} onClick={() => canSelect && onSelect(selectedPath)}>
          Select
        </Button>
      </div>
    </div>
  )
}
