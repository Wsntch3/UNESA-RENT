package catalog

import "regexp"

const (
	maxEstimatedValue    = 500_000
	minDescriptionLength = 10
	maxTermsLength       = 1000
	maxRentalDays        = 30
)

// Aksesori yang namanya mengandung kata terlarang.
var allowedPhrases = regexp.MustCompile(`(?i)\b(?:pistol (?:lem|cat|silikon|semprot))\b`)

var prohibitedItems = regexp.MustCompile(`(?i)\b(?:` +
	// senjata dan bahan peledak
	`senjata|pistol|senapan|airsoft|peluru|amunisi|celurit|golok|samurai|katana|sangkur|belati|petasan|mercon|kembang api|bahan peledak|dinamit|` +
	// narkotika, alkohol, rokok
	`narkoba|ganja|sabu(?:[- ]sabu)?|ekstasi|miras|minuman keras|vodka|whisky|rokok|vape|` +
	// dokumen identitas dan jasa kecurangan akademik
	`ktm asli|ijazah asli|joki` +
	`)\b`)

func prohibitedItem(title, description string) string {
	return prohibitedItems.FindString(allowedPhrases.ReplaceAllString(title+"\n"+description, " "))
}

// hiddenReason menjelaskan kepada pemilik kenapa listing tidak tampil di katalog.
func hiddenReason(l Listing) string {
	switch {
	case !l.IsActive:
		return "Diturunkan admin"
	case !l.OwnerVerified:
		return "KTM belum terverifikasi atau sudah dicabut"
	case l.CoverPhoto == nil && len(l.Photos) == 0:
		return "Belum ada foto"
	case l.PricePerDay > maxEstimatedValue:
		return "Harga sewa di atas Rp500.000, ubah harganya"
	default:
		return ""
	}
}
