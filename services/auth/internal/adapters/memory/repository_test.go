package memory

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Swiftmeds-bht/Swiftmeds/services/auth/internal/adapters/repotest"
	"github.com/Swiftmeds-bht/Swiftmeds/services/auth/internal/domain"
	"github.com/Swiftmeds-bht/Swiftmeds/services/auth/internal/ports"
)

func TestRepositoryContract(t *testing.T) {
	repotest.Run(t, func(*testing.T) ports.UserRepository { return NewRepository() })
}

func TestPasswordResetTokenExpiresAndCanOnlyBeUsedOnce(t *testing.T) {
	r := NewRepository()
	ctx := context.Background()
	user := domain.User{ID: "u1", Email: "u@example.com", PasswordHash: "old", Role: domain.RolePatient}
	if err := r.CreateUser(ctx, user); err != nil {
		t.Fatal(err)
	}
	if err := r.CreatePasswordReset(ctx, "expired", user.ID, time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := r.ConsumePasswordReset(ctx, "expired", "new"); !errors.Is(err, domain.ErrResetToken) {
		t.Fatalf("expired token error = %v", err)
	}
	if err := r.CreatePasswordReset(ctx, "once", user.ID, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := r.ConsumePasswordReset(ctx, "once", "new"); err != nil {
		t.Fatal(err)
	}
	if err := r.ConsumePasswordReset(ctx, "once", "again"); !errors.Is(err, domain.ErrResetToken) {
		t.Fatalf("reused token error = %v", err)
	}
	got, err := r.FindUserByID(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.PasswordHash != "new" {
		t.Fatalf("password hash = %q", got.PasswordHash)
	}
}
