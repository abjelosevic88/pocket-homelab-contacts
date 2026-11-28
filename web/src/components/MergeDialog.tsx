// Field-level merge preview modal: pick primary contact, photo, and tweak combined fields before merging.
import { useEffect, useState } from 'react'
import { api, V1 } from '../lib/api'
import { displayName } from '../lib/contacts'
import type { Card, Contact, MergePreview } from '../lib/types'
import { ContactAvatar } from './ContactAvatar'
import { Icon } from './icons'
import { errMsg, Field, Modal, Spinner, useToast } from './ui'

interface Props {
  ids: number[]
  initialPrimary?: number
  onClose: () => void
  onMerged: (c: Contact) => void
}

export function MergeDialog({ ids, initialPrimary, onClose, onMerged }: Props) {
  const { toast } = useToast()
  const [primaryId, setPrimaryId] = useState<number>(initialPrimary || ids[0])
  const [photoId, setPhotoId] = useState<number>(0)
  const [preview, setPreview] = useState<MergePreview | null>(null)
  const [card, setCard] = useState<Card | null>(null)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')

  useEffect(() => {
    let live = true
    setLoading(true); setErr('')
    api.post<MergePreview>(`${V1}/duplicates/preview`, { ids, primary_id: primaryId, photo_from_id: photoId })
      .then(r => {
        if (!live) return
        setPreview(r)
        setCard(r.card)
        if (!photoId && r.photo_contact_id) setPhotoId(r.photo_contact_id)
      })
      .catch(e => live && setErr(errMsg(e)))
      .finally(() => live && setLoading(false))
    return () => { live = false }
  }, [ids.join(','), primaryId, photoId]) // eslint-disable-line react-hooks/exhaustive-deps

  const run = async () => {
    if (!card) return
    setBusy(true)
    try {
      const merged = await api.post<Contact>(`${V1}/duplicates/merge`, {
        ids,
        primary_id: primaryId,
        photo_from_id: photoId,
        card,
      })
      toast(`Merged into ${displayName(merged)}`)
      onMerged(merged)
    } catch (e) {
      toast(errMsg(e), 'err')
    } finally {
      setBusy(false)
    }
  }

  const contacts = preview?.contacts || []
  const withPhoto = contacts.filter(c => c.has_photo)

  return (
    <Modal title={`Merge ${ids.length} contacts`} size="lg" onClose={onClose} footer={<>
      <span className="spacer" />
      <button type="button" className="btn" onClick={onClose}>Cancel</button>
      <button type="button" className="btn primary" disabled={loading || busy || !card} onClick={run}>
        {busy ? <Spinner size={13} /> : <Icon name="merge" size={14} />}Merge contacts
      </button>
    </>}>
      {err ? <div className="callout danger"><Icon name="alert" size={15} /><span>{err}</span></div>
        : loading && !card ? <div className="center pad"><Spinner /></div>
        : card && (
          <div className="stack loose">
            <Field label="Keep primary contact (UID & default name)" group>
              <div className="merge-picks">
                {contacts.map(c => (
                  <button key={c.id} type="button" className={`merge-pick ${c.id === primaryId ? 'on' : ''}`} onClick={() => setPrimaryId(c.id)}>
                    <ContactAvatar c={c} size={30} />
                    <span className="grow ellipsis">{displayName(c)}</span>
                    {c.id === primaryId && <Icon name="check" size={14} />}
                  </button>
                ))}
              </div>
            </Field>

            {withPhoto.length > 1 && (
              <Field label="Photo to keep" group>
                <div className="row wrap">
                  {withPhoto.map(c => (
                    <button key={c.id} type="button" className={`merge-photo-pick ${photoId === c.id ? 'on' : ''}`} onClick={() => setPhotoId(c.id)} title={`Photo from ${displayName(c)}`}>
                      <ContactAvatar c={c} size={44} />
                      <span className="xsmall ellipsis">{displayName(c).split(' ')[0]}</span>
                    </button>
                  ))}
                </div>
              </Field>
            )}

            <div className="set-section">
              <div className="set-section-head"><h3>Resulting card</h3></div>
              <div className="set-section-body stack">
                <div className="two-col tight">
                  <Field label="First name"><input value={card.given || ''} onChange={e => setCard({ ...card, given: e.target.value, fn: '' })} /></Field>
                  <Field label="Last name"><input value={card.family || ''} onChange={e => setCard({ ...card, family: e.target.value, fn: '' })} /></Field>
                </div>
                <div className="two-col tight">
                  <Field label="Company"><input value={card.org || ''} onChange={e => setCard({ ...card, org: e.target.value })} /></Field>
                  <Field label="Job title"><input value={card.title || ''} onChange={e => setCard({ ...card, title: e.target.value })} /></Field>
                </div>
                {!!(card.phones?.length) && (
                  <div className="merge-summary-row">
                    <span className="muted small"><Icon name="phone" size={12} /> Phones ({card.phones.length})</span>
                    <div className="chips">{card.phones.map((p, i) => <span key={i} className="chip sm">{p.value}</span>)}</div>
                  </div>
                )}
                {!!(card.emails?.length) && (
                  <div className="merge-summary-row">
                    <span className="muted small"><Icon name="mail" size={12} /> Emails ({card.emails.length})</span>
                    <div className="chips">{card.emails.map((e, i) => <span key={i} className="chip sm">{e.value}</span>)}</div>
                  </div>
                )}
                {!!(card.categories?.length) && (
                  <div className="merge-summary-row">
                    <span className="muted small"><Icon name="tag" size={12} /> Labels</span>
                    <div className="chips">{card.categories.map((l, i) => <span key={i} className="chip sm">{l}</span>)}</div>
                  </div>
                )}
                <Field label="Notes"><textarea rows={3} value={card.note || ''} onChange={e => setCard({ ...card, note: e.target.value })} /></Field>
              </div>
            </div>
            <p className="muted small" style={{ margin: 0 }}>The other {ids.length - 1} card{ids.length - 1 === 1 ? '' : 's'} move to Recently deleted (restorable for 30 days). Stars, keep-in-touch cadences and check-in logs are preserved.</p>
          </div>
        )}
    </Modal>
  )
}
