import { useEffect, useRef, type ReactNode } from 'react'

export function Dialog({ title, children, busy, close }: {
  title: string; children: ReactNode; busy: boolean; close: () => void
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const dialog = ref.current!
    dialog.showModal()
    return () => dialog.close()
  }, [])
  return <dialog ref={ref} className="adm-dialog" aria-labelledby="adm-dialog-title"
    onCancel={e => { e.preventDefault(); if (!busy) close() }}>
    <header><h2 id="adm-dialog-title">{title}</h2>
      <button className="adm-icon" type="button" aria-label="Закрыть" disabled={busy} onClick={close}>×</button>
    </header>{children}
  </dialog>
}
