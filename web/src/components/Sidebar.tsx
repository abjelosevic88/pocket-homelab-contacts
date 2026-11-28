import { useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { api, V1 } from '../lib/api'
import { useApp } from '../lib/app-context'
import type { Scope } from '../lib/scope'
import type { AddressBook, Group, SavedView } from '../lib/types'
import { BookDialog, canWrite, ShareDialog } from './BookDialogs'
import { Icon } from './icons'
import { Confirm, download, errMsg, Field, Kbd, type MenuItem, MenuButton, Modal, useToast } from './ui'

export interface Counts { all: number | null; favorites: number; birthdays: number; duplicates: number; keepInTouch: number }

interface Props {
  scope: Scope
  onScope: (s: Scope) => void
  counts: Counts
  onNew: () => void
  onOpen: (id: number) => void
  onNavigate: () => void
}

export function Sidebar({ scope, onScope, counts, onNew, onOpen, onNavigate }: Props) {
  const { books, categories, views, settings, patchBook, reloadBooks, reloadCategories, reloadViews, bump, status } = useApp()
  const { toast } = useToast()
  const navigate = useNavigate()
  const loc = useLocation()
  const [bookDlg, setBookDlg] = useState<AddressBook | 'new' | null>(null)
  const [share, setShare] = useState<AddressBook | null>(null)
  const [delBook, setDelBook] = useState<AddressBook | null>(null)
  const [renameLabel, setRenameLabel] = useState<string | null>(null)
  const [delLabel, setDelLabel] = useState<string | null>(null)
  const [newGroup, setNewGroup] = useState(false)
  const [renameGroup, setRenameGroup] = useState<Group | null>(null)
  const [delGroup, setDelGroup] = useState<Group | null>(null)

  const page = loc.pathname.split('/')[1] || ''
  const onList = page === '' || page === 'contacts'
  const is = (k: Scope['kind'], extra?: (s: Scope) => boolean) => onList && scope.kind === k && (!extra || extra(scope))
  const go = (s: Scope) => { onScope(s); if (!onList || page === 'contacts') navigate('/'); onNavigate() }
  const goPage = (p: string) => { navigate(p); onNavigate() }
  const labels = categories.labels || []
  const groups = categories.groups || []
  const title = settings?.title || status?.title || 'Pocket Contacts'
  const [t1, ...rest] = title.split(' ')

  const bookMenu = (b: AddressBook): MenuItem[] => {
    const manage = b.role === 'owner' || b.role === 'manage'
    return [
      { label: 'Show only this book', icon: 'eye', onSelect: () => go({ kind: 'book', id: b.id }) },
      { label: 'Name & colour…', icon: 'palette', disabled: !manage, onSelect: () => setBookDlg(b) },
      { label: 'Share…', icon: 'users', disabled: !manage || b.read_only && b.kind !== 'local', onSelect: () => setShare(b) },
      { label: 'Export .vcf', icon: 'download', onSelect: () => download(`${V1}/addressbooks/${b.id}/export.vcf`) },
      { label: 'Export .csv', icon: 'grid', onSelect: () => download(`${V1}/export.csv?book=${b.id}`) },
      ...(canWrite(b) && !b.is_default ? [{ label: 'Make default', icon: 'star', onSelect: () => patchBook(b.id, { is_default: true }).then(() => toast(`New contacts go to “${b.name}”`)).catch(e => toast(errMsg(e), 'err')) }] : []),
      'sep',
      b.role === 'owner'
        ? { label: 'Delete…', icon: 'trash', danger: true, onSelect: () => setDelBook(b) }
        : { label: 'Leave', icon: 'log-out', danger: true, onSelect: () => setDelBook(b) },
    ]
  }

  const removeBook = async (b: AddressBook) => {
    try {
      if (b.role === 'owner') await api.del(`${V1}/addressbooks/${b.id}`)
      else await api.post(`${V1}/addressbooks/${b.id}/leave`)
      if (scope.kind === 'book' && scope.id === b.id) onScope({ kind: 'all' })
      await reloadBooks(); bump()
      toast(b.role === 'owner' ? `“${b.name}” deleted` : `You left “${b.name}”`)
    } catch (e) { toast(errMsg(e), 'err') }
  }

  const deleteView = async (v: SavedView) => {
    try {
      await api.del(`${V1}/views/${v.id}`)
      if (scope.kind === 'view' && scope.id === v.id) onScope({ kind: 'all' })
      await reloadViews()
      toast(`Smart list “${v.name}” removed`)
    } catch (e) { toast(errMsg(e), 'err') }
  }

  return (
    <aside className="sidebar" aria-label="Contacts navigation">
      <div className="sb-brand">
        <img src="/favicon.svg" alt="" className="sb-logo" />
        <span className="sb-title"><b>{t1}</b>{rest.length ? ' ' + rest.join(' ') : ''}</span>
        {status?.version && <span className="sb-version" title={`Version ${status.version}`}>{/^v?\d+\.\d+/.test(status.version) ? 'v' + status.version.replace(/^v/, '').replace(/[-+].*$/, '') : status.version}</span>}
      </div>
      <div className="sb-actions">
        <button type="button" className="btn primary create-btn" onClick={() => { onNew(); onNavigate() }}><Icon name="user-plus" size={17} />New contact<Kbd>N</Kbd></button>
        <button type="button" className="btn icon-only import-btn" title="Import & scan" aria-label="Import" onClick={() => goPage('/import')}><Icon name="upload" size={16} /></button>
      </div>

      <nav className="sb-nav">
        {!!settings?.my_card_id && (
          <NavItem icon="user" label="My card" active={loc.pathname === `/contacts/${settings.my_card_id}`} onClick={() => { onOpen(settings.my_card_id); onNavigate() }} />
        )}
        <NavItem icon="contact" label="All contacts" count={counts.all} active={is('all')} onClick={() => go({ kind: 'all' })} />
        <NavItem icon="star" label="Favorites" count={counts.favorites || null} active={is('favorites')} onClick={() => go({ kind: 'favorites' })} />
        <NavItem icon="heart" label="Keep in touch" count={counts.keepInTouch || null} badge={counts.keepInTouch > 0} hint="due now" active={page === 'keep-in-touch'} onClick={() => goPage('/keep-in-touch')} />
        <NavItem icon="building" label="Companies" active={page === 'companies'} onClick={() => goPage('/companies')} />
        <NavItem icon="history" label="Recent" active={is('recent')} onClick={() => go({ kind: 'recent' })} />
        <NavItem icon="cake" label="Birthdays" count={counts.birthdays || null} hint="next 30 days" active={page === 'birthdays'} onClick={() => goPage('/birthdays')} />
        <NavItem icon="sparkles" label="Tidy up" count={counts.duplicates || null} badge active={page === 'duplicates' || page === 'cleanup'} onClick={() => goPage('/duplicates')} />
        <NavItem icon="trash" label="Recently deleted" active={page === 'deleted'} onClick={() => goPage('/deleted')} />
      </nav>

      {views.length > 0 && (
        <section className="sb-sec">
          <div className="sb-h"><span>Smart lists</span></div>
          <ul className="sb-list">
            {views.map(v => (
              <li key={v.id} className={`sb-row ${is('view', s => s.kind === 'view' && s.id === v.id) ? 'active' : ''}`}>
                <button type="button" className="sb-name with-ico" onClick={() => go({ kind: 'view', id: v.id, name: v.name, filters: v.filters })}><Icon name={v.icon || 'sliders'} size={14} className="sb-ico" /><span className="ellipsis">{v.name}</span></button>
                <MenuButton label={`More for ${v.name}`} className="btn ghost xs icon-only sb-more" align="right" items={[
                  { label: 'Remove smart list', icon: 'trash', danger: true, onSelect: () => deleteView(v) },
                ]}><Icon name="more" size={14} /></MenuButton>
              </li>
            ))}
          </ul>
        </section>
      )}

      <section className="sb-sec">
        <div className="sb-h"><span>Address books</span><button type="button" className="btn ghost xs icon-only" aria-label="New address book" title="New address book" onClick={() => setBookDlg('new')}><Icon name="plus" size={14} /></button></div>
        <ul className="sb-list">
          {books.map(b => {
            const shared = b.role !== 'owner'
            const active = is('book', s => s.kind === 'book' && s.id === b.id)
            return (
              <li key={b.id} className={`sb-row ${b.visible ? '' : 'off'} ${active ? 'active' : ''}`}>
                <button type="button" className="sb-box" style={{ ['--c' as string]: b.color }} role="checkbox" aria-checked={b.visible}
                  title={b.visible ? 'Shown in All contacts — click to hide' : 'Hidden from All contacts — click to show'}
                  onClick={() => patchBook(b.id, { visible: !b.visible }).catch(e => toast(errMsg(e), 'err'))}>
                  {b.visible && <Icon name="check" size={11} strokeWidth={3} />}
                </button>
                <button type="button" className="sb-name" onClick={() => go({ kind: 'book', id: b.id })} title={b.description || b.name}>
                  <span className="ellipsis">{b.name}</span>
                  {shared && <span className="sb-owner ellipsis">{b.owner?.name || b.owner?.email}</span>}
                  {!shared && !!b.shares?.length && <Icon name="users" size={12} className="sb-flag" title="Shared" />}
                  {b.kind !== 'local' && !b.read_only && <Icon name="refresh" size={11} className="sb-flag" title="Synced with another server" />}
                  {b.read_only && <Icon name="lock" size={11} className="sb-flag" title="Read-only — it mirrors an account" />}
                </button>
                <span className="sb-count tnum">{b.contacts || ''}</span>
                <MenuButton label={`More for ${b.name}`} className="btn ghost xs icon-only sb-more" align="right" items={() => bookMenu(b)}><Icon name="more" size={14} /></MenuButton>
              </li>
            )
          })}
        </ul>
      </section>

      <section className="sb-sec">
        <div className="sb-h">
          <span>Labels & Groups</span>
          <button type="button" className="btn ghost xs icon-only" aria-label="New Apple group" title="New Apple group" onClick={() => setNewGroup(true)}><Icon name="plus" size={14} /></button>
        </div>
        {labels.length === 0 && groups.length === 0 ? (
          <p className="muted xsmall" style={{ padding: '2px 10px', margin: 0 }}>No labels or groups yet</p>
        ) : (
          <ul className="sb-list">
            {labels.map(l => (
              <li key={l.name} className={`sb-row ${is('label', s => s.kind === 'label' && s.name === l.name) ? 'active' : ''}`}>
                <button type="button" className="sb-name with-ico" onClick={() => go({ kind: 'label', name: l.name })}><Icon name="tag" size={14} className="sb-ico" /><span className="ellipsis">{l.name}</span></button>
                <span className="sb-count tnum">{l.count}</span>
                <MenuButton label={`More for ${l.name}`} className="btn ghost xs icon-only sb-more" align="right" items={[
                  { label: 'Rename…', icon: 'edit', onSelect: () => setRenameLabel(l.name) },
                  { label: 'Export .csv', icon: 'grid', onSelect: () => download(`${V1}/export.csv?category=${encodeURIComponent(l.name)}`) },
                  { label: 'Remove label…', icon: 'trash', danger: true, onSelect: () => setDelLabel(l.name) },
                ]}><Icon name="more" size={14} /></MenuButton>
              </li>
            ))}
            {groups.map(g => (
              <li key={g.uid} className={`sb-row ${is('group', s => s.kind === 'group' && s.uid === g.uid) ? 'active' : ''}`}>
                <button type="button" className="sb-name with-ico" onClick={() => go({ kind: 'group', uid: g.uid, name: g.name })} title="Apple Contacts group"><Icon name="users" size={14} className="sb-ico" /><span className="ellipsis">{g.name}</span></button>
                <span className="sb-count tnum">{g.count}</span>
                <MenuButton label={`More for ${g.name}`} className="btn ghost xs icon-only sb-more" align="right" items={[
                  { label: 'Rename…', icon: 'edit', onSelect: () => setRenameGroup(g) },
                  { label: 'Delete group…', icon: 'trash', danger: true, onSelect: () => setDelGroup(g) },
                ]}><Icon name="more" size={14} /></MenuButton>
              </li>
            ))}
          </ul>
        )}
      </section>

      <div className="sb-foot">
        <button type="button" className={`sb-foot-link ${page === 'import' ? 'active' : ''}`} onClick={() => goPage('/import')}><Icon name="upload" size={15} />Import</button>
        <button type="button" className="sb-foot-link" onClick={() => goPage('/settings')}><Icon name="settings" size={15} />Settings</button>
      </div>

      {bookDlg && <BookDialog book={bookDlg === 'new' ? undefined : bookDlg} onClose={() => setBookDlg(null)} />}
      {share && <ShareDialog book={share} onClose={() => setShare(null)} />}
      {delBook && <Confirm title={delBook.role === 'owner' ? `Delete “${delBook.name}”?` : `Leave “${delBook.name}”?`} confirmLabel={delBook.role === 'owner' ? 'Delete' : 'Leave'}
        message={delBook.role === 'owner'
          ? <>Its {delBook.contacts} contact{delBook.contacts === 1 ? '' : 's'} are deleted too, also on every phone that syncs it. People it is shared with lose it.</>
          : <>It disappears from your list and your phone. {delBook.owner?.name || 'The owner'} keeps it and can share it again.</>}
        onCancel={() => setDelBook(null)} onConfirm={() => { const b = delBook; setDelBook(null); removeBook(b) }} />}
      {renameLabel && <RenameLabel from={renameLabel} onClose={() => setRenameLabel(null)} onDone={to => {
        if (scope.kind === 'label' && scope.name === renameLabel) onScope({ kind: 'label', name: to })
        setRenameLabel(null); reloadCategories(); bump()
      }} />}
      {delLabel && <Confirm title={`Remove the label “${delLabel}”?`} confirmLabel="Remove"
        message="The label comes off every contact you may change. The contacts themselves stay."
        onCancel={() => setDelLabel(null)} onConfirm={async () => {
          const name = delLabel; setDelLabel(null)
          try { await api.post(`${V1}/categories/delete`, { name }); if (scope.kind === 'label' && scope.name === name) onScope({ kind: 'all' }); reloadCategories(); bump(); toast(`Label “${name}” removed`) } catch (e) { toast(errMsg(e), 'err') }
        }} />}
      {newGroup && <GroupNameModal title="New Apple group" confirm="Create" onClose={() => setNewGroup(false)} onSave={async name => {
        setNewGroup(false)
        try { await api.post(`${V1}/groups`, { name }); reloadCategories(); bump(); toast(`Group “${name}” created`) } catch (e) { toast(errMsg(e), 'err') }
      }} />}
      {renameGroup && <GroupNameModal title="Rename group" initial={renameGroup.name} confirm="Rename" onClose={() => setRenameGroup(null)} onSave={async name => {
        const g = renameGroup; setRenameGroup(null)
        try {
          await api.put(`${V1}/groups/${encodeURIComponent(g.uid)}`, { name })
          if (scope.kind === 'group' && scope.uid === g.uid) onScope({ kind: 'group', uid: g.uid, name })
          reloadCategories(); bump(); toast(`Group renamed to “${name}”`)
        } catch (e) { toast(errMsg(e), 'err') }
      }} />}
      {delGroup && <Confirm title={`Delete group “${delGroup.name}”?`} confirmLabel="Delete"
        message="The group disappears from Apple Contacts. The contacts inside it stay."
        onCancel={() => setDelGroup(null)} onConfirm={async () => {
          const g = delGroup; setDelGroup(null)
          try {
            await api.del(`${V1}/groups/${encodeURIComponent(g.uid)}`)
            if (scope.kind === 'group' && scope.uid === g.uid) onScope({ kind: 'all' })
            reloadCategories(); bump(); toast(`Group “${g.name}” deleted`)
          } catch (e) { toast(errMsg(e), 'err') }
        }} />}
    </aside>
  )
}

function NavItem({ icon, label, count, active, onClick, hint, badge }: { icon: string; label: string; count?: number | null; active: boolean; onClick: () => void; hint?: string; badge?: boolean }) {
  return (
    <button type="button" className={`sb-item ${active ? 'active' : ''}`} onClick={onClick} aria-current={active ? 'page' : undefined} title={hint ? `${label} (${hint})` : label}>
      <Icon name={icon} size={16} />
      <span className="grow ellipsis">{label}</span>
      {count != null && count > 0 && <span className={badge ? 'badge warn' : 'sb-count tnum'}>{count}</span>}
    </button>
  )
}

function RenameLabel({ from, onClose, onDone }: { from: string; onClose: () => void; onDone: (to: string) => void }) {
  const { toast } = useToast()
  const [to, setTo] = useState(from)
  const [busy, setBusy] = useState(false)
  const save = async () => {
    const t = to.trim()
    if (!t || t === from) { onClose(); return }
    setBusy(true)
    try { const r = await api.post<{ changed: number }>(`${V1}/categories/rename`, { from, to: t }); toast(`Renamed on ${r?.changed ?? 0} contact${r?.changed === 1 ? '' : 's'}`); onDone(t) } catch (e) { toast(errMsg(e), 'err') } finally { setBusy(false) }
  }
  return (
    <Modal title="Rename label" size="sm" onClose={onClose} footer={<>
      <button type="button" className="btn" onClick={onClose}>Cancel</button>
      <button type="button" className="btn primary" disabled={busy || !to.trim()} onClick={save}>Rename</button>
    </>}>
      <form onSubmit={e => { e.preventDefault(); save() }}>
        <Field label="New name" help="Renames it on every contact you may change — on your phone too."><input value={to} onChange={e => setTo(e.target.value)} autoFocus /></Field>
      </form>
    </Modal>
  )
}

function GroupNameModal({ title, initial = '', confirm, onClose, onSave }: { title: string; initial?: string; confirm: string; onClose: () => void; onSave: (name: string) => void }) {
  const [name, setName] = useState(initial)
  return (
    <Modal title={title} size="sm" onClose={onClose} footer={<>
      <button type="button" className="btn" onClick={onClose}>Cancel</button>
      <button type="button" className="btn primary" disabled={!name.trim()} onClick={() => onSave(name.trim())}>{confirm}</button>
    </>}>
      <form onSubmit={e => { e.preventDefault(); if (name.trim()) onSave(name.trim()) }}>
        <Field label="Group name" help="Syncs with Apple Contacts on iPhone, iPad and Mac over CardDAV."><input value={name} onChange={e => setName(e.target.value)} autoFocus placeholder="e.g. Family, Close friends" /></Field>
      </form>
    </Modal>
  )
}
