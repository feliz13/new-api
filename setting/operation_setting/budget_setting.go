package operation_setting

// [TT-PATCH] 此文件为 TT 项目新增，上游 new-api 不包含此文件。
// 管理员可配置的预算周期选项。

import "github.com/QuantumNous/new-api/setting/config"

type BudgetSetting struct {
	ResetPeriods  []int `json:"reset_periods"`   // 可选的周期长度（秒），如 [3600, 86400, 604800]
	StartHours    []int `json:"start_hours"`     // 可选的起始时刻（0-23），如 [0, 8, 20]
}

var budgetSetting = BudgetSetting{
	ResetPeriods: []int{3600, 86400, 604800, 2592000},
	StartHours:   []int{0, 8, 20},
}

func init() {
	config.GlobalConfig.Register("budget_setting", &budgetSetting)
}

func GetBudgetSetting() *BudgetSetting {
	return &budgetSetting
}

// IsValidResetPeriod 校验用户选择的周期是否在管理员允许列表中。
func IsValidResetPeriod(seconds int) bool {
	if seconds == 0 {
		return true
	}
	for _, p := range budgetSetting.ResetPeriods {
		if p == seconds {
			return true
		}
	}
	return false
}

// IsValidStartHour 校验用户选择的起始时刻是否在管理员允许列表中。
func IsValidStartHour(hour int) bool {
	for _, h := range budgetSetting.StartHours {
		if h == hour {
			return true
		}
	}
	return false
}
