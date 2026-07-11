package user

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"vblog-stage1-book-api/internal/pkg/apperror"
	"vblog-stage1-book-api/internal/pkg/password"
)

const (
	DefaultPage     = 1
	DefaultPageSize = 10
	MaxPageSize     = 100
	// bcrypt.GenerateFromPassword 会拒绝超过 72 字节的密码。
	MaxBcryptPasswordBytes = 72
)

type Service struct {
	repo Repository
	log  *slog.Logger
}

func NewService(repo Repository, log *slog.Logger) *Service {
	return &Service{
		repo: repo,
		log:  log,
	}
}

// FindByUsername 为 Auth 等内部模块提供用户凭据查询。
func (s *Service) FindByUsername(ctx context.Context, username string) (User, error) {
	return s.repo.GetByUsername(ctx, strings.TrimSpace(username))
}

// FindByID 为 Auth 等内部模块提供用户状态查询。
func (s *Service) FindByID(ctx context.Context, id uint) (User, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *Service) Create(ctx context.Context, req CreateUserRequest) (UserResponse, error) {
	username := strings.TrimSpace(req.Username)
	displayName := strings.TrimSpace(req.DisplayName)
	email := strings.TrimSpace(req.Email)
	phone := strings.TrimSpace(req.Phone)

	if err := validateCreateUserInput(username, req.Password, displayName); err != nil {
		return UserResponse{}, err
	}

	exists, err := s.repo.ExistsUsername(ctx, username)
	if err != nil {
		return UserResponse{}, err
	}
	if exists {
		return UserResponse{}, apperror.Conflict("username already exists")
	}

	passwordHash, err := password.Hash(req.Password)
	if err != nil {
		return UserResponse{}, err
	}

	item := User{
		Username:     username,
		PasswordHash: passwordHash,
		DisplayName:  displayName,
		Email:        email,
		Phone:        phone,
		Status:       UserStatusActive,
	}

	created, err := s.repo.Create(ctx, item)
	if err != nil {
		return UserResponse{}, mapRepoError(err)
	}

	s.log.Info("user created", "id", created.ID, "username", created.Username)
	return created.ToResponse(), nil
}

func (s *Service) Get(ctx context.Context, id uint) (UserResponse, error) {
	item, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return UserResponse{}, mapRepoError(err)
	}
	return item.ToResponse(), nil
}

func (s *Service) List(ctx context.Context, query ListUsersQuery) (ListUsersResponse, error) {
	query.Page = normalizePage(query.Page)
	query.PageSize = normalizePageSize(query.PageSize)
	query.Status = strings.TrimSpace(query.Status)
	query.Keyword = strings.TrimSpace(query.Keyword)

	if query.Status != "" && !isValidUserStatus(query.Status) {
		return ListUsersResponse{}, apperror.BadRequest("invalid user status")
	}

	items, total, err := s.repo.List(ctx, query)
	if err != nil {
		return ListUsersResponse{}, err
	}

	result := make([]UserResponse, 0, len(items))
	for _, item := range items {
		result = append(result, item.ToResponse())
	}

	return ListUsersResponse{
		Items:    result,
		Total:    total,
		Page:     query.Page,
		PageSize: query.PageSize,
	}, nil
}

func (s *Service) Update(ctx context.Context, id uint, req UpdateUserRequest) (UserResponse, error) {
	item, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return UserResponse{}, mapRepoError(err)
	}

	if req.DisplayName != nil {
		displayName := strings.TrimSpace(*req.DisplayName)
		if displayName == "" {
			return UserResponse{}, apperror.BadRequest("display_name is required")
		}
		item.DisplayName = displayName
	}
	if req.Email != nil {
		item.Email = strings.TrimSpace(*req.Email)
	}
	if req.Phone != nil {
		item.Phone = strings.TrimSpace(*req.Phone)
	}

	updated, err := s.repo.Update(ctx, item)
	if err != nil {
		return UserResponse{}, mapRepoError(err)
	}

	s.log.Info("user updated", "id", updated.ID)
	return updated.ToResponse(), nil
}

func (s *Service) ChangeStatus(ctx context.Context, id uint, req ChangeUserStatusRequest) (UserResponse, error) {
	status := strings.TrimSpace(req.Status)
	if !isValidUserStatus(status) {
		return UserResponse{}, apperror.BadRequest("invalid user status")
	}

	item, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return UserResponse{}, mapRepoError(err)
	}
	if item.Status == status {
		return UserResponse{}, apperror.Conflict("user already in this status")
	}

	updated, err := s.repo.ChangeStatus(ctx, id, status)
	if err != nil {
		return UserResponse{}, mapRepoError(err)
	}

	s.log.Info("user status changed", "id", updated.ID, "status", updated.Status)
	return updated.ToResponse(), nil
}

func mapRepoError(err error) error {
	if errors.Is(err, ErrUserNotFound) {
		return apperror.NotFound("user not found")
	}
	if errors.Is(err, ErrUserConflict) {
		return apperror.Conflict("username already exists")
	}
	return err
}

func normalizePage(page int) int {
	if page <= 0 {
		return DefaultPage
	}
	return page
}

func normalizePageSize(pageSize int) int {
	if pageSize <= 0 {
		return DefaultPageSize
	}
	if pageSize > MaxPageSize {
		return MaxPageSize
	}
	return pageSize
}

func validateCreateUserInput(username, passwordValue, displayName string) error {
	if username == "" {
		return apperror.BadRequest("username is required")
	}
	if len([]rune(username)) < 3 {
		return apperror.BadRequest("username length must be at least 3")
	}
	if strings.TrimSpace(passwordValue) == "" {
		return apperror.BadRequest("password is required")
	}
	if len(passwordValue) < 6 {
		return apperror.BadRequest("password length must be at least 6")
	}
	if len([]byte(passwordValue)) > MaxBcryptPasswordBytes {
		return apperror.BadRequest("password must not exceed 72 bytes")
	}
	if displayName == "" {
		return apperror.BadRequest("display_name is required")
	}
	return nil
}

func isValidUserStatus(status string) bool {
	switch status {
	case UserStatusActive, UserStatusDisabled, UserStatusLocked:
		return true
	default:
		return false
	}
}
