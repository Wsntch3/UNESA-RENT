export const DOCUMENT_LABELS = {
  agreement: 'Surat Perjanjian',
  handover_proof: 'Bukti Serah Terima',
  return_proof: 'Bukti Pengembalian',
  cod_receipt: 'Kuitansi COD',
  signed_agreement: 'Perjanjian Bertanda Tangan',
  other: 'Dokumen Tambahan',
}

export function documentFilename(type, mimeType = '') {
  const ext = { 'image/png': 'png', 'image/jpeg': 'jpg' }[mimeType] || 'pdf'
  switch (type) {
    case 'signed_agreement': return `perjanjian-bertanda-tangan.${ext}`
    case 'agreement': return 'surat-perjanjian-sewa.pdf'
    case 'cod_receipt': return 'kuitansi-cod.pdf'
    case 'handover_proof': return 'bukti-serah-terima.jpg'
    case 'return_proof': return 'bukti-pengembalian.jpg'
    default: return 'dokumen-rental.pdf'
  }
}
