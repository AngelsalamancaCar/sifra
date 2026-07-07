// Package db owns the SQLite connection, schema migrations and seed data.
package db

import (
	"database/sql"
	_ "embed"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

type seedCategory struct {
	nameES, nameEN, bucket string
}

var seedCategories = []seedCategory{
	{"Vivienda", "Housing", "esencial"},
	{"Servicios (luz/agua/gas/internet)", "Utilities", "esencial"},
	{"Alimentación", "Groceries", "esencial"},
	{"Transporte", "Transport", "esencial"},
	{"Salud", "Health", "esencial"},
	{"Ocio y entretenimiento", "Leisure & entertainment", "discrecional"},
	{"Ropa y compras", "Clothing & shopping", "discrecional"},
	{"Otros", "Other", "discrecional"},
	{"Ahorro", "Savings", "ahorro"},
	{"Fondo de emergencia", "Emergency fund", "ahorro"},
	{"Pago de deudas", "Debt payments", "deuda"},
}

// Open connects to the SQLite database at path, creating and migrating the
// schema on first run. Safe to call repeatedly; migration only runs once
// (tracked via PRAGMA user_version).
func Open(path string) (*sql.DB, error) {
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, err
	}
	if err := migrate(conn); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func migrate(conn *sql.DB) error {
	var version int
	if err := conn.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("db: reading user_version: %w", err)
	}
	if version != 0 {
		return nil
	}

	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("db: begin migration: %w", err)
	}
	defer tx.Rollback()

	for _, stmt := range splitStatements(schemaSQL) {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("db: applying schema: %w (statement: %s)", err, stmt)
		}
	}

	for i, c := range seedCategories {
		_, err := tx.Exec(
			`INSERT INTO categories (name_es, name_en, bucket, sort_order) VALUES (?, ?, ?, ?)`,
			c.nameES, c.nameEN, c.bucket, i+1,
		)
		if err != nil {
			return fmt.Errorf("db: seeding categories: %w", err)
		}
	}

	if _, err := tx.Exec(`INSERT INTO settings (key, value) VALUES ('language', 'es')`); err != nil {
		return fmt.Errorf("db: seeding settings: %w", err)
	}

	if _, err := tx.Exec("PRAGMA user_version = 1"); err != nil {
		return fmt.Errorf("db: setting user_version: %w", err)
	}

	return tx.Commit()
}

// splitStatements breaks a .sql file's contents into individually executable
// statements. The embedded schema has no semicolons inside string literals,
// so a plain split on ";" is sufficient.
func splitStatements(sql string) []string {
	raw := strings.Split(sql, ";")
	stmts := make([]string, 0, len(raw))
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		stmts = append(stmts, s)
	}
	return stmts
}
