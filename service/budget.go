package service

// [TT-PATCH] 此文件为 TT 项目新增，上游 new-api 不包含此文件。
// 周期预算检查与结算逻辑。

import (
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/model"
)

// CheckAndConsumePeriodBudget 在 PreConsume 阶段检查并扣减周期预算。
// 如果 token 没有预算配置或 reset_seconds==0（不重置），直接通过。
// 如果周期已过期则 lazy reset。
// 返回 nil 表示通过，非 nil 表示超额（调用方应返回 429）。
func CheckAndConsumePeriodBudget(tokenId int, quota int) error {
	b, err := model.GetTokenBudget(tokenId)
	if err != nil {
		return fmt.Errorf("failed to check period budget: %w", err)
	}
	if b == nil {
		return nil
	}
	if b.CreditLimit < 0 {
		return nil
	}
	if b.ResetSeconds <= 0 {
		// 不重置模式：只检查总量
		return model.AtomicIncreasePeriodUsed(tokenId, int64(quota), b.CreditLimit)
	}

	now := time.Now()
	if now.Unix() >= b.PeriodEnd {
		b.ResetPeriod(now)
		if err := model.UpsertTokenBudget(b); err != nil {
			return fmt.Errorf("failed to reset period budget: %w", err)
		}
	}

	if err := model.AtomicIncreasePeriodUsed(tokenId, int64(quota), b.CreditLimit); err != nil {
		return fmt.Errorf("period budget exceeded, limit: %d, reset at: %s",
			b.CreditLimit, time.Unix(b.PeriodEnd, 0).Format(time.RFC3339))
	}
	return nil
}

// SettlePeriodBudget 在结算阶段调整周期用量。
// delta = actualQuota - preConsumedQuota，正数表示追加扣减，负数表示退还。
func SettlePeriodBudget(tokenId int, delta int) {
	if delta == 0 {
		return
	}
	b, err := model.GetTokenBudget(tokenId)
	if err != nil || b == nil {
		return
	}
	if b.CreditLimit < 0 {
		return
	}
	if delta > 0 {
		_ = model.AtomicIncreasePeriodUsed(tokenId, int64(delta), b.CreditLimit)
	} else {
		_ = model.AtomicDecreasePeriodUsed(tokenId, int64(-delta))
	}
}

// RefundPeriodBudget 在请求失败时退还预扣的周期用量。
func RefundPeriodBudget(tokenId int, quota int) {
	if quota <= 0 {
		return
	}
	b, err := model.GetTokenBudget(tokenId)
	if err != nil || b == nil {
		return
	}
	if b.CreditLimit < 0 {
		return
	}
	_ = model.AtomicDecreasePeriodUsed(tokenId, int64(quota))
}
