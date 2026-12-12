package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	gen "github.com/schadokar/munshiji/internal/repository/sqlite/db"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
)

var (
	_ ledger.AccountStore  = (*LedgerStore)(nil)
	_ ledger.CategoryStore = (*LedgerStore)(nil)
)

type LedgerStore struct{ db *sql.DB }

func NewLedgerStore(db *sql.DB) *LedgerStore { return &LedgerStore{db} }

func toAccount(id, profileID, name, kind, nature, class, currency string, tag, parent, cat, archived sql.NullString, limit sql.NullInt64, createdAt string) models.Account {
	var archivedAt time.Time
	if archived.Valid {
		archivedAt = parseTS(archived.String)
	}
	return models.Account{
		ID: models.ID(id), ProfileID: models.ID(profileID), Name: name, Kind: kind, Nature: nature, Class: class,
		Currency: models.Currency(currency), TagID: models.ID(tag.String), ParentID: models.ID(parent.String),
		CatalogueItemID: cat.String, CreditLimit: limit.Int64, Archived: archived.Valid, CreatedAt: parseTS(createdAt), ArchivedAt: archivedAt,
	}
}

func (s *LedgerStore) CreateAccount(ctx context.Context, a models.Account, loan *models.LoanTerms, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q, t := gen.New(tx), ts(now)
	err = q.InsertAccount(ctx, gen.InsertAccountParams{
		ID: string(a.ID), ProfileID: string(a.ProfileID), Name: a.Name, Kind: a.Kind, Nature: a.Nature, Class: a.Class,
		Currency: string(a.Currency), TagID: nullable(string(a.TagID)), CreditLimit: nullInt(a.CreditLimit), ParentAccountID: nullable(string(a.ParentID)),
		CatalogueItemID: nullable(a.CatalogueItemID), CreatedAt: t, UpdatedAt: t,
	})
	if err != nil {
		return err
	}
	if loan != nil {
		err = q.InsertLoanDetails(ctx, gen.InsertLoanDetailsParams{AccountID: string(a.ID), Principal: loan.Principal,
			TenureMonths: int64(loan.TenureMonths), StartOn: loan.StartOn, Emi: loan.EMI, CreatedAt: t, UpdatedAt: t})
		if err != nil {
			return fmt.Errorf("loan details: %w", err)
		}
		err = q.InsertLoanRate(ctx, gen.InsertLoanRateParams{AccountID: string(a.ID), EffectiveFrom: loan.StartOn,
			AnnualRatePpm: loan.AnnualRatePPM, CreatedAt: t})
		if err != nil {
			return fmt.Errorf("loan rate: %w", err)
		}
	}
	return tx.Commit()
}

func (s *LedgerStore) GetAccount(ctx context.Context, id models.ID) (models.Account, error) {
	r, err := gen.New(s.db).GetAccount(ctx, string(id))
	if err != nil {
		return models.Account{}, notFound(err, "account")
	}
	return toAccount(r.ID, r.ProfileID, r.Name, r.Kind, r.Nature, r.Class, r.Currency, r.TagID, r.ParentAccountID, r.CatalogueItemID, r.ArchivedAt, r.CreditLimit, r.CreatedAt), nil
}

func (s *LedgerStore) ListAccounts(ctx context.Context, scope models.Scope, includeArchived bool) ([]models.AccountRow, error) {
	ids := scope.IDs()
	args := make([]string, len(ids))
	for i, id := range ids {
		args[i] = string(id)
	}
	rows, err := gen.New(s.db).ListAccounts(ctx, gen.ListAccountsParams{ProfileIds: args, Column2: flag(includeArchived)})
	if err != nil {
		return nil, err
	}
	out := make([]models.AccountRow, len(rows))
	for i, r := range rows {
		out[i] = models.AccountRow{
			Account: toAccount(r.ID, r.ProfileID, r.Name, r.Kind, r.Nature, r.Class, r.Currency, r.TagID, r.ParentAccountID, r.CatalogueItemID, r.ArchivedAt, r.CreditLimit, r.CreatedAt),
			TagName: r.TagName,
		}
	}
	return out, nil
}

func (s *LedgerStore) UpdateAccount(ctx context.Context, id models.ID, name string, tagID models.ID, creditLimit int64, catalogueItemID string, now time.Time) error {
	n, err := gen.New(s.db).UpdateAccount(ctx, gen.UpdateAccountParams{Name: name, TagID: nullable(string(tagID)), CreditLimit: nullInt(creditLimit),
		CatalogueItemID: nullable(catalogueItemID), UpdatedAt: ts(now), ID: string(id)})
	return one(n, err, "account")
}

func (s *LedgerStore) SetAccountArchived(ctx context.Context, id models.ID, archived bool, now time.Time) error {
	n, err := gen.New(s.db).SetAccountArchivedAt(ctx, gen.SetAccountArchivedAtParams{ArchivedAt: archivedAt(archived, now), UpdatedAt: ts(now), ID: string(id)})
	return one(n, err, "account")
}

func (s *LedgerStore) ActiveChildCount(ctx context.Context, id models.ID) (int, error) {
	n, err := gen.New(s.db).CountActiveChildren(ctx, nullable(string(id)))
	return int(n), err
}

// ---- categories ----

func (s *LedgerStore) ListCategories(ctx context.Context, typ string, includeArchived bool) ([]models.Category, error) {
	rows, err := gen.New(s.db).ListCategories(ctx, gen.ListCategoriesParams{IncludeArchived: flag(includeArchived), Type: typ})
	out := make([]models.Category, len(rows))
	for i, r := range rows {
		out[i] = models.Category{ID: models.ID(r.ID), Name: r.Name, Type: r.Type, Archived: r.ArchivedAt.Valid}
	}
	return out, err
}

func (s *LedgerStore) CreateCategory(ctx context.Context, c models.Category, now time.Time) error {
	err := gen.New(s.db).InsertCategory(ctx, gen.InsertCategoryParams{ID: string(c.ID), Name: c.Name, Type: c.Type, CreatedAt: ts(now), UpdatedAt: ts(now)})
	return one(1, err, "category")
}

func (s *LedgerStore) RenameCategory(ctx context.Context, id models.ID, name string, now time.Time) error {
	n, err := gen.New(s.db).RenameCategory(ctx, gen.RenameCategoryParams{Name: name, UpdatedAt: ts(now), ID: string(id)})
	return one(n, err, "category")
}

func (s *LedgerStore) SetCategoryArchived(ctx context.Context, id models.ID, archived bool, now time.Time) error {
	n, err := gen.New(s.db).SetCategoryArchivedAt(ctx, gen.SetCategoryArchivedAtParams{ArchivedAt: archivedAt(archived, now), UpdatedAt: ts(now), ID: string(id)})
	return one(n, err, "category")
}
