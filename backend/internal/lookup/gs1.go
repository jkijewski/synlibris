package lookup

import "strconv"

// GS1Country is the country of a GS1 member organisation (ADD-200). The
// first 3 digits of an EAN-13 name the organisation that gave the company
// its prefix: nearly always the market the product was made for.
type GS1Country struct {
	Code string `json:"code"` // ISO 3166 ("PL")
	Lang string `json:"lang"` // main language, ISO 639-1 ("pl")
}

// gs1Ranges: first 3 digits, from–to inclusive (GS1 General Specifications,
// prefix list). Restricted circulation, ISBN, ISSN and coupon ranges are
// left out.
var gs1Ranges = []struct {
	from, to int
	c        GS1Country
}{
	{0, 139, GS1Country{"US", "en"}}, // USA and Canada (UPC)
	{300, 379, GS1Country{"FR", "fr"}},
	{380, 380, GS1Country{"BG", "bg"}},
	{383, 383, GS1Country{"SI", "sl"}},
	{385, 385, GS1Country{"HR", "hr"}},
	{400, 440, GS1Country{"DE", "de"}},
	{450, 459, GS1Country{"JP", "ja"}},
	{460, 469, GS1Country{"RU", "ru"}},
	{474, 474, GS1Country{"EE", "et"}},
	{475, 475, GS1Country{"LV", "lv"}},
	{477, 477, GS1Country{"LT", "lt"}},
	{482, 482, GS1Country{"UA", "uk"}},
	{490, 499, GS1Country{"JP", "ja"}},
	{500, 509, GS1Country{"GB", "en"}},
	{520, 521, GS1Country{"GR", "el"}},
	{539, 539, GS1Country{"IE", "en"}},
	{540, 549, GS1Country{"BE", "nl"}},
	{560, 560, GS1Country{"PT", "pt"}},
	{569, 569, GS1Country{"IS", "is"}},
	{570, 579, GS1Country{"DK", "da"}},
	{590, 590, GS1Country{"PL", "pl"}},
	{594, 594, GS1Country{"RO", "ro"}},
	{599, 599, GS1Country{"HU", "hu"}},
	{640, 649, GS1Country{"FI", "fi"}},
	{690, 699, GS1Country{"CN", "zh"}},
	{700, 709, GS1Country{"NO", "no"}},
	{729, 729, GS1Country{"IL", "he"}},
	{730, 739, GS1Country{"SE", "sv"}},
	{750, 750, GS1Country{"MX", "es"}},
	{760, 769, GS1Country{"CH", "de"}},
	{779, 779, GS1Country{"AR", "es"}},
	{789, 790, GS1Country{"BR", "pt"}},
	{800, 839, GS1Country{"IT", "it"}},
	{840, 849, GS1Country{"ES", "es"}},
	{858, 858, GS1Country{"SK", "sk"}},
	{859, 859, GS1Country{"CZ", "cs"}},
	{869, 869, GS1Country{"TR", "tr"}},
	{870, 879, GS1Country{"NL", "nl"}},
	{880, 880, GS1Country{"KR", "ko"}},
	{900, 919, GS1Country{"AT", "de"}},
	{930, 939, GS1Country{"AU", "en"}},
	{940, 949, GS1Country{"NZ", "en"}},
}

// GS1CountryOf gives the country of an EAN-13's GS1 prefix; false for
// ISBN/ISSN (977–979), in-store and unknown ranges.
func GS1CountryOf(ean13 string) (GS1Country, bool) {
	if len(ean13) != 13 {
		return GS1Country{}, false
	}
	n, err := strconv.Atoi(ean13[:3])
	if err != nil {
		return GS1Country{}, false
	}
	for _, r := range gs1Ranges {
		if n >= r.from && n <= r.to {
			return r.c, true
		}
	}
	return GS1Country{}, false
}

// gs1ByCode finds a country of the table by its ISO code.
func gs1ByCode(code string) (GS1Country, bool) {
	if code == "" {
		return GS1Country{}, false
	}
	for _, r := range gs1Ranges {
		if r.c.Code == code {
			return r.c, true
		}
	}
	return GS1Country{}, false
}

// marcCountries maps MARC 008/15-17 country codes to ISO 3166.
var marcCountries = map[string]string{
	"pl": "PL", "gw": "DE", "fr": "FR", "enk": "GB", "xxk": "GB", "stk": "GB", "xxu": "US",
	"it": "IT", "sp": "ES", "au": "AT", "sz": "CH", "sw": "SE", "no": "NO", "dk": "DK",
	"ja": "JP", "xr": "CZ", "ne": "NL", "be": "BE", "fi": "FI", "hu": "HU", "po": "PT",
	"ru": "RU", "un": "UA", "xo": "SK", "lh": "LT", "lv": "LV", "er": "EE", "gr": "GR",
}

// marcCountry: ISO code of a MARC country of publication ("pl " → "PL").
func marcCountry(s string) string {
	b := []byte(s)
	for len(b) > 0 && (b[len(b)-1] == ' ' || b[len(b)-1] == '#' || b[len(b)-1] == '|') {
		b = b[:len(b)-1]
	}
	if len(b) == 3 && b[2] == 'u' && string(b) != "xxu" { // US states ("nyu")
		return "US"
	}
	return marcCountries[string(b)]
}
