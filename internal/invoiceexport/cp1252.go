package invoiceexport

// cp1252High maps the bytes 0x80 to 0x9F of Windows-1252 to their runes;
// zero marks the five bytes the code page leaves undefined. The rest of the
// code page is ASCII below 0x80 and Latin-1 from 0xA0.
var cp1252High = [32]rune{
	0x20AC, 0, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0, 0x017D, 0,
	0, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0, 0x017E, 0x0178,
}

// encodeCP1252 converts UTF-8 text to Windows-1252. A rune the code page
// has no byte for becomes '?'.
func encodeCP1252(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r < 0x80, r >= 0xA0 && r <= 0xFF:
			out = append(out, byte(r))
		default:
			b := byte('?')
			for i, h := range cp1252High {
				if h != 0 && h == r {
					b = byte(0x80 + i)
					break
				}
			}
			out = append(out, b)
		}
	}
	return out
}
