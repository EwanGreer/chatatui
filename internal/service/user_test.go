package service

import (
	"errors"
	"testing"

	"github.com/EwanGreer/chatatui/internal/repository"
	mocks "github.com/EwanGreer/chatatui/internal/service/_mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestUserService_Register(t *testing.T) {
	users := mocks.NewMockUserStore(t)
	var created *repository.User
	users.EXPECT().Create(mock.Anything).Run(func(user *repository.User) { created = user }).Return(nil)

	key, err := NewUserService(users).Register("ewan")

	require.NoError(t, err)
	assert.Equal(t, "ewan", created.Name)
	assert.Equal(t, repository.HashAPIKey(key), created.APIKey, "the store must get the key's hash, not the key")
}

func TestUserService_Register_Errors(t *testing.T) {
	dbDown := errors.New("db unavailable")
	tests := []struct {
		name     string
		storeErr error
		wantErr  error
	}{
		{"duplicate name means the name is taken", repository.ErrDuplicateName, ErrNameTaken},
		{"other store errors pass through", dbDown, dbDown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := mocks.NewMockUserStore(t)
			users.EXPECT().Create(mock.Anything).Return(tt.storeErr)

			key, err := NewUserService(users).Register("ewan")

			assert.ErrorIs(t, err, tt.wantErr)
			assert.Empty(t, key)
		})
	}
}
