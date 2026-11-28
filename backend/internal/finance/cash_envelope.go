package finance

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
)

// Cash Drawer envelopes (docs/PENDING_FEATURE.md §7.3 C.4): a cash expense
// created through POST /transactions can say which envelope of the cash
// account pays for it. The envelope arithmetic lives in Cash Drawer; the
// app wires it in as Service.CashEnvelope so finance never depends on it.

// CashEnvelopeChoice picks an envelope: the default (the envelope linked to
// the category, else Unassigned), Unassigned, or a chosen envelope.
type CashEnvelopeChoice struct {
	Mode       string     `json:"mode" enum:"default,unassigned,envelope" default:"default"`
	EnvelopeID *uuid.UUID `json:"envelope_id,omitempty" doc:"Required when mode is envelope"`
}

// CashCoverChoice says where a shortfall comes from when the chosen envelope
// would go below zero.
type CashCoverChoice struct {
	Mode       string     `json:"mode" enum:"none,unassigned,envelope" default:"none"`
	EnvelopeID *uuid.UUID `json:"envelope_id,omitempty" doc:"Required when mode is envelope"`
}

// TransactionCashEnvelopeInput picks the envelope a new cash expense is paid
// from, and what to do when that envelope would go below zero.
type TransactionCashEnvelopeInput struct {
	Envelope      CashEnvelopeChoice `json:"envelope" doc:"default: the envelope linked to the category, else Unassigned"`
	Cover         CashCoverChoice    `json:"cover,omitempty" doc:"Take the shortfall from another envelope (or Unassigned) first"`
	AllowNegative bool               `json:"allow_negative,omitempty" doc:"Let the envelope go below zero instead"`
}

// TransactionCashEnvelopeDTO says which envelope a new cash expense is paid
// from, so the person sees where the money came from.
type TransactionCashEnvelopeDTO struct {
	EnvelopeID      *uuid.UUID      `json:"envelope_id,omitempty" doc:"Absent: Unassigned"`
	EnvelopeName    *string         `json:"envelope_name,omitempty"`
	EnvelopeBalance apitypes.Money  `json:"envelope_balance" doc:"What the envelope (or Unassigned) holds afterwards"`
	Covered         *apitypes.Money `json:"covered,omitempty" doc:"Moved in first from the cover envelope"`
}

// CashEnvelopeFunc records the envelope of the cash expense transactionID,
// created from in (in.CashEnvelope set), inside the create's transaction:
// an error rolls the whole create back.
type CashEnvelopeFunc func(ctx context.Context, tx pgx.Tx, uid, transactionID uuid.UUID, in TransactionInput) (*TransactionCashEnvelopeDTO, error)
