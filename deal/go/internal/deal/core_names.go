package deal

import "regexp"

// The deal and sale id shapes and the deal log's id: capsule-cli's core no
// longer carries them (capsule-cli#718), so the deal plugin names them here.
var (
	dealIDPattern = regexp.MustCompile(`^deal-[0-9a-f]{16}$`)
	saleIDPattern = regexp.MustCompile(`^sale-[0-9a-f]{16}$`)
)

func dealLogID(dealID string) string { return "deal/" + dealID }
