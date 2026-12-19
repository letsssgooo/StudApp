import { useEffect, useRef, type MouseEvent, type ReactNode } from 'react'

export function Dialog({ title, children, busy, close, animateClose = false, closeOnBackdrop = false, className }: {
  title: string; children: ReactNode; busy: boolean; close: () => void; animateClose?: boolean; closeOnBackdrop?: boolean; className?: string
}) {
  const ref = useRef<HTMLDialogElement>(null)
  const backdropPressed = useRef(false)
  const onClose = useRef(close)
  onClose.current = close

  useEffect(() => {
    const dialog = ref.current!
    dialog.showModal()
    return () => dialog.close()
  }, [])

  function dismiss() {
    const dialog = ref.current
    if (busy || !dialog || dialog.hasAttribute('data-closing')) return
    if (!animateClose || matchMedia('(prefers-reduced-motion: reduce)').matches) {
      close()
      return
    }

    dialog.setAttribute('data-closing', '')
    const animations = dialog.getAnimations()
    if (!animations.length) {
      dialog.removeAttribute('data-closing')
      close()
      return
    }
    dialog.inert = true
    void Promise.allSettled(animations.map(animation => animation.finished)).then(() => {
      if (!dialog.isConnected) return
      dialog.inert = false
      dialog.removeAttribute('data-closing')
      onClose.current()
    })
  }

  function isBackdrop(event: MouseEvent<HTMLDialogElement>) {
    if (event.target !== event.currentTarget) return false
    const bounds = event.currentTarget.getBoundingClientRect()
    return event.clientX < bounds.left || event.clientX >= bounds.right ||
      event.clientY < bounds.top || event.clientY >= bounds.bottom
  }

  return <dialog ref={ref} className={className ? 'adm-dialog ' + className : 'adm-dialog'} aria-labelledby="adm-dialog-title"
    onCancel={e => { e.preventDefault(); dismiss() }}
    onPointerDown={event => { backdropPressed.current = closeOnBackdrop && isBackdrop(event) }}
    onClick={event => {
      if (closeOnBackdrop && backdropPressed.current && isBackdrop(event)) dismiss()
      backdropPressed.current = false
    }}>
    <header><h2 id="adm-dialog-title">{title}</h2>
      <button className="adm-icon" type="button" aria-label="Закрыть" disabled={busy} onClick={dismiss}>×</button>
    </header>{children}
  </dialog>
}
