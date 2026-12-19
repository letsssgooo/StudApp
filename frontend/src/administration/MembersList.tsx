import { useCallback, useEffect, useRef, useState } from 'react'
import { ApiError } from '../account'
import { MemberIdentity } from './MemberPicker'
import { adminApi, type MemberPage, type MemberSummary } from './api'

interface Props {
  institutionId: number
  onSelect: (member: MemberSummary) => void
  onAccessChange: (status: 401 | 403) => void
}

export default function MembersList({ institutionId, onSelect, onAccessChange }: Props) {
  const [page, setPage] = useState<MemberPage | null>(null)
  const [loading, setLoading] = useState(false)
  const [failed, setFailed] = useState(false)
  const pending = useRef<AbortController | null>(null)

  const load = useCallback(async (after: string | null) => {
    if (pending.current) return
    const controller = new AbortController()
    pending.current = controller
    setLoading(true)
    setFailed(false)
    try {
      const result = await adminApi(institutionId, controller.signal).members(after)
      if (controller.signal.aborted) return
      setPage(previous => after && previous
        ? { ...result, items: [...previous.items, ...result.items] }
        : result)
    } catch (error) {
      if (controller.signal.aborted) return
      if (error instanceof ApiError && (error.status === 401 || error.status === 403)) onAccessChange(error.status)
      else setFailed(true)
    } finally {
      if (pending.current === controller) {
        pending.current = null
        setLoading(false)
      }
    }
  }, [institutionId, onAccessChange])

  useEffect(() => {
    void load(null)
    return () => {
      pending.current?.abort()
      pending.current = null
    }
  }, [load])

  return <section className="adm-card" aria-label="Список участников">
    <header className="adm-cardhead">
      <h2>Список участников</h2>
      {page && <span className="adm-muted" role="status">Показано {page.items.length}</span>}
    </header>
    {page?.items.length
      ? <ul className="adm-member-list">
        {page.items.map(member => <li className="adm-row adm-member-row" key={member.id}>
          <button type="button" className="adm-person adm-member-button" onClick={() => onSelect(member)}>
            <span className="adm-symbol" aria-hidden="true"><svg viewBox="0 0 24 24"><circle cx="12" cy="8" r="3.5" /><path d="M5 20v-1a7 7 0 0 1 14 0v1" /></svg></span>
            <span className="adm-grow"><MemberIdentity member={member} /></span><svg className="adm-chevron" viewBox="0 0 24 24" aria-hidden="true"><path d="m9 6 6 6-6 6" /></svg>
          </button>
        </li>)}
      </ul>
      : page && <p className="adm-empty">В заведении пока нет участников.</p>}
    {failed && <p className="adm-empty" role="alert">Не удалось загрузить список участников.</p>}
    {!page && loading && <p className="adm-empty" role="status">Загружаем участников…</p>}
    {(page?.nextAfter || failed) && <footer>
      <button type="button" className="adm-outline" disabled={loading} onClick={() => void load(page?.nextAfter ?? null)}>
        {loading ? 'Загружаем…' : failed ? 'Повторить' : 'Показать больше'}
      </button>
    </footer>}
  </section>
}
