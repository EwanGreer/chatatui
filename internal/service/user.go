package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"

	"github.com/EwanGreer/chatatui/internal/repository"
)

var ErrNameTaken = errors.New("name is already taken")

type UserService struct {
	users UserStore
}

func NewUserService(users UserStore) *UserService {
	return &UserService{users: users}
}

// The store keeps only the key's hash, so this is the one time the caller gets the key.
func (s *UserService) Register(name string) (string, error) {
	apiKey, err := generateAPIKey()
	if err != nil {
		return "", err
	}

	err = s.users.Create(&repository.User{Name: name, APIKey: repository.HashAPIKey(apiKey)})
	if errors.Is(err, repository.ErrDuplicateName) {
		return "", ErrNameTaken
	}
	if err != nil {
		return "", err
	}
	return apiKey, nil
}

func generateAPIKey() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
