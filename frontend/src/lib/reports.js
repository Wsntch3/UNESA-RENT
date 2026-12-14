// Shared by the report form and the admin queue.
export const REPORT_TYPES = [
  { value: 'damage', label: 'Kerusakan barang' },
  { value: 'loss', label: 'Kehilangan barang' },
  { value: 'late', label: 'Keterlambatan pengembalian' },
  { value: 'mismatch', label: 'Barang tidak sesuai' },
  { value: 'fraud', label: 'Penipuan' },
  { value: 'harassment', label: 'Pelecehan' },
  { value: 'safety', label: 'Keamanan' },
  { value: 'technical', label: 'Masalah teknis' },
  { value: 'other', label: 'Lainnya' },
]

export function reportTypeLabel(value) {
  return REPORT_TYPES.find((item) => item.value === value)?.label || value
}

export const MAX_ATTACHMENTS = 3
export const ATTACHMENT_ACCEPT = 'application/pdf,image/jpeg,image/png'

export function attachmentProblem(file) {
  if (!ATTACHMENT_ACCEPT.split(',').includes(file.type)) return 'Bukti harus PDF, JPG, atau PNG.'
  if (file.size > 5 * 1024 * 1024) return 'Ukuran tiap bukti maksimal 5 MB.'
  return null
}
