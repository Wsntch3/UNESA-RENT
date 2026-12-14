-- Aturan listing, nego harga, konfirmasi perjanjian, dan tindak lanjut laporan.

INSERT INTO categories (slug, name) VALUES ('buku-referensi', 'Buku dan Referensi')
ON CONFLICT (slug) DO UPDATE SET is_active = true;
-- Dinonaktifkan, bukan dihapus: listing lama masih merujuk ke kategori ini.
UPDATE categories SET is_active = false WHERE slug IN ('elektronik', 'fotografi');

-- estimated_value boleh NULL untuk listing lama; wajib diisi lewat API saat dibuat atau diedit.
ALTER TABLE listings
    ADD COLUMN estimated_value INTEGER,
    ADD COLUMN max_rental_days SMALLINT NOT NULL DEFAULT 30,
    ADD COLUMN rental_terms    TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT listings_estimated_value_range
        CHECK (estimated_value IS NULL OR estimated_value BETWEEN 1 AND 500000),
    ADD CONSTRAINT listings_max_rental_days_range CHECK (max_rental_days BETWEEN 1 AND 30),
    ADD CONSTRAINT listings_rental_terms_length CHECK (char_length(rental_terms) <= 1000);

ALTER TABLE rentals
    ADD COLUMN offered_price_per_day INTEGER,
    ADD COLUMN listed_price_per_day  INTEGER,
    ADD COLUMN renter_confirmed_at   TIMESTAMPTZ,
    ADD CONSTRAINT rentals_offer_positive CHECK (offered_price_per_day IS NULL OR offered_price_per_day > 0);

-- Sama dengan versi 0003, ditambah harga tawaran sebagai snapshot.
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
      FROM listings l
     WHERE l.id = NEW.listing_id;

    IF listing_owner IS NULL THEN
        RAISE EXCEPTION 'Listing tidak ditemukan' USING ERRCODE = '23503';
    END IF;

    NEW.owner_id := listing_owner;
    IF TG_OP = 'INSERT' THEN
        NEW.listed_price_per_day := listing_price;
        NEW.price_per_day_snapshot := COALESCE(NEW.offered_price_per_day, listing_price);
    END IF;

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

ALTER TABLE rental_documents DROP CONSTRAINT rental_documents_type_check;
ALTER TABLE rental_documents ADD CONSTRAINT rental_documents_type_check CHECK (
    type IN ('agreement', 'signed_agreement', 'handover_proof', 'return_proof', 'cod_receipt', 'other')
);

ALTER TABLE reports DROP CONSTRAINT reports_type_check;
ALTER TABLE reports ADD CONSTRAINT reports_type_check CHECK (
    type IN ('damage', 'loss', 'late', 'mismatch', 'technical', 'safety', 'fraud', 'harassment', 'other')
);
ALTER TABLE reports
    ADD COLUMN forwarded_at TIMESTAMPTZ,
    ADD COLUMN forwarded_by UUID REFERENCES users(id) ON DELETE SET NULL;

CREATE TABLE report_attachments (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    report_id       UUID NOT NULL REFERENCES reports(id) ON DELETE CASCADE,
    storage_key     TEXT NOT NULL UNIQUE,
    filename        VARCHAR(150) NOT NULL,
    mime_type       TEXT NOT NULL,
    file_size_bytes BIGINT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT report_attachments_mime_check CHECK (mime_type IN ('application/pdf', 'image/jpeg', 'image/png')),
    CONSTRAINT report_attachments_size_check CHECK (file_size_bytes > 0 AND file_size_bytes <= 5 * 1024 * 1024)
);
CREATE INDEX report_attachments_report_idx ON report_attachments (report_id, created_at);

ALTER TABLE moderation_actions DROP CONSTRAINT moderation_actions_action_check;
ALTER TABLE moderation_actions ADD CONSTRAINT moderation_actions_action_check CHECK (
    action IN (
        'takedown_listing', 'restore_listing',
        'suspend_user', 'reactivate_user',
        'resolve_report', 'reject_report', 'forward_report', 'approve_template',
        'delete_unverified_user', 'download_document', 'export_data', 'revoke_ktm',
        'verify_ktm', 'reject_ktm', 'view_ktm_file'
    )
);
