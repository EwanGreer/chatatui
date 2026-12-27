package repository

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Room struct {
	BaseModel
	Name string
	// No query loads this field. GORM needs it to create the room_members table.
	Members []User `gorm:"many2many:room_members;"`
}

type RoomRepository struct {
	db *gorm.DB
}

func NewRoomRepository(db *gorm.DB) *RoomRepository {
	return &RoomRepository{db: db}
}

func (r *RoomRepository) Create(room *Room) error {
	return r.db.Create(room).Error
}

func (r *RoomRepository) GetByID(id uuid.UUID) (*Room, error) {
	var room Room
	err := r.db.First(&room, "id = ?", id).Error
	return &room, err
}

func (r *RoomRepository) GetOrCreateByName(name string) (*Room, error) {
	var room Room
	err := r.db.FirstOrCreate(&room, Room{Name: name}).Error
	return &room, err
}

func (r *RoomRepository) List(limit, offset int) ([]Room, error) {
	var rooms []Room
	err := r.db.Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&rooms).Error
	return rooms, err
}

func (r *RoomRepository) Update(room *Room) error {
	return r.db.Save(room).Error
}

func (r *RoomRepository) Delete(id uuid.UUID) error {
	return r.db.Delete(&Room{}, "id = ?", id).Error
}

func (r *RoomRepository) AddMember(roomID, userID uuid.UUID) error {
	return r.db.Exec("INSERT INTO room_members (room_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING", roomID, userID).Error
}

// Ordered by the name that chat shows: the display name, or the user name when there is none.
// shortcut: no limit, so a room that every user has joined returns every user; add paging when rooms get large.
func (r *RoomRepository) Members(roomID uuid.UUID) ([]User, error) {
	var users []User
	err := r.db.Preload("Profile").
		Joins("JOIN room_members ON room_members.user_id = users.id").
		Joins("LEFT JOIN user_profiles ON user_profiles.user_id = users.id").
		Where("room_members.room_id = ?", roomID).
		Order("lower(coalesce(nullif(user_profiles.display_name, ''), users.name))").
		Find(&users).Error
	return users, err
}

func (r *RoomRepository) RemoveMember(roomID, userID uuid.UUID) error {
	return r.db.Exec("DELETE FROM room_members WHERE room_id = ? AND user_id = ?", roomID, userID).Error
}
