// Tidy up: Duplicates (with field-level merge), Phone E.164 normalization, and Data-health queue.
import { useState } from 'react'
import { api, V1 } from '../lib/api'
import { useApp } from '../lib/app-context'
import { displayName, fmtDate } from '../lib/contacts'
import type { Contact, DuplicateGroup, HealthReport, PhoneCleanupPlan, Summary } from '../lib/types'
import { ContactAvatar } from '../components/ContactAvatar'
import { Icon } from '../components/icons'
import { MergeDialog } from '../components/MergeDialog'
import { PageHead } from '../components/PageHead'
import { type Option, Select } from '../components/Select'
import { Confirm, errMsg, Segmented, Spinner, useAsync, useToast } from '../components/ui'

type Tab = 'dupes' | 'phones' | 'health'

const REGIONS: Option<string>[] = [
  ['', 'International only (00→+)'], ['BA', 'Bosnia and Herzegovina (+387)'], ['RS', 'Serbia (+381)'], ['HR', 'Croatia (+385)'], ['ME', 'Montenegro (+382)'], ['SI', 'Slovenia (+386)'],
  ['MK', 'North Macedonia (+389)'], ['AT', 'Austria (+43)'], ['DE', 'Germany (+49)'], ['CH', 'Switzerland (+41)'], ['GB', 'United Kingdom (+44)'], ['US', 'United States (+1)'],
  ['NL', 'Netherlands (+31)'], ['SE', 'Sweden (+46)'], ['IT', 'Italy (+39)'], ['FR', 'France (+33)'], ['ES', 'Spain (+34)'],
].map(([value, label]) => ({ value, label, keywords: value }))

export default function DuplicatesPage({ onMenu, onOpen }: { onMenu?: () => void; onOpen: (id: number) => void }) {
  const { version, bump, reloadBooks, reloadCategories, settings } = useApp()
  const { toast } = useToast()
  const [tab, setTab] = useState<Tab>('dupes')
  const [region, setRegion] = useState<string>(settings?.phone_region || 'BA')

  const list = useAsync(() => api.get<DuplicateGroup[]>(`${V1}/duplicates`), [version])
  const phonePlan = useAsync(() => api.get<PhoneCleanupPlan>(`${V1}/cleanup/phones?region=${encodeURIComponent(region)}`), [version, region])
  const health = useAsync(() => api.get<HealthReport>(`${V1}/cleanup/health`), [version])

  const [primary, setPrimary] = useState<Record<string, number>>({})
  const [busy, setBusy] = useState<string | null>(null)
  const [mergeAll, setMergeAll] = useState(false)
  const [customMerge, setCustomMerge] = useState<{ ids: number[]; primary?: number } | null>(null)
  const [progress, setProgress] = useState<{ done: number; of: number } | null>(null)
  const [phoneBusy, setPhoneBusy] = useState(false)
  const [pickedPhones, setPickedPhones] = useState<Set<number> | null>(null)

  const groups = list.data || []
  const phoneItems = phonePlan.data?.items || []
  const h = health.data

  const drop = (key: string) => list.setData(g => (g || []).filter(x => x.key !== key))
  const after = () => { bump(); reloadBooks().catch(() => {}); reloadCategories() }

  const merge = async (g: DuplicateGroup, quiet = false) => {
    const p = primary[g.key] ?? g.contacts[0].id
    await api.post(`${V1}/duplicates/merge`, { ids: g.contacts.map(c => c.id), primary_id: p })
    drop(g.key)
    if (!quiet) { toast(`Merged into ${displayName(g.contacts.find(c => c.id === p) || g.contacts[0])}`, 'ok', { label: 'Open', run: () => onOpen(p) }); after() }
  }
  const run = async (g: DuplicateGroup, what: 'merge' | 'ignore') => {
    setBusy(g.key)
    try {
      if (what === 'merge') await merge(g)
      else { await api.post(`${V1}/duplicates/ignore`, { ids: g.contacts.map(c => c.id) }); drop(g.key); toast('Got it — they stay apart'); after() }
    } catch (e) { toast(errMsg(e), 'err') } finally { setBusy(null) }
  }
  const runAll = async () => {
    setMergeAll(false)
    const todo = [...groups]
    setProgress({ done: 0, of: todo.length })
    let failed = 0
    for (let i = 0; i < todo.length; i++) {
      try { await merge(todo[i], true) } catch { failed++ }
      setProgress({ done: i + 1, of: todo.length })
    }
    setProgress(null)
    after()
    toast(failed ? `Merged ${todo.length - failed}, ${failed} failed` : `Merged ${todo.length} groups`, failed ? 'err' : 'ok')
  }

  const applyPhones = async () => {
    const ids = pickedPhones ? [...pickedPhones] : phoneItems.map(i => i.contact.id)
    if (!ids.length) return
    setPhoneBusy(true)
    try {
      const r = await api.post<{ updated: number; phones_changed: number; deduped: number }>(`${V1}/cleanup/phones`, { ids, region })
      toast(`Normalized ${r.phones_changed} number${r.phones_changed === 1 ? '' : 's'} across ${r.updated} contact${r.updated === 1 ? '' : 's'}${r.deduped ? ` (${r.deduped} dupes removed)` : ''}`)
      setPickedPhones(null)
      after()
    } catch (e) { toast(errMsg(e), 'err') } finally { setPhoneBusy(false) }
  }

  const convertToCompany = async (c: Summary) => {
    try {
      const full = await api.get<Contact>(`${V1}/contacts/${c.id}`)
      const card = { ...full.card, kind: 'org' as const, org: full.card.org || full.fn, given: '', family: '', fn: '' }
      await api.put(`${V1}/contacts/${c.id}`, { card, etag: full.etag })
      toast(`${c.fn} is now a company`)
      after()
    } catch (e) { toast(errMsg(e), 'err') }
  }

  const deleteOne = async (c: Summary) => {
    try {
      await api.del(`${V1}/contacts/${c.id}`)
      toast(`${displayName(c)} moved to Recently deleted`)
      after()
    } catch (e) { toast(errMsg(e), 'err') }
  }

  const selPhones = pickedPhones ?? new Set(phoneItems.map(i => i.contact.id))
  const togglePhone = (id: number) => {
    const n = new Set(selPhones)
    if (n.has(id)) n.delete(id); else n.add(id)
    setPickedPhones(n)
  }

  const healthCount = (h?.total_issues || 0) + (h?.likely_companies?.length || 0)

  return (
    <div className="page">
      <PageHead title="Tidy up" icon="sparkles" onMenu={onMenu}
        sub="Merge duplicates, normalize phone numbers to international format, and fix incomplete cards."
        actions={tab === 'dupes' && groups.length > 1 ? (
          <button type="button" className="btn sm" disabled={!!progress} onClick={() => setMergeAll(true)}>
            {progress ? <><Spinner size={12} />{progress.done}/{progress.of}</> : <><Icon name="merge" size={14} />Merge all ({groups.length})</>}
          </button>
        ) : undefined} />
      <div className="page-scroll">
        <div className="page-inner stack loose">
          <Segmented label="Tidy up sections" value={tab} onChange={v => setTab(v as Tab)} options={[
            { value: 'dupes', label: `Duplicates${groups.length ? ` (${groups.length})` : ''}` },
            { value: 'phones', label: `Phone numbers${phoneItems.length ? ` (${phoneItems.length})` : ''}` },
            { value: 'health', label: `Health${healthCount ? ` (${healthCount})` : ''}` },
          ]} />

          {tab === 'dupes' && (
            list.error ? <div className="callout danger"><Icon name="alert" size={15} /><span>{list.error}</span></div>
              : !list.data ? <div className="stack">{[0, 1].map(i => <div key={i} className="dupe skel"><span className="skeleton" style={{ height: 120 }} /><span className="skeleton" style={{ height: 120 }} /></div>)}</div>
              : !groups.length ? (
                <div className="empty"><div className="empty-ico"><Icon name="check-circle" size={22} /></div><h3>No duplicates</h3><div className="muted">Contacts with the same full name, email or phone number show up here. You can also select any contacts in the list and click Merge.</div></div>
              ) : (
                <div className="stack loose">
                  <p className="muted small" style={{ margin: 0 }}>Click a card to keep its name, or click <b>Customize</b> to pick photo and fields before merging. Others move to Recently deleted.</p>
                  {groups.map(g => {
                    const p = primary[g.key] ?? g.contacts[0].id
                    return (
                      <section key={g.key} className="dupe">
                        <div className="dupe-head"><span className="badge warn">{reasonText(g.reason)}</span><span className="spacer" />
                          <button type="button" className="btn ghost sm" disabled={busy === g.key} onClick={() => run(g, 'ignore')}>Not duplicates</button>
                          <button type="button" className="btn sm" disabled={busy === g.key} onClick={() => setCustomMerge({ ids: g.contacts.map(c => c.id), primary: p })}>Customize…</button>
                          <button type="button" className="btn primary sm" disabled={busy === g.key} onClick={() => run(g, 'merge')}>{busy === g.key ? <Spinner size={12} /> : <Icon name="merge" size={14} />}Merge</button>
                        </div>
                        <div className="dupe-cards">
                          {g.contacts.map(c => <DupeCard key={c.id} c={c} primary={c.id === p} onPick={() => setPrimary(m => ({ ...m, [g.key]: c.id }))} onOpen={() => onOpen(c.id)} />)}
                        </div>
                      </section>
                    )
                  })}
                </div>
              )
          )}

          {tab === 'phones' && (
            <div className="stack">
              <div className="row wrap" style={{ alignItems: 'center', gap: 10 }}>
                <div style={{ minWidth: 260 }}><Select value={region} options={REGIONS} onChange={v => { setRegion(v); setPickedPhones(null) }} label="Default country for local numbers" searchable /></div>
                <span className="spacer" />
                {phoneItems.length > 0 && (
                  <button type="button" className="btn primary sm" disabled={phoneBusy || selPhones.size === 0} onClick={applyPhones}>
                    {phoneBusy ? <Spinner size={12} /> : <Icon name="check" size={14} />}Normalize {selPhones.size} contact{selPhones.size === 1 ? '' : 's'}
                  </button>
                )}
              </div>
              {phonePlan.error ? <div className="callout danger"><Icon name="alert" size={15} /><span>{phonePlan.error}</span></div>
                : !phonePlan.data ? <div className="center pad"><Spinner /></div>
                : !phoneItems.length ? (
                  <div className="empty"><div className="empty-ico"><Icon name="check-circle" size={22} /></div><h3>All phone numbers look clean</h3><div className="muted">No local numbers or duplicate numbers on the same card to normalize for {region || 'international format'}.</div></div>
                ) : (
                  <div className="preview-wrap">
                    <table className="table preview">
                      <thead>
                        <tr>
                          <th style={{ width: 32 }}><input type="checkbox" checked={selPhones.size === phoneItems.length} onChange={e => setPickedPhones(e.target.checked ? new Set(phoneItems.map(i => i.contact.id)) : new Set())} aria-label="Select all" /></th>
                          <th>Contact</th>
                          <th>Before → After</th>
                        </tr>
                      </thead>
                      <tbody>
                        {phoneItems.map(it => (
                          <tr key={it.contact.id}>
                            <td><input type="checkbox" checked={selPhones.has(it.contact.id)} onChange={() => togglePhone(it.contact.id)} aria-label={`Select ${it.contact.fn}`} /></td>
                            <td><button type="button" className="link-btn" onClick={() => onOpen(it.contact.id)}>{displayName(it.contact)}</button></td>
                            <td>
                              <div className="stack tight">
                                {it.changes.map((ch, idx) => (
                                  <span key={idx} className="small"><span className="muted">{ch.before}</span> → <b>{ch.after}</b></span>
                                ))}
                                {it.deduped > 0 && <span className="badge warn">{it.deduped} duplicate number{it.deduped === 1 ? '' : 's'} removed</span>}
                              </div>
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
            </div>
          )}

          {tab === 'health' && (
            health.error ? <div className="callout danger"><Icon name="alert" size={15} /><span>{health.error}</span></div>
              : !h ? <div className="center pad"><Spinner /></div>
              : healthCount === 0 ? (
                <div className="empty"><div className="empty-ico"><Icon name="check-circle" size={22} /></div><h3>Your address book is in great shape</h3><div className="muted">No phone-only names, empty cards, or ambiguous single-word duplicates found.</div></div>
              ) : (
                <div className="stack loose">
                  {h.phone_as_name.length > 0 && (
                    <section className="set-section">
                      <div className="set-section-head"><h3>Phone number used as name ({h.phone_as_name.length})</h3><p>Give these people a real name or remove unknown callers.</p></div>
                      <div className="set-section-body stack tight">
                        {h.phone_as_name.map(c => (
                          <div key={c.id} className="health-row">
                            <ContactAvatar c={c} size={32} />
                            <button type="button" className="link-btn grow" style={{ textAlign: 'left' }} onClick={() => onOpen(c.id)}>{c.fn}</button>
                            <button type="button" className="btn ghost sm" onClick={() => onOpen(c.id)}>Open</button>
                            <button type="button" className="btn ghost sm danger-text" onClick={() => deleteOne(c)}>Delete</button>
                          </div>
                        ))}
                      </div>
                    </section>
                  )}

                  {h.empty.length > 0 && (
                    <section className="set-section">
                      <div className="set-section-head"><h3>No phone or email ({h.empty.length})</h3><p>Cards with no way to reach the person yet.</p></div>
                      <div className="set-section-body stack tight">
                        {h.empty.map(c => (
                          <div key={c.id} className="health-row">
                            <ContactAvatar c={c} size={32} />
                            <button type="button" className="link-btn grow" style={{ textAlign: 'left' }} onClick={() => onOpen(c.id)}>{displayName(c)}</button>
                            {c.birthday && <span className="muted small"><Icon name="cake" size={12} /> {fmtDate(c.birthday)}</span>}
                            <button type="button" className="btn ghost sm" onClick={() => onOpen(c.id)}>Open</button>
                            <button type="button" className="btn ghost sm danger-text" onClick={() => deleteOne(c)}>Delete</button>
                          </div>
                        ))}
                      </div>
                    </section>
                  )}

                  {h.duplicate_single_names.length > 0 && (
                    <section className="set-section">
                      <div className="set-section-head"><h3>Ambiguous single-word names ({h.duplicate_single_names.length})</h3><p>Multiple contacts share the same first name with no surname — add last names or merge if they are the same person.</p></div>
                      <div className="set-section-body stack">
                        {h.duplicate_single_names.map(g => (
                          <div key={g.name} className="dupe">
                            <div className="dupe-head">
                              <b>{g.name}</b><span className="muted small">({g.contacts.length})</span><span className="spacer" />
                              <button type="button" className="btn sm" onClick={() => setCustomMerge({ ids: g.contacts.map(c => c.id) })}><Icon name="merge" size={13} />Merge…</button>
                            </div>
                            <div className="stack tight">
                              {g.contacts.map(c => (
                                <div key={c.id} className="health-row">
                                  <ContactAvatar c={c} size={28} />
                                  <button type="button" className="link-btn" onClick={() => onOpen(c.id)}>{displayName(c)}</button>
                                  <span className="muted small grow ellipsis">{[...(c.phones || []), ...(c.emails || [])].join(' · ')}</span>
                                </div>
                              ))}
                            </div>
                          </div>
                        ))}
                      </div>
                    </section>
                  )}

                  {h.likely_companies.length > 0 && (
                    <section className="set-section">
                      <div className="set-section-head"><h3>Businesses saved as people ({h.likely_companies.length})</h3><p>Convert these to Company cards so they show up under Companies.</p></div>
                      <div className="set-section-body stack tight">
                        {h.likely_companies.slice(0, 30).map(c => (
                          <div key={c.id} className="health-row">
                            <ContactAvatar c={c} size={30} />
                            <button type="button" className="link-btn grow" style={{ textAlign: 'left' }} onClick={() => onOpen(c.id)}>{displayName(c)}</button>
                            <button type="button" className="btn sm" onClick={() => convertToCompany(c)}><Icon name="building" size={13} />Make company</button>
                          </div>
                        ))}
                      </div>
                    </section>
                  )}
                </div>
              )
          )}
        </div>
      </div>

      {mergeAll && <Confirm title={`Merge all ${groups.length} groups?`} confirmLabel="Merge all" danger={false}
        message="Each group is merged into the contact picked in it (the first one unless you chose another). The others go to Recently deleted, where you can get them back for 30 days."
        onCancel={() => setMergeAll(false)} onConfirm={runAll} />}
      {customMerge && <MergeDialog ids={customMerge.ids} initialPrimary={customMerge.primary} onClose={() => setCustomMerge(null)} onMerged={c => { setCustomMerge(null); after(); onOpen(c.id) }} />}
    </div>
  )
}

function reasonText(r: string): string {
  if (/name/.test(r)) return 'Same name'
  if (/email/.test(r)) return 'Same email'
  if (/phone/.test(r)) return 'Same phone'
  return r
}

function DupeCard({ c, primary, onPick, onOpen }: { c: Summary; primary: boolean; onPick: () => void; onOpen: () => void }) {
  return (
    <div className={`dupe-card ${primary ? 'primary' : ''}`} onClick={onPick} role="radio" aria-checked={primary} tabIndex={0} onKeyDown={e => { if (e.key === ' ' || e.key === 'Enter') { e.preventDefault(); onPick() } }}>
      <div className="dupe-top">
        <ContactAvatar c={c} size={40} />
        <div className="grow" style={{ minWidth: 0 }}>
          <div className="dupe-name ellipsis">{c.fn || c.org || 'No name'}</div>
          {(c.org || c.title) && <div className="muted small ellipsis">{[c.org, c.title].filter(Boolean).join(' · ')}</div>}
        </div>
        <span className="dupe-radio">{primary && <Icon name="check" size={12} strokeWidth={3} />}</span>
      </div>
      <ul className="dupe-vals">
        {(c.phones || []).map(p => <li key={'p' + p}><Icon name="phone" size={12} />{p}</li>)}
        {(c.emails || []).map(e => <li key={'e' + e}><Icon name="mail" size={12} />{e}</li>)}
        {c.birthday && <li><Icon name="cake" size={12} />{fmtDate(c.birthday)}</li>}
        {!c.phones?.length && !c.emails?.length && !c.birthday && <li className="faint">No phone or email</li>}
      </ul>
      <div className="dupe-foot">
        {primary ? <span className="dupe-keep">Keep this one</span> : <span className="faint small">Click to keep this one</span>}
        <button type="button" className="link-btn small" onClick={e => { e.stopPropagation(); onOpen() }}>Open</button>
      </div>
    </div>
  )
}
