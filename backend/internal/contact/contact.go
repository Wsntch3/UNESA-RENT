// Package contact mendeteksi kontak pribadi di teks yang dibaca pengguna lain.
package contact

import (
	"regexp"
	"strings"
)

// FR-05: kontak pribadi tidak boleh dibagikan lewat chat.
var contactPatterns = []*regexp.Regexp{
	// Nomor seluler Indonesia, termasuk yang dipisah spasi, titik, atau strip.
	regexp.MustCompile(`(?:\+?62|\b0)[\s.,\-]{0,2}8(?:[\s.,\-]{0,2}[0-9]){8,11}`),
	regexp.MustCompile(`(?i)\b(?:wa\.me|chat\.whatsapp\.com|instagram\.com|instagr\.am|t\.me|line\.me)\b`),
	// @username dan alamat email.
	regexp.MustCompile(`@[A-Za-z0-9_][A-Za-z0-9._]{2,}`),
	// "igku nabil", "ig aku: nabil", "ig: nabil".
	regexp.MustCompile(`(?i)\b(?:ig|insta|instagram|telegram|id line|line id)(?:ku\b|nya\s*[:=]|\s+(?:ku|aku|saya|gue|gw)\b|\s*[:=])\s*[:=]?\s*[A-Za-z0-9._]{3,}`),
	// "ig nabil_123": username terlihat dari titik, garis bawah, atau angka.
	regexp.MustCompile(`(?i)\b(?:ig|insta|instagram|telegram)\s+[A-Za-z]+[._0-9][A-Za-z0-9._]*`),
}

// Angka yang dieja ("nol delapan ...") dibaca sebagai digit agar tetap terdeteksi.
var digitWord = regexp.MustCompile(`(?i)\b(?:nol|kosong|enol|satu|dua|tiga|empat|lima|enam|tujuh|delapan|lapan|sembilan)\b`)

var digitOf = map[string]string{
	"nol": "0", "kosong": "0", "enol": "0", "satu": "1", "dua": "2", "tiga": "3",
	"empat": "4", "lima": "5", "enam": "6", "tujuh": "7", "delapan": "8", "lapan": "8", "sembilan": "9",
}

func Contains(body string) bool {
	body = digitWord.ReplaceAllStringFunc(body, func(w string) string { return digitOf[strings.ToLower(w)] })
	for _, p := range contactPatterns {
		if p.MatchString(body) {
			return true
		}
	}
	return false
}
