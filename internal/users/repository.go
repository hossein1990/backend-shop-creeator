package users

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalidName   = errors.New("full name must contain 1 to 120 characters")
	ErrInvalidMobile = errors.New("mobile must be in international format, such as +989121234567")
	ErrNotFound      = errors.New("user not found")
	ErrMobileTaken   = errors.New("mobile is already registered")
	mobilePattern    = regexp.MustCompile(`^[+][1-9][0-9]{1,14}$`)
)

type User struct {
	ID        string
	FullName  string
	Mobile    string
	UserType  int16
	Active    bool
	CreatedAt time.Time
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func validFullName(name string) bool {
	return name != "" && utf8.ValidString(name) && !strings.ContainsRune(name, 0) && utf8.RuneCountInString(name) <= 120
}

func (r *Repository) Create(ctx context.Context, fullName, mobile string) (User, error) {
	return r.create(ctx, fullName, mobile, nil, false)
}

func (r *Repository) create(ctx context.Context, fullName, mobile string, passwordHash *string, active bool) (User, error) {
	fullName = strings.TrimSpace(fullName)
	mobile = strings.TrimSpace(mobile)
	if !validFullName(fullName) {
		return User{}, ErrInvalidName
	}
	if !mobilePattern.MatchString(mobile) {
		return User{}, ErrInvalidMobile
	}

	const query = `
		INSERT INTO users (full_name, mobile, password_hash, active)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (mobile) DO NOTHING
		RETURNING id, full_name, mobile, user_type, active, created_at`
	var user User
	err := r.db.QueryRowContext(ctx, query, fullName, mobile, passwordHash, active).
		Scan(&user.ID, &user.FullName, &user.Mobile, &user.UserType, &user.Active, &user.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrMobileTaken
	}
	if err != nil {
		return User{}, fmt.Errorf("create user: %w", err)
	}
	return user, nil
}

func (r *Repository) FindByMobile(ctx context.Context, mobile string) (User, error) {
	mobile = strings.TrimSpace(mobile)
	if !mobilePattern.MatchString(mobile) {
		return User{}, ErrInvalidMobile
	}

	const query = `SELECT id, full_name, mobile, user_type, active, created_at FROM users WHERE mobile = $1`
	var user User
	err := r.db.QueryRowContext(ctx, query, mobile).
		Scan(&user.ID, &user.FullName, &user.Mobile, &user.UserType, &user.Active, &user.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("find user by mobile: %w", err)
	}
	return user, nil
}
