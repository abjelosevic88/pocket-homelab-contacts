// Share a contact (or My Card) in person via a scannable vCard QR code.
import { V1 } from '../lib/api'
import { buildShareVCard, displayName } from '../lib/contacts'
import type { Contact } from '../lib/types'
import { Icon } from './icons'
import { QRCode } from './QRCode'
import { copyText, download, Modal, useToast } from './ui'

export function ShareQRDialog({ contact, onClose }: { contact: Contact; onClose: () => void }) {
  const { toast } = useToast()
  const vcf = buildShareVCard(contact)
  const name = displayName(contact)

  return (
    <Modal title={`Share ${name}`} size="sm" onClose={onClose} footer={<>
      <button type="button" className="btn ghost sm" onClick={async () => toast(await copyText(vcf) ? 'Copied vCard' : 'Could not copy')}>
        <Icon name="copy" size={14} />Copy vCard
      </button>
      <button type="button" className="btn ghost sm" onClick={() => download(`${V1}/contacts/${contact.id}/vcf?download=1`)}>
        <Icon name="download" size={14} />Download .vcf
      </button>
      <span className="spacer" />
      <button type="button" className="btn primary sm" onClick={onClose}>Done</button>
    </>}>
      <div className="qr-share-box">
        <QRCode value={vcf} size={230} label={`vCard QR code for ${name}`} />
        <p className="muted small" style={{ textAlign: 'center', margin: 0 }}>
          Point any phone camera at this code to save {name}’s contact card.
        </p>
      </div>
    </Modal>
  )
}
