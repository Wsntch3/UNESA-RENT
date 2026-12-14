import { useState } from 'react'
import { fileSize } from '../lib/format'
import { saveBlobUrl } from '../lib/http'
import { Icon } from './ui'

export function AttachmentList({ items, load }) {
  const [busy, setBusy] = useState(null)
  const [error, setError] = useState(null)

  if (!items?.length) return null

  const download = async (item) => {
    setBusy(item.id)
    setError(null)
    try {
      saveBlobUrl(await load(item.id), item.filename)
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(null)
    }
  }

  return (
    <div className="attachment-list">
      {items.map((item) => (
        <button
          key={item.id}
          type="button"
          className="attachment"
          disabled={busy === item.id}
          onClick={() => download(item)}
          title={`Unduh ${item.filename}`}
        >
          <Icon name={busy === item.id ? 'hourglass_top' : 'download'} size={15} />
          <span className="truncate">{item.filename}</span>
          <span className="muted nowrap">{fileSize(item.size_bytes)}</span>
        </button>
      ))}
      {error ? <span className="field-error">{error}</span> : null}
    </div>
  )
}
