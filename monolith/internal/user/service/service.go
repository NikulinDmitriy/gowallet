package service

import (
	"context"
	"net/http"
	
	customError "github.com/DmitriyNikulin/gowallet/monolith/internal/errors"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/user/model"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/user/repository"
)

type UserService interface {
	Register(ctx context.Context, req model.CreatedUserRequest) (*model.User, error)
	GetProfile(ctx context.Context, id string) (*model.User, error)
	UpdateProfile(ctx context.Context, id string, req model.UpdateUserRequest) (*model.User, error)
}

type userService struct {
	repo repository.UserRepository
}

func NewUserService(repo repository.UserRepository) UserService {
	return &userService{repo: repo}
}

func (s *userService) Register(ctx context.Context, req model.CreatedUserRequest) (*model.User, error) {
	// 1. check if the email is already registered
	_, err := s.repo.FindByEmail(ctx, req.Email)
	if err != nil {
		return nil, customError.NewAppError(http.StatusConflict, "EMAIL_ALREADY_REGISTERED", "this email is already registered.")
	}
	
	// 2. create a new user object
	user := &model.User{
		FullName:     req.FullName,
		Email:        req.Email,
		PasswordHash: req.Password, // TODO: hashing password.
	}
	
	// 3. Insert into a database
	if err := s.repo.Create(ctx, user); err != nil {
		return nil, customError.ErrInternalServer
	}
	
	return s.repo.FindById(ctx, user.ID)
}

func (s *userService) GetProfile(ctx context.Context, id string) (*model.User, error) {
	u, err := s.repo.FindById(ctx, id)
	
	if err != nil {
		return nil, customError.NewAppError(http.StatusNotFound, "USER_NOT_FOUND", "user not found")
	}
	return u, nil
}

func (s *userService) UpdateProfile(ctx context.Context, id string, req model.UpdateUserRequest) (*model.User, error) {
	user, err := s.repo.FindById(ctx, id)
	if err != nil {
		return nil, customError.NewAppError(http.StatusNotFound, "USER_NOT_FOUND", "user not found")
	}
	user.FullName = req.FullName
	if err := s.repo.Update(ctx, user); err != nil {
		return nil, customError.ErrInternalServer
	}
	
	return s.repo.FindById(ctx, id)
}
