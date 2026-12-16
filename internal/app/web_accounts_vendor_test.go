package app

import (
	"testing"

	"cc-manager/internal/supplier"
)

func TestAutoCreateAccountSetsVendor(t *testing.T) {
	a, _, _ := routesFixture(t)
	tx, err := a.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	id, err := autoCreateAccount(tx, "conn", supplier.WebAccount{
		Email: "dual@example.test", Provider: "agy", Model: "agy/pro",
		Profile: supplier.WebProfile{Plan: "agy/pro", RegisterLocation: "US", RegisterTime: "2026-01-01", PlanStart: "2026-01-01", PlanEnd: "2026-02-01"},
	}, now())
	if err != nil {
		t.Fatal(err)
	}
	var vendor string
	if err = tx.QueryRow(`SELECT vendor FROM accounts WHERE id=?`, id).Scan(&vendor); err != nil {
		t.Fatal(err)
	}
	if vendor != "agy" {
		t.Fatalf("vendor=%q", vendor)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// Same email on Claude must not be linked when matching AGY.
	claudeID := "claude-dual"
	if _, err = a.DB.Exec(`INSERT INTO accounts(id,account,vendor,plan,created_at,updated_at) VALUES(?,?,?,?,?,?)`,
		claudeID, "dual@example.test", "claude", "claude/cc-Pro", now(), now()); err != nil {
		t.Fatal(err)
	}
	tx2, err := a.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx2.Rollback()
	var matched string
	err = tx2.QueryRow(`SELECT id FROM accounts WHERE lower(trim(account))=? AND COALESCE(vendor,'claude')=? ORDER BY archived,created_at LIMIT 1`,
		"dual@example.test", "agy").Scan(&matched)
	if err != nil {
		t.Fatal(err)
	}
	if matched != id {
		t.Fatalf("matched=%q want agy row %q", matched, id)
	}
}

func TestAutoCreateAccountSetsCopilotVendor(t *testing.T) {
	a, _, _ := routesFixture(t)
	tx, err := a.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	id, err := autoCreateAccount(tx, "conn", supplier.WebAccount{
		Email: "octocat", Provider: "copilot", Model: "copilot/business",
		Profile: supplier.WebProfile{Plan: "copilot/business", RegisterLocation: "US", RegisterTime: "2026-01-01", PlanStart: "2026-01-01", PlanEnd: "2026-02-01"},
	}, now())
	if err != nil {
		t.Fatal(err)
	}
	var vendor string
	if err = tx.QueryRow(`SELECT vendor FROM accounts WHERE id=?`, id).Scan(&vendor); err != nil {
		t.Fatal(err)
	}
	if vendor != "copilot" {
		t.Fatalf("vendor=%q", vendor)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
}
