package rental

import "regexp"

// FR-05: kontak pribadi tidak boleh dibagikan lewat chat.
var contactPatterns = []*regexp.Regexp{
	// Nomor seluler Indonesia, termasuk yang dipisah spasi, titik, atau strip.
	regexp.MustCompile(`(?:\+?62|\b0)[\s.\-]{0,2}8(?:[\s.\-]{0,2}[0-9]){8,11}`),
	regexp.MustCompile(`(?i)\b(?:wa\.me|chat\.whatsapp\.com|instagram\.com|instagr\.am|t\.me|line\.me)\b`),
	// @username dan alamat email.
	regexp.MustCompile(`@[A-Za-z0-9_][A-Za-z0-9._]{2,}`),
	// "igku nabil", "ig aku: nabil", "ig: nabil".
	regexp.MustCompile(`(?i)\b(?:ig|insta|instagram|telegram|id line|line id)(?:ku\b|nya\s*[:=]|\s+(?:ku|aku|saya|gue|gw)\b|\s*[:=])\s*[:=]?\s*[A-Za-z0-9._]{3,}`),
	// "ig nabil_123": username terlihat dari titik, garis bawah, atau angka.
	regexp.MustCompile(`(?i)\b(?:ig|insta|instagram|telegram)\s+[A-Za-z]+[._0-9][A-Za-z0-9._]*`),
}

func containsContact(body string) bool {
	for _, p := range contactPatterns {
		if p.MatchString(body) {
			return true
		}
	}
	return false
}
