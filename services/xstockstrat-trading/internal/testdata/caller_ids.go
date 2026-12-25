package testdata

// ReconciliationPollerCallerID must equal the xstockstrat-config internalWriteGrants grant
// the reconciliation poller authenticates as (x-internal-caller); config credits the write to it.
const ReconciliationPollerCallerID = "trading-reconciliation-poller"
