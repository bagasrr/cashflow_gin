package handler

import (
	"cashflow_gin/api"
	"cashflow_gin/models"
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

type stubDashboardService struct {
	summary *models.CashflowSummary
}

func (s *stubDashboardService) GetSummary(_ context.Context, _ uuid.UUID, _ api.GetDashboardSummaryParams) (*models.CashflowSummary, error) {
	return s.summary, nil
}

func TestGetDashboardSummary_InvestmentNotSubtractedFromCashflow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("user_id", uuid.New().String())
	c.Set("user_role", "3")

	h := &DashboardAPI{
		Service: &stubDashboardService{
			summary: &models.CashflowSummary{
				TotalInflow:     1000000,
				TotalOutflow:    400000,
				TotalInvestment: 200000,
			},
		},
	}

	today := openapi_types.Date{Time: time.Now()}
	res, err := h.GetDashboardSummary(c, api.GetDashboardSummaryRequestObject{
		Params: api.GetDashboardSummaryParams{
			StartDate: today,
			EndDate:   today,
			WalletId:  uuid.New().String(),
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	okRes, ok := res.(api.GetDashboardSummary200JSONResponse)
	if !ok || okRes.Data == nil {
		t.Fatalf("expected 200 response with data, got %T", res)
	}
	if okRes.Data.TotalCashflow != 600000 {
		t.Fatalf("expected TotalCashflow 600000 (inflow - outflow), got %v", okRes.Data.TotalCashflow)
	}
	if okRes.Data.TotalInvestment != 200000 {
		t.Fatalf("expected TotalInvestment 200000, got %v", okRes.Data.TotalInvestment)
	}
}
