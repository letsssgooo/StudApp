import { useState } from 'react'
import { roleNames, type Role, type Entry } from './api'

export function RoleFields({ groups, disciplines }: { groups: Entry[]; disciplines: Entry[] }) {
  const [name, setName] = useState<Role['name']>('student')
  return <>
    <label>Роль<select name="role" value={name} onChange={e => setName(e.target.value as Role['name'])}>
      {Object.entries(roleNames).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
    </select></label>
    {name === 'student' && <label>Область действия<select name="group">
      <option value="">Все заведение</option>
      {groups.map(g => <option value={g.id} key={g.id}>Группа {g.name}</option>)}
    </select></label>}
    {(name === 'teacher' || name === 'assistant') && <label>Дисциплина<select name="discipline" defaultValue="" required>
      <option value="" disabled>Выберите дисциплину</option>
      {disciplines.map(d => <option value={d.id} key={d.id}>{d.name}</option>)}
    </select></label>}
  </>
}
