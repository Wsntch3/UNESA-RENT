package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound        = errors.New("data tidak ditemukan")
	ErrUserHasActivity = errors.New("pengguna masih memiliki aktivitas")
	ErrUserVerified    = errors.New("pengguna sudah terverifikasi")
	ErrInvalidReport   = errors.New("laporan tidak valid")
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func nullable(raw string) any {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return strings.TrimSpace(raw)
}

func (s *PostgresStore) CreateReport(ctx context.Context, reporterID string, in ReportInput) (Report, error) {
	var report Report
	var rentalID, listingID *string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO reports (reporter_id, rental_id, listing_id, type, subject, body)
		VALUES ($1::uuid, nullif($2, '')::uuid, nullif($3, '')::uuid, $4, $5, $6)
		RETURNING id::text, reporter_id::text,
		          coalesce(rental_id::text, ''), coalesce(listing_id::text, ''),
		          type, subject, body, status, created_at`,
		reporterID, nullable(in.RentalID), nullable(in.ListingID), in.Type, in.Subject, in.Body,
	).Scan(&report.ID, &report.ReporterID, &rentalID, &listingID,
		&report.Type, &report.Subject, &report.Body, &report.Status, &report.CreatedAt)
	if err != nil {
		return Report{}, mapError(err)
	}
	if rentalID != nil && *rentalID != "" {
		report.RentalID = rentalID
	}
	if listingID != nil && *listingID != "" {
		report.ListingID = listingID
	}
	report.ReporterName, _ = s.userName(ctx, reporterID)
	return report, nil
}

const reportSelect = `
	SELECT r.id::text, r.reporter_id::text, u.name, coalesce(r.rental_id::text, ''),
	       coalesce(r.listing_id::text, (SELECT rt.listing_id::text FROM rentals rt WHERE rt.id = r.rental_id), ''), r.type, r.subject, r.body, r.status,
	       r.resolution_note, r.resolved_at, r.created_at, r.forwarded_at
	  FROM reports r JOIN users u ON u.id = r.reporter_id`

func scanReport(row pgx.Row) (Report, error) {
	var item Report
	var rentalID, listingID string
	err := row.Scan(&item.ID, &item.ReporterID, &item.ReporterName, &rentalID, &listingID,
		&item.Type, &item.Subject, &item.Body, &item.Status, &item.ResolutionNote,
		&item.ResolvedAt, &item.CreatedAt, &item.ForwardedAt)
	if rentalID != "" {
		item.RentalID = &rentalID
	}
	if listingID != "" {
		item.ListingID = &listingID
	}
	item.Attachments = []Attachment{}
	return item, err
}

func (s *PostgresStore) Reports(ctx context.Context, f ReportFilter) ([]Report, int, error) {
	where := []string{"TRUE"}
	args := []any{}
	if reporter := strings.TrimSpace(f.ReporterID); reporter != "" {
		args = append(args, reporter)
		where = append(where, fmt.Sprintf("r.reporter_id = $%d::uuid", len(args)))
	}
	if status := strings.TrimSpace(f.Status); status != "" {
		args = append(args, status)
		where = append(where, fmt.Sprintf("r.status = $%d", len(args)))
	}
	if typ := strings.TrimSpace(f.Type); typ != "" {
		args = append(args, typ)
		where = append(where, fmt.Sprintf("r.type = $%d", len(args)))
	}
	clause := strings.Join(where, " AND ")
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM reports r WHERE `+clause, args...).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := s.pool.Query(ctx, reportSelect+`
		 WHERE `+clause+`
		 ORDER BY r.created_at DESC, r.id DESC
		 LIMIT $`+fmt.Sprint(len(args)-1)+` OFFSET $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return nil, 0, mapError(err)
	}
	defer rows.Close()
	list := make([]Report, 0)
	for rows.Next() {
		item, err := scanReport(rows)
		if err != nil {
			return nil, 0, mapError(err)
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, mapError(err)
	}
	rows.Close()
	for i := range list {
		if list[i].Attachments, err = s.attachments(ctx, list[i].ID); err != nil {
			return nil, 0, err
		}
	}
	return list, total, nil
}

func (s *PostgresStore) ReportByID(ctx context.Context, id string) (Report, error) {
	item, err := scanReport(s.pool.QueryRow(ctx, reportSelect+` WHERE r.id = $1::uuid`, id))
	if err != nil {
		return Report{}, mapError(err)
	}
	item.Attachments, err = s.attachments(ctx, item.ID)
	return item, err
}

func (s *PostgresStore) attachments(ctx context.Context, reportID string) ([]Attachment, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, filename, mime_type, file_size_bytes, created_at
		  FROM report_attachments WHERE report_id = $1::uuid ORDER BY created_at, id`, reportID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	list := make([]Attachment, 0)
	for rows.Next() {
		var a Attachment
		if err := rows.Scan(&a.ID, &a.Filename, &a.MimeType, &a.SizeBytes, &a.CreatedAt); err != nil {
			return nil, mapError(err)
		}
		list = append(list, a)
	}
	return list, mapError(rows.Err())
}

func (s *PostgresStore) InsertAttachment(ctx context.Context, reportID, key string, a Attachment) (Attachment, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO report_attachments (report_id, storage_key, filename, mime_type, file_size_bytes)
		VALUES ($1::uuid, $2, $3, $4, $5)
		RETURNING id::text, created_at`,
		reportID, key, a.Filename, a.MimeType, a.SizeBytes,
	).Scan(&a.ID, &a.CreatedAt)
	return a, mapError(err)
}

func (s *PostgresStore) AttachmentKey(ctx context.Context, reportID, attachmentID string) (string, Attachment, error) {
	var key string
	var a Attachment
	err := s.pool.QueryRow(ctx, `
		SELECT storage_key, id::text, filename, mime_type, file_size_bytes, created_at
		  FROM report_attachments WHERE report_id = $1::uuid AND id = $2::uuid`, reportID, attachmentID,
	).Scan(&key, &a.ID, &a.Filename, &a.MimeType, &a.SizeBytes, &a.CreatedAt)
	return key, a, mapError(err)
}

// MarkForwarded mengembalikan false bila laporan sudah pernah diteruskan.
func (s *PostgresStore) MarkForwarded(ctx context.Context, reportID, adminID string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE reports
		   SET forwarded_at = now(), forwarded_by = $2::uuid,
		       status = CASE WHEN status = 'open' THEN 'in_review' ELSE status END
		 WHERE id = $1::uuid AND forwarded_at IS NULL`, reportID, adminID)
	if err != nil {
		return false, mapError(err)
	}
	return tag.RowsAffected() > 0, nil
}

func (s *PostgresStore) IsRentalParticipant(ctx context.Context, rentalID, userID string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM rentals WHERE id = $1::uuid AND (renter_id = $2::uuid OR owner_id = $2::uuid))`,
		rentalID, userID).Scan(&ok)
	return ok, mapError(err)
}

func (s *PostgresStore) ListingExists(ctx context.Context, listingID string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM listings WHERE id = $1::uuid)`, listingID).Scan(&ok)
	return ok, mapError(err)
}

func (s *PostgresStore) ResolveReport(ctx context.Context, id, adminID, status, note string) (Report, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE reports
		   SET status = $2, assigned_to = $3::uuid, resolution_note = $4, resolved_at = now(), updated_at = now()
		 WHERE id = $1::uuid AND status IN ('open', 'in_review')`, id, status, adminID, note)
	if err != nil {
		return Report{}, mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return Report{}, ErrNotFound
	}
	return s.ReportByID(ctx, id)
}

func (s *PostgresStore) Notify(ctx context.Context, userID, kind, title, body string, data map[string]any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO notifications (user_id, type, title, body, data)
		VALUES ($1::uuid, $2, $3, $4, $5::jsonb)`, userID, kind, title, body, string(raw))
	return mapError(err)
}

func (s *PostgresStore) userName(ctx context.Context, id string) (string, error) {
	var name string
	err := s.pool.QueryRow(ctx, `SELECT name FROM users WHERE id = $1::uuid`, id).Scan(&name)
	return name, mapError(err)
}

func (s *PostgresStore) AdminUsers(ctx context.Context, f UserFilter) ([]AdminUser, int, error) {
	where, args := userFilter(f)
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM users u WHERE `+strings.Join(where, " AND "), args...).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := s.pool.Query(ctx, `
		SELECT u.id::text, u.name, u.email, u.role, u.status, coalesce(u.nim, ''),
		       `+verifiedExpr+`, u.created_at, u.last_login_at
		  FROM users u
		 WHERE `+strings.Join(where, " AND ")+`
		 ORDER BY u.created_at DESC
		 LIMIT $`+fmt.Sprint(len(args)-1)+` OFFSET $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return nil, 0, mapError(err)
	}
	defer rows.Close()
	list := make([]AdminUser, 0)
	for rows.Next() {
		var item AdminUser
		if err := rows.Scan(&item.ID, &item.Name, &item.Email, &item.Role, &item.Status, &item.NIM,
			&item.IsVerified, &item.CreatedAt, &item.LastLoginAt); err != nil {
			return nil, 0, mapError(err)
		}
		list = append(list, item)
	}
	return list, total, mapError(rows.Err())
}

func (s *PostgresStore) AdminUserByID(ctx context.Context, id string) (AdminUser, error) {
	var item AdminUser
	err := s.pool.QueryRow(ctx, `
		SELECT u.id::text, u.name, u.email, u.role, u.status, coalesce(u.nim, ''),
		       `+verifiedExpr+`, u.created_at, u.last_login_at
		  FROM users u WHERE u.id = $1::uuid`, id).Scan(
		&item.ID, &item.Name, &item.Email, &item.Role, &item.Status, &item.NIM,
		&item.IsVerified, &item.CreatedAt, &item.LastLoginAt)
	return item, mapError(err)
}

func (s *PostgresStore) ExportUsers(ctx context.Context, f UserFilter) ([]AdminUser, error) {
	where, args := userFilter(f)
	rows, err := s.pool.Query(ctx, `
		SELECT u.id::text, u.name, u.email, u.role, u.status, coalesce(u.nim, ''),
		       `+verifiedExpr+`, u.created_at, u.last_login_at
		  FROM users u
		 WHERE `+strings.Join(where, " AND ")+`
		 ORDER BY u.created_at DESC`, args...)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	list := make([]AdminUser, 0)
	for rows.Next() {
		var item AdminUser
		if err := rows.Scan(&item.ID, &item.Name, &item.Email, &item.Role, &item.Status, &item.NIM,
			&item.IsVerified, &item.CreatedAt, &item.LastLoginAt); err != nil {
			return nil, mapError(err)
		}
		list = append(list, item)
	}
	return list, mapError(rows.Err())
}

// Status verifikasi KTM, terlepas dari akun sedang ditangguhkan atau tidak.
const verifiedExpr = `EXISTS (SELECT 1 FROM ktm_verifications k
	WHERE k.user_id = u.id AND k.status = 'verified' AND k.nim_snapshot = u.nim)`

func userFilter(f UserFilter) ([]string, []any) {
	where := []string{"TRUE"}
	args := []any{}
	if q := strings.TrimSpace(f.Query); q != "" {
		args = append(args, "%"+q+"%")
		where = append(where, fmt.Sprintf("(u.name ILIKE $%d OR u.email ILIKE $%d OR u.nim ILIKE $%d)", len(args), len(args), len(args)))
	}
	if role := strings.TrimSpace(f.Role); role != "" {
		args = append(args, role)
		where = append(where, fmt.Sprintf("u.role = $%d", len(args)))
	}
	if status := strings.TrimSpace(f.Status); status != "" {
		args = append(args, status)
		where = append(where, fmt.Sprintf("u.status = $%d", len(args)))
	}
	if v := strings.ToLower(strings.TrimSpace(f.Verified)); v == "true" || v == "false" {
		where = append(where, fmt.Sprintf("%s = %t", verifiedExpr, v == "true"))
	}
	return where, args
}

func (s *PostgresStore) SetUserStatus(ctx context.Context, id, status string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE users SET status = $2, token_version = token_version + 1, updated_at = now()
		 WHERE id = $1::uuid`, id, status)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) DeleteUnverifiedUser(ctx context.Context, id string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var verified bool
	var role, status string
	if err := tx.QueryRow(ctx, `
		SELECT `+verifiedExpr+`, u.role, u.status FROM users u WHERE u.id = $1::uuid FOR UPDATE`, id).
		Scan(&verified, &role, &status); err != nil {
		return mapError(err)
	}
	if verified || role != "mahasiswa" || status != "active" {
		return ErrUserVerified
	}
	var count int
	if err := tx.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM listings WHERE owner_id = $1::uuid) +
			(SELECT count(*) FROM rentals WHERE renter_id = $1::uuid OR owner_id = $1::uuid) +
			(SELECT count(*) FROM rental_messages WHERE sender_id = $1::uuid) +
			(SELECT count(*) FROM reports WHERE reporter_id = $1::uuid)`, id).Scan(&count); err != nil {
		return mapError(err)
	}
	if count > 0 {
		return ErrUserHasActivity
	}
	if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1::uuid`, id); err != nil {
		return mapError(err)
	}
	return tx.Commit(ctx)
}

func (s *PostgresStore) LogAction(ctx context.Context, actorID, action, targetType, targetID, reason string, metadata map[string]any) error {
	raw, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO moderation_actions (actor_id, action, target_type, target_id, reason, metadata)
		VALUES ($1::uuid, $2, $3, $4::uuid, $5, $6::jsonb)`,
		actorID, action, targetType, targetID, reason, string(raw))
	return mapError(err)
}

func (s *PostgresStore) Audit(ctx context.Context, f AuditFilter) ([]AuditEntry, int, error) {
	conditions, args := auditFilter(f)
	render := func(alias, actorColumn string) string {
		replacer := strings.NewReplacer("{alias}", alias, "{actor}", actorColumn)
		parts := make([]string, 0, len(conditions))
		for _, condition := range conditions {
			parts = append(parts, replacer.Replace(condition))
		}
		return strings.Join(parts, " AND ")
	}
	union := `
		SELECT m.id::text, m.actor_id::text, coalesce(u.name, '') AS actor_name, m.action, m.target_type,
		       m.target_id::text, coalesce(m.reason, '') AS reason, coalesce(m.metadata->>'ip', '') AS ip_address, m.created_at
		  FROM moderation_actions m LEFT JOIN users u ON u.id = m.actor_id
		 WHERE ` + render("m.", "actor_id") + `
		UNION ALL
		SELECT c.id::text, c.admin_id::text, coalesce(u.name, '') AS actor_name, c.action, 'rental' AS target_type,
		       c.rental_id::text, c.reason, coalesce(c.ip_address, '') AS ip_address, c.created_at
		  FROM chat_access_log c LEFT JOIN users u ON u.id = c.admin_id
		 WHERE ` + render("c.", "admin_id")
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM (`+union+`) a`, args...).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}
	limitArg, offsetArg := len(args)+1, len(args)+2
	rows, err := s.pool.Query(ctx, `SELECT id, actor_id, actor_name, action, target_type, target_id, reason, ip_address, created_at FROM (`+
		union+`) a ORDER BY created_at DESC, id DESC LIMIT $`+fmt.Sprint(limitArg)+` OFFSET $`+fmt.Sprint(offsetArg)+``,
		append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, mapError(err)
	}
	defer rows.Close()
	list := make([]AuditEntry, 0)
	for rows.Next() {
		var item AuditEntry
		if err := rows.Scan(&item.ID, &item.ActorID, &item.ActorName, &item.Action, &item.TargetType,
			&item.TargetID, &item.Reason, &item.IPAddress, &item.CreatedAt); err != nil {
			return nil, 0, mapError(err)
		}
		list = append(list, item)
	}
	return list, total, mapError(rows.Err())
}

func auditFilter(f AuditFilter) ([]string, []any) {
	conditions := []string{"TRUE"}
	args := []any{}
	if actor := strings.TrimSpace(f.ActorID); actor != "" {
		args = append(args, actor)
		conditions = append(conditions, fmt.Sprintf("{alias}{actor} = $%d::uuid", len(args)))
	}
	if action := strings.TrimSpace(f.Action); action != "" {
		args = append(args, action)
		conditions = append(conditions, fmt.Sprintf("{alias}action = $%d", len(args)))
	}
	if from := strings.TrimSpace(f.From); from != "" {
		if t, err := time.Parse("2006-01-02", from); err == nil {
			args = append(args, t)
			conditions = append(conditions, fmt.Sprintf("{alias}created_at >= $%d", len(args)))
		}
	}
	if to := strings.TrimSpace(f.To); to != "" {
		if t, err := time.Parse("2006-01-02", to); err == nil {
			args = append(args, t.AddDate(0, 0, 1))
			conditions = append(conditions, fmt.Sprintf("{alias}created_at < $%d", len(args)))
		}
	}
	return conditions, args
}

func (s *PostgresStore) Stats(ctx context.Context) (Stats, error) {
	var out Stats
	err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM users),
			(SELECT count(*) FROM users u WHERE `+verifiedExpr+`),
			(SELECT count(*) FROM listings WHERE is_active = true),
			(SELECT count(*) FROM reports WHERE status IN ('open', 'in_review')),
			(SELECT count(*) FROM rental_documents),
			(SELECT coalesce(sum(file_size_bytes), 0) FROM rental_documents)
	`).Scan(&out.TotalUsers, &out.VerifiedUsers, &out.ActiveListings, &out.OpenReports,
		&out.TotalDocuments, &out.StorageBytes)
	if err != nil {
		return Stats{}, mapError(err)
	}
	out.RentalsByStatus = make(map[string]int)
	rows, err := s.pool.Query(ctx, `SELECT status, count(*) FROM rentals GROUP BY status`)
	if err != nil {
		return Stats{}, mapError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return Stats{}, mapError(err)
		}
		out.RentalsByStatus[status] = count
	}
	return out, mapError(rows.Err())
}
