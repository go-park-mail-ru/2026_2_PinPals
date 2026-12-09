package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"2026_2_PinPals/auth_service/domain"
	"golang.org/x/crypto/bcrypt"
)

type fakeAuthRepository struct {
	user         domain.User
	passwordHash string
	createErr    error
	getErr       error
}

func (f *fakeAuthRepository) CreateUser(_ context.Context, input domain.RegisterInput, passwordHash string) (domain.User, error) {
	if f.createErr != nil {
		return domain.User{}, f.createErr
	}
	f.user = domain.User{ID: 1, Name: input.Name, UserTag: input.UserTag, BirthDate: input.BirthDate}
	f.passwordHash = passwordHash
	return f.user, nil
}

func (f *fakeAuthRepository) GetUserWithPasswordHash(_ context.Context, _ string) (domain.User, string, error) {
	if f.getErr != nil {
		return domain.User{}, "", f.getErr
	}
	return f.user, f.passwordHash, nil
}

func validInput() domain.RegisterInput {
	return domain.RegisterInput{Name: " Alex ", UserTag: " alex ", BirthDate: time.Date(2004, 7, 21, 0, 0, 0, 0, time.UTC), Password: "password123"}
}

func TestRegisterReturnsDomainUserAndHashesPassword(t *testing.T) {
	repo := &fakeAuthRepository{}
	user, err := NewService(repo).Register(context.Background(), validInput())
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if user.ID != 1 || user.Name != "Alex" || user.UserTag != "alex" {
		t.Fatalf("unexpected user: %+v", user)
	}
	if repo.passwordHash == "" {
		t.Fatal("password hash is empty")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(repo.passwordHash), []byte("password123")); err != nil {
		t.Fatalf("password hash mismatch: %v", err)
	}
}

func TestRegisterRepositoryError(t *testing.T) {
	want := errors.New("database error")
	_, err := NewService(&fakeAuthRepository{createErr: want}).Register(context.Background(), validInput())
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}

func TestLoginReturnsDomainUser(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	repo := &fakeAuthRepository{user: domain.User{ID: 42, UserTag: "alex"}, passwordHash: string(hash)}
	user, err := NewService(repo).Login(context.Background(), domain.LoginInput{UserTag: " alex ", Password: "password123"})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if user.ID != 42 {
		t.Fatalf("user ID = %d, want 42", user.ID)
	}
}

func TestLoginInvalidCredentials(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	repo := &fakeAuthRepository{user: domain.User{ID: 42}, passwordHash: string(hash)}
	_, err = NewService(repo).Login(context.Background(), domain.LoginInput{UserTag: "alex", Password: "wrong"})
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("error = %v, want invalid credentials", err)
	}
}

func TestLoginUserNotFoundIsInvalidCredentials(t *testing.T) {
	_, err := NewService(&fakeAuthRepository{getErr: domain.ErrUserNotFound}).Login(context.Background(), domain.LoginInput{UserTag: "alex", Password: "password123"})
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("error = %v, want invalid credentials", err)
	}
}

func TestValidateRegisterInput(t *testing.T) {
	now := time.Date(2026, 10, 4, 0, 0, 0, 0, time.UTC)
	valid := domain.RegisterInput{Name: "Alex", UserTag: "alex", BirthDate: time.Date(2004, 7, 21, 0, 0, 0, 0, time.UTC), Password: "password123"}
	tests := []struct {
		name    string
		mutate  func(*domain.RegisterInput)
		wantErr bool
	}{
		{name: "valid"},
		{name: "empty name", mutate: func(v *domain.RegisterInput) { v.Name = "" }, wantErr: true},
		{name: "empty user tag", mutate: func(v *domain.RegisterInput) { v.UserTag = "" }, wantErr: true},
		{name: "under 13", mutate: func(v *domain.RegisterInput) { v.BirthDate = time.Date(2014, 10, 5, 0, 0, 0, 0, time.UTC) }, wantErr: true},
		{name: "exactly 13", mutate: func(v *domain.RegisterInput) { v.BirthDate = time.Date(2013, 10, 4, 0, 0, 0, 0, time.UTC) }},
		{name: "birthday tomorrow", mutate: func(v *domain.RegisterInput) { v.BirthDate = time.Date(2013, 10, 5, 0, 0, 0, 0, time.UTC) }, wantErr: true},
		{name: "future birth date", mutate: func(v *domain.RegisterInput) { v.BirthDate = time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC) }, wantErr: true},
		{name: "short password", mutate: func(v *domain.RegisterInput) { v.Password = "1234567" }, wantErr: true},
		{name: "password without letter", mutate: func(v *domain.RegisterInput) { v.Password = "12345678" }, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := valid
			if tt.mutate != nil {
				tt.mutate(&input)
			}
			err := validateRegisterInput(input, now)
			if tt.wantErr && err == nil {
				t.Fatal("expected validation error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}
}
