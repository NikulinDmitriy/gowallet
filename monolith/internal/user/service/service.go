package service

import (
	"context"
	"fmt"
	"net/http"
	"time"
	
	"github.com/DmitriyNikulin/gowallet/monolith/internal/auth"
	customError "github.com/DmitriyNikulin/gowallet/monolith/internal/errors"
	"github.com/DmitriyNikulin/gowallet/monolith/internal/user/model"
	userRepo "github.com/DmitriyNikulin/gowallet/monolith/internal/user/repository"
	walletModel "github.com/DmitriyNikulin/gowallet/monolith/internal/wallet/model"
	walletRepo "github.com/DmitriyNikulin/gowallet/monolith/internal/wallet/repository"
	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"
)

type UserService interface {
	Register(ctx context.Context, req model.CreatedUserRequest) (*model.User, error)
	GetProfile(ctx context.Context, id string) (*model.User, error)
	UpdateProfile(ctx context.Context, id string, req model.UpdateUserRequest) (*model.User, error)
	Login(ctx context.Context, req model.LoginRequest) (*model.LoginResponse, error)
}

type userService struct {
	db         *sqlx.DB
	userRepo   userRepo.UserRepository
	walletRepo walletRepo.WalletRepository
}

func NewUserService(db *sqlx.DB, uRepo userRepo.UserRepository, wRepo walletRepo.WalletRepository) UserService {
	return &userService{db: db, userRepo: uRepo, walletRepo: wRepo}
}

func (s *userService) Register(ctx context.Context, req model.CreatedUserRequest) (*model.User, error) {
	// 1. check if the email is already registered
	existing, _ := s.userRepo.FindByEmail(ctx, req.Email)
	if existing != nil {
		return nil, customError.NewAppError(http.StatusConflict, "EMAIL_ALREADY_REGISTERED", "this email is already registered.")
	}
	
	// hash the password
	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		// return internal server error
		return nil, customError.ErrInternalServer
	}
	
	// 2. create a new user object
	user := &model.User{
		FullName:     req.FullName,
		Email:        req.Email,
		PasswordHash: string(hashedBytes),
	}
	
	// begin transaction database
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, customError.ErrInternalServer
	}
	
	// we should rollback if anything error or panic in the middle 
	defer tx.Rollback()
	
	// store user to db with a tx connection
	if err := s.userRepo.CreateTx(ctx, tx, user); err != nil {
		return nil, customError.ErrInternalServer
	}
	
	// create wallet for the user
	wallet := &walletModel.Wallet{
		UserID:   user.ID,
		Balance:  0.0,
		Currency: "USD",
		Status:   "active",
	}
	
	if err := s.walletRepo.CreateTx(ctx, tx, wallet); err != nil {
		return nil, customError.ErrInternalServer
	}
	
	// commit the transaction if all of the step success
	if err := tx.Commit(); err != nil {
		return nil, customError.ErrInternalServer
	}
	
	return s.userRepo.FindById(ctx, user.ID)
}

func (s *userService) GetProfile(ctx context.Context, id string) (*model.User, error) {
	u, err := s.userRepo.FindById(ctx, id)
	
	if err != nil {
		return nil, customError.NewAppError(http.StatusNotFound, "USER_NOT_FOUND", "user not found")
	}
	return u, nil
}

func (s *userService) UpdateProfile(ctx context.Context, id string, req model.UpdateUserRequest) (*model.User, error) {
	user, err := s.userRepo.FindById(ctx, id)
	if err != nil {
		return nil, customError.NewAppError(http.StatusNotFound, "USER_NOT_FOUND", "user not found")
	}
	user.FullName = req.FullName
	if err := s.userRepo.Update(ctx, user); err != nil {
		return nil, customError.ErrInternalServer
	}
	
	return s.userRepo.FindById(ctx, id)
}

func (s *userService) Login(ctx context.Context, req model.LoginRequest) (*model.LoginResponse, error) {
	// find by email
	user, err := s.userRepo.FindByEmail(ctx, req.Email)
	if err != nil {
		fmt.Println(err)
		return nil, customError.NewAppError(http.StatusUnauthorized, "INVALID_CREDENTIALS", "wrong email or password")
	}
	
	// verify the hash password
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return nil, customError.NewAppError(http.StatusUnauthorized, "INVALID_CREDENTIALS", "wrong email or password")
	}
	
	// generate access token 15 minutes
	accessToken, err := auth.GenerateToken(user.ID, user.Email, 15*time.Minute)
	if err != nil {
		return nil, customError.ErrInternalServer
	}
	
	// generate refresh token 7 days
	refreshToken, err := auth.GenerateToken(user.ID, user.Email, 7*24*time.Hour)
	if err != nil {
		return nil, customError.ErrInternalServer
	}
	
	// return the tokens
	return &model.LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	}, nil
	
}
