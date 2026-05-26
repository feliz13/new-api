package controller

// [TT-PATCH] 此文件为 TT 项目新增，上游 new-api 不包含此文件。
// Token 预算管理 API + 自助查询 API。

import (
	"net/http"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
)

type budgetRequest struct {
	CreditLimit  int64 `json:"credit_limit"`
	ResetSeconds int   `json:"reset_seconds"`
	StartHour    int   `json:"start_hour"`
}

type budgetResponse struct {
	TokenId         int    `json:"token_id"`
	CreditLimit     int64  `json:"credit_limit"`
	ResetSeconds    int    `json:"reset_seconds"`
	StartHour       int    `json:"start_hour"`
	PeriodUsed      int64  `json:"period_used"`
	PeriodStart     int64  `json:"period_start"`
	PeriodEnd       int64  `json:"period_end"`
	PeriodRemaining int64  `json:"period_remaining"`
	PeriodPct       int    `json:"period_pct"`
	ResetInSeconds  int64  `json:"reset_in_seconds"`
}

func buildBudgetResponse(b *model.TokenBudget) *budgetResponse {
	now := time.Now().Unix()
	remaining := b.CreditLimit - b.PeriodUsed
	if remaining < 0 || b.CreditLimit < 0 {
		remaining = 0
	}
	pct := 0
	if b.CreditLimit > 0 {
		pct = int(b.PeriodUsed * 100 / b.CreditLimit)
		if pct > 100 {
			pct = 100
		}
	}
	resetIn := b.PeriodEnd - now
	if resetIn < 0 || b.ResetSeconds <= 0 {
		resetIn = 0
	}
	return &budgetResponse{
		TokenId:         b.TokenId,
		CreditLimit:     b.CreditLimit,
		ResetSeconds:    b.ResetSeconds,
		StartHour:       b.StartHour,
		PeriodUsed:      b.PeriodUsed,
		PeriodStart:     b.PeriodStart,
		PeriodEnd:       b.PeriodEnd,
		PeriodRemaining: remaining,
		PeriodPct:       pct,
		ResetInSeconds:  resetIn,
	}
}

// GetTokenBudget 查询指定 token 的预算配置。
// GET /api/token/:id/budget （UserAuth）
func GetTokenBudget(c *gin.Context) {
	idStr := c.Param("id")
	tokenId, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid token id"})
		return
	}

	userId := c.GetInt("id")
	token, err := model.GetTokenById(tokenId)
	if err != nil || token.UserId != userId {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "token not found"})
		return
	}

	b, err := model.GetTokenBudget(tokenId)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	if b == nil {
		c.JSON(http.StatusOK, gin.H{"success": true, "data": nil})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": buildBudgetResponse(b)})
}

// UpdateTokenBudget 创建或更新指定 token 的预算配置。
// PUT /api/token/:id/budget （UserAuth）
func UpdateTokenBudget(c *gin.Context) {
	idStr := c.Param("id")
	tokenId, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid token id"})
		return
	}

	userId := c.GetInt("id")
	token, err := model.GetTokenById(tokenId)
	if err != nil || token.UserId != userId {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "token not found"})
		return
	}

	var req budgetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid request body"})
		return
	}

	if req.CreditLimit == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "credit_limit is required (use -1 for unlimited)"})
		return
	}

	if !operation_setting.IsValidResetPeriod(req.ResetSeconds) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid reset_seconds, not in allowed list"})
		return
	}

	if req.ResetSeconds > 0 && !operation_setting.IsValidStartHour(req.StartHour) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid start_hour, not in allowed list"})
		return
	}

	now := time.Now()
	periodStart, periodEnd := model.CalcPeriodWindow(now, req.ResetSeconds, req.StartHour)

	existing, _ := model.GetTokenBudget(tokenId)

	b := &model.TokenBudget{
		TokenId:      tokenId,
		CreditLimit:  req.CreditLimit,
		ResetSeconds: req.ResetSeconds,
		StartHour:    req.StartHour,
		PeriodUsed:   0,
		PeriodStart:  periodStart,
		PeriodEnd:    periodEnd,
		UpdatedAt:    common.GetTimestamp(),
	}

	// 如果周期配置没变，保留当前周期的 used 计数
	if existing != nil &&
		existing.ResetSeconds == req.ResetSeconds &&
		existing.StartHour == req.StartHour {
		b.PeriodUsed = existing.PeriodUsed
		b.PeriodStart = existing.PeriodStart
		b.PeriodEnd = existing.PeriodEnd
	}

	if err := model.UpsertTokenBudget(b); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": buildBudgetResponse(b)})
}

// DeleteTokenBudgetHandler 删除指定 token 的预算配置。
// DELETE /api/token/:id/budget （UserAuth）
func DeleteTokenBudgetHandler(c *gin.Context) {
	idStr := c.Param("id")
	tokenId, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid token id"})
		return
	}

	userId := c.GetInt("id")
	token, err := model.GetTokenById(tokenId)
	if err != nil || token.UserId != userId {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "token not found"})
		return
	}

	if err := model.DeleteTokenBudget(tokenId); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "budget deleted"})
}

// GetBudgetSelf 自助查询当前 Key 的预算状态。
// GET /api/budget/self （TokenAuthReadOnly，用 Bearer Key 鉴权）
func GetBudgetSelf(c *gin.Context) {
	tokenId := c.GetInt("token_id")
	if tokenId == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return
	}

	b, err := model.GetTokenBudget(tokenId)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if b == nil {
		c.JSON(http.StatusOK, gin.H{
			"has_budget": false,
		})
		return
	}

	// Lazy reset if period expired
	now := time.Now()
	if b.ResetSeconds > 0 && now.Unix() >= b.PeriodEnd {
		b.ResetPeriod(now)
		_ = model.UpsertTokenBudget(b)
	}

	resp := buildBudgetResponse(b)
	c.JSON(http.StatusOK, gin.H{
		"has_budget":       true,
		"credit_limit":     resp.CreditLimit,
		"reset_seconds":    resp.ResetSeconds,
		"start_hour":       resp.StartHour,
		"period_used":      resp.PeriodUsed,
		"period_remaining": resp.PeriodRemaining,
		"period_pct":       resp.PeriodPct,
		"period_start":     resp.PeriodStart,
		"period_end":       resp.PeriodEnd,
		"reset_in_seconds": resp.ResetInSeconds,
	})
}

// GetBudgetOptions 返回管理员配置的可选周期和起始时刻。
// GET /api/budget/options （公开，无需鉴权）
func GetBudgetOptions(c *gin.Context) {
	setting := operation_setting.GetBudgetSetting()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"reset_periods": setting.ResetPeriods,
			"start_hours":   setting.StartHours,
		},
	})
}
