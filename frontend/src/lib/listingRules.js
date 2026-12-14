// Mirrors backend/internal/catalog/rules.go; the server stays the authority.
export const MAX_ITEM_VALUE = 500000
export const MAX_RENTAL_DAYS = 30
export const MAX_PHOTOS = 3
export const MAX_PHOTO_BYTES = 5 * 1024 * 1024

const ALLOWED_PHRASES = /\b(?:pistol (?:lem|cat|silikon|semprot))\b/gi

const PROHIBITED = new RegExp(
  '\\b(?:senjata|pistol|senapan|airsoft|peluru|amunisi|celurit|golok|samurai|katana|sangkur|belati|petasan|mercon|kembang api|bahan peledak|dinamit|narkoba|ganja|sabu(?:[- ]sabu)?|ekstasi|miras|minuman keras|vodka|whisky|rokok|vape|ktm asli|ijazah asli|joki)\\b',
  'i',
)

export function photoProblem(file) {
  if (!['image/jpeg', 'image/png'].includes(file.type)) return 'Format foto harus JPEG atau PNG.'
  if (file.size > MAX_PHOTO_BYTES) return 'Ukuran foto maksimal 5 MB.'
  return null
}

export function listingErrors(form) {
  const fields = {}
  const title = form.title.trim()
  const description = form.description.trim()
  const price = Number(form.price_per_day)
  const value = Number(form.estimated_value)
  const days = Number(form.max_rental_days)

  if (title.length < 3) fields.title = 'Judul harus 3-120 karakter'
  if (description.length < 10) fields.description = 'Deskripsi wajib diisi, 10-2000 karakter'

  const banned = `${title}\n${description}`.replace(ALLOWED_PHRASES, ' ').match(PROHIBITED)
  if (banned) {
    fields.title = `Barang terlarang tidak boleh disewakan (terdeteksi: ${banned[0].toLowerCase()})`
  }

  if (!form.category_id) fields.category_id = 'Pilih kategori'
  if (!form.campus_location_id) fields.campus_location_id = 'Pilih lokasi COD'
  if (!Number.isInteger(value) || value < 1 || value > MAX_ITEM_VALUE) {
    fields.estimated_value = 'Nilai barang harus Rp1 sampai Rp500.000'
  }
  if (!Number.isInteger(price) || price < 1 || price > MAX_ITEM_VALUE) {
    fields.price_per_day = 'Harga per hari harus Rp1 sampai Rp500.000'
  } else if (!fields.estimated_value && price > value) {
    fields.price_per_day = 'Harga per hari tidak boleh melebihi nilai barang'
  }
  if (!Number.isInteger(days) || days < 1 || days > MAX_RENTAL_DAYS) {
    fields.max_rental_days = 'Durasi maksimal harus 1-30 hari'
  }
  return fields
}
