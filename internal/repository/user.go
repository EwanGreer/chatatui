package repository

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrDuplicateName = errors.New("duplicate user name")

const (
	uniqueViolation = "23505"
	// Must match the index name in the gorm tag on User.Name.
	nameIndex = "idx_users_name_lower"
)

func HashAPIKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

type User struct {
	BaseModel
	// lower(name): "Ewan" and "ewan" are the same handle (docs/PRD.md R-09).
	Name    string       `gorm:"uniqueIndex:idx_users_name_lower,expression:lower(name)"`
	APIKey  string       `gorm:"uniqueIndex"`
	Rooms   []Room       `gorm:"many2many:room_members;"`
	Profile *UserProfile `gorm:"constraint:OnDelete:CASCADE;"`
}

// Not BaseModel: the user_id primary key allows one profile per user, and the profile has no soft delete; it is deleted with its user.
type UserProfile struct {
	UserID      uuid.UUID `gorm:"type:uuid;primaryKey"`
	DisplayName string
	Pronouns    string
	Color       string
	StatusText  string
	Bio         string
	Timezone    string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type UserRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) Create(user *User) error {
	err := r.db.Create(user).Error
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == nameIndex {
		return ErrDuplicateName
	}
	return err
}

func (r *UserRepository) GetByAPIKey(apiKey string) (*User, error) {
	var user User
	err := r.db.Where("api_key = ?", HashAPIKey(apiKey)).First(&user).Error
	return &user, err
}

func (r *UserRepository) GetByID(id uuid.UUID) (*User, error) {
	var user User
	err := r.db.First(&user, "id = ?", id).Error
	return &user, err
}

func (r *UserRepository) List(limit, offset int) ([]User, error) {
	var users []User
	err := r.db.Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&users).Error
	return users, err
}

func (r *UserRepository) Update(user *User) error {
	return r.db.Save(user).Error
}

func (r *UserRepository) Delete(id uuid.UUID) error {
	return r.db.Delete(&User{}, "id = ?", id).Error
}

// Find, not First: a user who has not saved a profile gets an empty one, not an error.
func (r *UserRepository) GetProfile(userID uuid.UUID) (*UserProfile, error) {
	profile := UserProfile{UserID: userID}
	err := r.db.Find(&profile, "user_id = ?", userID).Error
	return &profile, err
}

// An upsert, not Save: Save also writes created_at, and callers give a profile without it.
func (r *UserRepository) SaveProfile(profile *UserProfile) error {
	return r.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(profile).Error
}
