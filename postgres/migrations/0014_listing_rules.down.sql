-- Gagal dijalankan bila sudah ada data yang memakai nilai baru (tipe laporan/dokumen,
-- aksi forward_report). Itu disengaja agar data tidak hilang diam-diam.
ALTER TABLE moderation_actions DROP CONSTRAINT moderation_actions_action_check;
ALTER TABLE moderation_actions ADD CONSTRAINT moderation_actions_action_check CHECK (
    action IN (
        'takedown_listing', 'restore_listing',
        'suspend_user', 'reactivate_user',
        'resolve_report', 'reject_report', 'approve_template',
        'delete_unverified_user', 'download_document', 'export_data', 'revoke_ktm',
        'verify_ktm', 'reject_ktm', 'view_ktm_file'
    )
);

DROP TABLE report_attachments;
ALTER TABLE reports DROP COLUMN forwarded_at, DROP COLUMN forwarded_by;
ALTER TABLE reports DROP CONSTRAINT reports_type_check;
ALTER TABLE reports ADD CONSTRAINT reports_type_check CHECK (
    type IN ('technical', 'safety', 'fraud', 'harassment', 'other')
);

ALTER TABLE rental_documents DROP CONSTRAINT rental_documents_type_check;
ALTER TABLE rental_documents ADD CONSTRAINT rental_documents_type_check CHECK (
    type IN ('agreement', 'handover_proof', 'return_proof', 'cod_receipt', 'other')
);

-- Fungsi rentals_before_write kembali ke versi 0003.
CREATE OR REPLACE FUNCTION rentals_before_write()
RETURNS TRIGGER AS $$
DECLARE
    listing_owner  UUID;
    listing_active BOOLEAN;
    listing_price  INTEGER;
BEGIN
    IF TG_OP = 'UPDATE' AND NEW.listing_id <> OLD.listing_id THEN
        RAISE EXCEPTION 'listing_id tidak boleh diubah' USING ERRCODE = '23514';
    END IF;
    IF TG_OP = 'UPDATE' AND NEW.renter_id <> OLD.renter_id THEN
        RAISE EXCEPTION 'renter_id tidak boleh diubah' USING ERRCODE = '23514';
    END IF;
    IF TG_OP = 'UPDATE' AND NEW.price_per_day_snapshot <> OLD.price_per_day_snapshot THEN
        RAISE EXCEPTION 'price_per_day_snapshot tidak boleh diubah' USING ERRCODE = '23514';
    END IF;
    SELECT l.owner_id, l.is_active, l.price_per_day
      INTO listing_owner, listing_active, listing_price
      FROM listings l WHERE l.id = NEW.listing_id;
    IF listing_owner IS NULL THEN
        RAISE EXCEPTION 'Listing tidak ditemukan' USING ERRCODE = '23503';
    END IF;
    NEW.owner_id := listing_owner;
    IF TG_OP = 'INSERT' THEN NEW.price_per_day_snapshot := listing_price; END IF;
    IF TG_OP = 'INSERT' AND NOT listing_active THEN
        RAISE EXCEPTION 'Listing sedang tidak aktif' USING ERRCODE = '23514';
    END IF;
    IF TG_OP = 'UPDATE' AND NEW.status = 'approved' AND OLD.status <> 'approved' AND NOT listing_active THEN
        RAISE EXCEPTION 'Listing sudah ditakedown dan tidak bisa disetujui' USING ERRCODE = '23514';
    END IF;
    IF TG_OP = 'UPDATE' AND NEW.status <> OLD.status THEN
        IF NOT (
            (OLD.status = 'pending' AND NEW.status IN ('approved', 'rejected', 'cancelled'))
            OR (OLD.status = 'approved' AND NEW.status IN ('completed', 'cancelled'))
        ) THEN
            RAISE EXCEPTION 'Transisi status rental tidak valid: % -> %', OLD.status, NEW.status
                USING ERRCODE = '23514';
        END IF;
    END IF;
    IF NEW.end_date < NEW.start_date THEN
        RAISE EXCEPTION 'end_date harus sama dengan atau setelah start_date' USING ERRCODE = '23514';
    END IF;
    IF NEW.status IN ('pending', 'approved') THEN
        IF EXISTS (
            SELECT 1 FROM listing_blocks lb
             WHERE lb.listing_id = NEW.listing_id
               AND lb.period && daterange(NEW.start_date, NEW.end_date, '[]')
        ) THEN
            RAISE EXCEPTION 'Rentang tanggal bertabrakan dengan tanggal yang diblokir penyedia'
                USING ERRCODE = '23P01';
        END IF;
    END IF;
    IF NEW.status = 'approved' AND NEW.approved_at IS NULL THEN NEW.approved_at := now(); END IF;
    IF NEW.status = 'rejected' AND NEW.rejected_at IS NULL THEN NEW.rejected_at := now(); END IF;
    IF NEW.status = 'cancelled' AND NEW.cancelled_at IS NULL THEN NEW.cancelled_at := now(); END IF;
    IF NEW.status = 'completed' AND NEW.completed_at IS NULL THEN NEW.completed_at := now(); END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

ALTER TABLE rentals
    DROP COLUMN offered_price_per_day,
    DROP COLUMN listed_price_per_day,
    DROP COLUMN renter_confirmed_at;
ALTER TABLE listings
    DROP COLUMN estimated_value,
    DROP COLUMN max_rental_days,
    DROP COLUMN rental_terms;

UPDATE categories SET is_active = true WHERE slug IN ('elektronik', 'fotografi');
UPDATE categories SET is_active = false WHERE slug = 'buku-referensi';
