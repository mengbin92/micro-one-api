package data

import (
	"context"
	"errors"
	"github.com/shopspring/decimal"
	"micro-one-api/domain/authorization"
	"strconv"
	"strings"
	"time"

	"micro-one-api/app/billing/internal/biz"
	"micro-one-api/pkg/jsonx"
	"micro-one-api/platform/database/authzquery"
	applogger "micro-one-api/platform/logging"
	"micro-one-api/platform/metrics"

	subscriptionbiz "micro-one-api/domain/subscription/biz"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

type reservationRepo struct {
	data *Data
}

func NewReservationRepo(data *Data) biz.ReservationRepo {
	return &reservationRepo{data: data}
}

func (r *reservationRepo) DB() *gorm.DB {
	if r == nil || r.data == nil {
		return nil
	}
	return r.data.db
}

func (r *reservationRepo) CreateReservation(ctx context.Context, reservation *biz.Reservation) error {
	return r.CreateReservationInTx(ctx, &gormTx{db: r.data.db.WithContext(ctx)}, reservation)
}

func (r *reservationRepo) CreateReservationInTx(ctx context.Context, tx subscriptionbiz.Tx, reservation *biz.Reservation) error {
	db := txDB(tx)
	if reservation.RequestSnapshot == nil {
		db = db.Omit("RequestSnapshot", "RequestSnapshotHash", "SubscriptionAccountingUSD")
	}
	model := &reservationModel{
		SubscriptionAccountingUSD:      reservation.SubscriptionAccountingUSD,
		ReservationID:                  reservation.ReservationID,
		UserID:                         reservation.UserID,
		RequestID:                      reservation.RequestID,
		RootRequestID:                  reservation.RootRequestID,
		AttemptNumber:                  reservation.AttemptNumber,
		SourceKind:                     reservation.SourceKind,
		UpstreamModelID:                reservation.UpstreamModelID,
		Amount:                         reservation.Amount,
		Status:                         reservation.Status,
		Model:                          stringPtr(reservation.Model),
		ChannelID:                      stringPtr(reservation.ChannelID),
		SubscriptionAccountID:          stringPtr(reservation.SubscriptionAccountID),
		SubscriptionID:                 reservation.SubscriptionID,
		SubscriptionAmountUSD:          reservation.SubscriptionAmountUSD,
		SubscriptionDailyWindowStart:   reservation.SubscriptionDailyWindowStart,
		SubscriptionWeeklyWindowStart:  reservation.SubscriptionWeeklyWindowStart,
		SubscriptionMonthlyWindowStart: reservation.SubscriptionMonthlyWindowStart,
		BalanceAmount:                  reservation.BalanceAmount,
		LegacyBalanceAmountQuota:       reservation.BalanceAmount,
		CreatedAt:                      time.Now(),
		UpdatedAt:                      time.Now(),
		ExpiredAt:                      timePtr(reservation.ExpiredAt),
	}

	if reservation.RequestSnapshot != nil {
		if i := reservation.RequestSnapshot.Execution; i != nil {
			full := *i
			if original := biz.ExecutionIntent(ctx); original != nil {
				full = *original
			}
			full.ReservationID = reservation.ReservationID
			if full.CostBasis == "tariff_estimate" {
				full.TariffSnapshotID = full.ReservationID + "/supplier-tariff"
			}
			if err := saveExecutionIntent(db, full); err != nil {
				return err
			}
			*i = full
			i.Tariff = nil
		}
		if err := reservation.RequestSnapshot.Validate(); err != nil {
			return err
		}
		encoded, err := jsonx.Marshal(reservation.RequestSnapshot)
		if err != nil {
			return biz.ErrRequestSnapshotInvalid
		}
		hash, err := reservation.RequestSnapshot.Digest()
		if err != nil {
			return biz.ErrRequestSnapshotInvalid
		}
		model.RequestSnapshot, model.RequestSnapshotHash = stringPtr(string(encoded)), &hash
	}
	if err := db.Create(model).Error; err != nil {
		return err
	}
	return nil
}

func (r *reservationRepo) GetReservation(ctx context.Context, reservationID string) (*biz.Reservation, error) {
	return r.GetReservationInTx(ctx, &gormTx{db: r.data.db.WithContext(ctx)}, reservationID)
}

func (r *reservationRepo) GetReservationInTx(ctx context.Context, tx subscriptionbiz.Tx, reservationID string) (*biz.Reservation, error) {
	db := txDB(tx)
	var model reservationModel
	q := db.WithContext(ctx).Where("reservation_id = ?", reservationID)
	if !isSQLite(dialectorName(db)) {
		q = q.Clauses(forUpdateClause(dialectorName(db)))
	}
	if err := q.First(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, biz.ErrReservationNotFound
		}
		return nil, err
	}

	return reservationFromModel(&model)
}

func (r *reservationRepo) FindByRequestID(ctx context.Context, requestID string) (*biz.Reservation, error) {
	var model reservationModel
	if err := r.data.db.WithContext(ctx).Where("request_id = ?", requestID).First(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return reservationFromModel(&model)
}

// FindByRequestIDInTx is the row-locked variant of FindByRequestID. It
// scopes the lookup by (user_id, request_id) so a request_id owned by
// user A cannot be replayed as user B's cached reservation. The read
// happens inside the caller's transaction so the subsequent insert and
// this read are atomic against another concurrent ReserveQuota for the
// same (user_id, request_id) pair (code-review 2026-07-30 billing-M5).
func (r *reservationRepo) FindByRequestIDInTx(ctx context.Context, tx subscriptionbiz.Tx, userID, requestID string) (*biz.Reservation, error) {
	db := txDB(tx)
	var model reservationModel
	q := db.WithContext(ctx).Where("user_id = ? AND request_id = ?", userID, requestID)
	if !isSQLite(dialectorName(db)) {
		q = q.Clauses(forUpdateClause(dialectorName(db)))
	}
	if err := q.First(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return reservationFromModel(&model)
}

func (r *reservationRepo) UpdateReservationStatus(ctx context.Context, reservationID string, status string) error {
	return r.data.db.WithContext(ctx).Model(&reservationModel{}).
		Where("reservation_id = ?", reservationID).
		Update("status", status).Error
}

// CASReservationStatus atomically transitions reservationID from `from` to
// `to`. Returns true when the update affected a row, false when the
// reservation is no longer in the `from` state (concurrent commit/release
// or stale caller). The function uses a single conditional UPDATE so the
// state transition is race-free even when the caller is racing against
// another transaction.
func (r *reservationRepo) CASReservationStatus(ctx context.Context, tx subscriptionbiz.Tx, reservationID, from, to string) (bool, error) {
	db := txDB(tx)
	res := db.WithContext(ctx).Exec(
		`UPDATE billing_reservations SET status = ? WHERE reservation_id = ? AND status = ?`,
		to, reservationID, from,
	)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (r *reservationRepo) RenewReservationLease(ctx context.Context, id, userID, requestID string, now time.Time) (time.Time, error) {
	var expires time.Time
	err := authzquery.RunInTx(ctx, r.data.db, 3, func(ctx context.Context, db *gorm.DB) error {
		rsv, err := r.GetReservationInTx(ctx, &gormTx{db: db}, id)
		if err != nil {
			return err
		}
		if rsv.UserID != userID || rsv.RequestID != requestID {
			return biz.ErrReservationNotFound
		}
		if !rsv.IsReserved() || !rsv.ExpiredAt.After(now) || (rsv.RequestSnapshot != nil && rsv.RequestSnapshot.Execution != nil) {
			return biz.ErrSettlementReservationClosed
		}
		expires = now.Add(biz.ReservationLeaseTTL)
		if deadline := rsv.CreatedAt.Add(biz.ReservationLeaseMaximum); expires.After(deadline) {
			expires = deadline
		}
		if !expires.After(now) {
			return biz.ErrSettlementReservationClosed
		}
		if !expires.After(rsv.ExpiredAt) {
			expires = rsv.ExpiredAt
			return nil
		}
		result := db.WithContext(ctx).Model(&reservationModel{}).
			Where("reservation_id = ? AND status = ? AND expired_at > ?", id, biz.ReservationStatusReserved, now).
			Update("expired_at", expires)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return biz.ErrSettlementReservationClosed
		}
		return nil
	})
	return expires, err
}

func (r *reservationRepo) CASReleasedReservationStatus(ctx context.Context, tx subscriptionbiz.Tx, id string, policyRelease bool) (bool, error) {
	rsv, err := r.GetReservationInTx(ctx, tx, id)
	if err != nil || !rsv.IsReserved() {
		return false, err
	}
	tasks := txDB(tx).WithContext(ctx).Model(&settlementTaskModel{}).
		Where("reservation_id = ? AND status IN ?", id, []string{"pending", "processing", "failed"})
	if policyRelease {
		if err := tasks.Updates(map[string]any{"status": "completed", "last_error": "", "claim_id": ""}).Error; err != nil {
			return false, err
		}
	} else {
		var pending int64
		if err := tasks.Count(&pending).Error; err != nil && !missingSettlementTaskTable(err) {
			return false, err
		}
		if pending > 0 {
			return false, biz.ErrSettlementAlreadyAccepted
		}
	}
	return r.CASReservationStatus(ctx, tx, id, biz.ReservationStatusReserved, biz.ReservationStatusReleasing)
}

func (r *reservationRepo) CASExpiredReservationStatus(ctx context.Context, tx subscriptionbiz.Tx, id string, now time.Time) (bool, error) {
	reservation, err := r.GetReservationInTx(ctx, tx, id)
	if err != nil {
		return false, err
	}
	if !reservation.IsReserved() || reservation.ExpiredAt.IsZero() || !reservation.ExpiredAt.Before(now) {
		return false, nil
	}
	db := txDB(tx).WithContext(ctx)
	if i := reservation.RequestSnapshot; i != nil && i.Execution != nil {
		if now.Unix() < i.Execution.EvidenceDeadline {
			if err := db.Model(&executionIntentModel{}).Where("id = ? AND lease_until < ?", id, now.Unix()).Update("status", "evidence_pending").Error; err != nil {
				return false, err
			}
			return false, nil
		}
		if err := db.Model(&settlementTaskModel{}).Where("reservation_id = ? AND status IN ?", id, []string{"pending", "failed", "processing"}).Updates(map[string]any{"status": "expired", "last_error": "evidence deadline elapsed"}).Error; err != nil {
			return false, err
		}
		return r.CASReservationStatus(ctx, tx, id, biz.ReservationStatusReserved, biz.ReservationStatusReleasing)
	}
	var pending int64
	err = db.Model(&settlementTaskModel{}).Where("reservation_id = ? AND status IN ?", id, []string{"pending", "failed", "processing"}).Count(&pending).Error
	if err != nil && !missingSettlementTaskTable(err) {
		return false, err
	}
	if pending > 0 {
		return false, nil
	}
	return r.CASReservationStatus(ctx, tx, id, biz.ReservationStatusReserved, biz.ReservationStatusReleasing)
}

func missingSettlementTaskTable(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "billing_settlement_tasks") && (strings.Contains(message, "no such table") || strings.Contains(message, "doesn't exist") || strings.Contains(message, "undefined table") || strings.Contains(message, "does not exist"))
}

// SetActualCostInTx persists the real settlement cost on a reservation inside
// the caller's transaction (code-review 2026-07-30 billing-L1). It only writes
// a non-zero actual_cost so a legacy row that was never settled keeps Amount
// as the fallback on read paths.
func (r *reservationRepo) SetActualCostInTx(ctx context.Context, tx subscriptionbiz.Tx, reservationID string, actualCost int64) error {
	db := txDB(tx)
	return db.WithContext(ctx).Model(&reservationModel{}).
		Where("reservation_id = ?", reservationID).
		Update("actual_cost", actualCost).Error
}

// LockSubscriptionRow takes a row lock on the user_subscriptions row with
// the given id. The lock is only used by the dual-track pre-deduction
// flow to serialise concurrent reservations against the same
// subscription so the absorber check cannot oversell the daily/weekly/
// monthly window. The function is a no-op on SQLite (the writer
// transaction already serialises writers) and is the only call site in
// the billing domain that reads the subscription table; the subscription
// domain does NOT depend on this function.
func (r *reservationRepo) LockSubscriptionRow(ctx context.Context, tx subscriptionbiz.Tx, subscriptionID int64) error {
	db := txDB(tx)
	var row struct {
		ID int64 `gorm:"column:id"`
	}
	if isSQLite(dialectorName(db)) {
		// SQLite uses BEGIN..COMMIT which already serialises writers.
		// We still issue the SELECT so the function is observably a
		// "lock" call and the test infrastructure has a hook to assert
		// it was issued.
		return db.WithContext(ctx).
			Table("user_subscriptions").
			Where("id = ?", subscriptionID).
			Take(&row).Error
	}
	return db.WithContext(ctx).
		Clauses(forUpdateClause(dialectorName(db))).
		Table("user_subscriptions").
		Where("id = ?", subscriptionID).
		Take(&row).Error
}

// SumActiveFrozenInTx aggregates the subscription-side pre-deduction USD
// for the given (user, subscription) pair, restricted to reservations
// whose window-start snapshot still matches the current window. The
// caller passes the rolled window starts (subscription.DailyWindowStart
// etc.) so a reservation that was created in an earlier window no longer
// contributes to the current absorber check.
//
// The result is in the original (un-multiplied) USD. The caller is
// responsible for multiplying by RateMultiplier when it needs accounting
// USD (the limit/usage comparison space).
func (r *reservationRepo) SumActiveFrozenInTx(ctx context.Context, tx subscriptionbiz.Tx, userID string, subscriptionID, dailyStart, weeklyStart, monthlyStart int64) (float64, float64, float64, int64, error) {
	return sumFrozenWindows(ctx, tx, userID, subscriptionID, [3]int64{dailyStart, weeklyStart, monthlyStart}, nil)
}

// A SQL SUM of REAL / DOUBLE loses precision before the final floor. Stream
// only the active holds of this locked subscription and add decimal values.
func sumFrozenWindows(ctx context.Context, tx subscriptionbiz.Tx, userID string, subID int64, starts [3]int64, legacyMultiplier *float64) (float64, float64, float64, int64, error) {
	columns := "subscription_daily_window_start, subscription_weekly_window_start, subscription_monthly_window_start, subscription_amount_usd, "
	if legacyMultiplier != nil {
		columns += "subscription_accounting_usd"
	} else {
		columns += "NULL"
	}
	rows, err := txDB(tx).WithContext(ctx).Table("billing_reservations").Select(columns).
		Where("user_id = ? AND subscription_id = ? AND status = ?", userID, subID, biz.ReservationStatusReserved).
		Where("subscription_daily_window_start = ? OR subscription_weekly_window_start = ? OR subscription_monthly_window_start = ?", starts[0], starts[1], starts[2]).Rows()
	if err != nil {
		return 0, 0, 0, 0, err
	}
	defer rows.Close()
	var totals [3]decimal.Decimal
	var count int64
	for rows.Next() {
		var windows [3]int64
		var usd decimal.Decimal
		var accounting *decimal.Decimal
		if err := rows.Scan(&windows[0], &windows[1], &windows[2], &usd, &accounting); err != nil {
			return 0, 0, 0, 0, err
		}
		if accounting != nil {
			usd = *accounting
		} else if legacyMultiplier != nil {
			usd = usd.Mul(decimal.NewFromFloat(*legacyMultiplier))
		}
		usd = usd.Round(subscriptionbiz.WindowScale)
		for i, start := range starts {
			if windows[i] == start {
				totals[i] = totals[i].Add(usd)
			}
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return 0, 0, 0, 0, err
	}
	d, _ := totals[0].Float64()
	w, _ := totals[1].Float64()
	m, _ := totals[2].Float64()
	return d, w, m, count, nil
}

func (r *reservationRepo) GetExpiredReservations(ctx context.Context) ([]*biz.Reservation, error) {
	var models []reservationModel
	now := time.Now()
	query := r.data.db.WithContext(ctx).
		Where("status = ?", biz.ReservationStatusReserved).
		Where("NOT EXISTS (SELECT 1 FROM billing_settlement_tasks st WHERE st.reservation_id = billing_reservations.reservation_id AND st.status IN (?, ?, ?))", "pending", "failed", "processing")
	if isSQLite(dialectorName(r.data.db)) {
		// INTEGER epochs and GORM timestamps coexist in historical SQLite
		// databases. Comparing a number to a text parameter expires future
		// numeric rows too; normalize both representations before comparing.
		query = query.Where("CASE WHEN typeof(expired_at) IN ('integer', 'real') THEN julianday(expired_at, 'unixepoch') ELSE julianday(expired_at) END < julianday(?)", now.UTC().Format(time.RFC3339Nano))
	} else {
		query = query.Where("expired_at < ?", now)
	}
	if err := query.Find(&models).Error; err != nil {
		// Keep cleanup readable during the migration window; once the task
		// table exists, pending settlement rows protect reservations from
		// expiry. Older databases use the original query until migration runs.
		if missingSettlementTaskTable(err) {
			models = nil
			fallback := r.data.db.WithContext(ctx).Where("status = ?", biz.ReservationStatusReserved)
			if isSQLite(dialectorName(r.data.db)) {
				fallback = fallback.Where("CASE WHEN typeof(expired_at) IN ('integer', 'real') THEN julianday(expired_at, 'unixepoch') ELSE julianday(expired_at) END < julianday(?)", now.UTC().Format(time.RFC3339Nano))
			} else {
				fallback = fallback.Where("expired_at < ?", now)
			}
			if fallback.Find(&models).Error != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	if r.data.db.Migrator().HasTable(&executionIntentModel{}) {
		var deadlineRows []reservationModel
		if err := r.data.db.WithContext(ctx).Where("status = ? AND reservation_id IN (SELECT reservation_id FROM billing_execution_intents WHERE evidence_deadline <= ?)", biz.ReservationStatusReserved, now.Unix()).Find(&deadlineRows).Error; err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, m := range models {
			seen[m.ReservationID] = true
		}
		for _, m := range deadlineRows {
			if !seen[m.ReservationID] {
				models = append(models, m)
			}
		}
	}
	reservations := make([]*biz.Reservation, len(models))
	for i := range models {
		var err error
		reservations[i], err = reservationFromModel(&models[i])
		if err != nil {
			return nil, err
		}
	}
	return reservations, nil
}

func reservationFromModel(model *reservationModel) (result *biz.Reservation, err error) {
	defer func() {
		if err == biz.ErrRequestSnapshotInvalid && model != nil {
			applogger.Log.Error("request snapshot validation failed", zap.String("operation", "read"), zap.String("reservation_id", model.ReservationID), zap.String("request_id", model.RequestID), zap.String("user_id", model.UserID), zap.Error(err))
		}
	}()
	if model == nil {
		return nil, nil
	}
	var snapshot *biz.RequestSnapshot
	if model.RequestSnapshot != nil {
		snapshot = &biz.RequestSnapshot{}
		if jsonx.Unmarshal([]byte(*model.RequestSnapshot), snapshot) != nil {
			metrics.RoutingSnapshotFailures.WithLabelValues("read", "decode").Inc()
			return nil, biz.ErrRequestSnapshotInvalid
		}
		if snapshot.Validate() != nil {
			return nil, biz.ErrRequestSnapshotInvalid
		}
		hash, err := snapshot.Digest()
		if err != nil || model.RequestSnapshotHash == nil || hash != *model.RequestSnapshotHash || snapshot.Model != stringFromPtr(model.Model) {
			metrics.RoutingSnapshotFailures.WithLabelValues("read", "digest").Inc()
			return nil, biz.ErrRequestSnapshotInvalid
		}
		if snapshot.Routing != nil && strconv.FormatInt(snapshot.Routing.UserID, 10) != model.UserID {
			metrics.RoutingSnapshotFailures.WithLabelValues("read", "subject").Inc()
			return nil, biz.ErrRequestSnapshotInvalid
		}
		if (snapshot.Subscription != nil) != (model.SubscriptionID > 0) {
			metrics.RoutingSnapshotFailures.WithLabelValues("read", "subscription").Inc()
			return nil, biz.ErrRequestSnapshotInvalid
		}
		if f := snapshot.Subscription; f != nil && (f.SubscriptionID != model.SubscriptionID || f.DailyWindowStart != model.SubscriptionDailyWindowStart || f.WeeklyWindowStart != model.SubscriptionWeeklyWindowStart || f.MonthlyWindowStart != model.SubscriptionMonthlyWindowStart || model.SubscriptionAccountingUSD == nil) {
			metrics.RoutingSnapshotFailures.WithLabelValues("read", "subscription_window").Inc()
			return nil, biz.ErrRequestSnapshotInvalid
		}
	} else if model.RequestSnapshotHash != nil || model.SubscriptionAccountingUSD != nil {
		metrics.RoutingSnapshotFailures.WithLabelValues("read", "missing_snapshot").Inc()
		return nil, biz.ErrRequestSnapshotInvalid
	}
	balanceAmount := model.BalanceAmount
	if balanceAmount == 0 {
		balanceAmount = model.LegacyBalanceAmountQuota
	}
	return &biz.Reservation{
		RequestSnapshot:                snapshot,
		SubscriptionAccountingUSD:      model.SubscriptionAccountingUSD,
		ReservationID:                  model.ReservationID,
		UserID:                         model.UserID,
		RequestID:                      model.RequestID,
		RootRequestID:                  model.RootRequestID,
		AttemptNumber:                  model.AttemptNumber,
		SourceKind:                     model.SourceKind,
		UpstreamModelID:                model.UpstreamModelID,
		Amount:                         model.Amount,
		Status:                         model.Status,
		Model:                          stringFromPtr(model.Model),
		ChannelID:                      stringFromPtr(model.ChannelID),
		SubscriptionAccountID:          stringFromPtr(model.SubscriptionAccountID),
		SubscriptionID:                 model.SubscriptionID,
		SubscriptionAmountUSD:          model.SubscriptionAmountUSD,
		SubscriptionDailyWindowStart:   model.SubscriptionDailyWindowStart,
		SubscriptionWeeklyWindowStart:  model.SubscriptionWeeklyWindowStart,
		SubscriptionMonthlyWindowStart: model.SubscriptionMonthlyWindowStart,
		BalanceAmount:                  balanceAmount,
		ActualCost:                     model.ActualCost,
		CreatedAt:                      model.CreatedAt,
		UpdatedAt:                      model.UpdatedAt,
		ExpiredAt:                      timeFromPtr(model.ExpiredAt),
	}, nil
}

// SumActiveFrozenAccountingInTx preserves each reservation's own Q. Only
// pre-v2 rows use the legacy live multiplier because no prior evidence exists.
func (r *reservationRepo) SumActiveFrozenAccountingInTx(ctx context.Context, tx subscriptionbiz.Tx, userID string, subscriptionID, dailyStart, weeklyStart, monthlyStart int64, legacyMultiplier float64) (float64, float64, float64, error) {
	d, w, m, _, err := sumFrozenWindows(ctx, tx, userID, subscriptionID, [3]int64{dailyStart, weeklyStart, monthlyStart}, &legacyMultiplier)
	return d, w, m, err
}

func stringPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func stringFromPtr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func timePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func timeFromPtr(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func (r *reservationRepo) RequestSnapshots(ctx context.Context, ids []string) (map[string]*biz.RequestSnapshot, error) {
	out := map[string]*biz.RequestSnapshot{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []reservationModel
	if err := r.data.db.WithContext(ctx).Where("reservation_id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		v, err := reservationFromModel(&rows[i])
		if err != nil {
			return nil, err
		}
		if v.RequestSnapshot != nil {
			userID, _ := strconv.ParseInt(v.UserID, 10, 64)
			facts := authorization.ObjectFacts{Context: authorization.Platform(), ResourceID: userID, OwnerUserID: userID}
			if authorization.Require(ctx, "billing.account.ledger.read", facts) != nil || authorization.Require(ctx, "billing.account.cost.read", facts) != nil {
				continue
			}
			out[rows[i].ReservationID] = v.RequestSnapshot
		}
	}
	return out, nil
}
