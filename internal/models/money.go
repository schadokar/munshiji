package models

import (
	"fmt"
	"math/big"
)

// Currency is an ISO 4217 code such as "INR".
type Currency string

// Money is an amount in minor units (paise, cents). All supported currencies
// have 2 decimals, so conversion needs no per-currency exponent.
type Money struct {
	Minor    int64
	Currency Currency
}

func (m Money) Add(o Money) (Money, error) {
	if m.Currency != o.Currency {
		return Money{}, fmt.Errorf("add %s to %s: %w", o.Currency, m.Currency, ErrInvalid)
	}
	s := m.Minor + o.Minor
	if (o.Minor > 0 && s < m.Minor) || (o.Minor < 0 && s > m.Minor) {
		return Money{}, fmt.Errorf("add: overflow: %w", ErrInvalid)
	}
	return Money{s, m.Currency}, nil
}

func (m Money) Sub(o Money) (Money, error) {
	if m.Currency != o.Currency {
		return Money{}, fmt.Errorf("subtract %s from %s: %w", o.Currency, m.Currency, ErrInvalid)
	}
	d := m.Minor - o.Minor
	if (o.Minor > 0 && d > m.Minor) || (o.Minor < 0 && d < m.Minor) {
		return Money{}, fmt.Errorf("subtract: overflow: %w", ErrInvalid)
	}
	return Money{d, m.Currency}, nil
}

var million = big.NewInt(1_000_000)

// Convert returns m in currency to at rateMicros (1 unit = rateMicros/1e6 of `to`),
// rounded half away from zero to the minor unit. Integer math only.
func (m Money) Convert(to Currency, rateMicros int64) (Money, error) {
	if rateMicros <= 0 {
		return Money{}, fmt.Errorf("rate must be positive: %w", ErrInvalid)
	}
	n := new(big.Int).Mul(big.NewInt(m.Minor), big.NewInt(rateMicros))
	neg := n.Sign() < 0
	n.Abs(n)
	q, r := new(big.Int).QuoRem(n, million, new(big.Int))
	if r.Lsh(r, 1).Cmp(million) >= 0 { // remainder >= half
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	if !q.IsInt64() {
		return Money{}, fmt.Errorf("convert: overflow: %w", ErrInvalid)
	}
	return Money{q.Int64(), to}, nil
}
