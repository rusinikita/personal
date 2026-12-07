package db

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"personal/domain"
	"personal/gateways"
	"personal/util"
)

// pgUniqueViolation is the Postgres SQLSTATE code for a unique constraint/index violation.
const pgUniqueViolation = "23505"

// pgForeignKeyViolation is the Postgres SQLSTATE code for a foreign-key constraint violation.
const pgForeignKeyViolation = "23503"

//go:embed migrations/*.sql
var migrationsFS embed.FS

// postgres is pgx.Conn methods abstraction
type postgres interface {
	Ping(ctx context.Context) error
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Begin(ctx context.Context) (pgx.Tx, error)
}

type repository struct {
	db postgres
}

var _ gateways.DB = (*repository)(nil)

var _ gateways.DBMaintainer = (*repository)(nil)

func NewRepository(db postgres) (gateways.DB, gateways.DBMaintainer) {
	r := &repository{db: db}
	return r, r
}

func (r *repository) CreateFood(ctx context.Context, food *domain.Food) (int64, error) {
	query := `
		INSERT INTO food (name, user_id, description, barcode, food_type, is_archived,
		                 serving_size_g, serving_name, nutrients, food_composition,
		                 created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id`

	now := time.Now()
	food.CreatedAt = now
	food.UpdatedAt = now

	var id int64
	err := r.db.QueryRow(ctx, query,
		food.Name,
		food.UserID,
		food.Description,
		food.Barcode,
		food.FoodType,
		food.IsArchived,
		food.ServingSizeG,
		food.ServingName,
		food.Nutrients,
		food.FoodComposition,
		food.CreatedAt,
		food.UpdatedAt,
	).Scan(&id)

	return id, err
}

func (r *repository) GetFood(ctx context.Context, id int64) (*domain.Food, error) {
	query := `
		SELECT id, name, user_id, description, barcode, food_type, is_archived,
		       serving_size_g, serving_name, nutrients, food_composition,
		       created_at, updated_at
		FROM food
		WHERE id = $1`

	food := &domain.Food{}
	err := r.db.QueryRow(ctx, query, id).Scan(
		&food.ID,
		&food.Name,
		&food.UserID,
		&food.Description,
		&food.Barcode,
		&food.FoodType,
		&food.IsArchived,
		&food.ServingSizeG,
		&food.ServingName,
		&food.Nutrients,
		&food.FoodComposition,
		&food.CreatedAt,
		&food.UpdatedAt,
	)

	if err != nil {
		return nil, err
	}

	return food, nil
}

func (r *repository) ApplyMigrations(ctx context.Context) error {
	// Read all .sql files from migrations directory
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("failed to read migrations directory: %w", err)
	}

	// Filter and sort SQL files
	var sqlFiles []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			sqlFiles = append(sqlFiles, entry.Name())
		}
	}
	sort.Strings(sqlFiles) // Apply migrations in alphabetical order

	// Apply each migration file
	for _, filename := range sqlFiles {
		migrationPath := filepath.Join("migrations", filename)
		migrationSQL, err := migrationsFS.ReadFile(migrationPath)
		if err != nil {
			return fmt.Errorf("failed to read migration file %s: %w", filename, err)
		}

		_, err = r.db.Exec(ctx, string(migrationSQL))
		if err != nil {
			return fmt.Errorf("failed to apply migration %s: %w", filename, err)
		}
	}

	return nil
}

// WriteMigrations writes every embedded migration file, in the order
// ApplyMigrations applies them, to w — lets cmd/webui-preview hash the schema
// to tell when its cached snapshot is stale.
func WriteMigrations(w io.Writer) error {
	return fs.WalkDir(migrationsFS, "migrations", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := migrationsFS.ReadFile(path)
		if err != nil {
			return err
		}
		_, err = w.Write(content)
		return err
	})
}

func (r *repository) TruncateUserData(ctx context.Context, userID int64) error {
	// plan_blocks reference activities, steps, ideas and activity_progress.
	for _, table := range []string{"plan_blocks", "plans", "plan_block_types"} {
		if _, err := r.db.Exec(ctx, `DELETE FROM `+table+` WHERE user_id = $1`, userID); err != nil {
			return err
		}
	}

	// achievements.exercise_id/activity_id/step_id are real FKs into exercises/activities/steps —
	// deleted first so those tables' own deletes below don't hit a
	// foreign-key violation.
	_, err := r.db.Exec(ctx, `DELETE FROM achievements WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}

	if _, err := r.db.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
		return err
	}

	for _, table := range []string{"oauth_code", "oauth_refresh_token", "user_keys"} {
		if _, err := r.db.Exec(ctx, `DELETE FROM `+table+` WHERE user_id = $1`, userID); err != nil {
			return err
		}
	}

	_, err = r.db.Exec(ctx, `DELETE FROM ideas WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}

	for _, table := range []string{"vocabulary_reviews", "vocabulary", "learning_exercises", "skills", "learning_plans"} {
		if _, err := r.db.Exec(ctx, `DELETE FROM `+table+` WHERE user_id = $1`, userID); err != nil {
			return err
		}
	}

	_, err = r.db.Exec(ctx, `DELETE FROM doc_chunks WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}

	_, err = r.db.Exec(ctx, `DELETE FROM docs WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}

	_, err = r.db.Exec(ctx, `DELETE FROM consumption_log WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}

	_, err = r.db.Exec(ctx, `DELETE FROM food WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}

	_, err = r.db.Exec(ctx, `DELETE FROM sets WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}

	_, err = r.db.Exec(ctx, `DELETE FROM workouts WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}

	_, err = r.db.Exec(ctx, `DELETE FROM exercises WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}

	_, err = r.db.Exec(ctx, `DELETE FROM activity_progress WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}

	_, err = r.db.Exec(ctx, `DELETE FROM activities WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}

	_, err = r.db.Exec(ctx, `DELETE FROM life_parts WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}

	_, err = r.db.Exec(ctx, `DELETE FROM transactions WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}

	return nil
}

// ---------------------------------------------------------------------------
// Money tracking
// ---------------------------------------------------------------------------

func (r *repository) AddTransactions(ctx context.Context, txs []*domain.Transaction) ([]*domain.Transaction, error) {
	now := time.Now().UTC()
	saved := make([]*domain.Transaction, 0, len(txs))
	for _, tx := range txs {
		tx.CreatedAt = now
		var id int64
		err := r.db.QueryRow(ctx, `
			INSERT INTO transactions
				(user_id, type, amount_original, currency, amount_eur, account, category,
				 merchant, note, original_description, idempotency_key, transacted_at, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
			RETURNING id`,
			tx.UserID, tx.Type, tx.AmountOriginal, tx.Currency, tx.AmountEUR,
			tx.Account, tx.Category, tx.Merchant, tx.Note, tx.OriginalDescription,
			tx.IdempotencyKey, tx.TransactedAt, tx.CreatedAt,
		).Scan(&id)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
				continue // already imported — skip duplicate idempotency_key
			}
			return nil, err
		}
		tx.ID = id
		saved = append(saved, tx)
	}
	return saved, nil
}

func (r *repository) EditTransactions(ctx context.Context, userID int64, updates []domain.TransactionUpdate) (int, error) {
	// Verify all IDs belong to userID first — atomicity guarantee.
	ids := make([]int64, len(updates))
	for i, u := range updates {
		ids[i] = u.ID
	}

	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)
	checkSQL, checkArgs, err := psql.
		Select("id").
		From("transactions").
		Where(squirrel.Eq{"id": ids, "user_id": userID}).
		ToSql()
	if err != nil {
		return 0, err
	}

	rows, err := r.db.Query(ctx, checkSQL, checkArgs...)
	if err != nil {
		return 0, err
	}
	found := 0
	for rows.Next() {
		found++
	}
	rows.Close()
	if rows.Err() != nil {
		return 0, rows.Err()
	}
	if found != len(ids) {
		return 0, fmt.Errorf("one or more transaction IDs not found or not owned by user")
	}

	// Apply each update individually.
	for _, u := range updates {
		q := psql.Update("transactions").Where(squirrel.Eq{"id": u.ID, "user_id": userID})
		if u.Type != nil {
			q = q.Set("type", *u.Type)
		}
		if u.AmountOriginal != nil {
			q = q.Set("amount_original", *u.AmountOriginal)
		}
		if u.Currency != nil {
			q = q.Set("currency", *u.Currency)
		}
		if u.AmountEUR != nil {
			q = q.Set("amount_eur", *u.AmountEUR)
		}
		if u.Account != nil {
			q = q.Set("account", *u.Account)
		}
		if u.Category != nil {
			q = q.Set("category", *u.Category)
		}
		if u.Merchant != nil {
			q = q.Set("merchant", *u.Merchant)
		}
		if u.Note != nil {
			q = q.Set("note", *u.Note)
		}
		if u.OriginalDescription != nil {
			q = q.Set("original_description", *u.OriginalDescription)
		}
		if u.TransactedAt != nil {
			q = q.Set("transacted_at", *u.TransactedAt)
		}
		sql, args, err := q.ToSql()
		if err != nil {
			return 0, err
		}
		if _, err = r.db.Exec(ctx, sql, args...); err != nil {
			return 0, err
		}
	}
	return len(updates), nil
}

func (r *repository) DeleteTransaction(ctx context.Context, id int64, userID int64) error {
	tag, err := r.db.Exec(ctx,
		`DELETE FROM transactions WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("transaction not found")
	}
	return nil
}

func (r *repository) GetTransactions(ctx context.Context, filter domain.TransactionFilter) ([]*domain.Transaction, int, error) {
	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)

	base := psql.Select(
		"id", "user_id", "type", "amount_original", "currency", "amount_eur",
		"account", "category", "merchant", "note", "original_description",
		"transacted_at", "created_at",
	).From("transactions").Where(squirrel.Eq{"user_id": filter.UserID})

	if filter.From != nil {
		base = base.Where(squirrel.GtOrEq{"transacted_at": *filter.From})
	}
	if filter.To != nil {
		base = base.Where(squirrel.LtOrEq{"transacted_at": *filter.To})
	}
	if filter.Account != nil {
		base = base.Where(squirrel.Eq{"account": *filter.Account})
	}
	if filter.Category != nil {
		base = base.Where("category LIKE ?", *filter.Category+"%")
	}
	if filter.Type != nil {
		base = base.Where(squirrel.Eq{"type": *filter.Type})
	}
	if filter.Merchant != nil {
		base = base.Where(squirrel.Eq{"merchant": *filter.Merchant})
	}

	// Count query
	countQ := base.RemoveColumns().Column("COUNT(*)")
	countSQL, countArgs, err := countQ.ToSql()
	if err != nil {
		return nil, 0, err
	}
	var total int
	if err = r.db.QueryRow(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	// Data query
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	dataQ := base.OrderBy("transacted_at DESC").Limit(uint64(limit)).Offset(uint64(filter.Offset))
	dataSQL, dataArgs, err := dataQ.ToSql()
	if err != nil {
		return nil, 0, err
	}

	rows, err := r.db.Query(ctx, dataSQL, dataArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var result []*domain.Transaction
	for rows.Next() {
		tx := &domain.Transaction{}
		if err = rows.Scan(
			&tx.ID, &tx.UserID, &tx.Type, &tx.AmountOriginal, &tx.Currency, &tx.AmountEUR,
			&tx.Account, &tx.Category, &tx.Merchant, &tx.Note, &tx.OriginalDescription,
			&tx.TransactedAt, &tx.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		result = append(result, tx)
	}
	if rows.Err() != nil {
		return nil, 0, rows.Err()
	}
	return result, total, nil
}

func (r *repository) GetSpendingByCategory(ctx context.Context, userID int64, from, to time.Time, depth int) ([]domain.SpendingByCategory, error) {
	if depth < 1 {
		depth = 1
	}
	// Build category prefix expression: array_to_string(ARRAY[...split_parts...], '/')
	parts := make([]string, depth)
	for i := range parts {
		parts[i] = fmt.Sprintf("split_part(category, '/', %d)", i+1)
	}
	catExpr := fmt.Sprintf("array_to_string(ARRAY[%s], '/', '')", join(parts, ", "))
	// Trim trailing slashes that appear when there are fewer depth levels than requested
	catExpr = fmt.Sprintf("TRIM(TRAILING '/' FROM %s)", catExpr)

	sql := fmt.Sprintf(`
		SELECT %s AS cat, SUM(amount_eur) AS total_eur, COUNT(*) AS cnt
		FROM transactions
		WHERE user_id = $1
		  AND type = 'expense'
		  AND transacted_at >= $2
		  AND transacted_at <= $3
		GROUP BY cat
		ORDER BY total_eur DESC`, catExpr)

	rows, err := r.db.Query(ctx, sql, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.SpendingByCategory
	for rows.Next() {
		var s domain.SpendingByCategory
		if err = rows.Scan(&s.Category, &s.TotalEUR, &s.Count); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func (r *repository) GetTopMerchants(ctx context.Context, userID int64, from, to time.Time, limit int) ([]domain.MerchantSummary, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := r.db.Query(ctx, `
		SELECT merchant, SUM(amount_eur) AS total_eur, COUNT(*) AS cnt
		FROM transactions
		WHERE user_id = $1
		  AND type = 'expense'
		  AND transacted_at >= $2
		  AND transacted_at <= $3
		GROUP BY merchant
		ORDER BY total_eur DESC
		LIMIT $4`, userID, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.MerchantSummary
	for rows.Next() {
		var m domain.MerchantSummary
		if err = rows.Scan(&m.Merchant, &m.TotalEUR, &m.Count); err != nil {
			return nil, err
		}
		result = append(result, m)
	}
	return result, rows.Err()
}

func (r *repository) GetSpendingForPeriod(ctx context.Context, userID int64, from, to time.Time) ([]domain.SpendingByCategory, error) {
	return r.GetSpendingByCategory(ctx, userID, from, to, 1)
}

// GetCategorySpend sums expense transactions whose category starts with the
// given prefix, within [from, to] — the same query the old Budget/
// BudgetProgress used, now achievement-scoped and powering money_spend achievements (see
// docs/functions/achievements-spec.md).
func (r *repository) GetCategorySpend(ctx context.Context, userID int64, category string, from, to time.Time) (float64, error) {
	var spent float64
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount_eur), 0)
		FROM transactions
		WHERE user_id = $1
		  AND type = 'expense'
		  AND category LIKE $2 || '%'
		  AND transacted_at >= $3
		  AND transacted_at <= $4`, userID, category, from, to,
	).Scan(&spent)
	return spent, err
}

func (r *repository) GetBalance(ctx context.Context, userID int64, from, to time.Time) (domain.BalanceResult, error) {
	var income, expense float64
	err := r.db.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN type = 'income'  THEN amount_eur ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN type = 'expense' THEN amount_eur ELSE 0 END), 0)
		FROM transactions
		WHERE user_id = $1
		  AND type IN ('income', 'expense')
		  AND transacted_at >= $2
		  AND transacted_at <= $3`, userID, from, to,
	).Scan(&income, &expense)
	if err != nil {
		return domain.BalanceResult{}, err
	}
	return domain.BalanceResult{
		From:       from,
		To:         to,
		IncomeEUR:  income,
		ExpenseEUR: expense,
		BalanceEUR: income - expense,
	}, nil
}

func (r *repository) GetMoneySummary(ctx context.Context, userID int64) (domain.MoneySummary, error) {
	var summary domain.MoneySummary
	err := r.db.QueryRow(ctx, `
		SELECT MIN(transacted_at), MAX(created_at)
		FROM transactions
		WHERE user_id = $1`, userID,
	).Scan(&summary.FirstTransactionAt, &summary.LastSyncedAt)
	if err != nil {
		return domain.MoneySummary{}, err
	}
	return summary, nil
}

// GetDailyTransactionSummary groups transactions by calendar day in the
// display timezone (Asia/Nicosia) — the same day boundaries the web
// dashboard's ?date= transaction filter uses — so a calendar day cell and
// its drill-down link always mean the same 24h window.
func (r *repository) GetDailyTransactionSummary(ctx context.Context, userID int64, from, to time.Time) ([]domain.DailySummary, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			(transacted_at AT TIME ZONE 'Asia/Nicosia')::date AS day,
			COUNT(*),
			COALESCE(SUM(CASE WHEN type = 'expense' THEN amount_eur ELSE 0 END), 0)
		FROM transactions
		WHERE user_id = $1
		  AND transacted_at >= $2
		  AND transacted_at <= $3
		GROUP BY day
		ORDER BY day`, userID, from, to,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.DailySummary
	for rows.Next() {
		var s domain.DailySummary
		if err := rows.Scan(&s.Date, &s.Count, &s.SpendEUR); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	return result, nil
}

// join is a local helper because strings.Join is not in scope here.
func join(parts []string, sep string) string {
	result := ""
	for i, p := range parts {
		if i > 0 {
			result += sep
		}
		result += p
	}
	return result
}

func (r *repository) AddConsumptionLog(ctx context.Context, log *domain.ConsumptionLog) error {
	query := `
		INSERT INTO consumption_log (user_id, consumed_at, food_id, food_name, amount_g, meal_type, note, nutrients)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	_, err := r.db.Exec(ctx, query,
		log.UserID,
		log.ConsumedAt,
		log.FoodID,
		log.FoodName,
		log.AmountG,
		log.MealType,
		log.Note,
		log.Nutrients,
	)

	return err
}

func (r *repository) SearchFood(ctx context.Context, filter domain.FoodFilter) ([]*domain.Food, error) {
	// Create PostgreSQL-compatible query builder
	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)

	// Build the base SELECT query
	query := psql.Select(
		"id", "name", "user_id", "description", "barcode", "food_type", "is_archived",
		"serving_size_g", "serving_name", "nutrients", "food_composition",
		"created_at", "updated_at",
	).From("food")

	// Add WHERE conditions based on filter
	if len(filter.IDs) > 0 {
		query = query.Where(squirrel.Eq{"id": filter.IDs})
	}

	if filter.Name != nil && *filter.Name != "" {
		query = query.Where("LOWER(name) LIKE LOWER('%' || ? || '%')", *filter.Name)
	}

	if filter.Barcode != nil && *filter.Barcode != "" {
		query = query.Where(squirrel.Eq{"barcode": *filter.Barcode})
	}

	// Add ORDER BY for consistent results
	query = query.OrderBy("name ASC")

	// Generate SQL and args
	sql, args, err := query.ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build SQL query: %w", err)
	}

	// Execute the query
	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// Scan results
	var foods []*domain.Food
	for rows.Next() {
		food := &domain.Food{}
		err := rows.Scan(
			&food.ID,
			&food.Name,
			&food.UserID,
			&food.Description,
			&food.Barcode,
			&food.FoodType,
			&food.IsArchived,
			&food.ServingSizeG,
			&food.ServingName,
			&food.Nutrients,
			&food.FoodComposition,
			&food.CreatedAt,
			&food.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		foods = append(foods, food)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return foods, nil
}

func (r *repository) GetConsumptionLog(ctx context.Context, userID int64, consumedAt time.Time) (*domain.ConsumptionLog, error) {
	query := `
		SELECT user_id, consumed_at, food_id, food_name, amount_g, meal_type, note, nutrients
		FROM consumption_log
		WHERE user_id = $1 AND consumed_at = $2`

	log := &domain.ConsumptionLog{}
	err := r.db.QueryRow(ctx, query, userID, consumedAt).Scan(
		&log.UserID,
		&log.ConsumedAt,
		&log.FoodID,
		&log.FoodName,
		&log.AmountG,
		&log.MealType,
		&log.Note,
		&log.Nutrients,
	)

	if err != nil {
		return nil, err
	}

	return log, nil
}

func (r *repository) GetConsumptionLogsByUser(ctx context.Context, userID int64) ([]*domain.ConsumptionLog, error) {
	query := `
		SELECT user_id, consumed_at, food_id, food_name, amount_g, meal_type, note, nutrients
		FROM consumption_log
		WHERE user_id = $1
		ORDER BY consumed_at DESC`

	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []*domain.ConsumptionLog
	for rows.Next() {
		log := &domain.ConsumptionLog{}
		err := rows.Scan(
			&log.UserID,
			&log.ConsumedAt,
			&log.FoodID,
			&log.FoodName,
			&log.AmountG,
			&log.MealType,
			&log.Note,
			&log.Nutrients,
		)
		if err != nil {
			return nil, err
		}
		logs = append(logs, log)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return logs, nil
}

func (r *repository) GetLastConsumptionTime(ctx context.Context, userID int64) (*time.Time, error) {
	query := `
		SELECT consumed_at
		FROM consumption_log
		WHERE user_id = $1
		ORDER BY consumed_at DESC
		LIMIT 1`

	var lastTime time.Time
	err := r.db.QueryRow(ctx, query, userID).Scan(&lastTime)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, err
	}

	return &lastTime, nil
}

func (r *repository) GetNutritionStats(ctx context.Context, filter domain.NutritionStatsFilter) ([]domain.NutritionStats, error) {
	// Build query using squirrel
	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)

	// Base SELECT with aggregations
	selectBuilder := psql.Select(
		"COALESCE(SUM((nutrients->>'calories')::numeric), 0) as total_calories",
		"COALESCE(SUM((nutrients->>'protein_g')::numeric), 0) as total_protein",
		"COALESCE(SUM((nutrients->>'total_fat_g')::numeric), 0) as total_fat",
		"COALESCE(SUM((nutrients->>'carbohydrates_g')::numeric), 0) as total_carbs",
		"COALESCE(SUM(amount_g), 0) as total_weight",
	).From("consumption_log").
		Where(squirrel.Eq{"user_id": filter.UserID}).
		Where(squirrel.GtOrEq{"consumed_at": filter.From}).
		Where(squirrel.LtOrEq{"consumed_at": filter.To})

	// Add aggregation-specific columns
	switch filter.Aggregation {
	case domain.AggregationTypeTotal:
		// For total: return filter time range as period_start
		selectBuilder = selectBuilder.
			Column(squirrel.Expr("min(consumed_at) as period_start")).
			Column(squirrel.Expr("max(consumed_at) as period_end"))

	case domain.AggregationTypeByDay:
		// For by_day: return start of each day as period_start, then group and sort
		selectBuilder = selectBuilder.
			Column(squirrel.Expr("date_trunc('day', consumed_at) as period_start")).
			Column(squirrel.Expr("(date_trunc('day', consumed_at) + (INTERVAL '1 day' - INTERVAL '1 second')) as period_end")).
			GroupBy("period_start", "period_end").
			OrderBy("period_start ASC")

	default:
		return nil, fmt.Errorf("unknown aggregation type: %s", filter.Aggregation)
	}

	// Generate SQL
	query, args, err := selectBuilder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build SQL query: %w", err)
	}

	// Execute query
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to execute SQL query: %w", err)
	}
	defer rows.Close()

	// Parse results
	var results []domain.NutritionStats
	for rows.Next() {
		var stats domain.NutritionStats

		err := rows.Scan(
			&stats.TotalCalories,
			&stats.TotalProtein,
			&stats.TotalFat,
			&stats.TotalCarbs,
			&stats.TotalWeight,
			&stats.PeriodStart,
			&stats.PeriodEnd,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		// Skip empty results (all zeros)
		if stats.TotalCalories == 0 && stats.TotalProtein == 0 && stats.TotalFat == 0 &&
			stats.TotalCarbs == 0 && stats.TotalWeight == 0 {
			continue
		}

		results = append(results, stats)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return results, nil
}

func (r *repository) GetTopProducts(ctx context.Context, userID int64, from time.Time, to time.Time, limit int) ([]domain.FoodStats, error) {
	query := `
		SELECT cl.food_id,
		       f.name as food_name,
		       COALESCE(f.serving_name, '') as serving_name,
		       COUNT(*) as log_count
		FROM consumption_log cl
		JOIN food f ON cl.food_id = f.id
		WHERE cl.user_id = $1
		  AND cl.consumed_at >= $2
		  AND cl.consumed_at <= $3
		  AND cl.food_id IS NOT NULL
		GROUP BY cl.food_id, f.name, f.serving_name
		ORDER BY log_count DESC, cl.food_id ASC
		LIMIT $4`

	rows, err := r.db.Query(ctx, query, userID, from, to, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to execute query: %w", err)
	}
	defer rows.Close()

	var results []domain.FoodStats
	for rows.Next() {
		var stats domain.FoodStats
		err := rows.Scan(
			&stats.FoodID,
			&stats.FoodName,
			&stats.ServingName,
			&stats.LogCount,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}
		results = append(results, stats)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return results, nil
}

func (r *repository) CreateExercise(ctx context.Context, exercise *domain.Exercise) (int64, error) {
	query := `
		INSERT INTO exercises (user_id, name, equipment_type, description, created_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id`

	now := time.Now()
	exercise.CreatedAt = now

	var id int64
	err := r.db.QueryRow(ctx, query,
		exercise.UserID,
		exercise.Name,
		exercise.EquipmentType,
		exercise.Description,
		exercise.CreatedAt,
	).Scan(&id)

	return id, err
}

func (r *repository) ListWithLastUsed(ctx context.Context, userID int64) ([]domain.Exercise, error) {
	query := `
		SELECT e.id, e.user_id, e.name, e.equipment_type, COALESCE(e.description, ''), e.created_at,
		       MAX(s.created_at) as last_used_at
		FROM exercises e
		LEFT JOIN sets s ON e.id = s.exercise_id
		WHERE e.user_id = $1
		GROUP BY e.id, e.user_id, e.name, e.equipment_type, e.description, e.created_at
		ORDER BY e.created_at DESC`

	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query exercises: %w", err)
	}
	defer rows.Close()

	var exercises []domain.Exercise
	for rows.Next() {
		var ex domain.Exercise
		err := rows.Scan(
			&ex.ID,
			&ex.UserID,
			&ex.Name,
			&ex.EquipmentType,
			&ex.Description,
			&ex.CreatedAt,
			&ex.LastUsedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan exercise: %w", err)
		}
		exercises = append(exercises, ex)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return exercises, nil
}

func (r *repository) ListExercises(ctx context.Context, userID int64, limit int64) ([]domain.Exercise, error) {
	query := `
		SELECT e.id, e.user_id, e.name, e.equipment_type, COALESCE(e.description, ''), e.created_at,
		       MAX(s.created_at) as last_used_at
		FROM exercises e
		LEFT JOIN sets s ON e.id = s.exercise_id AND s.user_id = $1
		WHERE e.user_id = $1 AND NOT e.archived
		GROUP BY e.id, e.user_id, e.name, e.equipment_type, e.description, e.created_at
		ORDER BY last_used_at DESC NULLS LAST, e.name ASC
		LIMIT $2`

	rows, err := r.db.Query(ctx, query, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query exercises: %w", err)
	}
	defer rows.Close()

	var exercises []domain.Exercise
	for rows.Next() {
		var ex domain.Exercise
		err := rows.Scan(
			&ex.ID,
			&ex.UserID,
			&ex.Name,
			&ex.EquipmentType,
			&ex.Description,
			&ex.CreatedAt,
			&ex.LastUsedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan exercise: %w", err)
		}
		exercises = append(exercises, ex)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return exercises, nil
}

func (r *repository) GetExercise(ctx context.Context, exerciseID int64, userID int64) (*domain.Exercise, error) {
	query := `
		SELECT e.id, e.user_id, e.name, e.equipment_type, COALESCE(e.description, ''), e.archived, e.created_at,
		       MAX(s.created_at) as last_used_at
		FROM exercises e
		LEFT JOIN sets s ON e.id = s.exercise_id AND s.user_id = $2
		WHERE e.id = $1 AND e.user_id = $2
		GROUP BY e.id, e.user_id, e.name, e.equipment_type, e.description, e.archived, e.created_at`

	var ex domain.Exercise
	err := r.db.QueryRow(ctx, query, exerciseID, userID).Scan(
		&ex.ID, &ex.UserID, &ex.Name, &ex.EquipmentType, &ex.Description, &ex.Archived, &ex.CreatedAt, &ex.LastUsedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get exercise: %w", err)
	}
	return &ex, nil
}

func (r *repository) UpdateExercise(ctx context.Context, exercise *domain.Exercise) error {
	query := `UPDATE exercises SET name = $1, equipment_type = $2, description = $3, archived = $4 WHERE id = $5 AND user_id = $6`
	tag, err := r.db.Exec(ctx, query, exercise.Name, exercise.EquipmentType, exercise.Description, exercise.Archived, exercise.ID, exercise.UserID)
	if err != nil {
		return fmt.Errorf("failed to update exercise: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("exercise not found")
	}
	return nil
}

func (r *repository) MoveSetsBetweenExercises(ctx context.Context, sourceID, targetID, userID int64) (int64, error) {
	tag, err := r.db.Exec(ctx,
		`UPDATE sets SET exercise_id = $2 WHERE exercise_id = $1 AND user_id = $3`,
		sourceID, targetID, userID,
	)
	if err != nil {
		return 0, fmt.Errorf("failed to move sets: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *repository) DeleteExercise(ctx context.Context, exerciseID int64, userID int64) error {
	tag, err := r.db.Exec(ctx,
		`DELETE FROM exercises WHERE id = $1 AND user_id = $2`,
		exerciseID, userID,
	)
	if err != nil {
		return fmt.Errorf("failed to delete exercise: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("exercise not found")
	}
	return nil
}

func (r *repository) SearchExercises(ctx context.Context, userID int64, query string) ([]domain.Exercise, error) {
	sql := `
		SELECT e.id, e.user_id, e.name, e.equipment_type, COALESCE(e.description, ''), e.archived, e.created_at,
		       MAX(s.created_at) as last_used_at
		FROM exercises e
		LEFT JOIN sets s ON e.id = s.exercise_id AND s.user_id = $1
		WHERE e.user_id = $1 AND e.name ILIKE $2
		GROUP BY e.id, e.user_id, e.name, e.equipment_type, e.description, e.archived, e.created_at
		ORDER BY last_used_at DESC NULLS LAST, e.name ASC`

	rows, err := r.db.Query(ctx, sql, userID, "%"+query+"%")
	if err != nil {
		return nil, fmt.Errorf("failed to search exercises: %w", err)
	}
	defer rows.Close()

	var exercises []domain.Exercise
	for rows.Next() {
		var ex domain.Exercise
		if err := rows.Scan(&ex.ID, &ex.UserID, &ex.Name, &ex.EquipmentType, &ex.Description, &ex.Archived, &ex.CreatedAt, &ex.LastUsedAt); err != nil {
			return nil, fmt.Errorf("failed to scan exercise: %w", err)
		}
		exercises = append(exercises, ex)
	}

	return exercises, rows.Err()
}

func (r *repository) CreateWorkout(ctx context.Context, workout *domain.Workout) (int64, error) {
	query := `
		INSERT INTO workouts (user_id, started_at, completed_at)
		VALUES ($1, $2, $3)
		RETURNING id`

	var id int64
	err := r.db.QueryRow(ctx, query,
		workout.UserID,
		workout.StartedAt,
		workout.CompletedAt,
	).Scan(&id)

	return id, err
}

func (r *repository) CloseWorkout(ctx context.Context, workoutID int64, completedAt time.Time) error {
	query := `
		UPDATE workouts
		SET completed_at = $1
		WHERE id = $2`

	_, err := r.db.Exec(ctx, query, completedAt, workoutID)
	return err
}

func (r *repository) ListWorkouts(ctx context.Context, userID int64) ([]domain.Workout, error) {
	query := `
		SELECT id, user_id, started_at, completed_at
		FROM workouts
		WHERE user_id = $1
		ORDER BY started_at DESC`

	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query workouts: %w", err)
	}
	defer rows.Close()

	var workouts []domain.Workout
	for rows.Next() {
		var w domain.Workout
		err := rows.Scan(
			&w.ID,
			&w.UserID,
			&w.StartedAt,
			&w.CompletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan workout: %w", err)
		}
		workouts = append(workouts, w)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return workouts, nil
}

func (r *repository) GetWorkoutByDate(ctx context.Context, userID int64, date time.Time) (*domain.Workout, error) {
	query := `
		SELECT id, user_id, started_at, completed_at
		FROM workouts
		WHERE user_id = $1
		  AND started_at >= $2
		  AND started_at < $3
		LIMIT 1`

	dayStart := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, date.Location())
	dayEnd := dayStart.AddDate(0, 0, 1)

	var w domain.Workout
	err := r.db.QueryRow(ctx, query, userID, dayStart, dayEnd).Scan(
		&w.ID, &w.UserID, &w.StartedAt, &w.CompletedAt,
	)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, err
	}

	return &w, nil
}

func (r *repository) CreateSet(ctx context.Context, set *domain.Set) (int64, error) {
	query := `
		INSERT INTO sets (user_id, workout_id, exercise_id, reps, duration_seconds, weight_kg, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id`

	var id int64
	err := r.db.QueryRow(ctx, query,
		set.UserID,
		set.WorkoutID,
		set.ExerciseID,
		util.NullIfZero(set.Reps),
		util.NullIfZero(set.DurationSeconds),
		util.NullIfZero(set.WeightKg),
		set.CreatedAt,
	).Scan(&id)

	return id, err
}

func (r *repository) GetLastSet(ctx context.Context, userID int64) (*domain.WorkoutSet, error) {
	query := `
		SELECT
			w.id, w.user_id, w.started_at, w.completed_at,
			s.id, s.user_id, s.workout_id, s.exercise_id,
			COALESCE(s.reps, 0), COALESCE(s.duration_seconds, 0), COALESCE(s.weight_kg, 0),
			s.created_at
		FROM sets s
		JOIN workouts w ON s.workout_id = w.id
		WHERE s.user_id = $1
		ORDER BY s.created_at DESC
		LIMIT 1`

	var ws domain.WorkoutSet
	err := r.db.QueryRow(ctx, query, userID).Scan(
		&ws.Workout.ID,
		&ws.Workout.UserID,
		&ws.Workout.StartedAt,
		&ws.Workout.CompletedAt,
		&ws.Set.ID,
		&ws.Set.UserID,
		&ws.Set.WorkoutID,
		&ws.Set.ExerciseID,
		&ws.Set.Reps,
		&ws.Set.DurationSeconds,
		&ws.Set.WeightKg,
		&ws.Set.CreatedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, err
	}

	return &ws, nil
}

func (r *repository) GetSetByID(ctx context.Context, setID int64, userID int64) (*domain.SetWithExercise, error) {
	query := `
		SELECT s.id, s.user_id, s.workout_id, s.exercise_id,
		       COALESCE(s.reps, 0), COALESCE(s.duration_seconds, 0), COALESCE(s.weight_kg, 0),
		       s.created_at, e.name
		FROM sets s
		JOIN exercises e ON s.exercise_id = e.id
		WHERE s.id = $1 AND s.user_id = $2`

	var s domain.SetWithExercise
	err := r.db.QueryRow(ctx, query, setID, userID).Scan(
		&s.ID,
		&s.UserID,
		&s.WorkoutID,
		&s.ExerciseID,
		&s.Reps,
		&s.DurationSeconds,
		&s.WeightKg,
		&s.CreatedAt,
		&s.ExerciseName,
	)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, fmt.Errorf("set not found")
		}
		return nil, err
	}

	return &s, nil
}

func (r *repository) DeleteSet(ctx context.Context, setID int64, userID int64) error {
	result, err := r.db.Exec(ctx, `DELETE FROM sets WHERE id = $1 AND user_id = $2`, setID, userID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("set not found")
	}
	return nil
}

func (r *repository) ListSets(ctx context.Context, userID int64, from time.Time, to time.Time) ([]domain.Set, error) {
	query := `
		SELECT id, user_id, workout_id, exercise_id,
		       COALESCE(reps, 0), COALESCE(duration_seconds, 0), COALESCE(weight_kg, 0),
		       created_at
		FROM sets
		WHERE user_id = $1
		  AND created_at >= $2
		  AND created_at <= $3
		ORDER BY created_at DESC`

	rows, err := r.db.Query(ctx, query, userID, from, to)
	if err != nil {
		return nil, fmt.Errorf("failed to query sets: %w", err)
	}
	defer rows.Close()

	var sets []domain.Set
	for rows.Next() {
		var s domain.Set
		err := rows.Scan(
			&s.ID,
			&s.UserID,
			&s.WorkoutID,
			&s.ExerciseID,
			&s.Reps,
			&s.DurationSeconds,
			&s.WeightKg,
			&s.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan set: %w", err)
		}
		sets = append(sets, s)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return sets, nil
}

func (r *repository) GetExercisesByIDs(ctx context.Context, userID int64, exerciseIDs []int64) ([]domain.Exercise, error) {
	if len(exerciseIDs) == 0 {
		return []domain.Exercise{}, nil
	}

	// Build query using squirrel for proper IN clause
	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)
	selectBuilder := psql.Select(
		"id", "user_id", "name", "equipment_type", "COALESCE(description, '')", "created_at",
	).From("exercises").
		Where(squirrel.Eq{"user_id": userID}).
		Where(squirrel.Eq{"id": exerciseIDs})

	query, args, err := selectBuilder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build query: %w", err)
	}

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query exercises: %w", err)
	}
	defer rows.Close()

	var exercises []domain.Exercise
	for rows.Next() {
		var ex domain.Exercise
		err := rows.Scan(
			&ex.ID,
			&ex.UserID,
			&ex.Name,
			&ex.EquipmentType,
			&ex.Description,
			&ex.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan exercise: %w", err)
		}
		exercises = append(exercises, ex)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return exercises, nil
}

func (r *repository) GetWorkoutsByIDs(ctx context.Context, userID int64, workoutIDs []int64) ([]domain.Workout, error) {
	if len(workoutIDs) == 0 {
		return []domain.Workout{}, nil
	}

	// Build query using squirrel for proper IN clause
	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)
	selectBuilder := psql.Select(
		"id", "user_id", "started_at", "completed_at",
	).From("workouts").
		Where(squirrel.Eq{"user_id": userID}).
		Where(squirrel.Eq{"id": workoutIDs})

	query, args, err := selectBuilder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build query: %w", err)
	}

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query workouts: %w", err)
	}
	defer rows.Close()

	var workouts []domain.Workout
	for rows.Next() {
		var w domain.Workout
		err := rows.Scan(
			&w.ID,
			&w.UserID,
			&w.StartedAt,
			&w.CompletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan workout: %w", err)
		}
		workouts = append(workouts, w)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return workouts, nil
}

func (r *repository) GetExerciseHistory(ctx context.Context, userID int64, exerciseID int64, limit int, offset int) ([]domain.Workout, error) {
	query := `
		SELECT DISTINCT w.id, w.user_id, w.started_at, w.completed_at
		FROM workouts w
		JOIN sets s ON s.workout_id = w.id
		WHERE s.user_id = $1 AND s.exercise_id = $2
		ORDER BY w.started_at DESC
		LIMIT $3 OFFSET $4`

	rows, err := r.db.Query(ctx, query, userID, exerciseID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to query exercise history: %w", err)
	}
	defer rows.Close()

	var workouts []domain.Workout
	for rows.Next() {
		var w domain.Workout
		if err := rows.Scan(&w.ID, &w.UserID, &w.StartedAt, &w.CompletedAt); err != nil {
			return nil, fmt.Errorf("failed to scan workout: %w", err)
		}
		workouts = append(workouts, w)
	}

	return workouts, rows.Err()
}

func (r *repository) GetPersonalRecords(ctx context.Context, userID int64, exerciseID int64) (*domain.PersonalRecords, error) {
	records := &domain.PersonalRecords{}

	scanSetRecord := func(query string) (*domain.SetRecord, error) {
		rec := &domain.SetRecord{}
		err := r.db.QueryRow(ctx, query, exerciseID, userID).Scan(&rec.WeightKg, &rec.Reps, &rec.CreatedAt)
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return rec, err
	}

	var err error
	records.MaxWeight, err = scanSetRecord(
		`SELECT weight_kg, reps, created_at FROM sets
		 WHERE exercise_id=$1 AND user_id=$2 AND reps>0 AND weight_kg>0
		 ORDER BY weight_kg DESC, reps DESC LIMIT 1`)
	if err != nil {
		return nil, fmt.Errorf("failed to query max_weight: %w", err)
	}

	records.MaxReps, err = scanSetRecord(
		`SELECT COALESCE(weight_kg, 0), reps, created_at FROM sets
		 WHERE exercise_id=$1 AND user_id=$2 AND reps>0
		 ORDER BY reps DESC, weight_kg DESC LIMIT 1`)
	if err != nil {
		return nil, fmt.Errorf("failed to query max_reps: %w", err)
	}

	vr := &domain.VolumeRecord{}
	err = r.db.QueryRow(ctx,
		`SELECT SUM(s.weight_kg*s.reps) AS vol, w.started_at
		 FROM sets s JOIN workouts w ON s.workout_id=w.id
		 WHERE s.exercise_id=$1 AND s.user_id=$2 AND s.reps>0 AND s.weight_kg>0
		 GROUP BY s.workout_id, w.started_at
		 ORDER BY vol DESC LIMIT 1`,
		exerciseID, userID,
	).Scan(&vr.Volume, &vr.StartedAt)
	if err != nil && err != pgx.ErrNoRows {
		return nil, fmt.Errorf("failed to query max_volume: %w", err)
	}
	if err == nil {
		records.MaxVolume = vr
	}

	return records, nil
}

// ListPersonalRecords returns every exercise the user has ever logged a set
// for, paired with its total set count and personal records, sorted by set
// count descending (most-performed first). Used by the workouts web
// dashboard's list view.
func (r *repository) ListPersonalRecords(ctx context.Context, userID int64) ([]domain.ExercisePersonalRecords, error) {
	query := `
		SELECT e.id, e.user_id, e.name, e.equipment_type, COALESCE(e.description, ''), e.created_at, COUNT(s.id) AS set_count
		FROM exercises e
		JOIN sets s ON s.exercise_id = e.id AND s.user_id = e.user_id
		WHERE e.user_id = $1
		GROUP BY e.id, e.user_id, e.name, e.equipment_type, e.description, e.created_at
		ORDER BY set_count DESC, e.name ASC`

	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query exercise usage: %w", err)
	}
	defer rows.Close()

	var results []domain.ExercisePersonalRecords
	for rows.Next() {
		var ex domain.Exercise
		var setCount int64
		if err := rows.Scan(&ex.ID, &ex.UserID, &ex.Name, &ex.EquipmentType, &ex.Description, &ex.CreatedAt, &setCount); err != nil {
			return nil, fmt.Errorf("failed to scan exercise usage: %w", err)
		}
		results = append(results, domain.ExercisePersonalRecords{Exercise: ex, SetCount: setCount})
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}

	for i := range results {
		records, err := r.GetPersonalRecords(ctx, userID, results[i].Exercise.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to get personal records for exercise %d: %w", results[i].Exercise.ID, err)
		}
		results[i].Records = *records
	}

	return results, nil
}

// ListExercisesByUsage returns every exercise of the user, archived ones
// included, sorted by how many sets were logged for it (most-logged first),
// never-used exercises last. Used by the workouts web workout screen: the
// selector skips archived exercises, the set table still names them.
func (r *repository) ListExercisesByUsage(ctx context.Context, userID int64) ([]domain.Exercise, error) {
	query := `
		SELECT e.id, e.user_id, e.name, e.equipment_type, COALESCE(e.description, ''), e.archived, e.created_at
		FROM exercises e
		LEFT JOIN sets s ON s.exercise_id = e.id AND s.user_id = e.user_id
		WHERE e.user_id = $1
		GROUP BY e.id, e.user_id, e.name, e.equipment_type, e.description, e.archived, e.created_at
		ORDER BY COUNT(s.id) DESC, e.name ASC`

	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query exercises by usage: %w", err)
	}
	defer rows.Close()

	var exercises []domain.Exercise
	for rows.Next() {
		var ex domain.Exercise
		if err := rows.Scan(&ex.ID, &ex.UserID, &ex.Name, &ex.EquipmentType, &ex.Description, &ex.Archived, &ex.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan exercise: %w", err)
		}
		exercises = append(exercises, ex)
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return exercises, nil
}

// ListExerciseSets returns the sets of one exercise from the user's
// workoutLimit newest workouts containing it, oldest set first.
// Used by the workouts web exercise drill-down (chart + set history table).
func (r *repository) ListExerciseSets(ctx context.Context, userID int64, exerciseID int64, workoutLimit int) ([]domain.Set, error) {
	query := `
		SELECT s.id, s.user_id, s.workout_id, s.exercise_id,
		       COALESCE(s.reps, 0), COALESCE(s.duration_seconds, 0), COALESCE(s.weight_kg, 0),
		       s.created_at
		FROM sets s
		WHERE s.user_id = $1
		  AND s.exercise_id = $2
		  AND s.workout_id IN (
			SELECT w.id
			FROM workouts w
			WHERE EXISTS (
				SELECT 1 FROM sets ws
				WHERE ws.workout_id = w.id AND ws.user_id = $1 AND ws.exercise_id = $2
			)
			ORDER BY w.started_at DESC
			LIMIT $3
		  )
		ORDER BY s.created_at ASC, s.id ASC`

	rows, err := r.db.Query(ctx, query, userID, exerciseID, workoutLimit)
	if err != nil {
		return nil, fmt.Errorf("failed to query exercise sets: %w", err)
	}
	defer rows.Close()

	var sets []domain.Set
	for rows.Next() {
		var s domain.Set
		if err := rows.Scan(&s.ID, &s.UserID, &s.WorkoutID, &s.ExerciseID, &s.Reps, &s.DurationSeconds, &s.WeightKg, &s.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan set: %w", err)
		}
		sets = append(sets, s)
	}

	return sets, rows.Err()
}

func (r *repository) ListSetsByExerciseAndWorkouts(ctx context.Context, userID int64, exerciseID int64, workoutIDs []int64) ([]domain.Set, error) {
	if len(workoutIDs) == 0 {
		return []domain.Set{}, nil
	}

	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)
	q, args, err := psql.Select(
		"id", "user_id", "workout_id", "exercise_id",
		"COALESCE(reps, 0)", "COALESCE(duration_seconds, 0)", "COALESCE(weight_kg, 0)", "created_at",
	).From("sets").
		Where(squirrel.Eq{"user_id": userID, "exercise_id": exerciseID, "workout_id": workoutIDs}).
		OrderBy("created_at ASC").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build query: %w", err)
	}

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query sets: %w", err)
	}
	defer rows.Close()

	var sets []domain.Set
	for rows.Next() {
		var s domain.Set
		if err := rows.Scan(&s.ID, &s.UserID, &s.WorkoutID, &s.ExerciseID, &s.Reps, &s.DurationSeconds, &s.WeightKg, &s.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan set: %w", err)
		}
		sets = append(sets, s)
	}

	return sets, rows.Err()
}

func (r *repository) ListLifeParts(ctx context.Context, userID int64) ([]domain.LifePart, error) {
	query := `
		SELECT id, user_id, name, description, created_at
		FROM life_parts
		WHERE user_id = $1
		ORDER BY name`

	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query life parts: %w", err)
	}
	defer rows.Close()

	var lifeParts []domain.LifePart
	for rows.Next() {
		var lp domain.LifePart
		if err := rows.Scan(&lp.ID, &lp.UserID, &lp.Name, &lp.Description, &lp.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan life part: %w", err)
		}
		lifeParts = append(lifeParts, lp)
	}

	return lifeParts, rows.Err()
}

func (r *repository) CreateActivity(ctx context.Context, activity *domain.Activity) (int64, error) {
	query := `
		INSERT INTO activities (user_id, life_part_ids, name, description, progress_type, status, deferred_until, frequency_days, started_at, ended_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id`

	now := time.Now()
	activity.CreatedAt = now
	if activity.Status == "" {
		activity.Status = domain.ActivityStatusActive
	}

	var id int64
	err := r.db.QueryRow(ctx, query,
		activity.UserID,
		activity.LifePartIDs,
		activity.Name,
		activity.Description,
		activity.ProgressType,
		activity.Status,
		activity.DeferredUntil,
		activity.FrequencyDays,
		activity.StartedAt,
		activity.EndedAt,
		activity.CreatedAt,
	).Scan(&id)

	return id, err
}

// applyActivityFilter adds the WHERE clauses shared by ListActivities and
// CountActivities, so the two can never drift out of sync on what counts as
// a match.
func applyActivityFilter(query squirrel.SelectBuilder, filter domain.ActivityFilter) squirrel.SelectBuilder {
	query = query.Where(squirrel.Eq{"user_id": filter.UserID})

	if filter.FutureOnly {
		// Не начавшиеся активности: started_at ещё не наступил.
		query = query.Where("started_at > NOW()")
	} else {
		query = query.Where("started_at <= NOW()")
	}

	if len(filter.Statuses) > 0 {
		query = query.Where(squirrel.Eq{"status": filter.Statuses})
	}

	if len(filter.LifePartIDs) > 0 {
		query = query.Where("life_part_ids && ?", filter.LifePartIDs)
	}

	if filter.ProgressType != "" {
		query = query.Where(squirrel.Eq{"progress_type": filter.ProgressType})
	}

	return query
}

// activityIsOngoing reports whether filter.Statuses is exactly the "still
// going" statuses (active/paused) — used by ListActivities to pick the
// check-in-urgency ordering instead of ended_at DESC.
func activityIsOngoing(statuses []domain.ActivityStatus) bool {
	for _, s := range statuses {
		if s == domain.ActivityStatusActive || s == domain.ActivityStatusPaused {
			return true
		}
	}
	return false
}

func (r *repository) ListActivities(ctx context.Context, filter domain.ActivityFilter) ([]domain.Activity, error) {
	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)

	query := applyActivityFilter(psql.Select(
		"id", "user_id", "life_part_ids", "name", "description",
		"progress_type", "status", "deferred_until", "frequency_days", "started_at", "ended_at", "created_at", "last_point_at",
	).From("activities"), filter)

	switch {
	case filter.FutureOnly:
		query = query.OrderBy("started_at ASC")
	case activityIsOngoing(filter.Statuses):
		query = query.OrderBy("COALESCE((last_point_at::date + frequency_days) - CURRENT_DATE, 999999) ASC")
	default:
		// Finished/dropped activities: most recently ended first.
		query = query.OrderBy("ended_at DESC")
	}

	if filter.Limit > 0 {
		query = query.Limit(uint64(filter.Limit))
	}
	if filter.Offset > 0 {
		query = query.Offset(uint64(filter.Offset))
	}

	sql, args, err := query.ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build query: %w", err)
	}

	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query activities: %w", err)
	}
	defer rows.Close()

	var activities []domain.Activity
	for rows.Next() {
		var a domain.Activity
		err := rows.Scan(
			&a.ID,
			&a.UserID,
			&a.LifePartIDs,
			&a.Name,
			&a.Description,
			&a.ProgressType,
			&a.Status,
			&a.DeferredUntil,
			&a.FrequencyDays,
			&a.StartedAt,
			&a.EndedAt,
			&a.CreatedAt,
			&a.LastPointAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan activity: %w", err)
		}
		activities = append(activities, a)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return activities, nil
}

func (r *repository) CountActivities(ctx context.Context, filter domain.ActivityFilter) (int, error) {
	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)

	query := applyActivityFilter(psql.Select("COUNT(*)").From("activities"), filter)

	sql, args, err := query.ToSql()
	if err != nil {
		return 0, fmt.Errorf("failed to build query: %w", err)
	}

	var count int
	if err := r.db.QueryRow(ctx, sql, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("failed to count activities: %w", err)
	}

	return count, nil
}

func (r *repository) GetActivity(ctx context.Context, activityID int64, userID int64) (*domain.Activity, error) {
	query := `
		SELECT id, user_id, life_part_ids, name, description,
		       progress_type, status, deferred_until, frequency_days, started_at, ended_at, created_at
		FROM activities
		WHERE id = $1 AND user_id = $2`

	var a domain.Activity
	err := r.db.QueryRow(ctx, query, activityID, userID).Scan(
		&a.ID,
		&a.UserID,
		&a.LifePartIDs,
		&a.Name,
		&a.Description,
		&a.ProgressType,
		&a.Status,
		&a.DeferredUntil,
		&a.FrequencyDays,
		&a.StartedAt,
		&a.EndedAt,
		&a.CreatedAt,
	)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, err
	}

	return &a, nil
}

func (r *repository) UpdateActivity(ctx context.Context, activity *domain.Activity) error {
	query := `
		UPDATE activities
		SET name = $1, description = $2, frequency_days = $3, life_part_ids = $4, progress_type = $5,
		    status = $6, deferred_until = $7, started_at = $8, ended_at = $9
		WHERE id = $10 AND user_id = $11`

	result, err := r.db.Exec(ctx, query,
		activity.Name,
		activity.Description,
		activity.FrequencyDays,
		activity.LifePartIDs,
		activity.ProgressType,
		activity.Status,
		activity.DeferredUntil,
		activity.StartedAt,
		activity.EndedAt,
		activity.ID,
		activity.UserID,
	)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("activity not found")
	}

	return nil
}

// DeleteActivity hard-deletes an activity; its activity_progress rows
// cascade via fk_progress_activity, but an achievement still referencing it
// (achievements.activity_id has no ON DELETE clause) blocks the delete with a
// foreign-key violation, surfaced here as a clear error.
func (r *repository) DeleteActivity(ctx context.Context, activityID int64, userID int64) error {
	result, err := r.db.Exec(ctx, `DELETE FROM activities WHERE id = $1 AND user_id = $2`, activityID, userID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgForeignKeyViolation {
			return fmt.Errorf("cannot delete activity: an achievement still references it — delete or repoint the achievement first")
		}
		return err
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("activity not found")
	}

	return nil
}

func (r *repository) CreateProgress(ctx context.Context, progress *domain.ActivityPoint) (int64, error) {
	query := `
		INSERT INTO activity_progress (activity_id, user_id, value, hours_left, note, progress_at, executed_step_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`

	// created_at is a TIMESTAMP without zone: store UTC, so a server outside
	// UTC doesn't shift it (the plan lays done blocks out from it).
	progress.CreatedAt = time.Now().UTC()

	var id int64
	err := r.db.QueryRow(ctx, query,
		progress.ActivityID,
		progress.UserID,
		progress.Value,
		progress.HoursLeft,
		progress.Note,
		progress.ProgressAt,
		progress.ExecutedStepID,
		progress.CreatedAt,
	).Scan(&id)

	if err != nil {
		return 0, err
	}

	// Update activity's last_point_at
	updateQuery := `UPDATE activities SET last_point_at = $1 WHERE id = $2`
	_, err = r.db.Exec(ctx, updateQuery, progress.ProgressAt, progress.ActivityID)
	if err != nil {
		return id, fmt.Errorf("failed to update last_point_at: %w", err)
	}

	return id, nil
}

func (r *repository) GetProgress(ctx context.Context, progressID int64, userID int64) (*domain.ActivityPoint, error) {
	query := `
		SELECT id, activity_id, user_id, value, hours_left, note, progress_at, executed_step_id, created_at
		FROM activity_progress
		WHERE id = $1 AND user_id = $2`

	var p domain.ActivityPoint
	err := r.db.QueryRow(ctx, query, progressID, userID).Scan(
		&p.ID,
		&p.ActivityID,
		&p.UserID,
		&p.Value,
		&p.HoursLeft,
		&p.Note,
		&p.ProgressAt,
		&p.ExecutedStepID,
		&p.CreatedAt,
	)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, err
	}

	return &p, nil
}

func (r *repository) UpdateProgress(ctx context.Context, progress *domain.ActivityPoint) error {
	query := `
		UPDATE activity_progress
		SET value = $1, hours_left = $2, note = $3, progress_at = $4
		WHERE id = $5 AND user_id = $6`

	result, err := r.db.Exec(ctx, query,
		progress.Value,
		progress.HoursLeft,
		progress.Note,
		progress.ProgressAt,
		progress.ID,
		progress.UserID,
	)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("progress point not found")
	}

	return r.refreshLastPointAt(ctx, progress.ActivityID)
}

func (r *repository) DeleteProgress(ctx context.Context, progressID int64, userID int64) error {
	query := `DELETE FROM activity_progress WHERE id = $1 AND user_id = $2 RETURNING activity_id`

	var activityID int64
	err := r.db.QueryRow(ctx, query, progressID, userID).Scan(&activityID)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return fmt.Errorf("progress point not found")
		}
		return err
	}

	return r.refreshLastPointAt(ctx, activityID)
}

// refreshLastPointAt recomputes activities.last_point_at after a progress
// point is edited or deleted — CreateProgress's naive "set to this point's
// progress_at" only holds for appending; editing or removing a point out of
// order needs the actual max over what's left.
func (r *repository) refreshLastPointAt(ctx context.Context, activityID int64) error {
	query := `UPDATE activities SET last_point_at = (SELECT MAX(progress_at) FROM activity_progress WHERE activity_id = $1) WHERE id = $1`

	if _, err := r.db.Exec(ctx, query, activityID); err != nil {
		return fmt.Errorf("failed to update last_point_at: %w", err)
	}

	return nil
}

// applyProgressFilter adds the WHERE clauses shared by ListProgress and
// CountProgress, so the two can never drift out of sync on what counts as
// a match.
func applyProgressFilter(query squirrel.SelectBuilder, filter domain.ProgressFilter) squirrel.SelectBuilder {
	query = query.Where(squirrel.Eq{"user_id": filter.UserID})

	if filter.ExecutedStepID != 0 {
		query = query.Where(squirrel.Eq{"executed_step_id": filter.ExecutedStepID})
	}

	if filter.ActivityID != 0 {
		query = query.Where(squirrel.Eq{"activity_id": filter.ActivityID})
	}

	if !filter.From.IsZero() {
		query = query.Where(squirrel.GtOrEq{"progress_at": filter.From})
	}

	if !filter.To.IsZero() {
		query = query.Where(squirrel.LtOrEq{"progress_at": filter.To})
	}

	return query
}

func (r *repository) ListProgress(ctx context.Context, filter domain.ProgressFilter) ([]domain.ActivityPoint, error) {
	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)

	query := applyProgressFilter(psql.Select(
		"id", "activity_id", "user_id", "value", "hours_left", "note", "progress_at", "executed_step_id", "created_at",
	).From("activity_progress"), filter).
		OrderBy("progress_at DESC")

	if filter.Limit > 0 {
		query = query.Limit(uint64(filter.Limit))
	}
	if filter.Offset > 0 {
		query = query.Offset(uint64(filter.Offset))
	}

	sql, args, err := query.ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build query: %w", err)
	}

	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query progress: %w", err)
	}
	defer rows.Close()

	var points []domain.ActivityPoint
	for rows.Next() {
		var p domain.ActivityPoint
		err := rows.Scan(
			&p.ID,
			&p.ActivityID,
			&p.UserID,
			&p.Value,
			&p.HoursLeft,
			&p.Note,
			&p.ProgressAt,
			&p.ExecutedStepID,
			&p.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan progress point: %w", err)
		}
		points = append(points, p)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return points, nil
}

func (r *repository) CountProgress(ctx context.Context, filter domain.ProgressFilter) (int, error) {
	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)

	query := applyProgressFilter(psql.Select("COUNT(*)").From("activity_progress"), filter)

	sql, args, err := query.ToSql()
	if err != nil {
		return 0, fmt.Errorf("failed to build query: %w", err)
	}

	var count int
	if err := r.db.QueryRow(ctx, sql, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("failed to count progress points: %w", err)
	}

	return count, nil
}

func (r *repository) SearchProgressNotes(ctx context.Context, filter domain.ProgressNoteSearchFilter) ([]domain.ActivityPointWithActivity, error) {
	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)

	query := psql.Select(
		"ap.id", "ap.activity_id", "ap.user_id", "ap.value", "ap.hours_left", "ap.note", "ap.progress_at", "ap.created_at",
		"a.name AS activity_name",
	).
		From("activity_progress ap").
		Join("activities a ON a.id = ap.activity_id").
		Where(squirrel.Eq{"ap.user_id": filter.UserID}).
		Where(squirrel.ILike{"ap.note": "%" + filter.Query + "%"}).
		OrderBy("ap.progress_at DESC")

	if filter.ActivityID != 0 {
		query = query.Where(squirrel.Eq{"ap.activity_id": filter.ActivityID})
	}

	if !filter.From.IsZero() {
		query = query.Where(squirrel.GtOrEq{"ap.progress_at": filter.From})
	}

	if !filter.To.IsZero() {
		query = query.Where(squirrel.LtOrEq{"ap.progress_at": filter.To})
	}

	if filter.ValueMin != nil {
		query = query.Where(squirrel.GtOrEq{"ap.value": *filter.ValueMin})
	}

	if filter.ValueMax != nil {
		query = query.Where(squirrel.LtOrEq{"ap.value": *filter.ValueMax})
	}

	sql, args, err := query.ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build query: %w", err)
	}

	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query progress notes: %w", err)
	}
	defer rows.Close()

	var results []domain.ActivityPointWithActivity
	for rows.Next() {
		var p domain.ActivityPointWithActivity
		err := rows.Scan(
			&p.ID,
			&p.ActivityID,
			&p.UserID,
			&p.Value,
			&p.HoursLeft,
			&p.Note,
			&p.ProgressAt,
			&p.CreatedAt,
			&p.ActivityName,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan progress note: %w", err)
		}
		results = append(results, p)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return results, nil
}

func (r *repository) CreateStep(ctx context.Context, step *domain.Step) (int64, error) {
	query := `
		INSERT INTO steps (user_id, activity_id, name, type, status, created_by_progress_point_id, completed_by_progress_point_id, closed_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id`

	now := time.Now()
	step.CreatedAt = now
	if step.Status == "" {
		step.Status = domain.StepStatusActive
	}

	var id int64
	err := r.db.QueryRow(ctx, query,
		step.UserID,
		step.ActivityID,
		step.Name,
		step.Type,
		step.Status,
		step.CreatedByProgressPointID,
		step.CompletedByProgressPointID,
		step.ClosedAt,
		step.CreatedAt,
	).Scan(&id)

	return id, err
}

func (r *repository) GetStep(ctx context.Context, stepID int64, userID int64) (*domain.Step, error) {
	query := `
		SELECT id, user_id, activity_id, name, type, status, created_by_progress_point_id, completed_by_progress_point_id, closed_at, created_at
		FROM steps
		WHERE id = $1 AND user_id = $2`

	var st domain.Step
	err := r.db.QueryRow(ctx, query, stepID, userID).Scan(
		&st.ID,
		&st.UserID,
		&st.ActivityID,
		&st.Name,
		&st.Type,
		&st.Status,
		&st.CreatedByProgressPointID,
		&st.CompletedByProgressPointID,
		&st.ClosedAt,
		&st.CreatedAt,
	)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, err
	}

	return &st, nil
}

// applyStepFilter adds the WHERE clauses shared by ListSteps and
// ListStepsWithActivity's step-side filtering.
func applyStepFilter(query squirrel.SelectBuilder, filter domain.StepFilter) squirrel.SelectBuilder {
	query = query.Where(squirrel.Eq{"user_id": filter.UserID})

	if filter.ActivityID != 0 {
		query = query.Where(squirrel.Eq{"activity_id": filter.ActivityID})
	}

	if len(filter.Statuses) > 0 {
		query = query.Where(squirrel.Eq{"status": filter.Statuses})
	}

	return query
}

// withStepExecutionStats adds the Step.LastExecutedAt and
// Step.ExecutionsLast30Days columns, computed from
// activity_progress.executed_step_id, for the steps table aliased as
// stepsAlias. The 30-day cutoff is a bound parameter, same as every other
// progress_at filter here.
func withStepExecutionStats(query squirrel.SelectBuilder, stepsAlias string) squirrel.SelectBuilder {
	return query.
		Column(fmt.Sprintf("(SELECT MAX(ep.progress_at) FROM activity_progress ep WHERE ep.executed_step_id = %s.id) AS last_executed_at", stepsAlias)).
		Column(squirrel.Expr(
			fmt.Sprintf("(SELECT COUNT(*) FROM activity_progress ep WHERE ep.executed_step_id = %s.id AND ep.progress_at >= ?) AS executions_last_30_days", stepsAlias),
			time.Now().AddDate(0, 0, -30),
		))
}

func (r *repository) ListSteps(ctx context.Context, filter domain.StepFilter) ([]domain.Step, error) {
	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)

	query := applyStepFilter(withStepExecutionStats(psql.Select(
		"id", "user_id", "activity_id", "name", "type", "status",
		"created_by_progress_point_id", "completed_by_progress_point_id", "closed_at", "created_at",
	), "steps").From("steps"), filter).OrderBy("created_at ASC")

	sql, args, err := query.ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build query: %w", err)
	}

	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query steps: %w", err)
	}
	defer rows.Close()

	var steps []domain.Step
	for rows.Next() {
		var st domain.Step
		err := rows.Scan(
			&st.ID,
			&st.UserID,
			&st.ActivityID,
			&st.Name,
			&st.Type,
			&st.Status,
			&st.CreatedByProgressPointID,
			&st.CompletedByProgressPointID,
			&st.ClosedAt,
			&st.CreatedAt,
			&st.LastExecutedAt,
			&st.ExecutionsLast30Days,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan step: %w", err)
		}
		steps = append(steps, st)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return steps, nil
}

// ListStepsWithActivity always forces activities.status='active', regardless
// of filter.Statuses (which still filters steps.status) — a step whose
// activity is paused/finished/dropped must never be visible via
// get_step_list, matching the web browse/drill-down visibility rule.
func (r *repository) ListStepsWithActivity(ctx context.Context, filter domain.StepFilter) ([]domain.StepWithActivity, error) {
	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)

	query := withStepExecutionStats(psql.Select(
		"s.id", "s.user_id", "s.activity_id", "s.name", "s.type", "s.status",
		"s.created_by_progress_point_id", "s.completed_by_progress_point_id", "s.closed_at", "s.created_at",
		"a.name AS activity_name",
	), "s").
		From("steps s").
		Join("activities a ON a.id = s.activity_id").
		Where(squirrel.Eq{"s.user_id": filter.UserID}).
		Where(squirrel.Eq{"a.status": domain.ActivityStatusActive}).
		OrderBy("s.created_at ASC")

	if filter.ActivityID != 0 {
		query = query.Where(squirrel.Eq{"s.activity_id": filter.ActivityID})
	}

	if len(filter.Statuses) > 0 {
		query = query.Where(squirrel.Eq{"s.status": filter.Statuses})
	}

	sql, args, err := query.ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build query: %w", err)
	}

	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query steps: %w", err)
	}
	defer rows.Close()

	var results []domain.StepWithActivity
	for rows.Next() {
		var st domain.StepWithActivity
		err := rows.Scan(
			&st.ID,
			&st.UserID,
			&st.ActivityID,
			&st.Name,
			&st.Type,
			&st.Status,
			&st.CreatedByProgressPointID,
			&st.CompletedByProgressPointID,
			&st.ClosedAt,
			&st.CreatedAt,
			&st.ActivityName,
			&st.LastExecutedAt,
			&st.ExecutionsLast30Days,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan step: %w", err)
		}
		results = append(results, st)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return results, nil
}

func (r *repository) UpdateStep(ctx context.Context, step *domain.Step) error {
	query := `
		UPDATE steps
		SET name = $1, status = $2, closed_at = $3, completed_by_progress_point_id = $4
		WHERE id = $5 AND user_id = $6`

	result, err := r.db.Exec(ctx, query,
		step.Name,
		step.Status,
		step.ClosedAt,
		step.CompletedByProgressPointID,
		step.ID,
		step.UserID,
	)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("step not found")
	}

	return nil
}

// DeleteStep hard-deletes a step; an achievement still referencing it
// (achievements.step_id has no ON DELETE clause) blocks the delete with a
// foreign-key violation, surfaced here as a clear error.
func (r *repository) DeleteStep(ctx context.Context, stepID int64, userID int64) error {
	result, err := r.db.Exec(ctx, `DELETE FROM steps WHERE id = $1 AND user_id = $2`, stepID, userID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgForeignKeyViolation {
			return fmt.Errorf("cannot delete step: an achievement still references it — delete the achievement first")
		}
		return err
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("step not found")
	}

	return nil
}

func (r *repository) GetTrendStats(ctx context.Context, activityID int64, userID int64, from time.Time, to time.Time) (domain.TrendStats, error) {
	query := `
		SELECT COUNT(*) as count,
		       COALESCE(AVG(value), 0) as average,
		       COALESCE(PERCENTILE_CONT(0.8) WITHIN GROUP (ORDER BY value), 0) as percentile_80
		FROM activity_progress
		WHERE activity_id = $1 AND user_id = $2 AND progress_at >= $3 AND progress_at <= $4`

	var stats domain.TrendStats
	err := r.db.QueryRow(ctx, query, activityID, userID, from, to).Scan(
		&stats.Count,
		&stats.Average,
		&stats.Percentile80,
	)
	if err != nil {
		return domain.TrendStats{}, err
	}

	return stats, nil
}

// ---------------------------------------------------------------------------
// Achievements tracking (see docs/functions/achievements-spec.md)
// ---------------------------------------------------------------------------

// achievementDetails is the JSON shape stored in achievements.details — assembled from and
// unpacked back into domain.Achievement's typed fields only here; action/achievements and
// the MCP tool handlers never see raw JSON, only domain.Achievement (see
// achievements-spec.md Best Practices).
type achievementDetails struct {
	Category           *string  `json:"category,omitempty"`
	Unit               *string  `json:"unit,omitempty"`
	BaselineBalanceEUR *float64 `json:"baseline_balance_eur,omitempty"`
	WeightKg           *float64 `json:"weight_kg,omitempty"`
}

func marshalAchievementDetails(g *domain.Achievement) ([]byte, error) {
	return json.Marshal(achievementDetails{
		Category:           g.Category,
		Unit:               g.Unit,
		BaselineBalanceEUR: g.BaselineBalanceEUR,
		WeightKg:           g.WeightKg,
	})
}

// achievementRowScanner is satisfied by both pgx.Row (QueryRow) and pgx.Rows
// (Query, one row at a time via Next()), so scanAchievement works for both GetAchievement
// and ListAchievements.
type achievementRowScanner interface {
	Scan(dest ...any) error
}

func scanAchievement(row achievementRowScanner) (*domain.Achievement, error) {
	var g domain.Achievement
	var details []byte
	err := row.Scan(
		&g.ID, &g.UserID, &g.Name, &g.AchievementType, &g.ExerciseID, &g.ActivityID, &g.StepID,
		&g.TargetValue, &g.CurrentValue, &details, &g.StartsAt, &g.EndsAt,
		&g.CreatedAt, &g.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	var d achievementDetails
	if err := json.Unmarshal(details, &d); err != nil {
		return nil, fmt.Errorf("failed to unmarshal achievement details: %w", err)
	}
	g.Category = d.Category
	g.Unit = d.Unit
	g.BaselineBalanceEUR = d.BaselineBalanceEUR
	g.WeightKg = d.WeightKg
	return &g, nil
}

const achievementColumns = "id, user_id, name, achievement_type, exercise_id, activity_id, step_id, target_value, current_value, details, starts_at, ends_at, created_at, updated_at"

func (r *repository) CreateAchievement(ctx context.Context, g *domain.Achievement) (int64, error) {
	details, err := marshalAchievementDetails(g)
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	g.CreatedAt = now
	g.UpdatedAt = now

	var id int64
	err = r.db.QueryRow(ctx, `
		INSERT INTO achievements (user_id, name, achievement_type, exercise_id, activity_id, step_id, target_value, current_value, details, starts_at, ends_at, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		RETURNING id`,
		g.UserID, g.Name, g.AchievementType, g.ExerciseID, g.ActivityID, g.StepID, g.TargetValue, g.CurrentValue,
		details, g.StartsAt, g.EndsAt, g.CreatedAt, g.UpdatedAt,
	).Scan(&id)
	return id, err
}

// UpdateAchievement is the only way to write to an existing achievement — every caller
// (the update_achievement MCP tool, refresh_achievements' recompute, log_achievement_progress's
// increment) builds a domain.AchievementUpdate and goes through this one dynamic
// partial update (see achievements-spec.md Best Practices). Category/Unit are
// never both set on the same call in practice — an achievement_type that allows one
// never allows the other — so the two jsonb_set branches never collide in
// the same generated SET clause.
func (r *repository) UpdateAchievement(ctx context.Context, userID int64, update domain.AchievementUpdate) error {
	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)
	q := psql.Update("achievements").Where(squirrel.Eq{"id": update.ID, "user_id": userID})

	if update.Name != nil {
		q = q.Set("name", *update.Name)
	}
	if update.TargetValue != nil {
		q = q.Set("target_value", *update.TargetValue)
	}
	if update.CurrentValue != nil {
		q = q.Set("current_value", *update.CurrentValue)
	}
	if update.ClearEndsAt {
		q = q.Set("ends_at", nil)
	} else if update.EndsAt != nil {
		q = q.Set("ends_at", *update.EndsAt)
	}
	if update.Category != nil {
		q = q.Set("details", squirrel.Expr("jsonb_set(details, '{category}', to_jsonb(?::text))", *update.Category))
	}
	if update.Unit != nil {
		q = q.Set("details", squirrel.Expr("jsonb_set(details, '{unit}', to_jsonb(?::text))", *update.Unit))
	}
	q = q.Set("updated_at", time.Now().UTC())

	sql, args, err := q.ToSql()
	if err != nil {
		return err
	}
	tag, err := r.db.Exec(ctx, sql, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("achievement not found")
	}
	return nil
}

func (r *repository) GetAchievement(ctx context.Context, achievementID int64, userID int64) (*domain.Achievement, error) {
	row := r.db.QueryRow(ctx, `SELECT `+achievementColumns+` FROM achievements WHERE id = $1 AND user_id = $2`, achievementID, userID)
	g, err := scanAchievement(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get achievement: %w", err)
	}
	return g, nil
}

// ListAchievements is a plain cached read of already-computed current_value
// columns — no per-achievement_type computation happens here, only in
// create_achievement/refresh_achievements (see achievements-spec.md Best Practices).
func (r *repository) ListAchievements(ctx context.Context, filter domain.AchievementFilter) ([]domain.Achievement, error) {
	psql := squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)
	q := psql.Select(strings.Split(achievementColumns, ", ")...).
		From("achievements").
		Where(squirrel.Eq{"user_id": filter.UserID})

	if filter.ActiveOnly {
		at := filter.At
		if at.IsZero() {
			at = time.Now().UTC()
		}
		q = q.Where(squirrel.LtOrEq{"starts_at": at}).
			Where(squirrel.Or{squirrel.Eq{"ends_at": nil}, squirrel.GtOrEq{"ends_at": at}})
	}
	if len(filter.Types) > 0 {
		q = q.Where(squirrel.Eq{"achievement_type": filter.Types})
	}
	if len(filter.ActivityIDs) > 0 {
		q = q.Where(squirrel.Eq{"activity_id": filter.ActivityIDs})
	}
	q = q.OrderBy("starts_at")

	sql, args, err := q.ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.Achievement
	for rows.Next() {
		g, err := scanAchievement(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, *g)
	}
	return result, rows.Err()
}

// GetExerciseVolume sums weight_kg * reps for an exercise since a given
// time — powers exercise_total_volume achievements. Only sets with both weight_kg
// and reps set count, the same restriction GetPersonalRecords already
// applies for its own max-weight/max-volume records.
func (r *repository) GetExerciseVolume(ctx context.Context, userID int64, exerciseID int64, since time.Time) (float64, error) {
	var volume float64
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(weight_kg * reps), 0)
		FROM sets
		WHERE user_id = $1 AND exercise_id = $2 AND reps > 0 AND weight_kg > 0 AND created_at >= $3`,
		userID, exerciseID, since,
	).Scan(&volume)
	return volume, err
}

// GetMaxRepsAtWeight returns the most reps done in one set of exerciseID at
// weight_kg >= minWeightKg, all time (0 when there is none) — powers
// exercise_reps_at_weight achievements.
func (r *repository) GetMaxRepsAtWeight(ctx context.Context, userID int64, exerciseID int64, minWeightKg float64) (int64, error) {
	var reps int64
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(reps), 0)
		FROM sets
		WHERE user_id = $1 AND exercise_id = $2 AND weight_kg >= $3`,
		userID, exerciseID, minWeightKg,
	).Scan(&reps)
	return reps, err
}

// ---------------------------------------------------------------------------
// Ideas (see docs/functions/ideas-spec.md)
// ---------------------------------------------------------------------------

// ideaSelect selects ideas with surface_count and last_surfaced_at computed
// from the ideas merged into each one; callers add WHERE clauses on "i".
func ideaSelect() squirrel.SelectBuilder {
	return squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar).
		Select(
			"i.id", "i.user_id", "i.body", "i.status", "i.resolution", "i.merged_into_id",
			"i.resolved_progress_point_id", "i.resolved_at", "i.created_at", "i.updated_at",
			"1 + COUNT(d.id) AS surface_count",
			"GREATEST(i.created_at, COALESCE(MAX(d.created_at), i.created_at)) AS last_surfaced_at",
		).
		From("ideas i").
		LeftJoin("ideas d ON d.merged_into_id = i.id").
		GroupBy("i.id")
}

func (r *repository) queryIdeas(ctx context.Context, query squirrel.SelectBuilder) ([]domain.Idea, error) {
	sql, args, err := query.ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build query: %w", err)
	}

	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query ideas: %w", err)
	}
	defer rows.Close()

	var ideas []domain.Idea
	for rows.Next() {
		var idea domain.Idea
		err := rows.Scan(
			&idea.ID,
			&idea.UserID,
			&idea.Body,
			&idea.Status,
			&idea.Resolution,
			&idea.MergedIntoID,
			&idea.ResolvedProgressPointID,
			&idea.ResolvedAt,
			&idea.CreatedAt,
			&idea.UpdatedAt,
			&idea.SurfaceCount,
			&idea.LastSurfacedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan idea: %w", err)
		}
		ideas = append(ideas, idea)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return ideas, nil
}

func (r *repository) CreateIdea(ctx context.Context, idea *domain.Idea) (int64, error) {
	query := `
		INSERT INTO ideas (user_id, body, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $4)
		RETURNING id`

	if idea.Status == "" {
		idea.Status = domain.IdeaStatusInbox
	}
	if idea.CreatedAt.IsZero() {
		idea.CreatedAt = time.Now()
	}
	idea.UpdatedAt = idea.CreatedAt

	var id int64
	err := r.db.QueryRow(ctx, query, idea.UserID, idea.Body, idea.Status, idea.CreatedAt).Scan(&id)

	return id, err
}

func (r *repository) GetIdea(ctx context.Context, ideaID int64, userID int64) (*domain.Idea, error) {
	ideas, err := r.queryIdeas(ctx, ideaSelect().Where(squirrel.Eq{"i.id": ideaID, "i.user_id": userID}))
	if err != nil {
		return nil, err
	}
	if len(ideas) == 0 {
		return nil, nil
	}

	return &ideas[0], nil
}

func (r *repository) ListIdeas(ctx context.Context, filter domain.IdeaFilter) ([]domain.Idea, error) {
	query := ideaSelect().
		Where(squirrel.Eq{"i.user_id": filter.UserID})

	if filter.Limit > 0 {
		query = query.OrderBy("i.created_at DESC", "i.id DESC").Limit(uint64(filter.Limit))
	} else {
		query = query.OrderBy("i.created_at ASC", "i.id ASC")
	}

	switch {
	case len(filter.Statuses) > 0:
		query = query.Where(squirrel.Eq{"i.status": filter.Statuses})
	case len(filter.Resolutions) == 0:
		query = query.Where(squirrel.NotEq{"i.status": domain.IdeaStatusResolved})
	}

	if len(filter.Resolutions) > 0 {
		query = query.Where(squirrel.Eq{"i.resolution": filter.Resolutions})
	}

	if filter.ResolvedFrom != nil {
		query = query.Where(squirrel.GtOrEq{"i.resolved_at": *filter.ResolvedFrom})
	}

	if filter.ResolvedTo != nil {
		query = query.Where(squirrel.Lt{"i.resolved_at": *filter.ResolvedTo})
	}

	return r.queryIdeas(ctx, query)
}

func (r *repository) SearchIdeas(ctx context.Context, filter domain.IdeaSearchFilter) ([]domain.Idea, error) {
	query := ideaSelect().
		Where(squirrel.Eq{"i.user_id": filter.UserID}).
		Where(squirrel.ILike{"i.body": "%" + filter.Query + "%"}).
		OrderBy("i.created_at DESC", "i.id DESC")

	if len(filter.Statuses) > 0 {
		query = query.Where(squirrel.Eq{"i.status": filter.Statuses})
	}

	return r.queryIdeas(ctx, query)
}

func (r *repository) UpdateIdea(ctx context.Context, idea *domain.Idea) error {
	query := `
		UPDATE ideas
		SET body = $1, status = $2, updated_at = $3
		WHERE id = $4 AND user_id = $5`

	idea.UpdatedAt = time.Now()

	result, err := r.db.Exec(ctx, query, idea.Body, idea.Status, idea.UpdatedAt, idea.ID, idea.UserID)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("idea not found")
	}

	return nil
}

func (r *repository) ResolveIdea(ctx context.Context, resolve domain.IdeaResolve) error {
	update := `
		UPDATE ideas
		SET status = 'resolved', resolution = $1, merged_into_id = $2, resolved_progress_point_id = $3, resolved_at = $4, updated_at = $4
		WHERE id = $5 AND user_id = $6`

	// Re-pointing the duplicate's own duplicates runs in the same statement,
	// so the merge is atomic without a transaction.
	if resolve.Resolution == domain.IdeaResolutionMerged {
		update = `
		WITH repoint AS (
			UPDATE ideas SET merged_into_id = $2 WHERE merged_into_id = $5 AND user_id = $6
		)` + update
	}

	result, err := r.db.Exec(ctx, update,
		resolve.Resolution,
		resolve.MergedIntoID,
		resolve.ResolvedProgressPointID,
		resolve.ResolvedAt,
		resolve.IdeaID,
		resolve.UserID,
	)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("idea not found")
	}

	return nil
}

// ---------------------------------------------------------------------------
// Docs (see docs/functions/docs-spec.md)
// ---------------------------------------------------------------------------

// inTx runs fn in a transaction, committing when it returns nil.
func (r *repository) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(tx); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// touchDoc sets the document's updated_at. It runs first in every
// chunk write, so its row lock also serializes writes to one document.
func touchDoc(ctx context.Context, tx pgx.Tx, docID int64, userID int64, at time.Time) error {
	result, err := tx.Exec(ctx, `UPDATE docs SET updated_at = $1 WHERE id = $2 AND user_id = $3`, at, docID, userID)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("doc not found")
	}

	return nil
}

func (r *repository) CreateDoc(ctx context.Context, doc *domain.Doc) (int64, error) {
	query := `
		INSERT INTO docs (user_id, title, description, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $4)
		RETURNING id`

	if doc.CreatedAt.IsZero() {
		doc.CreatedAt = time.Now().UTC()
	}
	doc.UpdatedAt = doc.CreatedAt

	var id int64
	err := r.db.QueryRow(ctx, query, doc.UserID, doc.Title, doc.Description, doc.CreatedAt).Scan(&id)

	return id, err
}

func (r *repository) GetDoc(ctx context.Context, docID int64, userID int64) (*domain.Doc, error) {
	query := `
		SELECT id, user_id, title, description, created_at, updated_at
		FROM docs
		WHERE user_id = $1 AND id = $2`

	var doc domain.Doc
	err := r.db.QueryRow(ctx, query, userID, docID).Scan(
		&doc.ID,
		&doc.UserID,
		&doc.Title,
		&doc.Description,
		&doc.CreatedAt,
		&doc.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &doc, nil
}

func (r *repository) ListDocs(ctx context.Context, userID int64) ([]domain.Doc, error) {
	query := `
		SELECT id, user_id, title, description, created_at, updated_at
		FROM docs
		WHERE user_id = $1
		ORDER BY id`

	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query docs: %w", err)
	}
	defer rows.Close()

	var docs []domain.Doc
	for rows.Next() {
		var doc domain.Doc
		err := rows.Scan(
			&doc.ID,
			&doc.UserID,
			&doc.Title,
			&doc.Description,
			&doc.CreatedAt,
			&doc.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan doc: %w", err)
		}
		docs = append(docs, doc)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return docs, nil
}

func (r *repository) UpdateDoc(ctx context.Context, doc *domain.Doc) error {
	query := `
		UPDATE docs
		SET title = $1, description = $2, updated_at = $3
		WHERE id = $4 AND user_id = $5`

	doc.UpdatedAt = time.Now().UTC()

	result, err := r.db.Exec(ctx, query, doc.Title, doc.Description, doc.UpdatedAt, doc.ID, doc.UserID)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("doc not found")
	}

	return nil
}

func (r *repository) CreateDocChunk(ctx context.Context, chunk *domain.DocChunk) (int64, error) {
	if chunk.CreatedAt.IsZero() {
		chunk.CreatedAt = time.Now().UTC()
	}
	chunk.UpdatedAt = chunk.CreatedAt

	var id int64
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		if err := touchDoc(ctx, tx, chunk.DocID, chunk.UserID, chunk.CreatedAt); err != nil {
			return err
		}

		if chunk.Position == 0 {
			err := tx.QueryRow(ctx,
				`SELECT COALESCE(MAX(position), 0) + 1 FROM doc_chunks WHERE doc_id = $1`,
				chunk.DocID,
			).Scan(&chunk.Position)
			if err != nil {
				return err
			}
		} else {
			_, err := tx.Exec(ctx,
				`UPDATE doc_chunks SET position = position + 1 WHERE doc_id = $1 AND position >= $2`,
				chunk.DocID, chunk.Position,
			)
			if err != nil {
				return err
			}
		}

		return tx.QueryRow(ctx, `
			INSERT INTO doc_chunks (user_id, doc_id, position, body, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $5)
			RETURNING id`,
			chunk.UserID, chunk.DocID, chunk.Position, chunk.Body, chunk.CreatedAt,
		).Scan(&id)
	})

	return id, err
}

func (r *repository) GetDocChunk(ctx context.Context, chunkID int64, userID int64) (*domain.DocChunk, error) {
	query := `
		SELECT id, user_id, doc_id, position, body, previous_body, created_at, updated_at
		FROM doc_chunks
		WHERE user_id = $1 AND id = $2`

	var chunk domain.DocChunk
	err := r.db.QueryRow(ctx, query, userID, chunkID).Scan(
		&chunk.ID,
		&chunk.UserID,
		&chunk.DocID,
		&chunk.Position,
		&chunk.Body,
		&chunk.PreviousBody,
		&chunk.CreatedAt,
		&chunk.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &chunk, nil
}

func (r *repository) ListDocChunks(ctx context.Context, docID int64, userID int64) ([]domain.DocChunk, error) {
	query := `
		SELECT id, user_id, doc_id, position, body, previous_body, created_at, updated_at
		FROM doc_chunks
		WHERE user_id = $1 AND doc_id = $2
		ORDER BY position`

	rows, err := r.db.Query(ctx, query, userID, docID)
	if err != nil {
		return nil, fmt.Errorf("failed to query doc chunks: %w", err)
	}
	defer rows.Close()

	var chunks []domain.DocChunk
	for rows.Next() {
		var chunk domain.DocChunk
		err := rows.Scan(
			&chunk.ID,
			&chunk.UserID,
			&chunk.DocID,
			&chunk.Position,
			&chunk.Body,
			&chunk.PreviousBody,
			&chunk.CreatedAt,
			&chunk.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan doc chunk: %w", err)
		}
		chunks = append(chunks, chunk)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return chunks, nil
}

func (r *repository) UpdateDocChunk(ctx context.Context, chunk *domain.DocChunk) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := touchDoc(ctx, tx, chunk.DocID, chunk.UserID, time.Now().UTC()); err != nil {
			return err
		}

		var oldPosition int
		err := tx.QueryRow(ctx,
			`SELECT position FROM doc_chunks WHERE id = $1 AND user_id = $2 AND doc_id = $3`,
			chunk.ID, chunk.UserID, chunk.DocID,
		).Scan(&oldPosition)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("doc chunk not found")
		}
		if err != nil {
			return err
		}

		switch {
		case chunk.Position < oldPosition:
			_, err = tx.Exec(ctx,
				`UPDATE doc_chunks SET position = position + 1 WHERE doc_id = $1 AND position >= $2 AND position < $3`,
				chunk.DocID, chunk.Position, oldPosition,
			)
		case chunk.Position > oldPosition:
			_, err = tx.Exec(ctx,
				`UPDATE doc_chunks SET position = position - 1 WHERE doc_id = $1 AND position > $2 AND position <= $3`,
				chunk.DocID, oldPosition, chunk.Position,
			)
		}
		if err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `
			UPDATE doc_chunks
			SET body = $1, previous_body = $2, updated_at = $3, position = $4
			WHERE id = $5`,
			chunk.Body, chunk.PreviousBody, chunk.UpdatedAt, chunk.Position, chunk.ID,
		)

		return err
	})
}

func (r *repository) DeleteDocChunk(ctx context.Context, chunkID int64, userID int64) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		var docID int64
		err := tx.QueryRow(ctx,
			`SELECT doc_id FROM doc_chunks WHERE id = $1 AND user_id = $2`,
			chunkID, userID,
		).Scan(&docID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("doc chunk not found")
		}
		if err != nil {
			return err
		}

		if err := touchDoc(ctx, tx, docID, userID, time.Now().UTC()); err != nil {
			return err
		}

		var position int
		err = tx.QueryRow(ctx,
			`DELETE FROM doc_chunks WHERE id = $1 AND user_id = $2 RETURNING position`,
			chunkID, userID,
		).Scan(&position)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("doc chunk not found")
		}
		if err != nil {
			return err
		}

		_, err = tx.Exec(ctx,
			`UPDATE doc_chunks SET position = position - 1 WHERE doc_id = $1 AND position > $2`,
			docID, position,
		)

		return err
	})
}
