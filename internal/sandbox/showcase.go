package sandbox

// ShowcaseFixture describes one named phone-review fixture: the path to open,
// where its data came from, and the note the review output prints.
type ShowcaseFixture struct {
	Path       string     `json:"path"`
	Provenance Provenance `json:"provenance"`
	Note       string     `json:"note"`
}

// ShowcaseFixtures returns the named phone-review fixtures keyed by name. The
// research showcase ships in Phase 3 of the visual review harness; until then
// there are none.
func ShowcaseFixtures() map[string]ShowcaseFixture {
	return map[string]ShowcaseFixture{}
}
