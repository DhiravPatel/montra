package insurance

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/files"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// PurposeDocument is the file purpose of policy and claim documents.
const PurposeDocument = "insurance_document"

// Claim statuses (R5).
const (
	ClaimFiled         = "filed"
	ClaimInReview      = "in_review"
	ClaimSettled       = "settled"
	ClaimPartlySettled = "partly_settled"
	ClaimRejected      = "rejected"
	ClaimWithdrawn     = "withdrawn"
)

var claimStatuses = map[string]bool{ClaimFiled: true, ClaimInReview: true, ClaimSettled: true, ClaimPartlySettled: true, ClaimRejected: true,
	ClaimWithdrawn: true}

func claimPaysOut(status string) bool { return status == ClaimSettled || status == ClaimPartlySettled }

// InsuranceClaimInput logs a claim (idempotent).
type InsuranceClaimInput struct {
	ClaimDate     string      `json:"claim_date" doc:"YYYY-MM-DD, not in the future"`
	WhatFor       string      `json:"what_for" maxLength:"600" doc:"What the claim is for"`
	Claimed       string      `json:"claimed" doc:"Amount claimed, in the policy's currency"`
	Status        string      `json:"status,omitempty" enum:"filed,in_review,settled,partly_settled,rejected,withdrawn," doc:"Default filed"`
	Settled       string      `json:"settled,omitempty" doc:"Amount settled: required for settled and partly_settled (less than claimed for partly_settled), not allowed otherwise"`
	TransactionID *uuid.UUID  `json:"transaction_id,omitempty" doc:"Settled or partly settled only: your posted income transaction in the policy's currency that received the money (one claim per transaction)"`
	DocumentIDs   []uuid.UUID `json:"document_file_ids,omitempty" maxItems:"10" doc:"Your ready files of purpose insurance_document"`
}

// InsuranceClaimPatch edits a claim (versioned). Omitted fields stay as
// they are.
type InsuranceClaimPatch struct {
	Version       int32   `json:"version"`
	ClaimDate     *string `json:"claim_date,omitempty"`
	WhatFor       *string `json:"what_for,omitempty" maxLength:"600"`
	Claimed       *string `json:"claimed,omitempty"`
	Status        *string `json:"status,omitempty" enum:"filed,in_review,settled,partly_settled,rejected,withdrawn"`
	Settled       *string `json:"settled,omitempty" doc:"\"\" removes it"`
	TransactionID *string `json:"transaction_id,omitempty" doc:"A transaction ID, or \"\" to unlink"`
}

// InsuranceDocumentInput attaches a file.
type InsuranceDocumentInput struct {
	FileID uuid.UUID `json:"file_id" doc:"Your ready file of purpose insurance_document"`
}

type claimRow struct {
	ID        uuid.UUID
	PolicyID  uuid.UUID
	Date      time.Time
	WhatFor   string
	Claimed   int64
	Settled   *int64
	Status    string
	TxID      *uuid.UUID
	Version   int32
	CreatedAt time.Time
}

// checkClaim validates a claim as a whole (R5).
func checkClaim(c *claimRow) error {
	switch {
	case claimPaysOut(c.Status) && (c.Settled == nil || *c.Settled <= 0):
		return apperr.FieldCode("body.settled", "settled_amount_required", "Enter the amount settled.", nil)
	case !claimPaysOut(c.Status) && c.Settled != nil:
		return apperr.FieldCode("body.settled", "settled_amount_not_allowed", "Only a settled or partly settled claim has an amount settled.", nil)
	case c.Status == ClaimPartlySettled && *c.Settled >= c.Claimed:
		return apperr.FieldCode("body.settled", "settled_not_partial", "A partly settled claim settles less than the amount claimed.", nil)
	case c.TxID != nil && !claimPaysOut(c.Status):
		return apperr.FieldCode("body.transaction_id", "claim_not_settled", "Only a settled or partly settled claim links to the money received.", nil)
	}
	return nil
}

// checkClaimTx validates the income transaction of a settled claim.
func checkClaimTx(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, cur string, self *uuid.UUID) error {
	var tcur, dir, status string
	var deleted bool
	err := tx.QueryRow(ctx, `select currency, direction, status, deleted_at is not null from transactions where id = $1 and user_id = $2`, id, uid).
		Scan(&tcur, &dir, &status, &deleted)
	if database.IsNoRows(err) {
		return apperr.FieldError("body.transaction_id", "Choose one of your transactions.")
	}
	if err != nil {
		return err
	}
	reason := ""
	switch {
	case deleted || status != "posted":
		reason = "status"
	case tcur != cur:
		reason = "currency"
	case dir != "inflow":
		reason = "direction"
	}
	if reason != "" {
		return apperr.Rule("claim_transaction_mismatch", "Choose your posted income transaction in the policy's currency.",
			map[string]string{"reason": reason, "field": "body.transaction_id"})
	}
	var taken bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from insurance_claims where transaction_id = $1 and ($2::uuid is null or id <> $2))`, id, self).
		Scan(&taken); err != nil {
		return err
	}
	if taken {
		return apperr.ConflictCode("claim_transaction_linked", "This transaction is already linked to another claim.", nil)
	}
	return nil
}

func claimDateField(ctx context.Context, s *Service, tx pgx.Tx, uid uuid.UUID, raw string) (time.Time, error) {
	d, err := dateField("body.claim_date", raw)
	if err != nil {
		return d, err
	}
	today, err := s.userToday(ctx, tx, uid)
	if err != nil {
		return d, err
	}
	if d.After(today) {
		return d, apperr.FieldError("body.claim_date", "The claim date cannot be in the future.")
	}
	return d, nil
}

// AddClaim logs a claim on a policy (idempotent).
func (s *Service) AddClaim(ctx context.Context, key string, id uuid.UUID, in InsuranceClaimInput) (*InsurancePolicyDetail, bool, error) {
	what, err := cleanText("body.what_for", in.WhatFor, 300)
	if err != nil {
		return nil, false, err
	}
	if what == nil {
		return nil, false, apperr.FieldError("body.what_for", "Say what the claim is for.")
	}
	status := in.Status
	if status == "" {
		status = ClaimFiled
	}
	if !claimStatuses[status] {
		return nil, false, apperr.FieldError("body.status", "Choose a claim status.")
	}
	return idemDetail(ctx, s, key, "insurance.claims.create", struct {
		ID uuid.UUID
		In InsuranceClaimInput
	}{id, in}, func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error) {
		p, err := loadPolicy(ctx, tx, uid, id, true)
		if err != nil {
			return uuid.Nil, err
		}
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from insurance_claims where policy_id = $1`, id).Scan(&n); err != nil {
			return uuid.Nil, err
		}
		if n >= maxClaims {
			return uuid.Nil, limitReached("insurance_claims", maxClaims, "A policy can keep up to 200 claims.")
		}
		c := claimRow{PolicyID: id, WhatFor: *what, Status: status, TxID: in.TransactionID}
		if c.Date, err = claimDateField(ctx, s, tx, uid, in.ClaimDate); err != nil {
			return uuid.Nil, err
		}
		if c.Claimed, err = amount("body.claimed", in.Claimed, p.Currency); err != nil {
			return uuid.Nil, err
		}
		if in.Settled != "" {
			v, err := amount("body.settled", in.Settled, p.Currency)
			if err != nil {
				return uuid.Nil, err
			}
			c.Settled = &v
		}
		if err := checkClaim(&c); err != nil {
			return uuid.Nil, err
		}
		if c.TxID != nil {
			if err := checkClaimTx(ctx, tx, uid, *c.TxID, p.Currency, nil); err != nil {
				return uuid.Nil, err
			}
		}
		err = tx.QueryRow(ctx, `insert into insurance_claims (policy_id, user_id, claim_date, what_for, claimed_minor, settled_minor, status,
			transaction_id) values ($1,$2,$3,$4,$5,$6,$7,$8) returning id`, id, uid, c.Date, c.WhatFor, c.Claimed, c.Settled, c.Status, c.TxID).
			Scan(&c.ID)
		if database.IsUniqueViolation(err, "insurance_claims_transaction_key") {
			return uuid.Nil, apperr.ConflictCode("claim_transaction_linked", "This transaction is already linked to another claim.", nil)
		}
		if err != nil {
			return uuid.Nil, err
		}
		for _, fid := range in.DocumentIDs {
			if err := attachDocument(ctx, tx, uid, "insurance_claim_documents", "claim_id", c.ID, fid, maxClaimDocuments); err != nil {
				return uuid.Nil, err
			}
		}
		if err := bump(ctx, tx, id); err != nil {
			return uuid.Nil, err
		}
		return id, record(ctx, tx, uid, "insurance_claim", c.ID, "created", map[string]any{"policy_id": id, "status": c.Status})
	})
}

// loadClaim reads and locks one of the caller's claims with its policy.
func loadClaim(ctx context.Context, tx pgx.Tx, uid, claimID uuid.UUID) (*claimRow, *policy, error) {
	var c claimRow
	err := tx.QueryRow(ctx, `select id, policy_id, claim_date, what_for, claimed_minor, settled_minor, status, transaction_id, version, created_at
		from insurance_claims where id = $1 and user_id = $2 for update`, claimID, uid).
		Scan(&c.ID, &c.PolicyID, &c.Date, &c.WhatFor, &c.Claimed, &c.Settled, &c.Status, &c.TxID, &c.Version, &c.CreatedAt)
	if database.IsNoRows(err) {
		return nil, nil, apperr.NotFound("claim")
	}
	if err != nil {
		return nil, nil, err
	}
	p, err := loadPolicy(ctx, tx, uid, c.PolicyID, true)
	return &c, p, err
}

// claimChange runs a change to one claim and answers its policy's detail.
func (s *Service) claimChange(ctx context.Context, claimID uuid.UUID, version *int32, fn func(tx pgx.Tx, uid uuid.UUID, c *claimRow, p *policy) error) (
	*InsurancePolicyDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *InsurancePolicyDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		c, p, err := loadClaim(ctx, tx, uid, claimID)
		if err != nil {
			return err
		}
		if version != nil && c.Version != *version {
			return apperr.VersionConflict()
		}
		if err := fn(tx, uid, c, p); err != nil {
			return err
		}
		if err := bump(ctx, tx, p.ID); err != nil {
			return err
		}
		out, err = s.detailInTx(ctx, tx, uid, p.ID)
		return err
	})
	return out, database.MapError(err)
}

// UpdateClaim edits a claim (versioned): its status, amounts and the
// income transaction of a settlement.
func (s *Service) UpdateClaim(ctx context.Context, claimID uuid.UUID, in InsuranceClaimPatch) (*InsurancePolicyDetail, error) {
	return s.claimChange(ctx, claimID, &in.Version, func(tx pgx.Tx, uid uuid.UUID, c *claimRow, p *policy) error {
		var err error
		if in.ClaimDate != nil {
			if c.Date, err = claimDateField(ctx, s, tx, uid, *in.ClaimDate); err != nil {
				return err
			}
		}
		if in.WhatFor != nil {
			what, err := cleanText("body.what_for", *in.WhatFor, 300)
			if err != nil {
				return err
			}
			if what == nil {
				return apperr.FieldError("body.what_for", "Say what the claim is for.")
			}
			c.WhatFor = *what
		}
		if in.Claimed != nil {
			if c.Claimed, err = amount("body.claimed", *in.Claimed, p.Currency); err != nil {
				return err
			}
		}
		if in.Status != nil {
			if !claimStatuses[*in.Status] {
				return apperr.FieldError("body.status", "Choose a claim status.")
			}
			c.Status = *in.Status
		}
		if in.Settled != nil {
			c.Settled = nil
			if *in.Settled != "" {
				v, err := amount("body.settled", *in.Settled, p.Currency)
				if err != nil {
					return err
				}
				c.Settled = &v
			}
		}
		linking := false
		if in.TransactionID != nil {
			if *in.TransactionID == "" {
				c.TxID = nil
			} else {
				tid, err := uuid.Parse(*in.TransactionID)
				if err != nil {
					return apperr.FieldError("body.transaction_id", "Choose one of your transactions.")
				}
				linking = c.TxID == nil || *c.TxID != tid
				c.TxID = &tid
			}
		}
		if err := checkClaim(c); err != nil {
			return err
		}
		if linking {
			if err := checkClaimTx(ctx, tx, uid, *c.TxID, p.Currency, &c.ID); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `update insurance_claims set claim_date = $2, what_for = $3, claimed_minor = $4, settled_minor = $5, status = $6,
			transaction_id = $7, version = version + 1 where id = $1`, c.ID, c.Date, c.WhatFor, c.Claimed, c.Settled, c.Status, c.TxID)
		if database.IsUniqueViolation(err, "insurance_claims_transaction_key") {
			return apperr.ConflictCode("claim_transaction_linked", "This transaction is already linked to another claim.", nil)
		}
		if err != nil {
			return err
		}
		return record(ctx, tx, uid, "insurance_claim", c.ID, "updated", map[string]any{"policy_id": p.ID, "status": c.Status})
	})
}

// DeleteClaim removes a claim from the log (its files stay in your files;
// a linked transaction is not touched).
func (s *Service) DeleteClaim(ctx context.Context, claimID uuid.UUID, version int32) (*InsurancePolicyDetail, error) {
	return s.claimChange(ctx, claimID, &version, func(tx pgx.Tx, uid uuid.UUID, c *claimRow, p *policy) error {
		if _, err := tx.Exec(ctx, `delete from insurance_claims where id = $1 and user_id = $2`, c.ID, uid); err != nil {
			return err
		}
		return record(ctx, tx, uid, "insurance_claim", c.ID, "deleted", map[string]any{"policy_id": p.ID})
	})
}

// AttachClaimDocument attaches one of the caller's files to a claim.
func (s *Service) AttachClaimDocument(ctx context.Context, claimID uuid.UUID, in InsuranceDocumentInput) (*InsurancePolicyDetail, error) {
	return s.claimChange(ctx, claimID, nil, func(tx pgx.Tx, uid uuid.UUID, c *claimRow, p *policy) error {
		if err := attachDocument(ctx, tx, uid, "insurance_claim_documents", "claim_id", c.ID, in.FileID, maxClaimDocuments); err != nil {
			return err
		}
		return record(ctx, tx, uid, "insurance_claim", c.ID, "document_attached", map[string]any{"file_id": in.FileID})
	})
}

// DetachClaimDocument detaches a file from a claim (the file stays in
// your files).
func (s *Service) DetachClaimDocument(ctx context.Context, claimID, fileID uuid.UUID) (*InsurancePolicyDetail, error) {
	return s.claimChange(ctx, claimID, nil, func(tx pgx.Tx, uid uuid.UUID, c *claimRow, p *policy) error {
		if err := detachDocument(ctx, tx, uid, "insurance_claim_documents", "claim_id", c.ID, fileID); err != nil {
			return err
		}
		return record(ctx, tx, uid, "insurance_claim", c.ID, "document_detached", map[string]any{"file_id": fileID})
	})
}

// AttachDocument attaches one of the caller's files to a policy.
func (s *Service) AttachDocument(ctx context.Context, id uuid.UUID, in InsuranceDocumentInput) (*InsurancePolicyDetail, error) {
	return s.documentChange(ctx, id, func(tx pgx.Tx, uid uuid.UUID) error {
		if err := attachDocument(ctx, tx, uid, "insurance_policy_documents", "policy_id", id, in.FileID, maxPolicyDocuments); err != nil {
			return err
		}
		return record(ctx, tx, uid, "insurance_policy", id, "document_attached", map[string]any{"file_id": in.FileID})
	})
}

// DetachDocument detaches a file from a policy (the file stays in your
// files).
func (s *Service) DetachDocument(ctx context.Context, id, fileID uuid.UUID) (*InsurancePolicyDetail, error) {
	return s.documentChange(ctx, id, func(tx pgx.Tx, uid uuid.UUID) error {
		if err := detachDocument(ctx, tx, uid, "insurance_policy_documents", "policy_id", id, fileID); err != nil {
			return err
		}
		return record(ctx, tx, uid, "insurance_policy", id, "document_detached", map[string]any{"file_id": fileID})
	})
}

func (s *Service) documentChange(ctx context.Context, id uuid.UUID, fn func(tx pgx.Tx, uid uuid.UUID) error) (*InsurancePolicyDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *InsurancePolicyDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if _, err := loadPolicy(ctx, tx, uid, id, true); err != nil {
			return err
		}
		if err := fn(tx, uid); err != nil {
			return err
		}
		if err := bump(ctx, tx, id); err != nil {
			return err
		}
		out, err = s.detailInTx(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

// attachDocument checks a file (the caller's own, purpose
// insurance_document, ready) and attaches it. Someone else's file is
// refused exactly like a missing one.
func attachDocument(ctx context.Context, tx pgx.Tx, uid uuid.UUID, table, col string, ownerID, fileID uuid.UUID, limit int) error {
	f, err := files.Get(ctx, tx, fileID)
	if err != nil || f.OwnerID != uid {
		return apperr.FieldError("body.file_id", "Choose one of your files.")
	}
	if f.Purpose != PurposeDocument {
		return apperr.FieldCode("body.file_id", "wrong_file_purpose", "Upload insurance documents with the purpose insurance_document.",
			map[string]string{"purpose": PurposeDocument})
	}
	if f.Status != "ready" {
		return apperr.Rule("document_not_ready", "This file is not ready yet. Finish the upload, then attach it.", map[string]string{"status": f.Status})
	}
	var n int
	if err := tx.QueryRow(ctx, `select count(*) from `+table+` where `+col+` = $1`, ownerID).Scan(&n); err != nil {
		return err
	}
	if n >= limit {
		return limitReached("insurance_documents", limit, "You can attach up to "+itoa(limit)+" documents here.")
	}
	tag, err := tx.Exec(ctx, `insert into `+table+` (`+col+`, user_id, file_id) values ($1,$2,$3) on conflict do nothing`, ownerID, uid, fileID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.ConflictCode("document_already_attached", "This file is already attached.", nil)
	}
	return nil
}

func detachDocument(ctx context.Context, tx pgx.Tx, uid uuid.UUID, table, col string, ownerID, fileID uuid.UUID) error {
	tag, err := tx.Exec(ctx, `delete from `+table+` where `+col+` = $1 and file_id = $2 and user_id = $3`, ownerID, fileID, uid)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("document")
	}
	return nil
}

// loadDocuments reads the files attached to policies or claims.
func loadDocuments(ctx context.Context, tx pgx.Tx, uid uuid.UUID, table, col string, ids []uuid.UUID) ([]InsuranceDocument, error) {
	m, err := loadDocumentsBy(ctx, tx, uid, table, col, ids)
	if err != nil {
		return nil, err
	}
	out := []InsuranceDocument{}
	for _, id := range ids {
		out = append(out, m[id]...)
	}
	return out, nil
}

func loadDocumentsBy(ctx context.Context, tx pgx.Tx, uid uuid.UUID, table, col string, ids []uuid.UUID) (map[uuid.UUID][]InsuranceDocument, error) {
	out := map[uuid.UUID][]InsuranceDocument{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `select d.`+col+`, d.file_id, f.original_filename, f.detected_mime, f.size_bytes, coalesce(f.status, 'deleted'), d.created_at
		from `+table+` d left join files f on f.id = d.file_id and f.owner_user_id = d.user_id
		where d.user_id = $1 and d.`+col+` = any($2) order by d.created_at, d.file_id`, uid, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var owner uuid.UUID
		var d InsuranceDocument
		if err := rows.Scan(&owner, &d.FileID, &d.Name, &d.ContentType, &d.SizeBytes, &d.Status, &d.AttachedAt); err != nil {
			return nil, err
		}
		out[owner] = append(out[owner], d)
	}
	return out, rows.Err()
}

// loadClaims reads a policy's claims, newest first, with their documents
// and settlement transactions.
func loadClaims(ctx context.Context, tx pgx.Tx, uid uuid.UUID, p *policy) ([]InsuranceClaim, error) {
	rows, err := tx.Query(ctx, `select c.id, c.claim_date, c.what_for, c.claimed_minor, c.settled_minor, c.status, c.transaction_id, c.version,
		c.created_at, x.local_date, x.amount_minor, x.description, x.account_id, x.status, x.deleted_at is not null
		from insurance_claims c left join transactions x on x.id = c.transaction_id and x.user_id = c.user_id
		where c.policy_id = $1 and c.user_id = $2 order by c.claim_date desc, c.created_at desc`, p.ID, uid)
	if err != nil {
		return nil, err
	}
	out := []InsuranceClaim{}
	ids := []uuid.UUID{}
	for rows.Next() {
		var c InsuranceClaim
		var date time.Time
		var claimed int64
		var settled, txAmount *int64
		var txID, txAccount *uuid.UUID
		var txDate *time.Time
		var txDesc, txStatus *string
		var txDeleted *bool
		if err := rows.Scan(&c.ID, &date, &c.WhatFor, &claimed, &settled, &c.Status, &txID, &c.Version, &c.CreatedAt, &txDate, &txAmount, &txDesc,
			&txAccount, &txStatus, &txDeleted); err != nil {
			rows.Close()
			return nil, err
		}
		c.PolicyID, c.ClaimDate, c.Claimed, c.Settled, c.Documents = p.ID, dateStr(date), money(claimed, p.Currency), moneyP(settled, p.Currency),
			[]InsuranceDocument{}
		if txID != nil && txDate != nil && txAmount != nil && txAccount != nil && txStatus != nil {
			c.Transaction = &InsuranceTransactionRef{ID: *txID, LocalDate: dateStr(*txDate), Amount: money(*txAmount, p.Currency), Description: txDesc,
				AccountID: *txAccount, Status: *txStatus, Deleted: txDeleted != nil && *txDeleted}
		}
		out = append(out, c)
		ids = append(ids, c.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	docs, err := loadDocumentsBy(ctx, tx, uid, "insurance_claim_documents", "claim_id", ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if d := docs[out[i].ID]; d != nil {
			out[i].Documents = d
		}
	}
	return out, nil
}
