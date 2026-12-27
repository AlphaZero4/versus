package trends

import "strings"

// Location is a place Google Trends publishes trending searches for.
type Location struct {
	Code  string `json:"code"` // country (IN), region (IN-KA) or US metro number (501)
	Name  string `json:"name"`
	Group string `json:"group"`
}

// Every code was checked against the live feed on 2026-12-27. Cities exist only
// as US metros; Google publishes nothing below state level for other countries.
var locations = buildLocations([][2]string{
	{"Countries", "IN India|US United States|GB United Kingdom|AR Argentina|AU Australia|AT Austria|BD Bangladesh|BE Belgium|BR Brazil|CA Canada|CL Chile|CO Colombia|CZ Czechia|DK Denmark|EG Egypt|FI Finland|FR France|DE Germany|GR Greece|HK Hong Kong|HU Hungary|ID Indonesia|IE Ireland|IL Israel|IT Italy|JP Japan|KE Kenya|MY Malaysia|MX Mexico|NP Nepal|NL Netherlands|NZ New Zealand|NG Nigeria|NO Norway|PK Pakistan|PE Peru|PH Philippines|PL Poland|PT Portugal|RO Romania|RU Russia|SA Saudi Arabia|SG Singapore|ZA South Africa|KR South Korea|ES Spain|LK Sri Lanka|SE Sweden|CH Switzerland|TW Taiwan|TH Thailand|TR Türkiye|UA Ukraine|AE United Arab Emirates|VN Vietnam"},
	{"India: states", "IN-AP Andhra Pradesh|IN-AR Arunachal Pradesh|IN-AS Assam|IN-BR Bihar|IN-CH Chandigarh|IN-CT Chhattisgarh|IN-DL Delhi|IN-GA Goa|IN-GJ Gujarat|IN-HR Haryana|IN-HP Himachal Pradesh|IN-JK Jammu and Kashmir|IN-JH Jharkhand|IN-KA Karnataka|IN-KL Kerala|IN-MP Madhya Pradesh|IN-MH Maharashtra|IN-MN Manipur|IN-ML Meghalaya|IN-MZ Mizoram|IN-OR Odisha|IN-PY Puducherry|IN-PB Punjab|IN-RJ Rajasthan|IN-TN Tamil Nadu|IN-TG Telangana|IN-TR Tripura|IN-UP Uttar Pradesh|IN-UT Uttarakhand|IN-WB West Bengal"},
	{"US: cities (metro areas)", "524 Atlanta|635 Austin|512 Baltimore|506 Boston|517 Charlotte|602 Chicago|510 Cleveland|623 Dallas–Fort Worth|751 Denver|505 Detroit|618 Houston|527 Indianapolis|616 Kansas City|839 Las Vegas|803 Los Angeles|528 Miami|613 Minneapolis|659 Nashville|501 New York|534 Orlando|504 Philadelphia|753 Phoenix|508 Pittsburgh|820 Portland|560 Raleigh–Durham|862 Sacramento|770 Salt Lake City|641 San Antonio|825 San Diego|807 San Francisco Bay Area|819 Seattle|609 St. Louis|539 Tampa|511 Washington, DC"},
	{"US: states", "US-AL Alabama|US-AK Alaska|US-AZ Arizona|US-AR Arkansas|US-CA California|US-CO Colorado|US-CT Connecticut|US-DE Delaware|US-DC District of Columbia|US-FL Florida|US-GA Georgia|US-HI Hawaii|US-ID Idaho|US-IL Illinois|US-IN Indiana|US-IA Iowa|US-KS Kansas|US-KY Kentucky|US-LA Louisiana|US-ME Maine|US-MD Maryland|US-MA Massachusetts|US-MI Michigan|US-MN Minnesota|US-MS Mississippi|US-MO Missouri|US-MT Montana|US-NE Nebraska|US-NV Nevada|US-NH New Hampshire|US-NJ New Jersey|US-NM New Mexico|US-NY New York State|US-NC North Carolina|US-ND North Dakota|US-OH Ohio|US-OK Oklahoma|US-OR Oregon|US-PA Pennsylvania|US-RI Rhode Island|US-SC South Carolina|US-SD South Dakota|US-TN Tennessee|US-TX Texas|US-UT Utah|US-VT Vermont|US-VA Virginia|US-WA Washington State|US-WV West Virginia|US-WI Wisconsin|US-WY Wyoming"},
	{"Other regions", "GB-ENG England|GB-NIR Northern Ireland|GB-SCT Scotland|GB-WLS Wales|AU-NSW New South Wales|AU-QLD Queensland|AU-VIC Victoria|CA-BC British Columbia|CA-ON Ontario|CA-QC Quebec"},
})

func buildLocations(groups [][2]string) []Location {
	var out []Location
	for _, g := range groups {
		for _, entry := range strings.Split(g[1], "|") {
			code, name, _ := strings.Cut(entry, " ")
			out = append(out, Location{Code: code, Name: name, Group: g[0]})
		}
	}
	return out
}

func findLocation(code string) (Location, bool) {
	for _, l := range locations {
		if l.Code == code {
			return l, true
		}
	}
	return Location{}, false
}

// country returns the ISO country a location belongs to (US metros are numeric).
func (l Location) country() string {
	if l.Code[0] >= '0' && l.Code[0] <= '9' {
		return "US"
	}
	return l.Code[:2]
}
