package services

import (
	"cashflow_gin/api"
	"cashflow_gin/models"
	"cashflow_gin/repository"
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

type p1WalletRepo struct {
	repository.WalletRepository
	wallets         map[uuid.UUID]*models.Wallet
	transferExpense *models.Transaction
	transferIncome  *models.Transaction
}

func (r *p1WalletRepo) FindByID(_ context.Context, id uuid.UUID) (*models.Wallet, error) {
	return r.wallets[id], nil
}
func (r *p1WalletRepo) TransferBalance(_ context.Context, expenseTrx, incomeTrx *models.Transaction) error {
	r.transferExpense = expenseTrx
	r.transferIncome = incomeTrx
	return nil
}

type p1CatRepo struct {
	repository.CategoryRepository
}

func (r *p1CatRepo) FindTransferCategory(_ context.Context, name string, catType models.CategoryType, _ uuid.UUID) (*models.Category, error) {
	return &models.Category{Base: models.Base{ID: uuid.New()}, Name: name, Type: catType}, nil
}

type p1TxRepo struct {
	repository.TransactionRepository
	capturedSortBy string
}

func (r *p1TxRepo) GetTransactionsByWallet(_ context.Context, _, _ uuid.UUID, _, _ time.Time, _, _ int, _, sortBy, _ string) ([]models.Transaction, int64, error) {
	r.capturedSortBy = sortBy
	return nil, 0, nil
}

func TestTransferBalance_SetsIsTransferTrue(t *testing.T) {
	userID := uuid.New()
	fromID := uuid.New()
	toID := uuid.New()

	wRepo := &p1WalletRepo{
		wallets: map[uuid.UUID]*models.Wallet{
			fromID: {Base: models.Base{ID: fromID}, UserID: &userID, Balance: 500000},
			toID:   {Base: models.Base{ID: toID}, UserID: &userID, Balance: 100000},
		},
	}
	svc := NewWalletService(wRepo, nil, &p1CatRepo{})

	if err := svc.TransferBalance(context.Background(), userID, fromID, toID, 150000, "pindah tabungan"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if wRepo.transferExpense == nil || !wRepo.transferExpense.IsTransfer {
		t.Fatal("expected expenseTrx.IsTransfer == true")
	}
	if wRepo.transferIncome == nil || !wRepo.transferIncome.IsTransfer {
		t.Fatal("expected incomeTrx.IsTransfer == true")
	}
}

func TestGetTransactionsByWallet_AllowsUpdatedAtAndCreatedAtSort(t *testing.T) {
	txRepo := &p1TxRepo{}
	svc := NewTransactionService(txRepo, nil, nil, nil, nil, nil)

	for _, col := range []string{"updated_at", "created_at"} {
		sortBy := col
		if _, _, err := svc.GetTransactionsByWallet(context.Background(), uuid.New(), uuid.New(), api.GetWalletTransactionsParams{SortBy: &sortBy}, 1, 10, 0); err != nil {
			t.Fatalf("expected %s to be allowed, got error: %v", col, err)
		}
		if txRepo.capturedSortBy != col {
			t.Fatalf("expected captured sortBy %s, got %s", col, txRepo.capturedSortBy)
		}
	}

	invalid := "update_at"
	if _, _, err := svc.GetTransactionsByWallet(context.Background(), uuid.New(), uuid.New(), api.GetWalletTransactionsParams{SortBy: &invalid}, 1, 10, 0); err == nil {
		t.Fatal("expected invalid sort_by column to be rejected")
	}
}
