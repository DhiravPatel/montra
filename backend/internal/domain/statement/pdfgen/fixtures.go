package pdfgen

import (
	"fmt"
	"time"
)

// Fixtures of common Indian statement layouts. Every name, number and
// amount is fictional. Dates are relative to base (day 0 is the newest
// transaction; rows are oldest first unless said otherwise).

// SBILike: "Txn Date | Value Date | Description | Ref No./Cheque No. |
// Debit | Credit | Balance", dates like "01 Apr 2026", an opening-balance
// row without a date, narrations wrapped over up to three lines, a title
// block and page footers.
//
// Expected rows after the opening balance (oldest first): -1,250.50
// (balance 48,749.50), +60,000.00 (1,08,749.50), -2,000.00 (1,06,749.50),
// +350.00 (1,07,099.50).
func SBILike(base time.Time, opt Options) []byte {
	d := func(n int) string { return base.AddDate(0, 0, -n).Format("02 Jan 2006") }
	cols := []Column{{X: 36}, {X: 96}, {X: 158, Width: 150}, {X: 312, Width: 100}, {X: 450, Right: true}, {X: 512, Right: true}, {X: 572, Right: true}}
	header := []string{"Txn Date", "Value Date", "Description", "Ref No./Cheque No.", "Debit", "Credit", "Balance"}
	rows := [][]string{
		{"", "", "Opening Balance", "", "", "", "50,000.00"},
		{d(9), d(9), "TO TRANSFER-UPI/DR/510112345678/GROCER MART WEEKLY SHOP/HDFC/grocer@okbank/Payment for groceries", "UPI-510112345678", "1,250.50", "", "48,749.50"},
		{d(8), d(8), "BY TRANSFER-NEFT*ACME WIDGETS PVT LTD*SALARY APR", "NEFT-N0920261", "", "60,000.00", "1,08,749.50"},
		{d(5), d(5), "ATM WDL-SBI ATM MG ROAD BRANCH", "", "2,000.00", "", "1,06,749.50"},
		{d(2), d(2), "BY TRANSFER-IMPS/P2A/REFUND ONLINE STORE ORDER 77213", "IMPS-6113", "", "350.00", "1,07,099.50"},
	}
	lay := Layout{Title: []string{"Fictional Bank of Bharat", "Account Statement", "Account Name: ASHA EXAMPLE", "Account No: XXXXXX4321",
		"Statement period: " + d(30) + " to " + d(0)}, Footer: true}
	return Build(Statement(cols, header, rows, lay), opt)
}

// HDFCLike: "Date | Narration | Chq./Ref.No. | Value Dt | Withdrawal Amt. |
// Deposit Amt. | Closing Balance" where the header wraps onto two lines
// ("Withdrawal" over "Amt."), dates dd/mm/yy, enough rows for a second
// page with the header repeated.
//
// Rows: 1 salary credit of 75,000.00, then 44 UPI debits of 100.00 each
// (balance from 1,25,000.00 down to 1,20,600.00), oldest first.
func HDFCLike(base time.Time, opt Options) []byte {
	d := func(n int) string { return base.AddDate(0, 0, -n).Format("02/01/06") }
	cols := []Column{{X: 36}, {X: 90, Width: 130}, {X: 226, Width: 70}, {X: 304}, {X: 420, Right: true}, {X: 490, Right: true}, {X: 572, Right: true}}
	header := []string{"Date", "Narration", "Chq./Ref.No.", "Value Dt", "Withdrawal", "Deposit", "Closing"}
	below := []string{"", "", "", "", "Amt.", "Amt.", "Balance"}
	rows := [][]string{{d(45), "NEFT CR-ACME WIDGETS PVT LTD-SALARY-ASHA EXAMPLE", "N0920261", d(45), "", "75,000.00", "1,25,000.00"}}
	bal := 12500000
	for i := 44; i >= 1; i-- {
		bal -= 10000
		rows = append(rows, []string{d(i), fmt.Sprintf("UPI-CHAI POINT-chaipoint@okbank-UPI%06d", 100000+i), fmt.Sprintf("%012d", 500000000000+i), d(i),
			"100.00", "", Indian(bal)})
	}
	lay := Layout{Title: []string{"Fictional Housing Bank", "Statement of account", "Account No: XXXXXXXXX8765"}, HeaderBelow: below, Footer: true, RowsPerPage: 30}
	return Build(Statement(cols, header, rows, lay), opt)
}

// ICICILike: "Transaction Date | Particulars | Amount (INR) | Balance (INR)"
// with Dr/Cr suffixes on amounts and balances, dates dd-MM-yy.
//
// Rows (oldest first): 1,250.50 Dr (bal 48,749.50 Cr), 75,000.00 Cr
// (1,23,749.50 Cr), 499.00 Dr (1,23,250.50 Cr).
func ICICILike(base time.Time, opt Options) []byte {
	d := func(n int) string { return base.AddDate(0, 0, -n).Format("02-01-06") }
	cols := []Column{{X: 36}, {X: 136, Width: 220}, {X: 460, Right: true}, {X: 572, Right: true}}
	header := []string{"Transaction Date", "Particulars", "Amount (INR)", "Balance (INR)"}
	rows := [][]string{
		{d(7), "UPI/510112345678/Payment to GROCER MART/grocer@okbank/UPI", "1,250.50 Dr", "48,749.50 Cr"},
		{d(6), "NEFT-ACME WIDGETS PVT LTD-SALARY", "75,000.00 Cr", "1,23,749.50 Cr"},
		{d(1), "VIN/STREAM SERVICE/MONTHLY PLAN", "499.00 Dr", "1,23,250.50 Cr"},
	}
	lay := Layout{Title: []string{"Fictional Commerce Bank", "Detailed statement", "Account: XXXXXXXX2468"}}
	return Build(Statement(cols, header, rows, lay), opt)
}

// CardLike: a credit-card statement "Transaction Date | Posting Date |
// Description | Amount (Rs.)": purchases are plain, the payment carries a
// Cr suffix and a reversal is in parentheses; dates dd/mm/yyyy.
//
// Rows: 2,499.00 purchase, 15,000.00 Cr payment, (350.00) reversal,
// 1,199.00 purchase.
func CardLike(base time.Time, opt Options) []byte {
	d := func(n int) string { return base.AddDate(0, 0, -n).Format("02/01/2006") }
	cols := []Column{{X: 36}, {X: 130}, {X: 230, Width: 230}, {X: 572, Right: true}}
	header := []string{"Transaction Date", "Posting Date", "Description", "Amount (Rs.)"}
	rows := [][]string{
		{d(12), d(11), "ONLINE STORE ORDER 77213 BENGALURU IN", "2,499.00"},
		{d(9), d(9), "PAYMENT RECEIVED - THANK YOU", "15,000.00 Cr"},
		{d(5), d(4), "ONLINE STORE REVERSAL 77213", "(350.00)"},
		{d(2), d(1), "STREAM SERVICE MONTHLY PLAN", "1,199.00"},
	}
	lay := Layout{Title: []string{"Fictional Card Services", "Card statement for XXXX XXXX XXXX 1111", "Total amount due: Rs. 3,348.00"}}
	return Build(Statement(cols, header, rows, lay), opt)
}

// BalanceSignLike: "Date | Description | Amount | Balance" with no Dr/Cr
// marks at all; the reader derives the sign from the running balance.
//
// Rows (oldest first): an opening balance of 50,000.00, then 1,250.50 out
// (bal 48,749.50), 60,000.00 in (1,08,749.50), 2,000.00 out (1,06,749.50).
func BalanceSignLike(base time.Time, opt Options) []byte {
	d := func(n int) string { return base.AddDate(0, 0, -n).Format("02/01/2006") }
	cols := []Column{{X: 36}, {X: 120, Width: 240}, {X: 470, Right: true}, {X: 572, Right: true}}
	header := []string{"Date", "Description", "Amount", "Balance"}
	rows := [][]string{
		{"", "Opening Balance", "", "50,000.00"},
		{d(6), "UPI/GROCER MART/WEEKLY SHOP", "1,250.50", "48,749.50"},
		{d(4), "NEFT ACME WIDGETS SALARY", "60,000.00", "1,08,749.50"},
		{d(1), "ATM WITHDRAWAL MG ROAD", "2,000.00", "1,06,749.50"},
	}
	return Build(Statement(cols, header, rows, Layout{Title: []string{"Fictional Savings Bank"}}), opt)
}

// Scanned is an image-only PDF (no text layer).
func Scanned() []byte {
	return Build([]Page{{ImageOnly: true}, {ImageOnly: true}}, Options{})
}

// Encrypted is a text statement protected with the given user password.
func Encrypted(base time.Time, password string) []byte {
	return ICICILike(base, Options{Password: password, Compress: true})
}

// Letter is text without any transaction table.
func Letter() []byte {
	return Build([]Page{{Texts: []Text{{X: 40, Y: 780, Size: 12, S: "Dear customer,"},
		{X: 40, Y: 760, Size: 10, S: "Thank you for banking with Fictional Bank of Bharat."},
		{X: 40, Y: 745, Size: 10, S: "Your statement will be sent separately."}}}}, Options{})
}

// ManyPages is a text PDF with n near-empty pages.
func ManyPages(n int) []byte {
	pages := make([]Page, n)
	for i := range pages {
		pages[i] = Page{Texts: []Text{{X: 40, Y: 800, Size: 9, S: fmt.Sprintf("Page %d", i+1)}}}
	}
	return Build(pages, Options{})
}

// Indian formats minor units with Indian digit grouping (1,23,456.78).
func Indian(minor int) string {
	neg := minor < 0
	if neg {
		minor = -minor
	}
	whole, frac := minor/100, minor%100
	s := fmt.Sprintf("%d", whole)
	if len(s) > 3 {
		head, tail := s[:len(s)-3], s[len(s)-3:]
		var groups []string
		for len(head) > 2 {
			groups = append([]string{head[len(head)-2:]}, groups...)
			head = head[:len(head)-2]
		}
		if head != "" {
			groups = append([]string{head}, groups...)
		}
		s = ""
		for _, g := range groups {
			s += g + ","
		}
		s += tail
	}
	out := fmt.Sprintf("%s.%02d", s, frac)
	if neg {
		return "-" + out
	}
	return out
}
