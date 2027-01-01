package xdealv1

import "github.com/action-state-group/actionstate/deal/go/internal/openedwith"

// The tests' names for what the internal package defines.
type (
	OpenedWith      = openedwith.With
	OpenedWithTexts = openedwith.Texts[Opened]
	SealedValue     = openedwith.Value
)

const (
	NotKnown      = openedwith.NotKnown
	RefundableYes = openedwith.RefundableYes
	RefundableNo  = openedwith.RefundableNo
)
