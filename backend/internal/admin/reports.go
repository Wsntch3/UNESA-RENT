package admin

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/go-pdf/fpdf"

	"unesarent/backend/internal/rental"
)

const maxAttachments = 3

var attachmentExt = map[string]string{"application/pdf": ".pdf", "image/jpeg": ".jpg", "image/png": ".png"}

// AddAttachment menambahkan bukti pada laporan milik pelapor yang belum ditutup.
func (s *Service) AddAttachment(ctx context.Context, userID, reportID, filename, mimeType string, data []byte) (Attachment, error) {
	report, err := s.ownReport(ctx, userID, reportID)
	if err != nil {
		return Attachment{}, err
	}
	if report.Status != "open" && report.Status != "in_review" {
		return Attachment{}, ErrReportClosed
	}
	if len(report.Attachments) >= maxAttachments {
		return Attachment{}, ErrAttachmentLimit
	}
	ext, ok := attachmentExt[mimeType]
	if !ok || s.files == nil {
		return Attachment{}, &ValidationError{Fields: map[string]string{"file": "Lampiran harus PDF, JPG, atau PNG"}}
	}
	key, err := rental.NewFileKey("reports", report.ID, ext)
	if err != nil {
		return Attachment{}, err
	}
	if err := s.files.Save(ctx, key, data); err != nil {
		return Attachment{}, err
	}
	name := []rune(strings.TrimSpace(filepath.Base(filename)))
	if len(name) == 0 || len(name) > 120 {
		name = []rune("lampiran" + ext)
	}
	return s.store.InsertAttachment(ctx, report.ID, key,
		Attachment{Filename: string(name), MimeType: mimeType, SizeBytes: int64(len(data))})
}

func (s *Service) ownReport(ctx context.Context, userID, reportID string) (Report, error) {
	if !uuidPattern.MatchString(reportID) {
		return Report{}, ErrNotFound
	}
	report, err := s.store.ReportByID(ctx, reportID)
	if err != nil {
		return Report{}, err
	}
	if report.ReporterID != userID {
		return Report{}, ErrNotFound
	}
	return report, nil
}

// AttachmentFile membuka lampiran; userID kosong berarti dipanggil oleh admin.
func (s *Service) AttachmentFile(ctx context.Context, userID, reportID, attachmentID string) (Attachment, []byte, error) {
	if !uuidPattern.MatchString(reportID) || !uuidPattern.MatchString(attachmentID) || s.files == nil {
		return Attachment{}, nil, ErrNotFound
	}
	if userID != "" {
		if _, err := s.ownReport(ctx, userID, reportID); err != nil {
			return Attachment{}, nil, err
		}
	}
	key, a, err := s.store.AttachmentKey(ctx, reportID, attachmentID)
	if err != nil {
		return Attachment{}, nil, err
	}
	file, err := s.files.Open(ctx, key)
	if err != nil {
		return Attachment{}, nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	return a, data, err
}

// Forward menandai laporan diteruskan ke Fakultas; berkasnya diunduh lewat Recap.
func (s *Service) Forward(ctx context.Context, adminID, reportID, note, ip, userAgent string) (Report, error) {
	if fields := reasonFields(note); fields != nil {
		return Report{}, &ValidationError{Fields: fields}
	}
	if !uuidPattern.MatchString(reportID) {
		return Report{}, ErrNotFound
	}
	changed, err := s.store.MarkForwarded(ctx, reportID, adminID)
	if err != nil {
		return Report{}, err
	}
	report, err := s.store.ReportByID(ctx, reportID)
	if err != nil {
		return Report{}, err
	}
	if changed {
		s.audit(ctx, adminID, "forward_report", "report", reportID, note, ip, userAgent)
		s.notify(ctx, report.ReporterID, "report_status", "Laporan diteruskan ke Fakultas",
			"Laporan Anda \""+report.Subject+"\" diteruskan ke Fakultas.",
			map[string]any{"report_id": reportID, "status": "forwarded"})
	}
	return report, nil
}

var reportTypeLabels = map[string]string{
	"damage": "Kerusakan barang", "loss": "Kehilangan barang", "late": "Keterlambatan",
	"mismatch": "Barang tidak sesuai", "technical": "Teknis", "safety": "Keamanan",
	"fraud": "Penipuan", "harassment": "Pelecehan", "other": "Lainnya",
}

// Recap membuat ringkasan PDF untuk diserahkan ke Fakultas.
func (s *Service) Recap(ctx context.Context, reportID string) ([]byte, error) {
	if !uuidPattern.MatchString(reportID) {
		return nil, ErrNotFound
	}
	report, err := s.store.ReportByID(ctx, reportID)
	if err != nil {
		return nil, err
	}

	pdf := fpdf.New("P", "mm", "A4", "")
	latin1 := pdf.UnicodeTranslatorFromDescriptor("")
	pdf.SetMargins(18, 18, 18)
	pdf.AddPage()
	pdf.SetFont("Helvetica", "B", 15)
	pdf.CellFormat(0, 9, "BERKAS LAPORAN UNESA RENT", "", 1, "C", false, 0, "")
	pdf.Ln(3)
	line := func(label, value string) {
		pdf.SetFont("Helvetica", "B", 10)
		pdf.CellFormat(45, 6, label+":", "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 10)
		pdf.MultiCell(0, 6, latin1(value), "", "L", false)
	}
	line("Nomor laporan", report.ID)
	line("Pelapor", report.ReporterName)
	line("Jenis", reportTypeLabels[report.Type])
	line("Judul", report.Subject)
	line("Dibuat", report.CreatedAt.Format("2006-01-02 15:04"))
	line("Status", report.Status)
	if report.RentalID != nil {
		line("ID sewa", *report.RentalID)
	}
	if report.ListingID != nil {
		line("ID barang", *report.ListingID)
	}
	line("Uraian", report.Body)
	if report.ResolutionNote != nil {
		line("Catatan admin", *report.ResolutionNote)
	}
	for i, a := range report.Attachments {
		line(fmt.Sprintf("Lampiran %d", i+1), a.Filename)
	}

	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
