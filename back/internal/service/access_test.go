package service

import (
	"errors"
	"testing"

	"chat.com/internal/domain"
)

func TestCanAccessAdmin(t *testing.T) {
	if CanAccessAdmin(domain.RoleUser) {
		t.Fatal("user must not access admin")
	}
	if CanAccessAdmin(domain.RoleAdmin) {
		t.Fatal("admin must not access admin")
	}
	if !CanAccessAdmin(domain.RoleHead) {
		t.Fatal("head must access admin")
	}
}

func TestCanSetRole(t *testing.T) {
	if err := CanSetRole(domain.RoleUser, domain.RoleUser, domain.RoleAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("user set role: %v", err)
	}
	if err := CanSetRole(domain.RoleAdmin, domain.RoleUser, domain.RoleAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin set role: %v", err)
	}
	if err := CanSetRole(domain.RoleHead, domain.RoleUser, domain.RoleHead); !errors.Is(err, ErrInvalidRole) {
		t.Fatalf("cannot assign head: %v", err)
	}
	if err := CanSetRole(domain.RoleHead, domain.RoleHead, domain.RoleUser); !errors.Is(err, ErrCannotChangeHead) {
		t.Fatalf("cannot change head: %v", err)
	}
	if err := CanSetRole(domain.RoleHead, domain.RoleUser, domain.RoleAdmin); err != nil {
		t.Fatalf("head can set admin: %v", err)
	}
}

func TestCanModerate(t *testing.T) {
	actorID := int64(1)
	if CanModerate(actorID, domain.User{ID: actorID, Role: domain.RoleUser}) {
		t.Fatal("self moderation must be denied")
	}
	if CanModerate(actorID, domain.User{ID: 2, Role: domain.RoleHead}) {
		t.Fatal("head target must be denied")
	}
	if !CanModerate(actorID, domain.User{ID: 2, Role: domain.RoleUser}) {
		t.Fatal("user target must be allowed")
	}
	if !CanModerate(actorID, domain.User{ID: 3, Role: domain.RoleAdmin}) {
		t.Fatal("admin target must be allowed")
	}
}
