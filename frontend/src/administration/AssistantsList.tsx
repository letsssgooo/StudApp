import { useEffect, useState } from 'react'
import { ApiError } from '../account'
import { MemberIdentity } from './MemberPicker'
import { adminApi, type MemberSummary } from './api'

interface Props {
  institutionId: number
  disciplineId: number
  onRemove: (member: MemberSummary) => void
  onAccessChange: (status: 401 | 403) => void
}

export default function AssistantsList({ institutionId, disciplineId, onRemove, onAccessChange }: Props) {
  const [assistants, setAssistants] = useState<MemberSummary[] | 'error' | null>(null)
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    async function load() {
      try {
        const members = await adminApi(institutionId, controller.signal).assistants(disciplineId)
        if (!controller.signal.aborted) setAssistants(members)
      } catch (error) {
        if (controller.signal.aborted) return
        if (error instanceof ApiError && (error.status === 401 || error.status === 403)) onAccessChange(error.status)
        else setAssistants('error')
      }
    }
    void load()
    return () => controller.abort()
  }, [institutionId, disciplineId, onAccessChange, attempt])

  return <section className="adm-assistants" aria-labelledby="assistants-heading">
    <h2 id="assistants-heading">Текущие ассистенты</h2>
    {assistants === 'error' && <div className="adm-card adm-inset">
      <p role="alert">Не удалось загрузить список ассистентов.</p>
      <button type="button" className="adm-outline" onClick={() => {
        setAssistants(null)
        setAttempt(previous => previous + 1)
      }}>Повторить</button>
    </div>}
    {assistants === null && <p className="adm-card adm-empty" role="status">Загружаем ассистентов…</p>}
    {Array.isArray(assistants) && (assistants.length === 0
      ? <p className="adm-card adm-empty">По этой дисциплине пока нет ассистентов.</p>
      : <ul className="adm-member-list">
        {assistants.map(member => {
          const name = member.email || member.name || "Участник №" + member.id
          return <li className="adm-card adm-row adm-assistant-card" key={member.id}>
            <div className="adm-grow"><MemberIdentity member={member} /></div>
            <button type="button" className="adm-outline adm-danger" aria-label={`Снять роль ассистента ${name}`}
              onClick={() => onRemove(member)}>Снять роль ассистента</button>
          </li>
        })}
      </ul>)}
  </section>
}
