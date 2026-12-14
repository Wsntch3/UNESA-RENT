package catalog

import "testing"

func TestProhibitedItem(t *testing.T) {
	for _, title := range []string{"Senapan angin", "Pistol airsoft", "Vape bekas", "Jasa joki tugas", "Celurit antik"} {
		if prohibitedItem(title, "") == "" {
			t.Errorf("%q seharusnya ditolak", title)
		}
	}
	for _, title := range []string{"Pistol lem tembak", "Jas lab ukuran L", "Kalkulator ilmiah", "Buku Mekanika Teknik", "Pisau cutter besar", "Sabuk pengaman proyek"} {
		if got := prohibitedItem(title, ""); got != "" {
			t.Errorf("%q seharusnya lolos, kena %q", title, got)
		}
	}
}
