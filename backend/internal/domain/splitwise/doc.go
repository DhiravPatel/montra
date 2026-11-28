// Package splitwise is the pure, versioned parser and reconstruction engine
// for Splitwise group CSV exports (docs/WAVE3_FEATURES.md §7). It performs no
// I/O: callers hand it bytes and get back typed rows, reconciliation results
// and the group expenses/settlements that reproduce the file's balances.
package splitwise
