package rental

import "testing"

func TestContainsContact(t *testing.T) {
	blocked := []string{
		"WA aku 081234567890", "hubungi 0812-3456-7890 ya", "+62 812 3456 7890",
		"ig aku nabil_najah", "igku nabilnajah", "IG: nabil", "cek @nabil.najah",
		"email nabil@mhs.unesa.ac.id",
		"nol delapan satu dua tiga empat lima enam tujuh delapan",
		"Kosong Delapan dua satu, tiga empat lima enam tujuh delapan",
		"08 satu dua tiga empat lima enam tujuh delapan", "wa.me/6281234567890", "instagram.com/nabil",
	}
	allowed := []string{
		"Halo kak, barangnya masih ada?", "COD di Gedung A FT jam 10.00", "Aku ambil tanggal 08-12-2026 ya",
		"Total Rp150.000 kan?", "ketemu @ lobi", "wah mantap", "nomor serinya 8812", "sewa 3 hari",
		"sewa satu dua hari saja", "nol delapan itu kode lemari",
	}
	for _, body := range blocked {
		if !containsContact(body) {
			t.Errorf("seharusnya diblokir: %q", body)
		}
	}
	for _, body := range allowed {
		if containsContact(body) {
			t.Errorf("seharusnya lolos: %q", body)
		}
	}
}
