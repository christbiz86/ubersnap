package main

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"
)

type DB struct {
	conn *sql.DB
}

func NewDB(dsn string) (*DB, error) {
	conn, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}

	conn.SetMaxOpenConns(100)
	conn.SetMaxIdleConns(10)
	conn.SetConnMaxLifetime(time.Hour)

	if err := conn.Ping(); err != nil {
		return nil, err
	}

	return &DB{conn: conn}, nil
}

func (db *DB) Close() error {
	return db.conn.Close()
}

func (db *DB) InitSchema() error {
	createCouponsTable := `
	CREATE TABLE IF NOT EXISTS coupons (
		name VARCHAR(255) PRIMARY KEY,
		amount INTEGER NOT NULL CHECK (amount >= 0),
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);`

	createClaimsTable := `
	CREATE TABLE IF NOT EXISTS claims (
		id SERIAL PRIMARY KEY,
		user_id VARCHAR(255) NOT NULL,
		coupon_name VARCHAR(255) NOT NULL REFERENCES coupons(name) ON DELETE CASCADE,
		claimed_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(user_id, coupon_name)
	);`

	createIndex := `
	CREATE INDEX IF NOT EXISTS idx_claims_coupon_name ON claims(coupon_name);`

	if _, err := db.conn.Exec(createCouponsTable); err != nil {
		return fmt.Errorf("failed to create coupons table: %w", err)
	}

	if _, err := db.conn.Exec(createClaimsTable); err != nil {
		return fmt.Errorf("failed to create claims table: %w", err)
	}

	if _, err := db.conn.Exec(createIndex); err != nil {
		return fmt.Errorf("failed to create index: %w", err)
	}

	return nil
}

func (db *DB) CreateCoupon(name string, amount int) error {
	query := `INSERT INTO coupons (name, amount) VALUES ($1, $2) ON CONFLICT (name) DO NOTHING`
	result, err := db.conn.Exec(query, name, amount)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return fmt.Errorf("coupon already exists")
	}

	return nil
}

func (db *DB) ClaimCoupon(userID, couponName string) error {
	tx, err := db.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var currentAmount int
	err = tx.QueryRow(
		`SELECT amount FROM coupons WHERE name = $1 FOR UPDATE`,
		couponName,
	).Scan(&currentAmount)

	if err == sql.ErrNoRows {
		return fmt.Errorf("coupon not found")
	}
	if err != nil {
		return err
	}

	var existingClaimID int
	err = tx.QueryRow(
		`SELECT id FROM claims WHERE user_id = $1 AND coupon_name = $2`,
		userID, couponName,
	).Scan(&existingClaimID)

	if err == nil {
		return fmt.Errorf("User has already claimed coupon")
	}
	if err != sql.ErrNoRows {
		return err
	}

	if currentAmount <= 0 {
		return fmt.Errorf("no stock")
	}

	_, err = tx.Exec(
		`INSERT INTO claims (user_id, coupon_name) VALUES ($1, $2)`,
		userID, couponName,
	)
	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok {
			if pqErr.Code == "23505" {
				return fmt.Errorf("already claimed")
			}
		}
		if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique constraint") {
			return fmt.Errorf("already claimed")
		}
		return err
	}

	_, err = tx.Exec(
		`UPDATE coupons SET amount = amount - 1 WHERE name = $1`,
		couponName,
	)
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	return nil
}

func (db *DB) GetCoupon(name string) (*Coupon, error) {
	var amount int
	err := db.conn.QueryRow(
		`SELECT amount FROM coupons WHERE name = $1`,
		name,
	).Scan(&amount)

	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("coupon not found")
	}
	if err != nil {
		return nil, err
	}

	rows, err := db.conn.Query(
		`SELECT user_id FROM claims WHERE coupon_name = $1 ORDER BY claimed_at`,
		name,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var claimedBy []string
	for rows.Next() {
		var userID string
		if err := rows.Scan(&userID); err != nil {
			return nil, err
		}
		claimedBy = append(claimedBy, userID)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	remainingAmount := amount

	return &Coupon{
		Name:           name,
		Amount:         amount + len(claimedBy),
		RemainingAmount: remainingAmount,
		ClaimedBy:      claimedBy,
	}, nil
}