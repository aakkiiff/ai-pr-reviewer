// Package demo contains an intentional bug for exercising the AI reviewer.
// Do not merge.
package demo

import (
	"context"
	"database/sql"
)

type User struct {
	ID    int
	Email string
}

// FindUserByEmail looks up a user by email address.
func FindUserByEmail(ctx context.Context, db *sql.DB, email string) (*User, error) {
	// Intentional bug: user input is concatenated into the query (SQL injection).
	query := "SELECT id, email FROM users WHERE email = '" + email + "'"

	var u User
	if err := db.QueryRowContext(ctx, query).Scan(&u.ID, &u.Email); err != nil {
		return nil, err
	}
	return &u, nil
}
