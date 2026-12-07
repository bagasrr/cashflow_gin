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

type stubTxRepo struct {
	repository.TransactionRepository
	tx          *models.Transaction
	deletedID   uuid.UUID
	deletedDelt int64
	bulkCalled  bool
	bulkTxs     []models.Transaction
	isOwner     bool
}

func (s *stubTxRepo) FindByID(_ context.Context, _ uuid.UUID) (*models.Transaction, error) {
	return s.tx, nil
}
func (s *stubTxRepo) SoftDeleteTransaction(_ context.Context, id uuid.UUID, delta int64, _ uuid.UUID) error {
	s.deletedID = id
	s.deletedDelt = delta
	return nil
}
func (s *stubTxRepo) ExecuteBulkImport(_ context.Context, txs []models.Transaction) error {
	s.bulkCalled = true
	s.bulkTxs = txs
	return nil
}
func (s *stubTxRepo) IsOwner(_ context.Context, _ uuid.UUID, _ string) bool {
	return s.isOwner
}

type stubUserRepo struct {
	repository.UserRepository
	user    *models.User
	isAdmin bool
}

func (s *stubUserRepo) FindMyProfile(_ context.Context, _ uuid.UUID) (*models.User, error) {
	return s.user, nil
}
func (s *stubUserRepo) IsRoleAdmin(_ context.Context, _ uuid.UUID) (bool, error) {
	return s.isAdmin, nil
}

type stubWalletRepo struct {
	repository.WalletRepository
	wallets       map[uuid.UUID]*models.Wallet
	balancesCalls int
	lastImpacts   map[uuid.UUID]int64
}

func (s *stubWalletRepo) FindByID(_ context.Context, id uuid.UUID) (*models.Wallet, error) {
	if w, ok := s.wallets[id]; ok {
		return w, nil
	}
	return nil, context.DeadlineExceeded
}
func (s *stubWalletRepo) CreateWallet(_ context.Context, w models.Wallet) (*models.Wallet, error) {
	return &w, nil
}
func (s *stubWalletRepo) UpdateBalances(_ context.Context, impacts map[uuid.UUID]int64) error {
	s.balancesCalls++
	s.lastImpacts = impacts
	return nil
}

type stubGroupRepo struct {
	repository.GroupRepository
	isAdmin  bool
	isMember bool
}

func (s *stubGroupRepo) IsGroupAdmin(_ context.Context, _, _ uuid.UUID) (bool, error) {
	return s.isAdmin, nil
}
func (s *stubGroupRepo) IsGroupMember(_ context.Context, _, _ uuid.UUID) (bool, error) {
	return s.isMember, nil
}
func (s *stubGroupRepo) IsGroupWallet(_ context.Context, _ uuid.UUID) (bool, uuid.UUID, error) {
	return false, uuid.Nil, nil
}
func (s *stubGroupRepo) GetGroupByID(_ context.Context, id uuid.UUID) (*models.Group, error) {
	return &models.Group{Base: models.Base{ID: id}, Name: "Test"}, nil
}

type stubCatRepo struct {
	repository.CategoryRepository
	cat      *models.Category
	existing []models.Category
}

func (s *stubCatRepo) FindByID(_ context.Context, _ uuid.UUID) (*models.Category, error) {
	return s.cat, nil
}
func (s *stubCatRepo) GetCategoriesByNames(_ context.Context, _ uuid.UUID, _ []string) ([]models.Category, error) {
	return s.existing, nil
}
func (s *stubCatRepo) CreateCategoriesBatch(_ context.Context, _ []models.Category) error {
	return nil
}
func (s *stubCatRepo) Update(_ context.Context, c *models.Category) (*models.Category, error) {
	return c, nil
}

type stubTxManager struct{}

func (s *stubTxManager) WithTransaction(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type stubAuthRepo struct {
	repository.AuthRepository
	resetCalled bool
}

func (s *stubAuthRepo) UpdatePassword(_ context.Context, _ *models.User) error {
	s.resetCalled = true
	return nil
}

func TestSoftDeleteTransaction_BalanceDelta(t *testing.T) {
	userID := uuid.New()
	walletID := uuid.New()
	trxID := uuid.New()

	cases := []struct {
		name     string
		catType  models.CategoryType
		amount   int64
		expected int64
	}{
		{"expense refunds positive", models.CategoryExpense, 50000, 50000},
		{"investment refunds positive", models.CategoryInvestment, 75000, 75000},
		{"income reverses negative", models.CategoryIncome, 100000, -100000},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			txRepo := &stubTxRepo{
				tx: &models.Transaction{
					Base:     models.Base{ID: trxID},
					UserID:   userID,
					WalletID: walletID,
					Amount:   tc.amount,
					Category: models.Category{Type: tc.catType},
				},
			}
			svc := NewTransactionService(txRepo, nil, &stubUserRepo{user: &models.User{Base: models.Base{ID: userID}}}, nil, nil, nil)
			if err := svc.SoftDeleteTransaction(context.Background(), userID, trxID); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if txRepo.deletedDelt != tc.expected {
				t.Fatalf("expected delta %d, got %d", tc.expected, txRepo.deletedDelt)
			}
		})
	}
}

func TestBulkImportTransactions_RejectsForeignWalletIDOR(t *testing.T) {
	callerID := uuid.New()
	otherOwnerID := uuid.New()
	foreignWalletID := uuid.New()

	txRepo := &stubTxRepo{}
	walletRepo := &stubWalletRepo{
		wallets: map[uuid.UUID]*models.Wallet{
			foreignWalletID: {Base: models.Base{ID: foreignWalletID}, UserID: &otherOwnerID},
		},
	}
	svc := NewTransactionService(txRepo, &stubCatRepo{}, nil, &stubGroupRepo{}, walletRepo, &stubTxManager{})

	err := svc.BulkImportTransactions(context.Background(), callerID, []api.BulkTransactionItemReq{
		{
			WalletId:     foreignWalletID,
			Title:        "Hijack",
			Amount:       10000,
			CategoryName: "Food",
			CategoryType: api.BulkTransactionItemReqCategoryTypeEXPENSE,
			Date:         time.Now(),
		},
	})
	if err == nil {
		t.Fatal("expected unauthorized error for foreign wallet")
	}
	if txRepo.bulkCalled || walletRepo.balancesCalls > 0 {
		t.Fatal("expected no bulk insert or balance update on IDOR rejection")
	}
}

func TestBulkImportTransactions_StoresPositiveAmount(t *testing.T) {
	ownerID := uuid.New()
	walletID := uuid.New()
	catID := uuid.New()

	txRepo := &stubTxRepo{}
	walletRepo := &stubWalletRepo{
		wallets: map[uuid.UUID]*models.Wallet{
			walletID: {Base: models.Base{ID: walletID}, UserID: &ownerID},
		},
	}
	catRepo := &stubCatRepo{
		existing: []models.Category{{Base: models.Base{ID: catID}, Name: "Food", Type: models.CategoryExpense}},
	}
	svc := NewTransactionService(txRepo, catRepo, nil, &stubGroupRepo{}, walletRepo, &stubTxManager{})

	err := svc.BulkImportTransactions(context.Background(), ownerID, []api.BulkTransactionItemReq{
		{
			WalletId:     walletID,
			Title:        "Lunch",
			Amount:       -25000,
			CategoryName: "Food",
			CategoryType: api.BulkTransactionItemReqCategoryTypeEXPENSE,
			Date:         time.Now(),
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(txRepo.bulkTxs) != 1 || txRepo.bulkTxs[0].Amount != 25000 {
		t.Fatalf("expected positive stored amount 25000, got %+v", txRepo.bulkTxs)
	}
	if walletRepo.lastImpacts[walletID] != -25000 {
		t.Fatalf("expected wallet impact -25000, got %d", walletRepo.lastImpacts[walletID])
	}
}

func TestCreateTransaction_RejectsForeignCategory(t *testing.T) {
	callerID := uuid.New()
	otherID := uuid.New()
	walletID := uuid.New()
	catID := uuid.New()

	svc := NewTransactionService(
		&stubTxRepo{isOwner: true},
		&stubCatRepo{cat: &models.Category{Base: models.Base{ID: catID}, UserID: &otherID, Type: models.CategoryExpense}},
		nil,
		&stubGroupRepo{},
		&stubWalletRepo{wallets: map[uuid.UUID]*models.Wallet{walletID: {Base: models.Base{ID: walletID}, UserID: &callerID}}},
		nil,
	)

	_, err := svc.Create(context.Background(), callerID, api.CreateTransactionReq{
		WalletId:   walletID.String(),
		CategoryId: catID.String(),
		Title:      "Test",
		Amount:     1000,
		Date:       time.Now(),
	})
	if err == nil {
		t.Fatal("expected error when using another user's category")
	}
}

func TestForgotPassword_Disabled(t *testing.T) {
	authRepo := &stubAuthRepo{}
	svc := NewAuthService(authRepo)
	if err := svc.ForgotPassword(context.Background(), "victim@example.com", "hacked123"); err == nil {
		t.Fatal("expected forgot password to fail while disabled")
	}
	if authRepo.resetCalled {
		t.Fatal("expected UpdatePassword not to be called")
	}
}

func TestCreateGroupWallet_RequiresGroupAdmin(t *testing.T) {
	groupID := uuid.New()
	svc := NewWalletService(&stubWalletRepo{}, &stubGroupRepo{isAdmin: false}, nil)
	_, err := svc.CreateGroupWallet(context.Background(), uuid.New(), models.Wallet{GroupID: &groupID, Name: "Shared"})
	if err == nil {
		t.Fatal("expected non-admin group wallet creation to fail")
	}
}

func TestGetGroupByID_RequiresMembershipOrAdmin(t *testing.T) {
	groupID := uuid.New()
	userID := uuid.New()
	svc := NewGroupService(&stubGroupRepo{isMember: false})

	if _, err := svc.GetGroupByID(context.Background(), userID, models.RoleUser, groupID); err == nil {
		t.Fatal("expected non-member to be rejected")
	}
	if _, err := svc.GetGroupByID(context.Background(), userID, models.RoleAdmin, groupID); err != nil {
		t.Fatalf("expected system admin to be allowed, got: %v", err)
	}
}

func TestCategoryUpdateById_BlocksNonAdminOnSystemCategory(t *testing.T) {
	catID := uuid.New()
	userID := uuid.New()
	svc := NewCategoryService(
		&stubCatRepo{cat: &models.Category{Base: models.Base{ID: catID}, UserID: nil, GroupID: nil}},
		&stubGroupRepo{},
		&stubUserRepo{isAdmin: false},
	)

	_, err := svc.UpdateById(context.Background(), userID, catID, api.UpdateCategoryReq{Name: "Hacked", Type: "EXPENSE"})
	if err == nil {
		t.Fatal("expected non-admin update on system category to be rejected")
	}
}
