// "Connected": the meetings, bookings, notes, to-dos, form answers, deals, table rows and leases about this person in the other Pocket apps.
import React, { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api, V1 } from '../lib/api'
import { displayName } from '../lib/contacts'
import type { BookingLink, Contact, Related, RelatedBooking, RelatedDeal, RelatedEvent, RelatedFormAnswer, RelatedLease, RelatedProjectItem, RelatedRow, RelatedSection, RelatedTask } from '../lib/types'
import { Icon } from './icons'
import { Select } from './Select'
import { CopyField, errMsg, Segmented, Spinner, useToast } from './ui'

export function RelatedPanel({ contact }: { contact: Contact }) {
  const [data, setData] = useState<Related | null>(null)
  const [err, setErr] = useState('')
  const id = contact.id
  useEffect(() => {
    let live = true
    setData(null); setErr('')
    api.get<Related>(`${V1}/contacts/${id}/related`).then(r => live && setData(r || {})).catch(e => live && setErr(errMsg(e)))
    return () => { live = false }
  }, [id])
  const name = displayName(contact).split(' ')[0]
  const upd = (patch: Partial<Related>) => setData(d => ({ ...(d || {}), ...patch }))

  const isCollapsed = (s?: RelatedSection<unknown>) =>
    !!data && (!s || s.status === 'off' || (s.status === 'error' && /not installed|switched.*off/i.test(s.detail || '')))

  const sections: { key: keyof Related; el: React.ReactNode }[] = [
    { key: 'calendar', el: <CalendarSection key="calendar" s={data ? data.calendar : undefined} loading={!data} contact={contact} name={name} onAdd={ev => upd({ calendar: { ...(data?.calendar || { status: 'ok', detail: '' }), items: [...(data?.calendar?.items || []), ev] } })} /> },
    { key: 'booking', el: <BookingSection key="booking" s={data ? data.booking : undefined} loading={!data} contact={contact} name={name} /> },
    { key: 'notes', el: <NotesSection key="notes" s={data ? data.notes : undefined} loading={!data} name={name} /> },
    { key: 'projects', el: <ProjectsSection key="projects" s={data ? data.projects : undefined} loading={!data} name={name} /> },
    { key: 'forms', el: <FormsSection key="forms" s={data ? data.forms : undefined} loading={!data} name={name} /> },
    { key: 'crm', el: <CRMSection key="crm" s={data ? data.crm : undefined} loading={!data} name={name} /> },
    { key: 'tables', el: <TablesSection key="tables" s={data ? data.tables : undefined} loading={!data} name={name} /> },
    { key: 'rentals', el: <RentalsSection key="rentals" s={data ? data.rentals : undefined} loading={!data} name={name} /> },
    { key: 'tasks', el: <TasksSection key="tasks" s={data ? data.tasks : undefined} loading={!data} contact={contact} name={name} onAdd={t => upd({ tasks: { ...(data?.tasks || { status: 'ok', detail: '' }), items: [...(data?.tasks?.items || []), t] } })} /> },
  ]
  const active = sections.filter(s => !isCollapsed(data?.[s.key] as RelatedSection<unknown> | undefined))
  const inactive = sections.filter(s => isCollapsed(data?.[s.key] as RelatedSection<unknown> | undefined))

  return (
    <aside className="related" aria-label="Connected">
      <h2 className="related-h"><Icon name="link" size={14} />Connected</h2>
      {err ? <div className="rel-card"><p className="rel-msg danger-text">{err}</p></div> : <>
        {active.map(s => s.el)}
        {inactive.length > 0 && (
          <details className="rel-more-apps">
            <summary><Icon name="plus" size={12} />{inactive.length} more Pocket app{inactive.length === 1 ? '' : 's'} (off)</summary>
            <div className="stack tight" style={{ marginTop: 8 }}>{inactive.map(s => s.el)}</div>
          </details>
        )}
      </>}
    </aside>
  )
}

const cap = (s: string) => s ? s.charAt(0).toUpperCase() + s.slice(1) : s

function Shell<T>({ icon, title, s, loading, children, action, empty, extra }: { icon: string; title: string; s: RelatedSection<T> | undefined; loading: boolean; children: React.ReactNode; action?: React.ReactNode; empty: string; extra?: React.ReactNode }) {
  const off = !loading && (!s || s.status === 'off')
  return (
    <section className={`rel-card ${off ? 'off' : ''}`}>
      <div className="rel-head">
        <span className="rel-ico"><Icon name={icon} size={14} /></span>
        {s?.app_url ? <a className="rel-title" href={s.app_url} target="_blank" rel="noreferrer">{title}</a> : <span className="rel-title">{title}</span>}
        <span className="spacer" />
        {!loading && s?.status === 'ok' && action}
      </div>
      {loading ? <div className="rel-skel"><span className="skeleton" style={{ width: '70%', height: 11 }} /><span className="skeleton" style={{ width: '45%', height: 11 }} /></div>
        : off ? <p className="rel-msg">{cap(s?.detail || '') || `${title} is off.`} <Link to="/settings/apps">Turn on in Settings → Apps</Link></p>
        : s!.status === 'error' ? <p className="rel-msg warn"><Icon name="alert" size={13} />{cap(s!.detail) || `${title} didn’t answer.`}</p>
        : !(s!.items || []).length ? <p className="rel-msg">{empty}</p>
        : children}
      {!loading && s?.status === 'ok' && extra}
    </section>
  )
}

function fmtWhen(e: RelatedEvent): string {
  const d = new Date(e.all_day ? e.start + 'T00:00:00' : e.start)
  if (isNaN(d.getTime())) return e.start
  const sameYear = d.getFullYear() === new Date().getFullYear()
  const day = d.toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short', year: sameYear ? undefined : 'numeric' })
  return e.all_day ? day : `${day}, ${d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })}`
}

function CalendarSection({ s, loading, contact, name, onAdd }: { s?: RelatedSection<RelatedEvent>; loading: boolean; contact: Contact; name: string; onAdd: (e: RelatedEvent) => void }) {
  const [open, setOpen] = useState(false)
  const [showPast, setShowPast] = useState(false)
  const items = s?.items || []
  const upcoming = items.filter(e => !e.past).sort((a, b) => a.start.localeCompare(b.start))
  const past = items.filter(e => e.past).sort((a, b) => b.start.localeCompare(a.start))
  return (
    <Shell icon="calendar" title="Pocket Calendar" s={s} loading={loading} empty={`No meetings with ${name} yet.`}
      action={<button type="button" className="btn ghost xs rel-add" onClick={() => setOpen(o => !o)} aria-expanded={open}><Icon name="plus" size={13} />New event</button>}>
      <ul className="rel-list">
        {upcoming.map(e => <EventItem key={e.id} e={e} />)}
        {upcoming.length === 0 && <li className="rel-msg">Nothing planned.</li>}
      </ul>
      {past.length > 0 && <>
        <button type="button" className="rel-more" onClick={() => setShowPast(p => !p)}><Icon name={showPast ? 'chevron-up' : 'chevron-down'} size={12} />{past.length} past meeting{past.length === 1 ? '' : 's'}</button>
        {showPast && <ul className="rel-list past">{past.slice(0, 20).map(e => <EventItem key={e.id} e={e} />)}</ul>}
      </>}
      {open && <NewEvent contact={contact} name={name} onDone={e => { setOpen(false); if (e) onAdd(e) }} />}
    </Shell>
  )
}

function EventItem({ e }: { e: RelatedEvent }) {
  return <li><a href={e.url} target="_blank" rel="noreferrer" className="rel-item"><span className="rel-item-title">{e.title || 'Untitled'}</span><span className="rel-item-sub">{fmtWhen(e)}</span></a></li>
}

const pad = (n: number) => String(n).padStart(2, '0')

function NewEvent({ contact, name, onDone }: { contact: Contact; name: string; onDone: (e: RelatedEvent | null) => void }) {
  const { toast } = useToast()
  const t = new Date(Date.now() + 86400000)
  const [title, setTitle] = useState(`Meet ${name}`)
  const [date, setDate] = useState(`${t.getFullYear()}-${pad(t.getMonth() + 1)}-${pad(t.getDate())}`)
  const [time, setTime] = useState('10:00')
  const [dur, setDur] = useState(60)
  const [busy, setBusy] = useState(false)
  const save = async () => {
    if (!title.trim() || !date || !time) return
    setBusy(true)
    try {
      const r = await api.post<{ item: RelatedEvent }>(`${V1}/contacts/${contact.id}/event`, { title: title.trim(), start: `${date}T${time}`, duration_min: dur })
      toast(contact.emails?.length ? `Event created — ${name} is invited` : 'Event created')
      onDone(r?.item || null)
    } catch (e) { toast(errMsg(e), 'err') } finally { setBusy(false) }
  }
  return (
    <form className="rel-form" onSubmit={e => { e.preventDefault(); save() }}>
      <input value={title} onChange={e => setTitle(e.target.value)} aria-label="Title" autoFocus />
      <div className="row">
        <input type="date" value={date} onChange={e => setDate(e.target.value)} aria-label="Date" required />
        <input type="time" value={time} onChange={e => setTime(e.target.value)} aria-label="Time" required step={300} />
      </div>
      <Segmented size="sm" label="Duration" value={dur} onChange={setDur} options={[{ value: 30, label: '30 min' }, { value: 60, label: '1 h' }, { value: 90, label: '1½ h' }, { value: 120, label: '2 h' }]} />
      {!contact.emails?.length && <p className="muted xsmall" style={{ margin: 0 }}>{name} has no email, so nobody is invited.</p>}
      <div className="row"><button type="submit" className="btn primary sm" disabled={busy || !title.trim()}>{busy && <Spinner size={12} />}Create</button><button type="button" className="btn ghost sm" onClick={() => onDone(null)}>Cancel</button></div>
    </form>
  )
}

function NotesSection({ s, loading, name }: { s?: RelatedSection<{ id: string; title: string; snippet?: string; updated_at?: string; url: string }>; loading: boolean; name: string }) {
  return (
    <Shell icon="note" title="Pocket Notes" s={s} loading={loading} empty={`No notes mention ${name} yet.`}
      action={s?.new_url ? <a className="btn ghost xs rel-add" href={s.new_url} target="_blank" rel="noreferrer"><Icon name="plus" size={13} />New note</a> : undefined}>
      <ul className="rel-list">
        {(s?.items || []).map(n => (
          <li key={n.id}><a href={n.url} target="_blank" rel="noreferrer" className="rel-item"><span className="rel-item-title">{n.title || 'Untitled'}</span>{n.snippet && <span className="rel-item-sub clamp">{n.snippet}</span>}</a></li>
        ))}
      </ul>
    </Shell>
  )
}

const HEALTH: Record<string, string> = { on_track: 'On track', at_risk: 'At risk', off_track: 'Off track' }

function ProjectsSection({ s, loading, name }: { s?: RelatedSection<RelatedProjectItem>; loading: boolean; name: string }) {
  const items = (s?.items || []).filter(i => i.kind === 'project' || !i.done)
  return (
    <Shell icon="briefcase" title="Pocket Projects" s={s} loading={loading} empty={`${name} isn't on any project yet.`}>
      <ul className="rel-list">
        {items.map(it => (
          <li key={it.id}><a href={it.url} target="_blank" rel="noreferrer" className={`rel-item ${it.kind === 'issue' ? 'task' : ''}`}>
            {it.kind === 'issue' && <Icon name="circle" size={13} className="rel-check" />}
            <span className="rel-item-title">{it.kind === 'issue' ? <><span className="muted">{it.identifier}</span> {it.title}</> : it.title}</span>
            {it.kind === 'project' && <span className="rel-item-sub">{[it.done ? 'Done' : HEALTH[it.health || ''], typeof it.progress === 'number' ? `${Math.round(it.progress)}% done` : '', it.target_date ? `target ${fmtDue(it.target_date)}` : ''].filter(Boolean).join(' · ')}</span>}
            {it.kind === 'issue' && it.due && <span className={`rel-due ${it.due < today() ? 'late' : ''}`}>{fmtDue(it.due)}</span>}
          </a></li>
        ))}
      </ul>
    </Shell>
  )
}

function fmtDay(iso: string): string {
  const d = new Date(iso)
  if (isNaN(d.getTime())) return iso
  return d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: d.getFullYear() === new Date().getFullYear() ? undefined : 'numeric' })
}

function FormsSection({ s, loading, name }: { s?: RelatedSection<RelatedFormAnswer>; loading: boolean; name: string }) {
  return (
    <Shell icon="inbox" title="Pocket Forms" s={s} loading={loading} empty={s?.detail ? cap(s.detail) + '.' : `${name} hasn't answered any of your forms yet.`}>
      <ul className="rel-list">
        {(s?.items || []).map(a => (
          <li key={a.id}><a href={a.url} target="_blank" rel="noreferrer" className="rel-item">
            <span className="rel-item-title">{a.emoji ? `${a.emoji} ` : ''}{a.title || 'Form'}</span>
            {a.snippet && <span className="rel-item-sub clamp">{a.snippet}</span>}
            <span className="rel-item-sub">{[a.number ? `#${a.number}` : '', fmtDay(a.created_at), a.status === 'new' ? 'New' : ''].filter(Boolean).join(' · ')}</span>
          </a></li>
        ))}
      </ul>
    </Shell>
  )
}

function fmtMoney(amount: number, currency?: string): string {
  try {
    return new Intl.NumberFormat('en-GB', { style: 'currency', currency: currency || 'EUR', maximumFractionDigits: Number.isInteger(amount) ? 0 : 2 }).format(amount)
  } catch { return `${amount.toLocaleString('en-GB')} ${currency || ''}`.trim() }
}

function CRMSection({ s, loading, name }: { s?: RelatedSection<RelatedDeal>; loading: boolean; name: string }) {
  const [showClosed, setShowClosed] = useState(false)
  const items = s?.items || []
  const open_ = items.filter(d => d.status === 'open')
  const closed = items.filter(d => d.status !== 'open')
  return (
    <Shell icon="activity" title="Pocket CRM" s={s} loading={loading} empty={s?.detail ? cap(s.detail) + '.' : `No deals with ${name} yet.`}
      action={s?.new_url ? <a className="btn ghost xs rel-add" href={s.new_url} target="_blank" rel="noreferrer"><Icon name="plus" size={13} />Start a deal</a> : undefined}>
      <ul className="rel-list">
        {open_.map(d => (
          <li key={d.id}><a href={d.url} target="_blank" rel="noreferrer" className="rel-item">
            <span className="rel-item-title">{d.title || 'Deal'}</span>
            <span className="rel-item-sub rel-deal-line">
              <span className="rel-stage"><span className="rel-stage-dot" style={d.stage_color ? { background: d.stage_color } : undefined} />{d.stage_name || 'Open'}</span>
              {typeof d.amount === 'number' && d.amount > 0 && <span>· {fmtMoney(d.amount, d.currency)}</span>}
            </span>
            {(d.next_action || d.next_due) && <span className={`rel-item-sub ${d.overdue ? 'rel-late' : ''}`}>{[d.next_action || 'Next step', d.next_due ? fmtDue(d.next_due) + (d.overdue ? ' (late)' : '') : ''].filter(Boolean).join(' · ')}</span>}
          </a></li>
        ))}
        {open_.length === 0 && <li className="rel-msg">No open deals.</li>}
      </ul>
      {closed.length > 0 && <ul className="rel-list past">
        {(showClosed ? closed : closed.slice(0, 3)).map(d => (
          <li key={d.id}><a href={d.url} target="_blank" rel="noreferrer" className="rel-item">
            <span className="rel-item-sub">{d.status === 'won' ? 'Won' : 'Lost'} · {d.title || 'Deal'}{typeof d.amount === 'number' && d.amount > 0 ? ` · ${fmtMoney(d.amount, d.currency)}` : ''}</span>
          </a></li>
        ))}
      </ul>}
      {closed.length > 3 && <button type="button" className="rel-more" onClick={() => setShowClosed(p => !p)}><Icon name={showClosed ? 'chevron-up' : 'chevron-down'} size={12} />{showClosed ? 'Fewer' : `${closed.length - 3} more won or lost`}</button>}
    </Shell>
  )
}

function TablesSection({ s, loading, name }: { s?: RelatedSection<RelatedRow>; loading: boolean; name: string }) {
  const [showAll, setShowAll] = useState(false)
  const items = s?.items || []
  return (
    <Shell icon="grid" title="In your tables" s={s} loading={loading} empty={`No rows about ${name} in your tables yet.`}>
      <ul className="rel-list">
        {(showAll ? items : items.slice(0, 8)).map(r => (
          <li key={r.id}><a href={r.url} target="_blank" rel="noreferrer" className="rel-item" title="Open the row in Pocket Tables">
            <span className="rel-item-title">{r.title || 'Row'}</span>
            <span className="rel-item-sub">{[r.base && r.base !== r.table ? `${r.table} in ${r.base}` : r.table, r.field ? `by ${r.field}` : ''].filter(Boolean).join(' · ')}</span>
          </a></li>
        ))}
      </ul>
      {items.length > 8 && <button type="button" className="rel-more" onClick={() => setShowAll(p => !p)}><Icon name={showAll ? 'chevron-up' : 'chevron-down'} size={12} />{showAll ? 'Fewer' : `${items.length - 8} more rows`}</button>}
    </Shell>
  )
}

function fmtDate(d?: string): string {
  if (!d) return ''
  const x = new Date(d.slice(0, 10) + 'T00:00:00')
  return isNaN(x.getTime()) ? d : x.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })
}

function RentalsSection({ s, loading, name }: { s?: RelatedSection<RelatedLease>; loading: boolean; name: string }) {
  const [showEnded, setShowEnded] = useState(false)
  const items = s?.items || []
  const current = items.filter(l => l.status !== 'ended')
  const ended = items.filter(l => l.status === 'ended')
  const owes = (l: RelatedLease) => l.balance > 0 ? <span className="rel-late">· owes {fmtMoney(l.balance, l.currency)}</span> : null
  return (
    <Shell icon="key" title="Renting" s={s} loading={loading} empty={s?.detail ? cap(s.detail) + '.' : `${name} doesn't rent from you.`}
      action={s?.page_url ? <a className="btn ghost xs rel-add" href={s.page_url} target="_blank" rel="noreferrer" title="Their tenant page in Pocket Rentals"><Icon name="external" size={13} />Tenant</a> : undefined}>
      <ul className="rel-list">
        {current.map(l => (
          <li key={l.id}><a href={l.url} target="_blank" rel="noreferrer" className="rel-item" title="Open the lease in Pocket Rentals">
            <span className="rel-item-title">{l.place || 'Lease'}</span>
            <span className="rel-item-sub rel-deal-line">
              <span>{l.status === 'draft' ? 'Draft' : 'Active'}</span>
              {l.rent > 0 && <span>· {fmtMoney(l.rent, l.currency)} rent</span>}
              {owes(l)}
            </span>
            {(l.start_date || l.end_date) && <span className="rel-item-sub">{l.end_date ? `${fmtDate(l.start_date)} – ${fmtDate(l.end_date)}` : `Since ${fmtDate(l.start_date)}`}</span>}
          </a></li>
        ))}
        {current.length === 0 && <li className="rel-msg">No lease running now.</li>}
      </ul>
      {ended.length > 0 && <ul className="rel-list past">
        {(showEnded ? ended : ended.slice(0, 3)).map(l => (
          <li key={l.id}><a href={l.url} target="_blank" rel="noreferrer" className="rel-item" title="Open the lease in Pocket Rentals">
            <span className="rel-item-sub">Ended{l.end_date ? ` ${fmtDate(l.end_date)}` : ''} · {l.place || 'Lease'}{l.rent > 0 ? ` · ${fmtMoney(l.rent, l.currency)} rent` : ''} {owes(l)}</span>
          </a></li>
        ))}
      </ul>}
      {ended.length > 3 && <button type="button" className="rel-more" onClick={() => setShowEnded(p => !p)}><Icon name={showEnded ? 'chevron-up' : 'chevron-down'} size={12} />{showEnded ? 'Fewer' : `${ended.length - 3} more ended`}</button>}
    </Shell>
  )
}

const BOOKING_STATUS: Record<string, string> = { pending: 'Waits for you to confirm', confirmed: 'Confirmed', declined: 'You said no', cancelled: 'Cancelled', done: 'Happened', no_show: 'They didn’t come' }

function fmtBookingWhen(b: RelatedBooking): string {
  const d = new Date(b.start)
  if (isNaN(d.getTime())) return b.start
  const now = new Date()
  const tomorrow = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1)
  const time = d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })
  const day = d.toDateString() === now.toDateString() ? 'Today' : d.toDateString() === tomorrow.toDateString() ? 'Tomorrow'
    : d.toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short', year: d.getFullYear() === now.getFullYear() ? undefined : 'numeric' })
  return `${day}, ${time}`
}

function BookingSection({ s, loading, contact, name }: { s?: RelatedSection<RelatedBooking>; loading: boolean; contact: Contact; name: string }) {
  const [open, setOpen] = useState(false)
  const [showPast, setShowPast] = useState(false)
  const items = s?.items || []
  const live = (b: RelatedBooking) => b.status !== 'cancelled' && b.status !== 'declined'
  const upcoming = items.filter(b => !b.past)
  const next = upcoming.find(live)
  const later = upcoming.filter(b => b !== next)
  const past = items.filter(b => b.past)
  return (
    <Shell icon="clock" title="Bookings" s={s} loading={loading} empty={s?.detail ? cap(s.detail) + '.' : `${name} hasn't booked a time with you yet.`}
      action={<button type="button" className="btn ghost xs rel-add" onClick={() => setOpen(o => !o)} aria-expanded={open} title="A link just for them: it books once, with their name and email filled in"><Icon name="link" size={13} />Send a booking link</button>}
      extra={open && <BookingLinkForm contact={contact} name={name} types={s?.types || []} appURL={s?.app_url} onClose={() => setOpen(false)} />}>
      {next ? <a href={next.url} target="_blank" rel="noreferrer" className="rel-item rel-next" title="Open the booking in Pocket Booking">
        <span className="rel-next-label">Next</span>
        <span className="rel-item-title">{next.emoji ? `${next.emoji} ` : ''}{next.title || 'Booking'}</span>
        <span className="rel-item-sub">{fmtBookingWhen(next)}{next.minutes ? ` · ${next.minutes} min` : ''}</span>
        {next.status === 'pending' && <span className="rel-item-sub rel-wait">{BOOKING_STATUS.pending}</span>}
      </a> : <p className="rel-msg">Nothing booked ahead.</p>}
      {later.length > 0 && <ul className="rel-list">
        {later.map(b => (
          <li key={b.id}><a href={b.url} target="_blank" rel="noreferrer" className="rel-item" title="Open the booking in Pocket Booking">
            <span className="rel-item-title">{b.emoji ? `${b.emoji} ` : ''}{b.title || 'Booking'}</span>
            <span className="rel-item-sub">{[fmtBookingWhen(b), b.status !== 'confirmed' ? BOOKING_STATUS[b.status] || b.status : ''].filter(Boolean).join(' · ')}</span>
          </a></li>
        ))}
      </ul>}
      {past.length > 0 && <ul className="rel-list past">
        {(showPast ? past : past.slice(0, 3)).map(b => (
          <li key={b.id}><a href={b.url} target="_blank" rel="noreferrer" className="rel-item" title="Open the booking in Pocket Booking">
            <span className="rel-item-sub">{[fmtBookingWhen(b), `${b.emoji ? b.emoji + ' ' : ''}${b.title || 'Booking'}`, b.status !== 'done' && b.status !== 'confirmed' ? BOOKING_STATUS[b.status] || b.status : ''].filter(Boolean).join(' · ')}</span>
          </a></li>
        ))}
      </ul>}
      {past.length > 3 && <button type="button" className="rel-more" onClick={() => setShowPast(p => !p)}><Icon name={showPast ? 'chevron-up' : 'chevron-down'} size={12} />{showPast ? 'Fewer' : `${past.length - 3} more before`}</button>}
    </Shell>
  )
}

function BookingLinkForm({ contact, name, types, appURL, onClose }: { contact: Contact; name: string; types: { id: string; title: string; emoji?: string; durations?: number[] }[]; appURL?: string; onClose: () => void }) {
  const { toast } = useToast()
  const [typeID, setTypeID] = useState(types[0]?.id || '')
  const [days, setDays] = useState(14)
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [made, setMade] = useState<BookingLink | null>(null)
  const email = contact.emails?.[0] || ''
  if (!types.length) return (
    <div className="rel-form">
      <p className="rel-msg" style={{ margin: 0 }}>You have no open booking page yet. {appURL ? <a href={appURL} target="_blank" rel="noreferrer">Make one in Pocket Booking</a> : 'Make one in Pocket Booking'}, then come back.</p>
      <div className="row"><button type="button" className="btn ghost sm" onClick={onClose}>Close</button></div>
    </div>
  )
  if (made) {
    const until = made.expires_at ? new Date(made.expires_at) : null
    const mail = email ? `mailto:${encodeURIComponent(email)}?subject=${encodeURIComponent(`Book a time: ${made.type || 'with me'}`)}&body=${encodeURIComponent(`Hi ${name},\n\nPick a time that suits you here:\n${made.url}\n`)}` : ''
    return (
      <div className="rel-form">
        <p className="rel-msg" style={{ margin: 0 }}>A link for {name}{made.type ? ` to book “${made.type}”` : ''}. It works once{until && !isNaN(until.getTime()) ? `, until ${until.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })}` : ''}; their name{email ? ' and email are' : ' is'} filled in.</p>
        <CopyField value={made.url} label="Booking link" />
        <div className="row">
          {mail && <a className="btn sm" href={mail}><Icon name="mail" size={13} />Email it</a>}
          <button type="button" className="btn ghost sm" onClick={onClose}>Done</button>
        </div>
      </div>
    )
  }
  const make = async () => {
    setBusy(true)
    try {
      const r = await api.post<BookingLink>(`${V1}/contacts/${contact.id}/booking-link`, { type_id: typeID, days, note: note.trim() })
      setMade(r)
    } catch (e) { toast(errMsg(e), 'err') } finally { setBusy(false) }
  }
  return (
    <form className="rel-form" onSubmit={e => { e.preventDefault(); make() }}>
      {types.length > 1 && <Select label="Which booking page" value={typeID} onChange={setTypeID} options={types.map(t => ({ value: t.id, label: `${t.emoji ? t.emoji + ' ' : ''}${t.title || 'Booking page'}`, hint: t.durations?.length ? t.durations.map(m => `${m} min`).join(', ') : undefined }))} />}
      {types.length === 1 && <p className="rel-msg" style={{ margin: 0 }}>For “{types[0].emoji ? types[0].emoji + ' ' : ''}{types[0].title}”</p>}
      <input value={note} onChange={e => setNote(e.target.value)} placeholder="A note for you (optional)" aria-label="A note for you (optional)" />
      <Segmented size="sm" label="Works for" value={days} onChange={setDays} options={[{ value: 7, label: '1 week' }, { value: 14, label: '2 weeks' }, { value: 30, label: '1 month' }]} />
      {!email && <p className="muted xsmall" style={{ margin: 0 }}>{name} has no email, so they type it in when they book.</p>}
      <div className="row"><button type="submit" className="btn primary sm" disabled={busy}>{busy && <Spinner size={12} />}Make the link</button><button type="button" className="btn ghost sm" onClick={onClose}>Cancel</button></div>
    </form>
  )
}

function TasksSection({ s, loading, contact, name, onAdd }: { s?: RelatedSection<RelatedTask>; loading: boolean; contact: Contact; name: string; onAdd: (t: RelatedTask) => void }) {
  const [open, setOpen] = useState(false)
  const open_ = (s?.items || []).filter(t => !t.done)
  return (
    <Shell icon="check-square" title="Pocket Tasks" s={s} loading={loading} empty={`No open to-dos about ${name}.`}
      action={<button type="button" className="btn ghost xs rel-add" onClick={() => setOpen(o => !o)} aria-expanded={open}><Icon name="bell" size={13} />Remind me</button>}>
      <ul className="rel-list">
        {open_.map(t => (
          <li key={t.id}><a href={t.url} target="_blank" rel="noreferrer" className="rel-item task"><Icon name="circle" size={13} className="rel-check" /><span className="rel-item-title">{t.title}</span>{t.due && <span className={`rel-due ${t.due < today() ? 'late' : ''}`}>{fmtDue(t.due)}</span>}</a></li>
        ))}
        {open_.length === 0 && <li className="rel-msg">All done.</li>}
      </ul>
      {open && <NewTask contact={contact} name={name} onDone={t => { setOpen(false); if (t) onAdd(t) }} />}
    </Shell>
  )
}

const today = () => { const d = new Date(); return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}` }
function fmtDue(s: string): string {
  if (s === today()) return 'Today'
  const d = new Date(s + 'T00:00:00')
  return isNaN(d.getTime()) ? s : d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })
}

function NewTask({ contact, name, onDone }: { contact: Contact; name: string; onDone: (t: RelatedTask | null) => void }) {
  const { toast } = useToast()
  const [title, setTitle] = useState(`Call ${name}`)
  const [due, setDue] = useState('')
  const [busy, setBusy] = useState(false)
  const save = async () => {
    if (!title.trim()) return
    setBusy(true)
    try {
      const r = await api.post<{ item: RelatedTask }>(`${V1}/contacts/${contact.id}/task`, { title: title.trim(), ...(due ? { due } : {}) })
      toast('Added to Pocket Tasks')
      onDone(r?.item || null)
    } catch (e) { toast(errMsg(e), 'err') } finally { setBusy(false) }
  }
  return (
    <form className="rel-form" onSubmit={e => { e.preventDefault(); save() }}>
      <input value={title} onChange={e => setTitle(e.target.value)} aria-label="What to do" autoFocus />
      <div className="row"><span className="muted small">Due</span><input type="date" value={due} onChange={e => setDue(e.target.value)} aria-label="Due date (optional)" /></div>
      <div className="row"><button type="submit" className="btn primary sm" disabled={busy || !title.trim()}>{busy && <Spinner size={12} />}Add</button><button type="button" className="btn ghost sm" onClick={() => onDone(null)}>Cancel</button></div>
    </form>
  )
}
