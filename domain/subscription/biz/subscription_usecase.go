package biz

import (
	"context"
	"errors"
	"fmt"
	"micro-one-api/domain/authorization"
	"strings"
	"time"

	"micro-one-api/pkg/jsonx"
)

const (
	quotaDailyWindow   = 24 * time.Hour
	quotaWeeklyWindow  = 7 * 24 * time.Hour
	quotaMonthlyWindow = 30 * 24 * time.Hour
)

type SubscriptionUsecase struct {
	authorization authorization.Resolver
	consumer      string
	routingGroups ContractGroupReader
	repo          SubscriptionRepository
	groupRepo     GroupRepository
	now           func() time.Time
	// txRunner, when wired, lets ChangeSubscription run its read-validate-
	// mutate-write inside a single row-locked transaction (code-review M6,
	// 2026-08-05). Left nil in memory/test mode, where the unlocked path is
	// used and the in-memory repo's own lock protects the map.
	txRunner TxRunner
}

func (uc *SubscriptionUsecase) SetContractGroupReader(r ContractGroupReader) { uc.routingGroups = r }

func NewSubscriptionUsecase(repo SubscriptionRepository, groupRepo GroupRepository) *SubscriptionUsecase {
	return &SubscriptionUsecase{
		repo:      repo,
		groupRepo: groupRepo,
		now:       time.Now,
	}
}

// SetTxRunner wires an optional transaction runner so ChangeSubscription
// takes a row lock on the subscription while mutating it. It is safe to call
// once at wiring time; calling it with nil clears the runner.
func (uc *SubscriptionUsecase) SetTxRunner(r TxRunner) { uc.txRunner = r }

func (uc *SubscriptionUsecase) Assign(ctx context.Context, req *AssignSubscriptionRequest) (*UserSubscription, error) {
	if req != nil && req.Reason != "" {
		ctx = authorization.WithWriteReason(ctx, req.Reason)
	}
	var authErr error
	ctx, authErr = prepareSubscription(ctx, uc.authorization, uc.consumer, "user_subscriptions", "assign")
	if authErr != nil {
		return nil, authErr
	}
	if req == nil {
		return nil, fmt.Errorf("nil request")
	}
	group, err := uc.prepareAssignment(ctx, nil, req)
	if err != nil {
		return nil, err
	}
	if group.Status != SubscriptionGroupStatusEnabled {
		return nil, ErrSubscriptionGroupDisabled
	}
	// Enforce a single active subscription per user. GetActiveSubscriptionByUser
	// and the quota accounting assume one active row per user; allowing a second
	// (even in a different group) would split usage unpredictably. A genuine DB
	// error must not be swallowed and treated as "no active subscription".
	active, err := uc.repo.GetActiveSubscriptionByUser(ctx, req.UserID)
	if err != nil && !errors.Is(err, ErrSubscriptionNotFound) {
		return nil, err
	}
	if active != nil {
		return nil, ErrSubscriptionAlreadyAssigned
	}
	now := uc.now().Unix()
	startsAt := req.StartsAt
	if startsAt == 0 {
		startsAt = now
	}
	subscription := &UserSubscription{
		PricePaid: req.PricePaid, Contract: CloneContract(req.Contract), SourceOrder: req.SourceOrder, EntitlementRevision: 1,
		UserID:           req.UserID,
		GroupID:          req.GroupID,
		SubscriptionName: req.SubscriptionName,
		Status:           SubscriptionStatusActive,
		StartsAt:         startsAt,
		ExpiresAt:        req.ExpiresAt,
		// M2: a fresh grant (no active subscription existed — including an
		// expired one, which GetActiveSubscriptionByUser filters out via
		// expires_at > now) is recorded as a "new" renewal strategy.
		RenewalStrategy:    RenewalStrategyNew,
		Metadata:           req.Metadata,
		CreatedAt:          now,
		UpdatedAt:          now,
		DailyWindowStart:   startsAt,
		WeeklyWindowStart:  startsAt,
		MonthlyWindowStart: startsAt,
	}
	if err := uc.repo.CreateSubscription(ctx, subscription); err != nil {
		return nil, err
	}
	return subscription, nil
}

// AssignInTx is the in-transaction variant of Assign used by the payment
// assigner so the subscription grant commits or rolls back with the payment
// order status transition (code-review 2026-07-30 billing-H2). The active-
// subscription check and the create both run inside the caller's tx, with a
// row lock on the existing active row (when present) so two concurrent grants
// cannot both pass the "no active subscription" guard.
func (uc *SubscriptionUsecase) AssignInTx(ctx context.Context, tx Tx, req *AssignSubscriptionRequest) (*UserSubscription, error) {
	if req == nil {
		return nil, fmt.Errorf("nil request")
	}
	group, err := uc.prepareAssignment(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	if group.Status != SubscriptionGroupStatusEnabled {
		return nil, ErrSubscriptionGroupDisabled
	}
	active, err := uc.repo.GetActiveSubscriptionByUserInTx(ctx, tx, req.UserID)
	if err != nil && !errors.Is(err, ErrSubscriptionNotFound) {
		return nil, err
	}
	if active != nil {
		return nil, ErrSubscriptionAlreadyAssigned
	}
	now := uc.now().Unix()
	startsAt := req.StartsAt
	if startsAt == 0 {
		startsAt = now
	}
	subscription := &UserSubscription{
		PricePaid: req.PricePaid, Contract: CloneContract(req.Contract), SourceOrder: req.SourceOrder, EntitlementRevision: 1,
		UserID:           req.UserID,
		GroupID:          req.GroupID,
		SubscriptionName: req.SubscriptionName,
		Status:           SubscriptionStatusActive,
		StartsAt:         startsAt,
		ExpiresAt:        req.ExpiresAt,
		// M2: a fresh grant (no active subscription existed — including an
		// expired one, which GetActiveSubscriptionByUser filters out via
		// expires_at > now) is recorded as a "new" renewal strategy.
		RenewalStrategy:    RenewalStrategyNew,
		Metadata:           req.Metadata,
		CreatedAt:          now,
		UpdatedAt:          now,
		DailyWindowStart:   startsAt,
		WeeklyWindowStart:  startsAt,
		MonthlyWindowStart: startsAt,
	}
	if err := uc.repo.CreateSubscriptionInTx(ctx, tx, subscription); err != nil {
		return nil, err
	}
	return subscription, nil
}

func (uc *SubscriptionUsecase) AssignOrExtend(ctx context.Context, req *AssignSubscriptionRequest) (*UserSubscription, bool, error) {
	var authErr error
	ctx, authErr = prepareSubscription(ctx, uc.authorization, uc.consumer, "user_subscriptions", "assign")
	if authErr != nil {
		return nil, false, authErr
	}
	if uc.txRunner != nil && req != nil {
		// Resolve new routing coverage before acquiring database locks.
		if EntitlementsEnabled() && req.Contract == nil && !req.LegacyPurchase {
			if _, err := uc.prepareAssignment(ctx, nil, req); err != nil {
				return nil, false, err
			}
		}
		var sub *UserSubscription
		var extended bool
		err := uc.txRunner.RunInTx(ctx, func(c context.Context, tx Tx) error {
			var err error
			sub, extended, err = uc.assignOrExtend(c, tx, req)
			return err
		})
		return sub, extended, err
	}
	return uc.assignOrExtend(ctx, nil, req)
}

// AssignOrExtendInTx is the in-transaction variant of AssignOrExtend used
// by the payment assigner so the subscription grant/extension and the
// payment order status transition commit atomically (code-review
// 2026-07-30 billing-H2). When tx is non-nil the active-subscription
// read takes a row lock so two concurrent renewals cannot both observe
// "no active subscription" and both insert.
func (uc *SubscriptionUsecase) AssignOrExtendInTx(ctx context.Context, tx Tx, req *AssignSubscriptionRequest) (*UserSubscription, bool, error) {
	return uc.assignOrExtend(ctx, tx, req)
}

// assignOrExtend is the shared implementation. When tx is nil it behaves
// exactly as the historical AssignOrExtend (each write in its own tx);
// when tx is non-nil every read/write runs inside the caller's tx.
func (uc *SubscriptionUsecase) assignOrExtend(ctx context.Context, tx Tx, req *AssignSubscriptionRequest) (*UserSubscription, bool, error) {
	if req == nil {
		return nil, false, fmt.Errorf("nil request")
	}
	group, err := uc.prepareAssignment(ctx, tx, req)
	if err != nil {
		return nil, false, err
	}
	if group.Status != SubscriptionGroupStatusEnabled {
		return nil, false, ErrSubscriptionGroupDisabled
	}
	var active *UserSubscription
	if tx != nil {
		active, err = uc.repo.GetActiveSubscriptionByUserInTx(ctx, tx, req.UserID)
	} else {
		active, err = uc.repo.GetActiveSubscriptionByUser(ctx, req.UserID)
	}
	if err != nil && !errors.Is(err, ErrSubscriptionNotFound) {
		return nil, false, err
	}
	if active == nil {
		var sub *UserSubscription
		var sErr error
		if tx != nil {
			sub, sErr = uc.AssignInTx(ctx, tx, req)
		} else {
			sub, sErr = uc.Assign(ctx, req)
		}
		return sub, false, sErr
	}
	contractChanged := false
	if (active.Contract != nil || req.Contract != nil) && (active.Contract == nil || req.Contract == nil || active.Contract.Digest != req.Contract.Digest) {
		pending, ok := pendingChangeMetadata(active.Metadata)
		if !ok || req.Contract == nil || pending.Contract == nil || pending.Contract.Digest != req.Contract.Digest {
			return nil, true, ErrSubscriptionContractConflict
		}
		active.Contract = CloneContract(req.Contract)
		active.SourceOrder = req.SourceOrder
		active.Metadata = clearPendingChangeMetadata(active.Metadata)
		contractChanged = true
	}
	// Apply a scheduled next-cycle change (downgrade) when the renewal targets
	// the pending group. The renewal-initiation layer (admin/service) is
	// responsible for reading pending_change and creating the renewal order for
	// the target group (review H9 fix); this branch then applies it. A
	// same-group renewal (user renews the current plan) intentionally leaves a
	// pending_change in place so the downgrade still takes effect at the next
	// renewal that targets the pending group.
	groupChanged := false
	if active.GroupID != req.GroupID {
		pending, ok := pendingChangeMetadata(active.Metadata)
		if !contractChanged && (!ok || pending.ToGroupID != req.GroupID) {
			return nil, true, ErrSubscriptionAlreadyAssigned
		}
		active.GroupID = req.GroupID
		active.Metadata = clearPendingChangeMetadata(active.Metadata)
		groupChanged = true
	}
	// Extension always accumulates remaining time (review H3 fix): the new
	// expires_at is max(active.ExpiresAt, now) + requestedDuration. The
	// previous code dropped remaining time when the renewal duration was
	// shorter than the remaining window (the common "renew close to expiry"
	// case), truncating the user's entitlement. Centralizing the accumulation
	// here makes the payment-callback path and the admin issuance path use the
	// same renewal semantics.
	now := uc.now().Unix()
	// domain-M4: normalize StartsAt==0 to now, matching Assign's documented
	// "0 means now" contract. Without this, a caller that reuses that convention
	// here would compute duration = expires_at - 0 (~55 years of entitlement).
	startsAt := req.StartsAt
	if startsAt == 0 {
		startsAt = now
	}
	duration := req.ExpiresAt - startsAt
	base := max(active.ExpiresAt, now)
	active.ExpiresAt = base + duration
	if req.SubscriptionName != "" {
		active.SubscriptionName = req.SubscriptionName
	}
	// M2: an active subscription is renewed in place — record the strategy so
	// the "expired but not revoked" policy is explicit and observable.
	active.RenewalStrategy = RenewalStrategyExtend
	active.Metadata = mergeSubscriptionMetadata(active.Metadata, req.Metadata)
	active.UpdatedAt = now
	// domain-H1: write ONLY the columns this renewal changes. The usage/window
	// columns are owned by AddUsage; writing them here from a read snapshot
	// taken before a concurrent AddUsage commits would clobber that increment.
	active.PricePaid = req.PricePaid
	fields := []SubscriptionField{SubscriptionFieldExpiresAt, SubscriptionFieldMetadata, SubscriptionFieldRenewalStrategy, SubscriptionFieldPricePaid}
	if contractChanged {
		fields = append(fields, SubscriptionFieldContract)
	}
	if req.SubscriptionName != "" {
		fields = append(fields, SubscriptionFieldSubscriptionName)
	}
	if groupChanged {
		fields = append(fields, SubscriptionFieldGroupID)
	}
	if tx != nil {
		if err := uc.repo.UpdateSubscriptionFieldsInTx(ctx, tx, active, fields); err != nil {
			return nil, true, err
		}
	} else {
		if err := uc.repo.UpdateSubscriptionFields(ctx, active, fields); err != nil {
			return nil, true, err
		}
	}
	return active, true, nil
}

func (uc *SubscriptionUsecase) Revoke(ctx context.Context, id int64, reason string) error {
	if reason != "" {
		ctx = authorization.WithWriteReason(ctx, reason)
	}
	var authErr error
	ctx, authErr = prepareSubscription(ctx, uc.authorization, uc.consumer, "user_subscriptions", "revoke")
	if authErr != nil {
		return authErr
	}
	subscription, err := uc.repo.GetSubscriptionByID(ctx, id)
	if err != nil {
		return err
	}
	if err := authorization.Require(ctx, "subscription.user_subscription.revoke", subscriptionFacts(subscription)); err != nil {
		return err
	}
	if subscription.Status == SubscriptionStatusRevoked {
		return nil
	}
	subscription.Status = SubscriptionStatusRevoked
	subscription.UpdatedAt = uc.now().Unix()
	subscription.Metadata = mergeMetadataReason(subscription.Metadata, reason)
	return uc.repo.UpdateSubscriptionFields(ctx, subscription, []SubscriptionField{SubscriptionFieldStatus, SubscriptionFieldMetadata})
}

func (uc *SubscriptionUsecase) RevokeInTx(ctx context.Context, tx Tx, id int64, reason string) error {
	subscription, err := uc.repo.GetByIDInTx(ctx, tx, id)
	if err != nil {
		return err
	}
	if subscription.Status == SubscriptionStatusRevoked {
		return nil
	}
	subscription.Status = SubscriptionStatusRevoked
	subscription.UpdatedAt = uc.now().Unix()
	subscription.Metadata = mergeMetadataReason(subscription.Metadata, reason)
	return uc.repo.UpdateSubscriptionFieldsInTx(ctx, tx, subscription, []SubscriptionField{SubscriptionFieldStatus, SubscriptionFieldMetadata})
}

func (uc *SubscriptionUsecase) Extend(ctx context.Context, id int64, newExpiresAt int64) error {
	var authErr error
	ctx, authErr = prepareSubscription(ctx, uc.authorization, uc.consumer, "user_subscriptions", "extend")
	if authErr != nil {
		return authErr
	}
	if uc.txRunner != nil {
		return uc.txRunner.RunInTx(ctx, func(ctx context.Context, tx Tx) error {
			return uc.extend(ctx, tx, id, newExpiresAt)
		})
	}
	return uc.extend(ctx, nil, id, newExpiresAt)
}

func (uc *SubscriptionUsecase) extend(ctx context.Context, tx Tx, id, newExpiresAt int64) error {
	var subscription *UserSubscription
	var err error
	if tx != nil {
		subscription, err = uc.repo.GetByIDInTx(ctx, tx, id)
	} else {
		subscription, err = uc.repo.GetSubscriptionByID(ctx, id)
	}
	if err != nil {
		return err
	}
	if err := authorization.Require(ctx, "subscription.user_subscription.extend", subscriptionFacts(subscription)); err != nil {
		return err
	}
	if subscription.Status == SubscriptionStatusRevoked {
		return ErrSubscriptionRevoked
	}
	subscription.ExpiresAt = newExpiresAt
	// M2: a direct expiry extension is an in-place renewal — record the
	// strategy so the "expired but not revoked" policy stays observable on
	// this path too (previously only AssignOrExtend wrote the field, leaving
	// admin-initiated Extend rows stuck on the initial 'new'/'' value).
	subscription.RenewalStrategy = RenewalStrategyExtend
	// Extend also reactivates a subscription the hourly checker already marked
	// expired: extending only expires_at would leave status='expired', and the
	// active read path (status='active' AND expires_at > now) would keep the
	// user without usable entitlement despite the fresh expiry.
	fields := []SubscriptionField{SubscriptionFieldExpiresAt, SubscriptionFieldRenewalStrategy}
	if subscription.Status == SubscriptionStatusExpired {
		subscription.Status = SubscriptionStatusActive
		fields = append(fields, SubscriptionFieldStatus)
	}
	subscription.UpdatedAt = uc.now().Unix()
	// domain-H1: write ONLY the columns this mutation changes. The previous
	// full UpdateSubscription wrote from a read snapshot and would clobber a
	// concurrent AddUsage increment committed between the read and the write
	// — the same hazard the assignOrExtend path was fixed to avoid.
	if tx != nil {
		return uc.repo.UpdateSubscriptionFieldsInTx(ctx, tx, subscription, fields)
	}
	return uc.repo.UpdateSubscriptionFields(ctx, subscription, fields)
}

// Shorten pulls a subscription's expires_at back by subtractSeconds, used by
// the refund/reversal flow when a prorated refund claws back part of the
// entitlement. It refuses to operate on a revoked subscription and clamps the
// new expiry at now so a refund cannot push expires_at into the future.
func (uc *SubscriptionUsecase) Shorten(ctx context.Context, id int64, subtractSeconds int64) error {
	if subtractSeconds <= 0 {
		return errors.New("subtract_seconds must be positive")
	}
	subscription, err := uc.repo.GetSubscriptionByID(ctx, id)
	if err != nil {
		return err
	}
	if subscription.Status == SubscriptionStatusRevoked {
		return ErrSubscriptionRevoked
	}
	now := uc.now().Unix()
	newExpiry := max(subscription.ExpiresAt-subtractSeconds, now)
	subscription.ExpiresAt = newExpiry
	subscription.UpdatedAt = now
	return uc.repo.UpdateSubscription(ctx, subscription)
}

func (uc *SubscriptionUsecase) ShortenInTx(ctx context.Context, tx Tx, id int64, subtractSeconds int64) error {
	if subtractSeconds <= 0 {
		return errors.New("subtract_seconds must be positive")
	}
	subscription, err := uc.repo.GetByIDInTx(ctx, tx, id)
	if err != nil {
		return err
	}
	if subscription.Status == SubscriptionStatusRevoked {
		return ErrSubscriptionRevoked
	}
	now := uc.now().Unix()
	newExpiry := max(subscription.ExpiresAt-subtractSeconds, now)
	subscription.ExpiresAt = newExpiry
	subscription.UpdatedAt = now
	return uc.repo.UpdateSubscriptionFieldsInTx(ctx, tx, subscription, []SubscriptionField{SubscriptionFieldExpiresAt})
}

func (uc *SubscriptionUsecase) ResetQuota(ctx context.Context, id int64, scope string) error {
	var authErr error
	ctx, authErr = prepareSubscription(ctx, uc.authorization, uc.consumer, "user_subscriptions", "quota.reset")
	if authErr != nil {
		return authErr
	}
	subscription, err := uc.repo.GetSubscriptionByID(ctx, id)
	if err != nil {
		return err
	}
	if err := authorization.Require(ctx, "subscription.user_subscription.quota.reset", subscriptionFacts(subscription)); err != nil {
		return err
	}
	now := uc.now().Unix()
	switch scope {
	case "daily":
		subscription.DailyUsageUSD = 0
		subscription.DailyWindowStart = now
	case "weekly":
		subscription.WeeklyUsageUSD = 0
		subscription.WeeklyWindowStart = now
	case "monthly":
		subscription.MonthlyUsageUSD = 0
		subscription.MonthlyWindowStart = now
	case "all":
		subscription.DailyUsageUSD = 0
		subscription.WeeklyUsageUSD = 0
		subscription.MonthlyUsageUSD = 0
		subscription.DailyWindowStart = now
		subscription.WeeklyWindowStart = now
		subscription.MonthlyWindowStart = now
	default:
		return ErrInvalidQuotaScope
	}
	subscription.UpdatedAt = now
	// domain-H1: write only the usage/window columns. ResetQuota is a legitimate
	// usage-column writer (it zeroes usage), so it selects the usage field set;
	// the unselected status/expires_at/name/metadata columns are preserved.
	return uc.repo.UpdateSubscriptionFields(ctx, subscription, []SubscriptionField{SubscriptionFieldUsageAll})
}

func (uc *SubscriptionUsecase) RecordUsage(ctx context.Context, userID int64, costUSD float64) error {
	if costUSD < 0 {
		return fmt.Errorf("negative usage")
	}
	subscription, err := uc.repo.GetActiveSubscriptionByUser(ctx, userID)
	if err != nil {
		return err
	}
	// domain-M5: apply the group's billing multiplier so recorded spend matches
	// what the quota check charges. The group lookup MUST NOT silently fall back
	// to 1.0x on a transient DB error: that would permanently under-record usage
	// (quota is charged at the multiplier via CheckQuota), letting users exceed
	// their paid window. Propagate the error so the usage write fails and can be
	// retried. A zero/unset multiplier legitimately means "no scaling" (1.0).
	group, gerr := uc.GetGroupForSubscription(ctx, subscription)
	if gerr != nil {
		return fmt.Errorf("lookup billing group %d for usage recording: %w", subscription.GroupID, gerr)
	}
	effectiveCost := costUSD
	if group != nil && group.RateMultiplier > 0 {
		effectiveCost = ScaleWindowUSD(costUSD, group.RateMultiplier)
	}
	// Delegate the read-roll-increment to the repository so it happens atomically
	// (single transaction / lock). Doing it here would be a lost-update race:
	// concurrent requests read the same base row and clobber each other's
	// increment, letting users blow past their quota.
	return uc.repo.AddUsage(ctx, userID, effectiveCost, uc.now().Unix())
}

// RecordUsageForSubscriptionInTx is the row-locked variant of RecordUsage.
// It is the canonical write path for the dual-track commit pipeline: it
// takes a Tx owned by the caller so the subscription write commits
// in the same transaction as the wallet side-effects. costUSD is the
// *original* (un-multiplied) USD cost; this function multiplies by the
// group's RateMultiplier before storing so the running usage matches
// the limit/usage accounting space.
func (uc *SubscriptionUsecase) RecordUsageForSubscriptionInTx(ctx context.Context, tx Tx, subscriptionID int64, costUSD float64, now int64) error {
	if costUSD < 0 {
		return fmt.Errorf("negative usage")
	}
	subscription, err := uc.repo.GetByIDInTx(ctx, tx, subscriptionID)
	if err != nil {
		return err
	}
	if subscription == nil {
		return ErrSubscriptionNotFound
	}
	// domain-M5: propagate the group lookup error instead of silently falling
	// back to 1.0x (see RecordUsage). This runs inside the dual-track commit tx,
	// so failing here rolls the whole settlement back for retry rather than
	// persisting under-recorded usage.
	group, gerr := uc.GetGroupForSubscriptionInTx(ctx, tx, subscription)
	if gerr != nil {
		return fmt.Errorf("lookup billing group %d for usage recording: %w", subscription.GroupID, gerr)
	}
	effectiveCost := costUSD
	if group != nil && group.RateMultiplier > 0 {
		effectiveCost = ScaleWindowUSD(costUSD, group.RateMultiplier)
	}
	return uc.repo.AddUsageByIDInTx(ctx, tx, subscriptionID, effectiveCost, now)
}

// GetActiveSubscriptionForUser is the read-only variant of
// GetActiveSubscriptionByUser. The billing domain uses it during
// pre-deduction so the reservation is bound to a specific subscription
// row id (the same id the dual-track commit pipeline later writes the
// actual cost to).
func (uc *SubscriptionUsecase) GetActiveSubscriptionForUser(ctx context.Context, userID int64) (*UserSubscription, error) {
	var authErr error
	ctx, authErr = prepareSubscription(ctx, uc.authorization, uc.consumer, "user_subscriptions", "read")
	if authErr != nil {
		return nil, authErr
	}
	return uc.repo.GetActiveSubscriptionByUser(ctx, userID)
}

// GetActiveSubscriptionForUserInTx is the row-locked variant of
// GetActiveSubscriptionForUser. Billing calls it AFTER taking
// LockSubscriptionRow inside the dual-track transaction so the
// usage/window snapshot fed to the absorber is the locked read,
// not a stale pre-lock snapshot (code-review 2026-07-30 billing-H3).
func (uc *SubscriptionUsecase) GetActiveSubscriptionForUserInTx(ctx context.Context, tx Tx, userID int64) (*UserSubscription, error) {
	return uc.repo.GetActiveSubscriptionByUserInTx(ctx, tx, userID)
}

// GetGroupForSubscription is a convenience wrapper used by the billing
// domain to load the limits + multiplier for a subscription's group.
// It deliberately does not return early when the subscription is in a
// non-active state: the billing domain still needs the limits to decide
// how much to absorb when the subscription has been revoked mid-window
// (the row-lock guarantees we still see a consistent snapshot).
func (uc *SubscriptionUsecase) GetGroupForSubscription(ctx context.Context, subscription *UserSubscription) (*SubscriptionGroup, error) {
	if subscription == nil {
		return nil, ErrSubscriptionNotFound
	}
	if subscription.Contract != nil {
		if err := subscription.Contract.Validate(); err != nil {
			return nil, err
		}
		return subscription.Contract.Group(), nil
	}
	return uc.groupRepo.GetGroupByID(ctx, subscription.GroupID)
}

// GetGroupForSubscriptionInTx reads limits and multiplier in the caller transaction.
func (uc *SubscriptionUsecase) GetGroupForSubscriptionInTx(ctx context.Context, tx Tx, subscription *UserSubscription) (*SubscriptionGroup, error) {
	if subscription == nil {
		return nil, ErrSubscriptionNotFound
	}
	if subscription.Contract != nil {
		return uc.GetGroupForSubscription(ctx, subscription)
	}
	return uc.groupRepo.GetGroupByIDInTx(ctx, tx, subscription.GroupID)
}

func (uc *SubscriptionUsecase) CheckQuota(ctx context.Context, userID int64, estimatedCost float64) (*QuotaCheckResult, error) {
	subscription, err := uc.repo.GetActiveSubscriptionByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	group, err := uc.GetGroupForSubscription(ctx, subscription)
	if err != nil {
		return nil, err
	}
	rolled := uc.rollWindows(subscription)
	return checkQuotaAgainstGroup(rolled, group, estimatedCost), nil
}

func (uc *SubscriptionUsecase) GetProgress(ctx context.Context, userID int64) (*SubscriptionProgress, error) {
	var authErr error
	ctx, authErr = prepareSubscription(ctx, uc.authorization, uc.consumer, "user_subscriptions", "read")
	if authErr != nil {
		return nil, authErr
	}
	subscription, err := uc.repo.GetActiveSubscriptionByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	rolled := uc.rollWindows(subscription)
	now := uc.now().Unix()
	group, gerr := uc.GetGroupForSubscription(ctx, rolled)
	if gerr != nil && rolled.Contract != nil {
		return nil, gerr
	}
	return BuildSubscriptionProgress(rolled, group, now), nil
}

// BuildSubscriptionProgress shares window and contract semantics with billing.
// Frozen and available stay unknown until billing supplies its reservation sum.
func BuildSubscriptionProgress(subscription *UserSubscription, group *SubscriptionGroup, now int64) *SubscriptionProgress {
	rolled := RollUsageWindows(subscription, now)
	// Surface the group's limits so Remaining is meaningful. Without them every
	// dimension reported Remaining=0, indistinguishable from "quota exhausted".
	var dailyLimit, weeklyLimit, monthlyLimit *float64
	groupName := ""
	if rolled.Contract != nil {
		groupName = rolled.SubscriptionName
	}
	multiplier := 1.0
	if group != nil {
		if group.RateMultiplier > 0 {
			multiplier = group.RateMultiplier
		}
		dailyLimit, weeklyLimit, monthlyLimit = group.DailyLimitUSD, group.WeeklyLimitUSD, group.MonthlyLimitUSD
		if groupName == "" {
			groupName = group.DisplayName
		}
		if groupName == "" {
			groupName = group.Name
		}
	}
	progress := &SubscriptionProgress{
		RateMultiplier:   multiplier,
		UsageSource:      "settled_only",
		ObservedAt:       now,
		Contract:         CloneContract(rolled.Contract),
		ID:               rolled.ID,
		Status:           rolled.Status,
		StartsAt:         rolled.StartsAt,
		ExpiresAt:        rolled.ExpiresAt,
		GroupID:          rolled.GroupID,
		SubscriptionName: groupName,
		// NextRefresh is the moment the current window ends and usage resets.
		// Windows are anchored to starts_at, so daily/weekly/monthly refresh
		// countdowns stay aligned to the subscription success time.
		DailyUsed:        makeDimension(rolled.DailyUsageUSD, dailyLimit, rolled.DailyWindowStart+int64(quotaDailyWindow.Seconds())),
		WeeklyUsed:       makeDimension(rolled.WeeklyUsageUSD, weeklyLimit, rolled.WeeklyWindowStart+int64(quotaWeeklyWindow.Seconds())),
		MonthlyUsed:      makeDimension(rolled.MonthlyUsageUSD, monthlyLimit, rolled.MonthlyWindowStart+int64(quotaMonthlyWindow.Seconds())),
		RemainingSeconds: maxInt64(0, rolled.ExpiresAt-now),
	}
	progress.DailyUsed.WindowStart = rolled.DailyWindowStart
	progress.WeeklyUsed.WindowStart = rolled.WeeklyWindowStart
	progress.MonthlyUsed.WindowStart = rolled.MonthlyWindowStart
	return progress
}

func (uc *SubscriptionUsecase) ListByUser(ctx context.Context, userID int64) ([]*UserSubscription, error) {
	var authErr error
	ctx, authErr = prepareSubscription(ctx, uc.authorization, uc.consumer, "user_subscriptions", "list")
	if authErr != nil {
		return nil, authErr
	}
	return uc.repo.ListSubscriptionsByUser(ctx, userID)
}

func (uc *SubscriptionUsecase) List(ctx context.Context) ([]*UserSubscription, error) {
	var authErr error
	ctx, authErr = prepareSubscription(ctx, uc.authorization, uc.consumer, "user_subscriptions", "list")
	if authErr != nil {
		return nil, authErr
	}
	return uc.repo.ListAllSubscriptions(ctx)
}

func (uc *SubscriptionUsecase) rollWindows(subscription *UserSubscription) *UserSubscription {
	return RollUsageWindows(subscription, uc.now().Unix())
}

// RollUsageWindows returns a copy of subscription with any usage window that has
// aged past its period reset to zero, relative to now (unix seconds). It is a
// pure function so both the usecase and the data layer's atomic AddUsage can
// share one definition of the rolling rules.
func RollUsageWindows(subscription *UserSubscription, now int64) *UserSubscription {
	if subscription == nil {
		return nil
	}
	cloned := *subscription
	cloned.DailyUsageUSD, cloned.DailyWindowStart = rollUsageWindow(cloned.DailyUsageUSD, cloned.DailyWindowStart, cloned.StartsAt, now, quotaDailyWindow)
	cloned.WeeklyUsageUSD, cloned.WeeklyWindowStart = rollUsageWindow(cloned.WeeklyUsageUSD, cloned.WeeklyWindowStart, cloned.StartsAt, now, quotaWeeklyWindow)
	cloned.MonthlyUsageUSD, cloned.MonthlyWindowStart = rollUsageWindow(cloned.MonthlyUsageUSD, cloned.MonthlyWindowStart, cloned.StartsAt, now, quotaMonthlyWindow)
	return &cloned
}

func rollUsageWindow(used float64, windowStart, anchor, now int64, period time.Duration) (float64, int64) {
	periodSec := int64(period.Seconds())
	if periodSec <= 0 {
		return used, windowStart
	}
	if anchor <= 0 {
		anchor = windowStart
	}
	if anchor <= 0 {
		anchor = now
	}
	currentStart := alignedWindowStart(anchor, now, periodSec)
	if windowStart <= 0 {
		return used, currentStart
	}
	if windowStart < currentStart {
		return 0, currentStart
	}
	if windowStart != currentStart {
		return used, currentStart
	}
	return used, windowStart
}

func alignedWindowStart(anchor, now, periodSec int64) int64 {
	if now <= anchor {
		return anchor
	}
	return anchor + ((now-anchor)/periodSec)*periodSec
}

func checkQuotaAgainstGroup(subscription *UserSubscription, group *SubscriptionGroup, estimatedCost float64) *QuotaCheckResult {
	estimated := estimatedCost
	if estimated < 0 {
		estimated = 0
	}
	// Scale the projected cost by the group's billing multiplier so the quota
	// check charges the same amount RecordUsage will later record.
	if group != nil && group.RateMultiplier > 0 {
		estimated = ScaleWindowUSD(estimated, group.RateMultiplier)
	}
	result := &QuotaCheckResult{Allowed: true}
	result.Daily = makeDimension(AddWindowUSD(subscription.DailyUsageUSD, estimated), group.DailyLimitUSD, 0)
	result.Weekly = makeDimension(AddWindowUSD(subscription.WeeklyUsageUSD, estimated), group.WeeklyLimitUSD, 0)
	result.Monthly = makeDimension(AddWindowUSD(subscription.MonthlyUsageUSD, estimated), group.MonthlyLimitUSD, 0)
	result.Reasons = make([]string, 0, 3)
	if result.Daily.Limit != nil && result.Daily.Used > *result.Daily.Limit {
		result.Allowed = false
		result.Reasons = append(result.Reasons, "daily quota exceeded")
	}
	if result.Weekly.Limit != nil && result.Weekly.Used > *result.Weekly.Limit {
		result.Allowed = false
		result.Reasons = append(result.Reasons, "weekly quota exceeded")
	}
	if result.Monthly.Limit != nil && result.Monthly.Used > *result.Monthly.Limit {
		result.Allowed = false
		result.Reasons = append(result.Reasons, "monthly quota exceeded")
	}
	return result
}

// makeDimension builds a QuotaDimension for a usage window. nextRefresh is the
// unix timestamp at which the window rolls over and usage resets to zero; pass
// 0 when there is no meaningful window (e.g. the dimension is not applicable).
func makeDimension(used float64, limit *float64, nextRefresh int64) *QuotaDimension {
	remaining := 0.0
	if limit != nil {
		remaining = *limit - used
	}
	return &QuotaDimension{
		Settled:     used,
		Unlimited:   limit == nil,
		OverLimit:   limit != nil && used > *limit,
		Used:        used,
		Limit:       limit,
		Remaining:   remaining,
		NextRefresh: nextRefresh,
	}
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// mergeMetadataReason records a revoke reason into the subscription's metadata
// without corrupting an existing opaque payload. It only injects the reason when
// metadata is empty or a JSON object; otherwise the original value is preserved.
func mergeMetadataReason(metadata, reason string) string {
	if reason == "" {
		return metadata
	}
	trimmed := strings.TrimSpace(metadata)
	if trimmed == "" {
		if b, err := jsonx.Marshal(map[string]string{"revoke_reason": reason}); err == nil {
			return string(b)
		}
		return metadata
	}
	var obj map[string]jsonx.RawMessage
	if err := jsonx.Unmarshal([]byte(trimmed), &obj); err != nil || obj == nil {
		// Not a JSON object we can safely extend; leave it untouched.
		return metadata
	}
	if b, err := jsonx.Marshal(reason); err == nil {
		obj["revoke_reason"] = b
		if merged, err := jsonx.Marshal(obj); err == nil {
			return string(merged)
		}
	}
	return metadata
}

func mergeSubscriptionMetadata(existing, next string) string {
	if strings.TrimSpace(next) == "" {
		return existing
	}
	if strings.TrimSpace(existing) == "" {
		return next
	}
	return next
}

func (uc *SubscriptionUsecase) GetInTx(ctx context.Context, tx Tx, id int64) (*UserSubscription, error) {
	return uc.repo.GetByIDInTx(ctx, tx, id)
}
func (uc *SubscriptionUsecase) ChangeSubscriptionInTx(ctx context.Context, tx Tx, req ChangeRequest) (*ChangeResult, error) {
	return uc.changeSubscription(ctx, tx, req)
}
