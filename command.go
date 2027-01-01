package main

import (
	"context"
	"fmt"
	"os"

	"isley/handlers"
	"isley/model"
	"isley/twofactor"
)

// runCommand runs a one-off command (isley <command>) instead of the server
// and returns the exit code.
func runCommand(args []string) int {
	if len(args) != 1 || args[0] != "reset-2fa" {
		fmt.Fprintln(os.Stderr, "Usage: isley              start the server\n"+
			"       isley reset-2fa    turn off two-factor authentication, for a lost device")
		return 2
	}
	if err := resetTwoFactor(); err != nil {
		fmt.Fprintln(os.Stderr, "Two-factor authentication was not reset:", err)
		return 1
	}
	return 0
}

// resetTwoFactor turns two-factor authentication off and signs everyone out,
// in case the lost device was still logged in. The server can stay running.
func resetTwoFactor() error {
	model.InitDB()
	db, err := model.GetDB()
	if err != nil {
		return err
	}
	defer model.CloseDB()
	if model.IsSQLite() {
		// Wait for the running server's writes instead of failing on them.
		db.SetMaxOpenConns(1)
		if _, err := db.Exec("PRAGMA busy_timeout = 10000"); err != nil {
			return err
		}
	}
	wasOn, err := twofactor.Disable(context.Background(), db)
	if err != nil {
		return err
	}
	if !wasOn {
		fmt.Println("Two-factor authentication was not on. Nothing changed.")
		return nil
	}
	if err := handlers.UpdateSetting(db, nil, "session_version", handlers.NewSessionVersion()); err != nil {
		return fmt.Errorf("it is off, but existing sessions could not be signed out: %w", err)
	}
	fmt.Println("Two-factor authentication is off and every session is signed out. Log in with your password.")
	return nil
}
