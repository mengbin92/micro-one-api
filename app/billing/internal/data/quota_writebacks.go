package data

import (
	"context"
	"time"

	"micro-one-api/app/billing/internal/biz"
	subscriptionbiz "micro-one-api/domain/subscription/biz"
)

type quotaWritebackModel biz.QuotaWriteback

func (quotaWritebackModel) TableName() string { return "billing_quota_writebacks" }

func NewQuotaWritebackRepo(d *Data) biz.QuotaWritebackRepo {
	return &reservationRepo{data: d}
}

func (r *reservationRepo) InsertQuotaWriteback(ctx context.Context, tx subscriptionbiz.Tx, item biz.QuotaWriteback) error {
	row := quotaWritebackModel(item)
	return txDB(tx).WithContext(ctx).Create(&row).Error
}

func (r *reservationRepo) ClaimQuotaWriteback(ctx context.Context, now time.Time) (*biz.QuotaWriteback, error) {
	db := r.data.db.WithContext(ctx)
	var row quotaWritebackModel
	candidate := db.Where("next_attempt <= ?", now.Unix()).Order("next_attempt, reservation_id").Limit(1).Find(&row)
	if candidate.Error != nil || candidate.RowsAffected == 0 {
		return nil, candidate.Error
	}
	lease := now.Add(time.Minute).Unix()
	result := db.Model(&quotaWritebackModel{}).
		Where("reservation_id = ? AND next_attempt = ?", row.ReservationID, row.NextAttempt).
		Update("next_attempt", lease)
	if result.Error != nil || result.RowsAffected != 1 {
		return nil, result.Error
	}
	row.NextAttempt = lease
	writeback := biz.QuotaWriteback(row)
	return &writeback, nil
}

func (r *reservationRepo) AcknowledgeQuotaWriteback(ctx context.Context, w biz.QuotaWriteback) error {
	return r.data.db.WithContext(ctx).Where("reservation_id = ? AND next_attempt = ?", w.ReservationID, w.NextAttempt).
		Delete(&quotaWritebackModel{}).Error
}
