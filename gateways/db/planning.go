package db

// Planning (see docs/functions/planning-spec.md)

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"

	"personal/domain"
)

// ---------------------------------------------------------------------------
// Plans
// ---------------------------------------------------------------------------

const planColumns = "id, user_id, focus, ends_at, created_at, updated_at"

func scanPlan(row pgx.Row) (*domain.Plan, error) {
	var plan domain.Plan
	err := row.Scan(&plan.ID, &plan.UserID, &plan.Focus, &plan.EndsAt, &plan.CreatedAt, &plan.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &plan, nil
}

func (r *repository) CreatePlan(ctx context.Context, plan *domain.Plan, now time.Time) (int64, error) {
	plan.CreatedAt = now
	plan.UpdatedAt = now

	err := r.inTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`UPDATE plans SET ends_at = $1, updated_at = $1 WHERE user_id = $2 AND ends_at > $1`,
			now, plan.UserID,
		)
		if err != nil {
			return fmt.Errorf("failed to end the open plan: %w", err)
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO plans (user_id, focus, ends_at, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $4)
			RETURNING id`,
			plan.UserID, plan.Focus, plan.EndsAt, now,
		).Scan(&plan.ID)
		if err != nil {
			return fmt.Errorf("failed to insert plan: %w", err)
		}

		for i := range plan.Blocks {
			block := &plan.Blocks[i]
			block.UserID = plan.UserID
			block.PlanID = plan.ID
			block.Position = i + 1
			block.CreatedAt = now
			block.UpdatedAt = now
			if err := insertPlanBlock(ctx, tx, block); err != nil {
				return err
			}
		}
		return nil
	})

	return plan.ID, err
}

func (r *repository) GetPlan(ctx context.Context, planID int64, userID int64) (*domain.Plan, error) {
	plan, err := scanPlan(r.db.QueryRow(ctx,
		`SELECT `+planColumns+` FROM plans WHERE id = $1 AND user_id = $2`,
		planID, userID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return plan, err
}

func (r *repository) ListPlans(ctx context.Context, filter domain.PlanFilter) ([]domain.Plan, error) {
	query := psql().
		Select(planColumns).
		From("plans").
		Where(squirrel.Eq{"user_id": filter.UserID}).
		OrderBy("ends_at DESC", "id DESC")

	if filter.OpenAt != nil {
		query = query.Where(squirrel.Gt{"ends_at": *filter.OpenAt})
	}
	if filter.EndsFrom != nil {
		query = query.Where(squirrel.GtOrEq{"ends_at": *filter.EndsFrom})
	}
	if filter.EndsTo != nil {
		query = query.Where(squirrel.Lt{"ends_at": *filter.EndsTo})
	}
	if filter.Limit > 0 {
		query = query.Limit(uint64(filter.Limit))
	}

	sql, args, err := query.ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build query: %w", err)
	}

	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query plans: %w", err)
	}
	defer rows.Close()

	var plans []domain.Plan
	for rows.Next() {
		plan, err := scanPlan(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan plan: %w", err)
		}
		plans = append(plans, *plan)
	}

	return plans, rows.Err()
}

func (r *repository) UpdatePlan(ctx context.Context, plan *domain.Plan) error {
	plan.UpdatedAt = time.Now().UTC()

	result, err := r.db.Exec(ctx, `
		UPDATE plans
		SET focus = $1, ends_at = $2, updated_at = $3
		WHERE id = $4 AND user_id = $5`,
		plan.Focus, plan.EndsAt, plan.UpdatedAt, plan.ID, plan.UserID,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("plan not found")
	}

	return nil
}

func (r *repository) DeletePlan(ctx context.Context, planID int64, userID int64) error {
	result, err := r.db.Exec(ctx, `DELETE FROM plans WHERE id = $1 AND user_id = $2`, planID, userID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("plan not found")
	}

	return nil
}

// ---------------------------------------------------------------------------
// Plan blocks
// ---------------------------------------------------------------------------

func insertPlanBlock(ctx context.Context, tx pgx.Tx, block *domain.PlanBlock) error {
	err := tx.QueryRow(ctx, `
		INSERT INTO plan_blocks (user_id, plan_id, position, activity_id, step_id, idea_id, title, priority, progress_point_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
		RETURNING id`,
		block.UserID, block.PlanID, block.Position, block.ActivityID, block.StepID, block.IdeaID,
		block.Title, block.Priority, block.ProgressPointID, block.CreatedAt,
	).Scan(&block.ID)
	if err != nil {
		return fmt.Errorf("failed to insert plan block: %w", err)
	}
	return nil
}

func (r *repository) CreatePlanBlock(ctx context.Context, block *domain.PlanBlock) (int64, error) {
	if block.CreatedAt.IsZero() {
		block.CreatedAt = time.Now().UTC()
	}
	block.UpdatedAt = block.CreatedAt

	err := r.inTx(ctx, func(tx pgx.Tx) error {
		return insertPlanBlock(ctx, tx, block)
	})

	return block.ID, err
}

func (r *repository) ListPlanBlocks(ctx context.Context, planIDs []int64, userID int64) ([]domain.PlanBlock, error) {
	if len(planIDs) == 0 {
		return nil, nil
	}

	sql, args, err := psql().
		Select(
			"b.id", "b.user_id", "b.plan_id", "b.position", "b.activity_id", "b.step_id", "b.idea_id",
			"b.title", "b.priority", "b.progress_point_id", "b.created_at", "b.updated_at",
			"a.name", "s.name", "p.created_at",
		).
		From("plan_blocks b").
		Join("activities a ON a.id = b.activity_id").
		LeftJoin("steps s ON s.id = b.step_id").
		LeftJoin("activity_progress p ON p.id = b.progress_point_id").
		Where(squirrel.Eq{"b.user_id": userID, "b.plan_id": planIDs}).
		OrderBy("b.plan_id", "b.position", "b.id").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build query: %w", err)
	}

	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query plan blocks: %w", err)
	}
	defer rows.Close()

	var blocks []domain.PlanBlock
	for rows.Next() {
		var b domain.PlanBlock
		err := rows.Scan(
			&b.ID, &b.UserID, &b.PlanID, &b.Position, &b.ActivityID, &b.StepID, &b.IdeaID,
			&b.Title, &b.Priority, &b.ProgressPointID, &b.CreatedAt, &b.UpdatedAt,
			&b.ActivityName, &b.StepName, &b.DoneAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan plan block: %w", err)
		}
		blocks = append(blocks, b)
	}

	return blocks, rows.Err()
}

func (r *repository) UpdatePlanBlock(ctx context.Context, block *domain.PlanBlock) error {
	block.UpdatedAt = time.Now().UTC()

	result, err := r.db.Exec(ctx, `
		UPDATE plan_blocks
		SET position = $1, title = $2, step_id = $3, idea_id = $4, priority = $5, progress_point_id = $6, updated_at = $7
		WHERE id = $8 AND user_id = $9`,
		block.Position, block.Title, block.StepID, block.IdeaID, block.Priority, block.ProgressPointID, block.UpdatedAt,
		block.ID, block.UserID,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("plan block not found")
	}

	return nil
}

func (r *repository) SwapPlanBlocks(ctx context.Context, blockID, otherBlockID int64, userID int64) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, `
			UPDATE plan_blocks b
			SET position = o.position, updated_at = $4
			FROM plan_blocks o
			WHERE o.user_id = $3 AND b.user_id = $3
			  AND ((b.id = $1 AND o.id = $2) OR (b.id = $2 AND o.id = $1))`,
			blockID, otherBlockID, userID, time.Now().UTC(),
		)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 2 {
			return fmt.Errorf("plan block not found")
		}
		return nil
	})
}

func (r *repository) DeletePlanBlock(ctx context.Context, blockID int64, userID int64) error {
	result, err := r.db.Exec(ctx, `DELETE FROM plan_blocks WHERE id = $1 AND user_id = $2`, blockID, userID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("plan block not found")
	}

	return nil
}
