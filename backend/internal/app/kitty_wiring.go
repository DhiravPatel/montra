package app

import (
	"montra/backend/internal/kitty"
	"montra/backend/internal/privacy"
)

// wireKitty connects Kitty — Group Pool to groups (kitty-paid expenses,
// leave and archive guards) and to account deletion (settlements only the
// deleted person could confirm are resolved, ADR-056). Groups never import
// the kitty package: they reach it through groups.KittyHooks. The dashboard
// widget "kitty" is in the analytics widget registry and reads GET /kitties.
func wireKitty(s *Services) {
	s.Groups.Kitty = kitty.Hooks{S: s.Kitty}
	s.Privacy.DeletionSteps = append(s.Privacy.DeletionSteps, privacy.DeletionStep{Name: "kitty_settlements", Run: s.Kitty.ResolveForDeletedAccount})
}
