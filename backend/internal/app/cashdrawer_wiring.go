package app

// wireCashDrawer lets a cash expense created through POST /transactions
// say which Cash Drawer envelope pays for it (cash_envelope), without the
// finance package depending on Cash Drawer.
func wireCashDrawer(s *Services) {
	s.Finance.CashEnvelope = s.CashDrawer.PayNewExpenseInTx
}
