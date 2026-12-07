package services

import (
	"cashflow_gin/api"
	"cashflow_gin/models"
	"cashflow_gin/repository"
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

type DashboardService interface {
	GetSummary(ctx context.Context, userID uuid.UUID, params api.GetDashboardSummaryParams) (*models.CashflowSummary, error)
}
type dashboardService struct {
	repo   repository.DashboardRepository
	trRepo repository.TransactionRepository
}

func NewDashboardService(r repository.DashboardRepository, trRepo repository.TransactionRepository) DashboardService {
	return &dashboardService{repo: r, trRepo: trRepo}
}
func (s *dashboardService) GetSummary(ctx context.Context, userID uuid.UUID, params api.GetDashboardSummaryParams) (*models.CashflowSummary, error) {
	walletId, err := uuid.Parse(params.WalletId)
	if err != nil {
		return nil, err
	}
	isOwner := s.trRepo.IsOwner(ctx, userID, params.WalletId)
	if !isOwner {
		return nil, errors.New("forbidden: wallet does not belong to user")
	}
	//now := time.Now()
	//endDate := now
	//
	//startDate := now.AddDate(0, 0, -30)

	parsedEnd := params.EndDate.Time
	endDate := time.Date(parsedEnd.Year(), parsedEnd.Month(), parsedEnd.Day(), 23, 59, 59, 0, parsedEnd.Location())

	parsedStart := params.StartDate.Time
	// Set ke jam 00:00:00
	startDate := time.Date(parsedStart.Year(), parsedStart.Month(), parsedStart.Day(), 0, 0, 0, 0, parsedStart.Location())

	// 4. Lempar rentang waktu yang udah absolut ke Repository
	return s.repo.GetDashboardSummary(ctx, userID, startDate, endDate, walletId)
}
