package workspace

import "strings"

const maxSlugLen = 40

var trailNames = []string{
	"Aconcagua", "Annapurna", "Appalachian", "Arizona Trail", "Ben Nevis", "Camino", "Cho Oyu",
	"Colorado Trail", "Continental Divide", "Denali", "Dolomites", "Eiger", "El Capitan", "Elbrus",
	"Everest", "Fitz Roy", "Fuji", "GR20", "Great Divide", "Hadrians Wall", "Half Dome", "Hood",
	"Inca Trail", "John Muir", "K2", "Kailash", "Katahdin", "Kilimanjaro", "Kosciuszko", "Kungsleden",
	"Laugavegur", "Lhotse", "Logan", "Long Trail", "Makalu", "Manaslu", "Matterhorn", "Milford",
	"Mont Blanc", "Nanga Parbat", "Olympus", "Overland", "Ozark", "Pacific Crest", "Pennine Way",
	"Rainier", "Robson", "Routeburn", "Rwenzori", "Shasta", "Snowdon", "Superior", "Te Araroa",
	"Teton", "Toubkal", "Torres del Paine", "Triglav", "Vinson", "Washington", "West Highland",
	"Whitney", "Wonderland", "Zugspitze",
}

func slugify(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false

			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}

	slug := b.String()
	if len(slug) > maxSlugLen {
		slug = slug[:maxSlugLen]
	}

	return strings.TrimRight(slug, "-")
}
