package auth

import (
	"database/sql"
	"errors"
)

var errUserNotFound = errors.New("user not found")

type AuthRepository struct {
	db *sql.DB
}

func NewAuthRepository(db *sql.DB) *AuthRepository {
	return &AuthRepository{
		db: db,
	}
}

func (r *AuthRepository) CountUsers() (int, error) {
	var count int
	err := r.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	return count, err
}

func (r *AuthRepository) createInitialUser(data User) (bool, error) {
	result, err := r.db.Exec(`
		INSERT INTO users (id, username, password, created_at)
		SELECT ?, ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM users)
	`, data.ID, data.Username, data.Password, data.CreatedAt)
	if err != nil {
		return false, err
	}
	inserted, err := result.RowsAffected()
	return inserted != 0, err
}

func (r *AuthRepository) GetUserByUsername(username string) (*User, error) {
	var user User
	err := r.db.QueryRow("SELECT id, username, password FROM users WHERE username = $1", username).
		Scan(&user.ID, &user.Username, &user.Password)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errUserNotFound
		}
		return nil, err
	}
	return &user, nil
}
