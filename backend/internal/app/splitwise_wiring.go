package app

import (
	"montra/backend/internal/splitwiseimport"
)

// wireSplitwiseImport builds Import from Splitwise (§3.46, ADR-063). It
// writes through the groups package (exact-split expenses and confirmed
// settlements in the group's own tables) and reads uploads through the
// file pipeline (purpose splitwise_import, malware scan included); groups
// never import it.
func wireSplitwiseImport(s *Services) {
	s.SplitwiseImport = &splitwiseimport.Service{DB: s.Groups.DB, Groups: s.Groups, Files: s.Files}
}
