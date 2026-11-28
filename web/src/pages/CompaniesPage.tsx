// Companies: group every contact by organization and browse teams/companies at a glance.
import { useState } from 'react'
import { api, V1 } from '../lib/api'
import { useApp } from '../lib/app-context'
import { displayName, fold } from '../lib/contacts'
import type { Scope } from '../lib/scope'
import type { CompanyGroup } from '../lib/types'
import { ContactAvatar } from '../components/ContactAvatar'
import { Icon } from '../components/icons'
import { PageHead } from '../components/PageHead'
import { Spinner, useAsync } from '../components/ui'

export default function CompaniesPage({ onMenu, onOpen, onScope }: { onMenu?: () => void; onOpen: (id: number) => void; onScope: (s: Scope) => void }) {
  const { version, settings } = useApp()
  const data = useAsync(() => api.get<CompanyGroup[]>(`${V1}/companies`), [version])
  const [q, setQ] = useState('')
  const all = data.data || []
  const fq = fold(q)
  const list = fq ? all.filter(g => fold(g.name).includes(fq) || g.contacts.some(c => fold(c.fn).includes(fq))) : all

  return (
    <div className="page">
      <PageHead title="Companies" icon="building" onMenu={onMenu}
        sub={data.data ? `${all.length} compan${all.length === 1 ? 'y' : 'ies'} across your contacts` : undefined} />
      <div className="page-scroll">
        <div className="page-inner">
          {data.error ? <div className="callout danger"><Icon name="alert" size={15} /><span>{data.error}</span></div>
            : !data.data ? <div className="center pad"><Spinner /></div>
            : !all.length ? (
              <div className="empty">
                <div className="empty-ico"><Icon name="building" size={22} /></div>
                <h3>No companies yet</h3>
                <div className="muted">Add a company to a contact (or create a Company card) and everyone who works there is grouped here.</div>
              </div>
            ) : (
              <div className="stack">
                <div className="search" style={{ maxWidth: 340 }}>
                  <Icon name="search" size={15} className="search-ico" />
                  <input type="search" value={q} onChange={e => setQ(e.target.value)} placeholder="Filter companies or people…" aria-label="Filter companies" />
                </div>
                <div className="company-grid">
                  {list.map(g => (
                    <section key={g.key} className="company-card">
                      <header className="company-head">
                        <span className="company-ico"><Icon name="building" size={16} /></span>
                        <div className="grow" style={{ minWidth: 0 }}>
                          <h3 className="ellipsis" title={g.name}>{g.name}</h3>
                          <span className="muted small">{g.count} {g.count === 1 ? 'contact' : 'contacts'}</span>
                        </div>
                        <button type="button" className="btn ghost xs" onClick={() => onScope({ kind: 'org', name: g.name })} title="Open in list">Open list</button>
                      </header>
                      <ul className="company-members">
                        {g.contacts.slice(0, 6).map(c => (
                          <li key={c.id}>
                            <button type="button" className="company-member" onClick={() => onOpen(c.id)}>
                              <ContactAvatar c={c} size={26} />
                              <span className="grow ellipsis">{displayName(c, settings?.display_order)}</span>
                              {c.title && <span className="muted xsmall ellipsis company-member-title" title={c.title}>{c.title}</span>}
                            </button>
                          </li>
                        ))}
                        {g.contacts.length > 6 && (
                          <li><button type="button" className="link-btn small" onClick={() => onScope({ kind: 'org', name: g.name })}>+{g.contacts.length - 6} more…</button></li>
                        )}
                      </ul>
                    </section>
                  ))}
                </div>
              </div>
            )}
        </div>
      </div>
    </div>
  )
}
