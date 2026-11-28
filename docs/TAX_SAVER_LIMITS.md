# Tax Saver limits tables

The Tax Saver Tracker (India) (docs/FEATURES.md §3.47, ADR-064) compares
what a person tracked in each deduction category with the limits Montra
recorded for that financial year. The limits are **data**, one validated
JSON file per financial year, embedded in the backend:

| Financial year | File | Act | Status |
|---|---|---|---|
| FY 2025-26 (1 April 2025 – 31 March 2026) | `backend/internal/taxsaver/limits/fy2025_26.json` | Income-tax Act, 1961 | `pending_review`: verify before release |
| FY 2026-27 (1 April 2026 – 31 March 2027) | `backend/internal/taxsaver/limits/fy2026_27.json` | Income-tax Act, 2025 | `pending_review`: verify before release |

Montra is a tracker, not tax advice. It never computes tax, taxable income,
a qualifying donation amount or an HRA exemption, and never recommends a
regime. Every screen and document shows the year, the Act, the disclaimer
"Limits for FY {year} as recorded by Montra. These deductions apply only
under the old tax regime. Check with a tax professional." and a
"Pending review" badge while a table's `status` is `pending_review`.

## Categories and limits as recorded

Amounts are whole rupees. "Senior" is the senior-citizen variant, picked by
the person's choice for the year (`self`: you; `parents`: a parent).

| Category | FY 2025-26 label | FY 2026-27 label | Limit | Senior |
|---|---|---|---|---|
| `investments_and_insurance` | Section 80C | Income-tax Act, 2025 — section reference pending review (formerly 80C) | 1,50,000 | — |
| `home_loan_principal` | Section 80C (home-loan principal) | … (formerly 80C) | counted inside `investments_and_insurance` | — |
| `nps_additional` | Section 80CCD(1B) | … (formerly 80CCD(1B)) | 50,000 | — |
| `health_insurance_self_family` | Section 80D (self, spouse and children) | … (formerly 80D) | 25,000 | 50,000 (self) |
| `health_insurance_parents` | Section 80D (parents) | … (formerly 80D) | 25,000 | 50,000 (parents) |
| `preventive_health_checkup` | Section 80D (preventive health check-up) | … (formerly 80D) | 5,000 in total, inside the two health limits | — |
| `education_loan_interest` | Section 80E | … (formerly 80E) | no limit | — |
| `home_loan_interest_self_occupied` | Section 24(b) | … (formerly 24(b)) | 2,00,000 | — |
| `savings_interest` | Section 80TTA / 80TTB | … (formerly 80TTA / 80TTB) | 10,000 | 50,000 (self) |
| `donations` | Section 80G | … (formerly 80G) | tracked with the 50 % or 100 % eligibility the person chooses; no qualifying limit is computed | — |
| `rent_paid` | HRA (rent paid) | … (formerly HRA) | tracked with receipts; no exemption is computed | — |

FY 2026-27 carries the FY 2025-26 categories and limits forward unchanged.
Montra does not name the Income-tax Act, 2025 section numbers until the
owner reviews them.

## Sources

- FY 2025-26: the Income-tax Act, 1961 as it applies to FY 2025-26
  (sections 80C, 80CCD(1B), 80D, 80E, 24(b), 80G, 80TTA and 80TTB), recorded
  from the widely published limits. Not yet signed off.
- FY 2026-27: carried over from FY 2025-26. The Income-tax Act, 2025 applies
  from 1 April 2026 with different section numbers. Not yet signed off.

## Owner review (required before release)

Montra's team does not mark a table reviewed; the owner does, in one
change that touches the data, the pinned tests and the docs together.

1. FY 2025-26: check every limit and senior-citizen variant above against
   the Income-tax Act, 1961 and official guidance for FY 2025-26.
2. FY 2026-27: check whether each category and limit carries over under the
   Income-tax Act, 2025, and decide which section reference to show for each
   category (`section_label`). Keep `former_section` (the 1961 section, shown
   as "formerly …"): a 2025 Act table must name it. While a 2025 Act table
   is `pending_review`, `taxcalc.ParseTable` refuses any `section_label`
   other than "Income-tax Act, 2025 — section reference pending review", so
   a section number can only appear in a reviewed table.
3. In each reviewed file set `"status": "reviewed"`, remove `review_note`
   (an empty or missing note is fine once reviewed), and update `source`
   with what was checked and when. If a limit changes, change it in the
   JSON only; no code or schema change is needed.
4. Update the tests that pin the shipped state, in the same change:
   - `backend/internal/taxsaver/tables_test.go`,
     `TestTaxSaverLimitsTablesShipped`: the "must stay pending review"
     assertion, the pinned limits (`want`) if any changed, and for FY
     2026-27 the pinned `section_label`.
   - `backend/tests/api/tax_saver_test.go`: `taxLimits` (it expects
     `table_status: pending_review`, `pending_review: true` and a review
     note containing "verify before release"), the FY 2026-27 label check in
     `TestTaxSaverTotalsLoansAndLock`, and the proof-pack PDF checks in
     `TestTaxSaverProofsRentReceiptsAndProofPack` ("Limits table: pending
     review", the review note line, "Section \d" refused for FY 2026-27).
   - `web/e2e/tax-saver.spec.ts`: `expectLimitsNotice` expects the
     "Pending review" badge from the live API.
   - Client unit-test fixtures (`web/src/tests/taxSaverFixtures.ts`,
     `mobile/test/features/tax_saver/tax_saver_fixtures.dart`) build their
     own pending tables and need no change.
5. Run `go test ./internal/taxsaver/ ./internal/domain/taxcalc/`, then the
   API tests `go test -run TaxSaver ./tests/api/` and the e2e spec.
6. Update the status column above, ADR-064 (its status "table review
   pending: owner" and the "Both tables ship as pending_review" sentence)
   and docs/FEATURES.md §3.47 ("Both are pending_review …").

## Adding a year

Add `fyYYYY_YY.json` (for example `fy2027_28.json` for FY 2027-28) with every
category, the Act, a `status` and a `source`; `taxcalc.ParseTable` refuses a
table that misses a category, lists one twice, has an unknown Act or status,
a non-positive limit, a senior limit without its basis, an Act that is
not the one in force that year (1961 up to FY 2025-26, 2025 from FY
2026-27), a 2025 Act table without `former_section` hints, a 1961 Act table
with them, or a pending 2025 Act table that names a section number. A year without a
table answers 422 `tax_year_not_supported`, and the API tests skip with a
message naming the missing file.
