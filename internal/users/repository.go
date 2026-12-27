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
	mobilePattern    = regexp.MustCompile(`^[+][1-9][0-9]{1,14}$`)
)

type User struct {
	ID        string
	FullName  string
	Mobile    string
	TypeUser  string
	Active    bool
	CreatedAt time.Time
}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, fullName, mobile string) (User, error) {
	fullName = strings.TrimSpace(fullName)
	mobile = strings.TrimSpace(mobile)
	if !utf8.ValidString(fullName) || strings.ContainsRune(fullName, 0) || fullName == "" || utf8.RuneCountInString(fullName) > 120 {
		return User{}, ErrInvalidName
	}
	if !mobilePattern.MatchString(mobile) {
		return User{}, ErrInvalidMobile
	}

	const query = `
		INSERT INTO users (full_name, mobile)
		VALUES ($1, $2)
		RETURNING id, full_name, mobile, type_user, active, created_at`
	var user User
	err := r.db.QueryRowContext(ctx, query, fullName, mobile).
		Scan(&user.ID, &user.FullName, &user.Mobile, &user.TypeUser, &user.Active, &user.CreatedAt)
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

	const query = `SELECT id, full_name, mobile, type_user, active, created_at FROM users WHERE mobile = $1`
	var user User
	err := r.db.QueryRowContext(ctx, query, mobile).
		Scan(&user.ID, &user.FullName, &user.Mobile, &user.TypeUser, &user.Active, &user.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("find user by mobile: %w", err)
	}
	return user, nil
}
