package api_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/apitest"
)

// A bill carries an uploaded bill document: only the owner's own ready
// `bill_document` upload is accepted, the owner can read it through a
// signed link, nobody else can see the bill or the file, and the file goes
// with the bill when the document is cleared.
func TestBillDocumentAttachAndAccess(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "billdoc"))
	other, _ := s.Login(t, s.Register(t, "billdocsnoop"))
	pdf := []byte("%PDF-1.4\n1 0 obj<</Type/Catalog>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n")
	doc := uploadFile(t, c, "bill_document", "electricity.pdf", "application/pdf", pdf)
	receipt := uploadFile(t, c, "receipt", "r.png", "image/png", pngBytes(t))
	theirs := uploadFile(t, other, "bill_document", "theirs.pdf", "application/pdf", append(pdf, '\n'))
	start := time.Now().UTC().AddDate(0, 0, 5).Format(day)
	body := func(fileID string) map[string]any {
		return map[string]any{"name": "Electricity", "provider_name": "PowerCo", "expected_amount": "1870", "frequency": "monthly",
			"start_date": start, "timezone": "UTC", "document_file_id": fileID}
	}
	// Wrong purpose, someone else's file and an unknown file are refused on the field.
	for _, bad := range []string{receipt, theirs, uuid.NewString()} {
		gfField(t, c.Do(t, http.MethodPost, "/bills", body(bad), "Idempotency-Key", key()), "body.document_file_id")
	}
	bill := c.Do(t, http.MethodPost, "/bills", body(doc), "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	if bill["document_file_id"] != doc {
		t.Fatalf("bill document = %v", bill["document_file_id"])
	}
	bid := bill["id"].(string)
	// The owner reads the document through the usual signed link; others see neither.
	if acc := c.Do(t, http.MethodGet, "/files/"+doc+"/access", nil).Expect(t, http.StatusOK).Data(); acc["url"] == nil {
		t.Fatalf("no access link: %v", acc)
	}
	other.Do(t, http.MethodGet, "/files/"+doc+"/access", nil).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodGet, "/bills/"+bid, nil).Expect(t, http.StatusNotFound)
	// The document can be replaced and cleared; the file itself stays the owner's.
	gfField(t, c.Do(t, http.MethodPatch, "/bills/"+bid, map[string]any{"version": bill["version"], "document_file_id": theirs}), "body.document_file_id")
	doc2 := uploadFile(t, c, "bill_document", "electricity-2.pdf", "application/pdf", append(pdf, ' '))
	p := c.Do(t, http.MethodPatch, "/bills/"+bid, map[string]any{"version": bill["version"], "document_file_id": doc2}).Expect(t, http.StatusOK).Data()
	if p["document_file_id"] != doc2 {
		t.Fatalf("replaced document = %v", p["document_file_id"])
	}
	p = c.Do(t, http.MethodPatch, "/bills/"+bid, map[string]any{"version": p["version"], "clear": []string{"document_file_id"}}).Expect(t, http.StatusOK).Data()
	if p["document_file_id"] != nil {
		t.Fatalf("cleared document = %v", p["document_file_id"])
	}
	c.Do(t, http.MethodGet, "/files/"+doc2+"/access", nil).Expect(t, http.StatusOK)
}
