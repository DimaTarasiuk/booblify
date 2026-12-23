package service

import "chat.com/internal/domain"

func CanAccessAdmin(role string) bool {
	return role == domain.RoleHead
}

func CanSetRole(actorRole, targetRole, newRole string) error {
	if !CanAccessAdmin(actorRole) {
		return ErrForbidden
	}
	if newRole != domain.RoleUser && newRole != domain.RoleAdmin {
		return ErrInvalidRole
	}
	if targetRole == domain.RoleHead {
		return ErrCannotChangeHead
	}
	return nil
}

func CanModerate(actorID int64, target domain.User) bool {
	return target.ID != actorID && target.Role != domain.RoleHead
}
