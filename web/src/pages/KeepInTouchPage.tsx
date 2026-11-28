// Keep in touch: Personal CRM cadence dashboard with overdue, due soon, and on-track catch-ups.
import { useState } from 'react'
import { api, V1 } from '../lib/api'
import { useApp } from '../lib/app-context'
import { ago, displayName } from '../lib/contacts'
import type { KeepInTouchItem, KeepInTouchResponse, Summary } from '../lib/types'
import { ContactAvatar } from '../components/ContactAvatar'
import { Icon } from '../components/icons'
import { PageHead } from '../components/PageHead'
import { errMsg, Field, Modal, Segmented, Spinner, useAsync, useToast } from '../components/ui'

export const CADENCE_OPTIONS = [
  { value: 0, label: 'Off' },
  { value: 7, label: 'Weekly' },
  { value: 14, label: 'Every 2 weeks' },
  { value: 30, label: 'Monthly' },
  { value: 60, label: 'Every 2 months' },
  { value: 90, label: 'Quarterly' },
  { value: 180, label: 'Every 6 months' },
  { value: 365, label: 'Yearly' },
]

export function cadenceLabel(days: number): string {
  return CADENCE_OPTIONS.find(o => o.value === days)?.label || `Every ${days} days`
}

export default function KeepInTouchPage({ onMenu, onOpen, all }: { onMenu?: () => void; onOpen: (id: number) => void; all: Summary[] | null }) {
  const { version, bump, settings } = useApp()
  const { toast } = useToast()
  const data = useAsync(() => api.get<KeepInTouchResponse>(`${V1}/keep-in-touch`), [version])
  const [busyId, setBusyId] = useState<number | null>(null)
  const [logFor, setLogFor] = useState<KeepInTouchItem | null>(null)
  const [addOpen, setAddOpen] = useState(false)

  const items = data.data?.items || []
  const due = items.filter(i => i.days_until_due <= 0)
  const soon = items.filter(i => i.days_until_due > 0 && i.days_until_due <= 7)
  const ok = items.filter(i => i.days_until_due > 7)

  const quickLog = async (it: KeepInTouchItem, kind: 'call' | 'message' | 'meeting' | 'email' = 'message', note = '') => {
    setBusyId(it.contact.id)
    try {
      await api.post(`${V1}/contacts/${it.contact.id}/interactions`, { kind, note })
      toast(`Logged check-in with ${displayName(it.contact, settings?.display_order)}`)
      bump()
    } catch (e) { toast(errMsg(e), 'err') } finally { setBusyId(null) }
  }

  const snooze = async (it: KeepInTouchItem, days = 7) => {
    setBusyId(it.contact.id)
    const d = new Date(Date.now() + days * 86400000)
    const iso = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
    try {
      await api.put(`${V1}/contacts/${it.contact.id}/cadence`, { cadence_days: it.cadence_days, snoozed_until: iso })
      toast(`Snoozed ${displayName(it.contact, settings?.display_order)} for ${days} days`)
      bump()
    } catch (e) { toast(errMsg(e), 'err') } finally { setBusyId(null) }
  }

  const renderGroup = (heading: string, list: KeepInTouchItem[], warn = false) => {
    if (!list.length) return null
    return (
      <section className="bday-month">
        <h2 className="bday-month-h">{heading} ({list.length})</h2>
        <ul className="kit-list">
          {list.map(it => {
            const name = displayName(it.contact, settings?.display_order)
            const dueText = it.days_until_due < 0
              ? `${-it.days_until_due}d overdue`
              : it.days_until_due === 0
                ? 'Due today'
                : `in ${it.days_until_due}d`
            return (
              <li key={it.contact.id} className={`kit-row ${warn ? 'hot' : ''}`}>
                <button type="button" className="kit-who" onClick={() => onOpen(it.contact.id)}>
                  <ContactAvatar c={it.contact} size={38} />
                  <span className="grow kit-text">
                    <span className="kit-name ellipsis">{name}</span>
                    <span className="kit-sub">
                      {cadenceLabel(it.cadence_days)} · {it.last_contacted_at ? `Last ${ago(it.last_contacted_at)}` : 'Never logged'}
                    </span>
                  </span>
                  <span className={`kit-when ${warn ? 'hot' : ''}`}>{dueText}</span>
                </button>
                <div className="kit-actions">
                  <button type="button" className="btn sm primary" disabled={busyId === it.contact.id} onClick={() => setLogFor(it)} title="Log check-in">
                    {busyId === it.contact.id ? <Spinner size={12} /> : <Icon name="check" size={13} />}Check in
                  </button>
                  {it.days_until_due <= 0 && (
                    <button type="button" className="btn ghost sm" disabled={busyId === it.contact.id} onClick={() => snooze(it, 7)} title="Snooze 1 week">
                      <Icon name="clock" size={13} />+7d
                    </button>
                  )}
                </div>
              </li>
            )
          })}
        </ul>
      </section>
    )
  }

  return (
    <div className="page">
      <PageHead title="Keep in touch" icon="heart" onMenu={onMenu}
        sub={data.data ? (items.length ? `${items.length} tracked · ${due.length} due now` : 'Set a check-in cadence on the people who matter most') : undefined}
        actions={<button type="button" className="btn primary sm" onClick={() => setAddOpen(true)}><Icon name="plus" size={14} />Track someone</button>} />
      <div className="page-scroll">
        <div className="page-inner narrow">
          {data.error ? <div className="callout danger"><Icon name="alert" size={15} /><span>{data.error}</span></div>
            : !data.data ? <div className="center pad"><Spinner /></div>
            : !items.length ? (
              <div className="empty">
                <div className="empty-ico"><Icon name="heart" size={22} /></div>
                <h3>Stay close to the people who matter</h3>
                <div className="muted">Pick a cadence (weekly, monthly, quarterly) for friends, family or clients. Pocket Contacts reminds you when it’s time to reach out.</div>
                <button type="button" className="btn primary sm mt-s" onClick={() => setAddOpen(true)}><Icon name="plus" size={14} />Track your first contact</button>
              </div>
            ) : (
              <div className="stack">
                {renderGroup('Due now', due, true)}
                {renderGroup('Coming up this week', soon)}
                {renderGroup('On track', ok)}
              </div>
            )}
        </div>
      </div>

      {logFor && <LogCheckInModal item={logFor} onClose={() => setLogFor(null)} onSave={async (kind, note) => { const it = logFor; setLogFor(null); await quickLog(it, kind, note) }} />}
      {addOpen && <AddCadenceModal all={all || []} tracked={new Set(items.map(i => i.contact.id))} onClose={() => setAddOpen(false)} onDone={() => { setAddOpen(false); bump() }} />}
    </div>
  )
}

function LogCheckInModal({ item, onClose, onSave }: { item: KeepInTouchItem; onClose: () => void; onSave: (kind: 'call' | 'message' | 'meeting' | 'email', note: string) => void }) {
  const [kind, setKind] = useState<'call' | 'message' | 'meeting' | 'email'>('call')
  const [note, setNote] = useState('')
  return (
    <Modal title={`Check in with ${displayName(item.contact)}`} size="sm" onClose={onClose} footer={<>
      <button type="button" className="btn" onClick={onClose}>Cancel</button>
      <button type="button" className="btn primary" onClick={() => onSave(kind, note)}>Save check-in</button>
    </>}>
      <form className="stack" onSubmit={e => { e.preventDefault(); onSave(kind, note) }}>
        <Segmented label="How" value={kind} onChange={v => setKind(v as typeof kind)} options={[
          { value: 'call', label: 'Call' }, { value: 'message', label: 'Message' }, { value: 'meeting', label: 'Met' }, { value: 'email', label: 'Email' },
        ]} />
        <Field label="Note (optional)"><input value={note} onChange={e => setNote(e.target.value)} placeholder="Grabbed coffee, talked about…" autoFocus /></Field>
      </form>
    </Modal>
  )
}

function AddCadenceModal({ all, tracked, onClose, onDone }: { all: Summary[]; tracked: Set<number>; onClose: () => void; onDone: () => void }) {
  const { toast } = useToast()
  const [q, setQ] = useState('')
  const [picked, setPicked] = useState<Summary | null>(null)
  const [days, setDays] = useState(30)
  const [busy, setBusy] = useState(false)
  const matches = all.filter(c => !tracked.has(c.id) && (!q.trim() || c.fn.toLowerCase().includes(q.trim().toLowerCase()))).slice(0, 12)

  const save = async () => {
    if (!picked) return
    setBusy(true)
    try {
      await api.put(`${V1}/contacts/${picked.id}/cadence`, { cadence_days: days })
      toast(`Keeping in touch with ${displayName(picked)} (${cadenceLabel(days).toLowerCase()})`)
      onDone()
    } catch (e) { toast(errMsg(e), 'err') } finally { setBusy(false) }
  }

  return (
    <Modal title="Keep in touch with someone" onClose={onClose} footer={<>
      <button type="button" className="btn" onClick={onClose}>Cancel</button>
      <button type="button" className="btn primary" disabled={!picked || busy} onClick={save}>{busy && <Spinner size={12} />}Start tracking</button>
    </>}>
      <div className="stack">
        <Field label="Person">
          <input value={q} onChange={e => { setQ(e.target.value); setPicked(null) }} placeholder="Search your contacts…" autoFocus />
        </Field>
        {!picked ? (
          <div className="found-list" style={{ maxHeight: 220, overflowY: 'auto' }}>
            {matches.map(c => (
              <button key={c.id} type="button" className="found-row" onClick={() => { setPicked(c); setQ(displayName(c)) }}>
                <ContactAvatar c={c} size={28} />
                <span className="grow ellipsis">{displayName(c)}</span>
                {c.org && <span className="muted small ellipsis">{c.org}</span>}
              </button>
            ))}
            {matches.length === 0 && <p className="muted small">No matching contacts.</p>}
          </div>
        ) : (
          <div className="found-row on">
            <ContactAvatar c={picked} size={30} />
            <span className="grow"><b>{displayName(picked)}</b></span>
            <button type="button" className="btn ghost xs" onClick={() => { setPicked(null); setQ('') }}>Change</button>
          </div>
        )}
        <Field label="How often" group>
          <div className="chips">
            {CADENCE_OPTIONS.filter(o => o.value > 0).map(o => (
              <button key={o.value} type="button" className={`chip ${days === o.value ? 'active' : ''}`} onClick={() => setDays(o.value)}>{o.label}</button>
            ))}
          </div>
        </Field>
      </div>
    </Modal>
  )
}
