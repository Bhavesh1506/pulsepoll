package service

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"pulsepoll-backend/internal/models"
	"pulsepoll-backend/internal/realtime"
	"pulsepoll-backend/internal/repository"

	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"golang.org/x/crypto/bcrypt"
)

type AuthService struct {
	users          repository.UserRepository
	store          realtime.RealtimeStore
	jwtSecret      []byte
	jwtExpiry      time.Duration
	rateLimitPerMn int
}

func NewAuthService(
	users repository.UserRepository,
	store realtime.RealtimeStore,
	jwtSecret string,
	jwtExpiry time.Duration,
	rateLimitPerMin int,
) *AuthService {
	return &AuthService{
		users:          users,
		store:          store,
		jwtSecret:      []byte(jwtSecret),
		jwtExpiry:      jwtExpiry,
		rateLimitPerMn: rateLimitPerMin,
	}
}

func (s *AuthService) Signup(ctx context.Context, req models.SignupRequest, clientIP string) (*models.AuthResponse, error) {
	if err := s.enforceRateLimit(ctx, clientIP); err != nil {
		return nil, err
	}

	name := strings.TrimSpace(req.Name)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	password := req.Password

	if err := validateSignupInput(name, email, password); err != nil {
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to process credentials.")
	}

	user := &models.User{
		Name:         name,
		Email:        email,
		PasswordHash: string(hash),
		CreatedAt:    time.Now().UTC(),
	}

	if err := s.users.Create(ctx, user); err != nil {
		if errors.Is(err, models.ErrEmailExists) {
			return nil, models.NewAppError(http.StatusConflict, "EMAIL_EXISTS", "An account with this email already exists.")
		}
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create account.")
	}

	token, err := s.signToken(user)
	if err != nil {
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to issue session token.")
	}

	return &models.AuthResponse{Token: token, User: *user}, nil
}

func (s *AuthService) Login(ctx context.Context, req models.LoginRequest, clientIP string) (*models.AuthResponse, error) {
	if err := s.enforceRateLimit(ctx, clientIP); err != nil {
		return nil, err
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	password := req.Password

	if !isValidEmail(email) || strings.TrimSpace(password) == "" {
		return nil, models.NewValidationError("Please provide a valid email and password.", nil)
	}

	user, err := s.users.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, models.NewAppError(http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password.")
		}
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to sign in.")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, models.NewAppError(http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password.")
	}

	token, err := s.signToken(user)
	if err != nil {
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to issue session token.")
	}

	return &models.AuthResponse{Token: token, User: *user}, nil
}

func (s *AuthService) GetMe(ctx context.Context, userID primitive.ObjectID) (*models.User, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, models.NewAppError(http.StatusUnauthorized, "UNAUTHORIZED", "Account not found.")
		}
		return nil, models.NewAppError(http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to fetch profile.")
	}
	return user, nil
}

// ParseToken verifies an HS256 JWT and returns the authenticated user's ObjectID.
func (s *AuthService) ParseToken(tokenString string) (primitive.ObjectID, error) {
	token, err := jwt.Parse(tokenString, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return s.jwtSecret, nil
	})
	if err != nil || !token.Valid {
		return primitive.NilObjectID, errors.New("invalid or expired token")
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return primitive.NilObjectID, errors.New("invalid token claims")
	}

	sub, ok := claims["sub"].(string)
	if !ok || sub == "" {
		return primitive.NilObjectID, errors.New("missing subject claim")
	}

	oid, err := primitive.ObjectIDFromHex(sub)
	if err != nil {
		return primitive.NilObjectID, errors.New("invalid subject ID")
	}
	return oid, nil
}

func (s *AuthService) signToken(user *models.User) (string, error) {
	now := time.Now().UTC()
	claims := jwt.MapClaims{
		"sub":   user.ID.Hex(),
		"email": user.Email,
		"iat":   now.Unix(),
		"exp":   now.Add(s.jwtExpiry).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.jwtSecret)
}

func (s *AuthService) enforceRateLimit(ctx context.Context, clientIP string) error {
	if s.store == nil || s.rateLimitPerMn <= 0 {
		return nil
	}
	allowed, err := s.store.CheckRateLimit(ctx, "auth", HashIP(clientIP), s.rateLimitPerMn, time.Minute)
	if err == nil && !allowed {
		return models.NewAppError(http.StatusTooManyRequests, "RATE_LIMITED", "Too many authentication attempts. Please try again in a minute.")
	}
	return nil
}

func validateSignupInput(name, email, password string) error {
	details := make(map[string]interface{})

	if len(name) < 2 || len(name) > 80 {
		details["name"] = "Name must be between 2 and 80 characters."
	}
	if !isValidEmail(email) {
		details["email"] = "Please provide a valid email address."
	}
	if len(password) < 8 || len(password) > 72 {
		details["password"] = "Password must be between 8 and 72 characters."
	} else {
		var hasLetter, hasDigit bool
		for _, r := range password {
			if unicode.IsLetter(r) {
				hasLetter = true
			}
			if unicode.IsDigit(r) {
				hasDigit = true
			}
		}
		if !hasLetter || !hasDigit {
			details["password"] = "Password must contain at least one letter and one number."
		}
	}

	if len(details) > 0 {
		return models.NewValidationError("Please fix the highlighted fields.", details)
	}
	return nil
}

func isValidEmail(email string) bool {
	if len(email) < 5 || len(email) > 254 {
		return false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}
	parts := strings.Split(email, "@")
	if len(parts) != 2 || !strings.Contains(parts[1], ".") {
		return false
	}
	return true
}
