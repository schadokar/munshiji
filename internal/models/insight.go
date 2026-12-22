package models

// Assumptions are the household's editable insight targets (D-130).
type Assumptions struct {
	EmergencyMonthsMin   int64
	EmergencyMonthsIdeal int64
	EMIIncomeMaxBP       int64
	SavingsRateMinBP     int64
	DebtAssetsMaxBP      int64
	InflationPPM         int64
	ExpectedReturnPPM    int64
}
