package usecase

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	"2026_2_PinPals/auth_service/domain"
	"2026_2_PinPals/pkg/birthdate"

	"golang.org/x/crypto/bcrypt"
)

type UserRepository interface {
	CreateUser(
		ctx context.Context,
		user domain.RegisterInput,
		passwordHash string,
	) (domain.User, error)

	GetUserWithPasswordHash(
		ctx context.Context,
		userTag string,
	) (domain.User, string, error)
}

type Service struct {
	repository UserRepository
}

func NewService(repository UserRepository) *Service {
	return &Service{repository: repository}
}

func (s *Service) Register(ctx context.Context, input domain.RegisterInput) (domain.User, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.UserTag = strings.TrimSpace(input.UserTag)

	if err := validateRegisterInput(input, time.Now()); err != nil {
		return domain.User{}, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return domain.User{}, err
	}

	return s.repository.CreateUser(ctx, input, string(hash))
}

func (s *Service) Login(ctx context.Context, input domain.LoginInput) (domain.User, error) {
	input.UserTag = strings.TrimSpace(input.UserTag)
	if input.UserTag == "" || input.Password == "" {
		return domain.User{}, domain.ErrValidation
	}

	user, passwordHash, err := s.repository.GetUserWithPasswordHash(ctx, input.UserTag)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.User{}, domain.ErrInvalidCredentials
		}
		return domain.User{}, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(input.Password)); err != nil {
		return domain.User{}, domain.ErrInvalidCredentials
	}

	return user, nil
}

func validateRegisterInput(input domain.RegisterInput, now time.Time) error {
	fields := make(map[string]string)

	if input.Name == "" {
		fields["name"] = domain.ValidationRequired
	} else if len(input.Name) > 255 {
		fields["name"] = domain.ValidationTooLong
	}

	if input.UserTag == "" {
		fields["user_tag"] = domain.ValidationRequired
	} else if len(input.UserTag) > 64 {
		fields["user_tag"] = domain.ValidationTooLong
	}

	if input.BirthDate.IsZero() {
		fields["birth_date"] = domain.ValidationRequired
	} else if err := birthdate.Validate(input.BirthDate, now); err != nil {
		fields["birth_date"] = err.Error()
	}

	if input.Password == "" {
		fields["password"] = domain.ValidationRequired
	} else {
		switch {
		case len(input.Password) < 8:
			fields["password"] = domain.ValidationTooShort
		case !hasLetter(input.Password):
			fields["password"] = domain.ValidationMustContainLetter
		}
	}

	if len(fields) > 0 {
		return &domain.ValidationErrors{Fields: fields}
	}

	return nil
}

func hasLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}
