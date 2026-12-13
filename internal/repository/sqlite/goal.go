package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	gen "github.com/schadokar/munshiji/internal/repository/sqlite/db"
	"github.com/schadokar/munshiji/internal/usecase/goal"
)

var _ goal.Store = (*GoalStore)(nil)

type GoalStore struct{ db *sql.DB }

func NewGoalStore(db *sql.DB) *GoalStore { return &GoalStore{db} }

func milestone(m int64) sql.NullInt64 { return sql.NullInt64{Int64: m, Valid: m > 0} }

// writeParts replaces a goal's members and allocations using q (a transaction's queries).
func writeParts(ctx context.Context, q *gen.Queries, g models.Goal) error {
	for _, m := range g.Members {
		if err := q.InsertGoalMember(ctx, gen.InsertGoalMemberParams{GoalID: string(g.ID), ProfileID: string(m)}); err != nil {
			return err
		}
	}
	for _, a := range g.Allocations {
		if err := q.InsertGoalAllocation(ctx, gen.InsertGoalAllocationParams{GoalID: string(g.ID), AccountID: string(a.AccountID), ShareBp: a.ShareBP}); err != nil {
			return err
		}
	}
	return nil
}

func (s *GoalStore) CreateGoal(ctx context.Context, g models.Goal, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := gen.New(tx)
	err = q.InsertGoal(ctx, gen.InsertGoalParams{ID: string(g.ID), Name: g.Name, TargetAmount: g.TargetAmount, TargetOn: nullable(g.TargetOn), MilestoneAmount: milestone(g.Milestone), CreatedAt: ts(now), UpdatedAt: ts(now)})
	if err != nil {
		return err
	}
	if err := writeParts(ctx, q, g); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *GoalStore) ReplaceGoal(ctx context.Context, g models.Goal, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := gen.New(tx)
	n, err := q.UpdateGoal(ctx, gen.UpdateGoalParams{Name: g.Name, TargetAmount: g.TargetAmount, TargetOn: nullable(g.TargetOn), MilestoneAmount: milestone(g.Milestone), UpdatedAt: ts(now), ID: string(g.ID)})
	if err := one(n, err, "goal"); err != nil {
		return err
	}
	if err := q.DeleteGoalMembers(ctx, string(g.ID)); err != nil {
		return err
	}
	if err := q.DeleteGoalAllocations(ctx, string(g.ID)); err != nil {
		return err
	}
	if err := writeParts(ctx, q, g); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *GoalStore) GetGoal(ctx context.Context, id models.ID) (models.Goal, error) {
	q := gen.New(s.db)
	r, err := q.GetGoal(ctx, string(id))
	if err != nil {
		return models.Goal{}, notFound(err, "goal")
	}
	g := models.Goal{ID: id, Name: r.Name, TargetAmount: r.TargetAmount, TargetOn: r.TargetOn.String, Milestone: r.MilestoneAmount.Int64, Archived: r.ArchivedAt.Valid}
	ms, err := q.ListGoalMembers(ctx, string(id))
	if err != nil {
		return g, err
	}
	for _, m := range ms {
		g.Members = append(g.Members, models.ID(m))
	}
	as, err := q.ListGoalAllocations(ctx, string(id))
	if err != nil {
		return g, err
	}
	for _, a := range as {
		g.Allocations = append(g.Allocations, models.Allocation{AccountID: models.ID(a.AccountID), ShareBP: a.ShareBp})
	}
	return g, nil
}

func (s *GoalStore) ListGoals(ctx context.Context, scope models.Scope, includeArchived bool) ([]models.Goal, error) {
	ids := scope.IDs()
	args := make([]string, len(ids))
	for i, id := range ids {
		args[i] = string(id)
	}
	rows, err := gen.New(s.db).ListGoalIDsByProfiles(ctx, gen.ListGoalIDsByProfilesParams{ProfileIds: args, Column2: flag(includeArchived)})
	if err != nil {
		return nil, err
	}
	out := make([]models.Goal, len(rows))
	for i, r := range rows {
		if out[i], err = s.GetGoal(ctx, models.ID(r.ID)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *GoalStore) SetArchived(ctx context.Context, id models.ID, archived bool, now time.Time) error {
	n, err := gen.New(s.db).SetGoalArchivedAt(ctx, gen.SetGoalArchivedAtParams{ArchivedAt: archivedAt(archived, now), UpdatedAt: ts(now), ID: string(id)})
	return one(n, err, "goal")
}

func (s *GoalStore) RemoveMember(ctx context.Context, goalID, profileID models.ID) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := gen.New(tx)
	if err := q.DeleteMemberAllocations(ctx, gen.DeleteMemberAllocationsParams{GoalID: string(goalID), ProfileID: string(profileID)}); err != nil {
		return err
	}
	n, err := q.DeleteGoalMember(ctx, gen.DeleteGoalMemberParams{GoalID: string(goalID), ProfileID: string(profileID)})
	if err := one(n, err, "member"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *GoalStore) OtherShares(ctx context.Context, accountID, excludeGoal models.ID) (int64, error) {
	return gen.New(s.db).SumOtherActiveShares(ctx, gen.SumOtherActiveSharesParams{AccountID: string(accountID), ID: string(excludeGoal)})
}
