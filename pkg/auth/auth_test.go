package auth

import (
	"testing"
)

func TestNewAuthenticator(t *testing.T) {
	auth := NewAuthenticator()
	if auth == nil {
		t.Fatal("authenticator should not be nil")
	}

	if auth.users == nil {
		t.Error("users map should be initialized")
	}
}

func TestAddUser(t *testing.T) {
	auth := NewAuthenticator()

	err := auth.AddUser("testuser", "password123")
	if err != nil {
		t.Fatalf("failed to add user: %v", err)
	}

	if len(auth.users) != 1 {
		t.Errorf("expected 1 user, got %d", len(auth.users))
	}

	user, exists := auth.users["testuser"]
	if !exists {
		t.Error("user should exist")
	}

	if user.Username != "testuser" {
		t.Errorf("expected username testuser, got %s", user.Username)
	}

	if len(user.PasswordHash) == 0 {
		t.Error("password hash should not be empty")
	}
}

func TestValidateUser(t *testing.T) {
	auth := NewAuthenticator()

	auth.AddUser("testuser", "password123")

	if !auth.ValidateUser("testuser", "password123") {
		t.Error("validation should succeed for correct password")
	}

	if auth.ValidateUser("testuser", "wrongpassword") {
		t.Error("validation should fail for wrong password")
	}

	if auth.ValidateUser("nonexistent", "password123") {
		t.Error("validation should fail for nonexistent user")
	}
}

func TestRemoveUser(t *testing.T) {
	auth := NewAuthenticator()

	auth.AddUser("testuser", "password123")
	auth.AddUser("otheruser", "password456")

	auth.RemoveUser("testuser")

	if len(auth.users) != 1 {
		t.Errorf("expected 1 user after removal, got %d", len(auth.users))
	}

	if _, exists := auth.users["testuser"]; exists {
		t.Error("user should be removed")
	}

	auth.RemoveUser("nonexistent")
	if len(auth.users) != 1 {
		t.Error("removing nonexistent user should not affect count")
	}
}

func TestHasUser(t *testing.T) {
	auth := NewAuthenticator()

	auth.AddUser("testuser", "password123")

	if !auth.HasUser("testuser") {
		t.Error("user should exist")
	}

	if auth.HasUser("nonexistent") {
		t.Error("nonexistent user should not exist")
	}
}

func TestHashPassword(t *testing.T) {
	hash, err := HashPassword("password123")
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	if len(hash) == 0 {
		t.Error("hash should not be empty")
	}
}

func TestCheckPassword(t *testing.T) {
	hash, err := HashPassword("password123")
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	if !CheckPassword(hash, []byte("password123")) {
		t.Error("password check should succeed for correct password")
	}

	if CheckPassword(hash, []byte("wrongpassword")) {
		t.Error("password check should fail for wrong password")
	}
}
