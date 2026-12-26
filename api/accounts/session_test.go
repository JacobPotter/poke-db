package accounts

import (
	"testing"
	"time"

	"github.com/JacobPotter/poke-db/api/mail"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// A sign-in that checked the old password must not outlive a reset that
// finished in between.
func TestNoSessionForAPasswordThatJustChanged(t *testing.T) {
	models.ConnectDatabase()
	svc, err := NewService(models.DB, &mail.MemorySender{}, "https://poke.example.com")
	require.NoError(t, err)
	user := models.User{Email: "race-" + uuid.NewString() + "@example.com", PasswordHash: "old"}
	require.NoError(t, models.DB.Create(&user).Error)
	t.Cleanup(func() {
		models.DB.Where("user_id = ?", user.ID).Delete(&models.Session{})
		models.DB.Delete(&models.User{}, user.ID)
	})
	checked := user
	require.NoError(t, svc.createPasswordSession(models.DB, checked, uuid.NewString(), time.Now()))
	require.NoError(t, models.DB.Model(&user).Update("password_hash", "new").Error)
	require.ErrorIs(t, svc.createPasswordSession(models.DB, checked, uuid.NewString(), time.Now()), ErrInvalidCredentials)
}
