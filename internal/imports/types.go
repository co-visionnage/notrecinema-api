package imports

// ImportedSeries -- прямой аналог ImportedSeries из notrecinema-app.
type ImportedSeries struct {
	ExternalID    string   `json:"externalId"`
	Source        string   `json:"source"`
	Title         string   `json:"title"`
	Year          int      `json:"year"`
	Genres        []string `json:"genres"`
	ImageURL      string   `json:"imageUrl,omitempty"`
	TotalSeasons  *int     `json:"totalSeasons,omitempty"`
	TotalEpisodes *int     `json:"totalEpisodes,omitempty"`
}
