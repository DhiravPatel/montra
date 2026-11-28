package splitwiseimport

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/ratelimit"
)

// GroupPath binds {id} (the group).
type GroupPath struct {
	ID uuid.UUID `path:"id"`
}

// BatchPath binds {id} (the group) and {batchId}.
type BatchPath struct {
	ID      uuid.UUID `path:"id"`
	BatchID uuid.UUID `path:"batchId"`
}

func describe(op huma.Operation, d string) huma.Operation {
	op.Description = d
	return op
}

func wrap(ctx context.Context) func(*SplitwiseBatchDTO, error) (*httpx.Response[SplitwiseBatchDTO], error) {
	return func(x *SplitwiseBatchDTO, err error) (*httpx.Response[SplitwiseBatchDTO], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *x), nil
	}
}

// Routes mounts the Import from Splitwise endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Splitwise import"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	const nf = " Non-members of the group get 404; members who are not admins get 403 for changes."
	const v = " 409 VERSION_CONFLICT on a stale version."

	httpx.Protected(api, describe(httpx.Op("group-splitwise-imports-list", http.MethodGet, "/groups/{id}/splitwise-imports",
		"A group's Splitwise import history", tag),
		"Every import into the group, newest first (at most 100), with counts and whether an admin may still undo it."+nf),
		func(ctx context.Context, in *GroupPath) (*httpx.Response[[]SplitwiseBatchSummaryDTO], error) {
			l, err := s.List(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("group-splitwise-imports-create", http.MethodPost, "/groups/{id}/splitwise-imports",
		"Read a Splitwise export into an import draft (idempotent)", tag),
		"Group admins. file_id is a ready upload of yours with purpose splitwise_import (the malware scan must have passed: 409 file_scan_pending "+
			"/ file_infected). The file is read by a versioned parser (header Date, Description, Category, Cost, Currency and one column per "+
			"member holding paid − owed; a Total balance row per currency); 422 splitwise_file_invalid (params reason: empty, malformed, "+
			"not_splitwise, too_large, too_many_rows, too_many_columns, cell_too_long, duplicate_member, no_total_row). Members whose display "+
			"name is exactly a Splitwise name are suggested. 429 daily_cap after 30 exports in 24 hours."+nf))),
		func(ctx context.Context, in *struct {
			GroupPath
			httpx.IdemHeader
			Body SplitwiseCreateInput
		}) (*httpx.ReplayOutput[SplitwiseBatchDTO], error) {
			x, replayed, err := s.Create(ctx, in.Key, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("group-splitwise-imports-get", http.MethodGet, "/groups/{id}/splitwise-imports/{batchId}",
		"One Splitwise import", tag),
		"The member mapping, rates and preview: counts, date range, currencies, every member's rebuilt balance against the Total balance "+
			"row, the change to each group balance, skipped rows with reasons, and what blocks confirming."+nf),
		func(ctx context.Context, in *BatchPath) (*httpx.Response[SplitwiseBatchDTO], error) {
			return wrap(ctx)(s.Get(ctx, in.ID, in.BatchID))
		})
	httpx.Protected(api, write(describe(httpx.Op("group-splitwise-imports-update", http.MethodPatch, "/groups/{id}/splitwise-imports/{batchId}",
		"Map members and enter rates (versioned)", tag),
		"Drafts only (409 splitwise_import_not_draft). Each Splitwise name maps to one current member; a member can't stand for two names."+v+nf)),
		func(ctx context.Context, in *struct {
			BatchPath
			Body SplitwiseUpdateInput
		}) (*httpx.Response[SplitwiseBatchDTO], error) {
			return wrap(ctx)(s.Update(ctx, in.ID, in.BatchID, in.Body))
		})
	type action struct {
		path, op, summary, desc string
		fn                      func(context.Context, uuid.UUID, uuid.UUID, SplitwiseVersionInput) (*SplitwiseBatchDTO, error)
	}
	for _, x := range []action{
		{"confirm", "confirm", "Import the rows",
			"Every row becomes a group expense (dated as in the file, exact split, category mapped where a match exists; several payers: a " +
				"balance-preserving \"imported (net)\" entry with the full cost in the notes) or a confirmed settlement marked as imported, in one " +
				"transaction: all or nothing. Rows in other currencies keep their original amount and the rate entered. One activity entry " +
				"\"Imported {n} records from Splitwise\"; nobody is notified per row. 422 splitwise_members_unmapped (params names, count), " +
				"splitwise_rate_required (params currencies), splitwise_totals_mismatch, splitwise_nothing_to_import; 409 " +
				"splitwise_file_already_imported, splitwise_rows_already_imported, splitwise_import_not_draft.", s.Confirm},
		{"undo", "undo", "Undo an import",
			"Removes every record of the batch (expenses deleted, settlements voided; history kept) so the group is exactly as before, while " +
				"no member has changed any of them (409 splitwise_import_changed, params reason: expense_changed, settlement_changed, commented, " +
				"disputed, personal_record). 409 splitwise_import_not_imported.", s.Undo},
		{"discard", "discard", "Discard a draft", "Drafts only (409 splitwise_import_not_draft); nothing was imported.", s.Discard},
	} {
		x := x
		httpx.Protected(api, write(describe(httpx.Op("group-splitwise-imports-"+x.op, http.MethodPost, "/groups/{id}/splitwise-imports/{batchId}/"+x.path,
			x.summary, tag), x.desc+v+nf)),
			func(ctx context.Context, in *struct {
				BatchPath
				Body SplitwiseVersionInput
			}) (*httpx.Response[SplitwiseBatchDTO], error) {
				return wrap(ctx)(x.fn(ctx, in.ID, in.BatchID, in.Body))
			})
	}
}
