import type { ReactNode } from 'react'
import { Dialog } from '@base-ui/react/dialog'
import { Button } from './ui'

type Props = {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: string
  description: ReactNode
  confirmLabel: string
  cancelLabel?: string
  confirmVariant?: 'blue' | 'green' | 'red' | 'orange' | 'gray'
  secondaryLabel?: string
  secondaryVariant?: 'blue' | 'green' | 'red' | 'orange' | 'gray'
  secondaryDisabled?: boolean
  onSecondary?: () => void
  onConfirm: () => void
}

export function ConfirmDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel,
  cancelLabel = 'Cancel',
  confirmVariant = 'blue',
  secondaryLabel,
  secondaryVariant = 'gray',
  secondaryDisabled = false,
  onSecondary,
  onConfirm,
}: Props) {
  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Backdrop className="fixed inset-0 z-40 bg-black/70 backdrop-blur-sm" />
        <Dialog.Popup className="fixed left-1/2 top-1/2 z-50 w-[min(92vw,460px)] -translate-x-1/2 -translate-y-1/2 rounded-xl border border-zinc-800 bg-zinc-900 p-5 shadow-2xl shadow-black/60 outline-none">
          <Dialog.Title className="text-base font-semibold text-zinc-100">{title}</Dialog.Title>
          <div className="mt-2 text-sm leading-relaxed text-zinc-400">{description}</div>
          <div className="mt-5 flex justify-end gap-2">
            <Dialog.Close className="inline-flex cursor-pointer items-center rounded-md px-3 py-1.5 text-sm font-medium text-zinc-300 transition-colors hover:bg-zinc-800 hover:text-zinc-100">
              {cancelLabel}
            </Dialog.Close>
            {secondaryLabel && onSecondary && (
              <Button
                variant={secondaryVariant}
                disabled={secondaryDisabled}
                onClick={() => {
                  onSecondary()
                  onOpenChange(false)
                }}
              >
                {secondaryLabel}
              </Button>
            )}
            <Button
              variant={confirmVariant}
              onClick={() => {
                onConfirm()
                onOpenChange(false)
              }}
            >
              {confirmLabel}
            </Button>
          </div>
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
