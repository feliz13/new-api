package model

import (
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// TokenBudget 令牌周期预算（独立表，不修改 Token 结构体）。
// [TT-PATCH] 此文件为 TT 项目新增，上游 new-api 不包含此文件。
type TokenBudget struct {
	TokenId      int   `json:"token_id" gorm:"primaryKey"`
	CreditLimit  int64 `json:"credit_limit"`                       // 周期预算上限（quota 单位），-1=无限
	ResetSeconds int   `json:"reset_seconds"`                      // 周期长度（秒），0=不重置
	StartHour    int   `json:"start_hour" gorm:"default:0"`        // 起始时刻（0-23）
	PeriodUsed   int64 `json:"period_used" gorm:"default:0"`       // 当前周期已用
	PeriodStart  int64 `json:"period_start"`                       // 当前周期起始时间戳
	PeriodEnd    int64 `json:"period_end"`                         // 当前周期结束时间戳
	UpdatedAt    int64 `json:"updated_at" gorm:"autoUpdateTime"`
}

func (TokenBudget) TableName() string {
	return "token_budgets"
}

// GetTokenBudget 根据 tokenId 查询预算记录，不存在返回 nil, nil。
func GetTokenBudget(tokenId int) (*TokenBudget, error) {
	var b TokenBudget
	err := DB.Where("token_id = ?", tokenId).First(&b).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get token budget: %w", err)
	}
	return &b, nil
}

// UpsertTokenBudget 创建或更新预算记录。
func UpsertTokenBudget(b *TokenBudget) error {
	b.UpdatedAt = common.GetTimestamp()
	return DB.Save(b).Error
}

// DeleteTokenBudget 删除预算记录。
func DeleteTokenBudget(tokenId int) error {
	return DB.Where("token_id = ?", tokenId).Delete(&TokenBudget{}).Error
}

// AtomicIncreasePeriodUsed 原子增加当前周期已用额度，返回增加后的值。
// 如果增加后超出 credit_limit 则不执行并返回错误。
func AtomicIncreasePeriodUsed(tokenId int, delta int64, creditLimit int64) error {
	result := DB.Model(&TokenBudget{}).
		Where("token_id = ? AND period_used + ? <= ?", tokenId, delta, creditLimit).
		Update("period_used", gorm.Expr("period_used + ?", delta))
	if result.Error != nil {
		return fmt.Errorf("failed to increase period used: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("period budget exceeded")
	}
	return nil
}

// AtomicDecreasePeriodUsed 原子减少当前周期已用额度（退款用）。
func AtomicDecreasePeriodUsed(tokenId int, delta int64) error {
	result := DB.Model(&TokenBudget{}).
		Where("token_id = ?", tokenId).
		Update("period_used", gorm.Expr("CASE WHEN period_used - ? < 0 THEN 0 ELSE period_used - ? END", delta, delta))
	return result.Error
}

// ResetPeriod 重置周期计数器并计算新的窗口边界。
func (b *TokenBudget) ResetPeriod(now time.Time) {
	b.PeriodUsed = 0
	b.PeriodStart, b.PeriodEnd = CalcPeriodWindow(now, b.ResetSeconds, b.StartHour)
}

// CalcPeriodWindow 根据当前时间、周期秒数和起始小时计算窗口。
// 找到最近的一个 <= now 的对齐点作为 period_start。
func CalcPeriodWindow(now time.Time, resetSeconds int, startHour int) (start int64, end int64) {
	if resetSeconds <= 0 {
		return 0, 0
	}

	loc := now.Location()

	if resetSeconds >= 86400 {
		// 按天对齐：找到最近的 startHour 点
		anchor := time.Date(now.Year(), now.Month(), now.Day(), startHour, 0, 0, 0, loc)
		if anchor.After(now) {
			anchor = anchor.Add(-24 * time.Hour)
		}
		// 按 resetSeconds 往前对齐
		periodDuration := time.Duration(resetSeconds) * time.Second
		elapsed := now.Sub(anchor)
		periods := int64(elapsed / periodDuration)
		periodStart := anchor.Add(time.Duration(periods) * periodDuration)
		return periodStart.Unix(), periodStart.Add(periodDuration).Unix()
	}

	// 小时级周期：以当天 startHour 为锚点
	anchor := time.Date(now.Year(), now.Month(), now.Day(), startHour, 0, 0, 0, loc)
	if anchor.After(now) {
		anchor = anchor.Add(-24 * time.Hour)
	}
	periodDuration := time.Duration(resetSeconds) * time.Second
	elapsed := now.Sub(anchor)
	periods := int64(elapsed / periodDuration)
	periodStart := anchor.Add(time.Duration(periods) * periodDuration)
	return periodStart.Unix(), periodStart.Add(periodDuration).Unix()
}
