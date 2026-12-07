package services

import (
	"cashflow_gin/api"
	"cashflow_gin/models"
	"cashflow_gin/repository"
	"context"
	"errors"

	"github.com/google/uuid"
)

type CategoryService interface {
	CreateMyDefault(ctx context.Context, userId uuid.UUID, input api.CreateCategoryReq) (*models.Category, error)
	CreateSystemCategories(ctx context.Context) error
	GetAllCategories(ctx context.Context, userRole models.UserRole, limit, page int) (*[]models.Category, int64, error)
	GetSystemCategories(ctx context.Context, limit, page int) (*[]models.Category, int64, error)

	Create(ctx context.Context, userID uuid.UUID, input api.CreateCategoryReq) (*models.Category, error)
	CreateMy(ctx context.Context, userID uuid.UUID, input api.CreateCategoryReq) (*models.Category, error)
	GetMine(ctx context.Context, userID uuid.UUID, params *api.GetMyCategoriesParams) (*[]models.Category, error)

	GetById(ctx context.Context, categoryID, reqId uuid.UUID, reqRole models.UserRole) (*models.Category, error)
	UpdateById(ctx context.Context, userID, catId uuid.UUID, input api.UpdateCategoryReq) (*models.Category, error)
	DeleteById(ctx context.Context, userID, categoryID uuid.UUID) error
}

type categoryService struct {
	repo      repository.CategoryRepository
	groupRepo repository.GroupRepository
	userRepo  repository.UserRepository
}

func NewCategoryService(r repository.CategoryRepository, gr repository.GroupRepository, ur repository.UserRepository) CategoryService {
	return &categoryService{repo: r, groupRepo: gr, userRepo: ur}
}

func (s *categoryService) CreateMyDefault(ctx context.Context, userId uuid.UUID, input api.CreateCategoryReq) (*models.Category, error) {
	category := models.Category{
		Name:   input.Name,
		Type:   models.CategoryType(input.Type),
		UserID: &userId,
	}
	err := s.repo.CreateMyDefault(ctx, &category)
	if err != nil {
		return nil, err
	}

	res := &models.Category{
		Base: models.Base{
			ID: category.ID,
		},
		UserID:  category.UserID,
		GroupID: category.GroupID,
		Name:    category.Name,
		Type:    category.Type,
	}

	return res, err
}

func (s *categoryService) Create(ctx context.Context, userID uuid.UUID, input api.CreateCategoryReq) (*models.Category, error) {
	// Create
	// Cek User Role Admin atau bukan
	// Jika admin, auto buat category default ke repo
	// Jika bukan admin,
	// Apakah ada group id?
	// Jika ada, cek apakah user itu admin group tersebut?
	// Jika iya, buat category dengan group id tersebut
	// Jika tidak, return error unauthorized
	// Jika tidak ada, buat category dengan user id tersebut

	isRoleAdmin, err := s.userRepo.IsRoleAdmin(ctx, userID)
	if err != nil {
		return nil, err
	}
	var createdCategory *models.Category
	if isRoleAdmin {
		category := models.Category{
			Name:   input.Name,
			Type:   models.CategoryType(input.Type),
			UserID: nil,
		}
		createdCategory, err = s.repo.Create(ctx, &category)
		if err != nil {
			return nil, err
		}
		// res := &models.Category{
		// 	ID:      createdCategory.ID,
		// 	UserID:  createdCategory.UserID.String(),
		// 	GroupID: createdCategory.GroupID.String(),
		// 	Name:    createdCategory.Name,
		// 	Type:    createdCategory.Type,
		// }
		// return res, nil
	} else {
		category := models.Category{
			UserID: &userID,
			Name:   input.Name,
			Type:   models.CategoryType(input.Type),
		}

		if input.GroupId != nil {
			id, err := uuid.Parse(*input.GroupId)
			if err != nil {
				return nil, errors.New("invalid group id")
			}
			isGroupAdmin, err := s.groupRepo.IsGroupAdmin(ctx, id, userID)
			if err != nil {
				return nil, errors.New("failed to check group admin status")
			}
			if !isGroupAdmin {
				return nil, errors.New("unauthorized: user is not an admin of the group")
			}
			category.GroupID = &id
		}
		createdCategory, err = s.repo.Create(ctx, &category)
		if err != nil {
			return nil, err
		}

		// res := models.Category{
		// 	ID:     createdCategory.ID,
		// 	UserID: createdCategory.UserID.String(),
		// 	Name:   createdCategory.Name,
		// 	Type:   createdCategory.Type,
		// }
		// if createdCategory.GroupID != nil {
		// 	res.GroupID = createdCategory.GroupID.String()
		// }

		// return &res, nil
	}
	res := models.Category{
		Base: models.Base{
			ID: createdCategory.ID,
		},
		UserID:  createdCategory.UserID,
		GroupID: createdCategory.GroupID,
		Name:    createdCategory.Name,
		Type:    createdCategory.Type,
	}

	return &res, nil
}

func (s *categoryService) CreateSystemCategories(ctx context.Context) error {
	err := s.repo.CreateSystemCategories(ctx)
	return err
}

// Tanda tangan fungsi berubah: nambahin return 'int64' buat totalItems
func (s *categoryService) GetAllCategories(ctx context.Context, userRole models.UserRole, limit, page int) (*[]models.Category, int64, error) {
	if userRole > models.RoleModerator {
		return nil, 0, errors.New("forbidden: access is denied")
	}

	if limit <= 0 { // Langsung tangkap angka minus juga pakai <=
		limit = 10
	}
	if page <= 0 {
		page = 1
	}
	if limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit

	// Panggil Repo yang sekarang mengembalikan 3 nilai
	cat, totalItems, err := s.repo.FindAll(ctx, limit, offset)
	if err != nil {
		return nil, 0, err
	}

	// RETURN LANGSUNG. Jangan pakai looping sampah.
	return cat, totalItems, nil
}

func (s *categoryService) GetSystemCategories(ctx context.Context, limit, page int) (*[]models.Category, int64, error) {
	if limit <= 0 { // Langsung tangkap angka minus juga pakai <=
		limit = 10
	}
	if page <= 0 {
		page = 1
	}
	if limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit
	cat, totalItems, err := s.repo.GetSystemCategories(ctx, limit, offset)
	return cat, totalItems, err
}

func (s *categoryService) CreateMy(ctx context.Context, userID uuid.UUID, input api.CreateCategoryReq) (*models.Category, error) {
	category := models.Category{
		UserID: &userID,
		Name:   input.Name,
		Type:   models.CategoryType(input.Type),
	}

	if input.GroupId != nil {
		id, err := uuid.Parse(*input.GroupId)
		if err != nil {
			return nil, errors.New("invalid group id")
		}
		category.GroupID = &id
	}

	createdCategory, err := s.repo.Create(ctx, &category)
	if err != nil {
		return nil, err
	}
	return createdCategory, nil
}

func (s *categoryService) GetMine(ctx context.Context, userID uuid.UUID, params *api.GetMyCategoriesParams) (*[]models.Category, error) {

	var filterType string
	if params.Type != nil {
		// Bongkar paksa (Explicit Casting) tipe kustom menjadi string
		filterType = string(*params.Type)
	}

	categories, err := s.repo.FindByUserID(ctx, userID, filterType)
	if err != nil {
		return nil, err
	}

	return categories, nil
}

func (s *categoryService) canMutateCategory(ctx context.Context, userID uuid.UUID, cat *models.Category) (bool, error) {
	isSystemAdmin, err := s.userRepo.IsRoleAdmin(ctx, userID)
	if err != nil {
		return false, err
	}
	if isSystemAdmin {
		return true, nil
	}
	if cat.UserID == nil && cat.GroupID == nil {
		return false, nil
	}
	if cat.GroupID != nil {
		return s.groupRepo.IsGroupAdmin(ctx, *cat.GroupID, userID)
	}
	return cat.UserID != nil && *cat.UserID == userID, nil
}

func (s *categoryService) GetById(ctx context.Context, categoryID, reqId uuid.UUID, reqRole models.UserRole) (*models.Category, error) {
	category, err := s.repo.FindByID(ctx, categoryID)
	if err != nil {
		return nil, errors.New("category not found")
	}

	authorized := false
	switch {
	case category.UserID == nil && category.GroupID == nil:
		authorized = true // system category is readable by authenticated users
	case reqRole <= models.RoleModerator:
		authorized = true
	case category.GroupID != nil:
		isMember, err := s.groupRepo.IsGroupMember(ctx, *category.GroupID, reqId)
		if err != nil {
			return nil, errors.New("failed to check group membership")
		}
		authorized = isMember
	case category.UserID != nil:
		authorized = *category.UserID == reqId
	}
	if !authorized {
		return nil, errors.New("unauthorized: user is not allowed to view this category")
	}

	res := models.Category{
		Base: models.Base{
			ID: category.ID,
		},
		UserID:  category.UserID,
		GroupID: category.GroupID,
		Name:    category.Name,
		Type:    category.Type,
	}

	return &res, nil
}

func (s *categoryService) UpdateById(ctx context.Context, userID, catId uuid.UUID, input api.UpdateCategoryReq) (*models.Category, error) {
	category, err := s.repo.FindByID(ctx, catId)
	if err != nil {
		return nil, errors.New("category not found")
	}

	allowed, err := s.canMutateCategory(ctx, userID, category)
	if err != nil {
		return nil, errors.New("failed to verify category authorization")
	}
	if !allowed {
		return nil, errors.New("unauthorized: user is not allowed to update this category")
	}

	category.Name = input.Name
	category.Type = models.CategoryType(input.Type)

	if input.GroupId != nil {
		groupID, err := uuid.Parse(*input.GroupId)
		if err != nil {
			return nil, errors.New("invalid group id")
		}
		isSystemAdmin, err := s.userRepo.IsRoleAdmin(ctx, userID)
		if err != nil {
			return nil, errors.New("failed to check user role")
		}
		if !isSystemAdmin {
			isTargetGroupAdmin, err := s.groupRepo.IsGroupAdmin(ctx, groupID, userID)
			if err != nil || !isTargetGroupAdmin {
				return nil, errors.New("unauthorized: user is not an admin of the target group")
			}
		}
		category.GroupID = &groupID
	} else {
		category.GroupID = nil
	}

	updatedCategory, err := s.repo.Update(ctx, category)
	if err != nil {
		return nil, err
	}

	res := models.Category{
		Base: models.Base{
			ID: updatedCategory.ID,
		},
		UserID:  updatedCategory.UserID,
		GroupID: updatedCategory.GroupID,
		Name:    updatedCategory.Name,
		Type:    updatedCategory.Type,
	}

	return &res, nil
}

func (s *categoryService) DeleteById(ctx context.Context, userID, categoryID uuid.UUID) error {
	cat, err := s.repo.FindByID(ctx, categoryID)
	if err != nil {
		return errors.New("category not found")
	}

	allowed, err := s.canMutateCategory(ctx, userID, cat)
	if err != nil {
		return errors.New("failed to verify category authorization")
	}
	if !allowed {
		return errors.New("unauthorized: user is not allowed to delete this category")
	}

	return s.repo.Delete(ctx, cat)
}
