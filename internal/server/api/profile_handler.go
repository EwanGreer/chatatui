package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/EwanGreer/chatatui/internal/limits"
	"github.com/EwanGreer/chatatui/internal/middleware"
	"github.com/EwanGreer/chatatui/internal/repository"
	"github.com/google/uuid"
)

type ProfileStore interface {
	GetProfile(userID uuid.UUID) (*repository.UserProfile, error)
	SaveProfile(profile *repository.UserProfile) error
}

type ProfileHandler struct {
	profiles ProfileStore
}

func NewProfileHandler(profiles ProfileStore) *ProfileHandler {
	return &ProfileHandler{profiles: profiles}
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type profileBody struct {
	DisplayName string `json:"display_name"`
	Pronouns    string `json:"pronouns"`
	Color       string `json:"color"`
	StatusText  string `json:"status_text"`
	Bio         string `json:"bio"`
	Timezone    string `json:"timezone"`
}

type profileResponse struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	profileBody
}

func (h *ProfileHandler) Get(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())

	p, err := h.profiles.GetProfile(user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load profile")
		return
	}

	writeProfile(w, user, toProfileBody(p))
}

func toProfileBody(p *repository.UserProfile) profileBody {
	return profileBody{
		DisplayName: p.DisplayName,
		Pronouns:    p.Pronouns,
		Color:       p.Color,
		StatusText:  p.StatusText,
		Bio:         p.Bio,
		Timezone:    p.Timezone,
	}
}

func (h *ProfileHandler) Update(w http.ResponseWriter, r *http.Request) {
	var req profileBody
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "invalid request body")
		return
	}

	if code, message := validateProfile(req); code != "" {
		writeError(w, http.StatusBadRequest, code, message)
		return
	}

	user := middleware.UserFromContext(r.Context())
	err := h.profiles.SaveProfile(&repository.UserProfile{
		UserID:      user.ID,
		DisplayName: req.DisplayName,
		Pronouns:    req.Pronouns,
		Color:       req.Color,
		StatusText:  req.StatusText,
		Bio:         req.Bio,
		Timezone:    req.Timezone,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to save profile")
		return
	}

	writeProfile(w, user, req)
}

func writeProfile(w http.ResponseWriter, user *repository.User, p profileBody) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(profileResponse{Name: user.Name, CreatedAt: user.CreatedAt, profileBody: p})
}

func validateProfile(p profileBody) (code, message string) {
	for _, f := range []struct {
		name, value string
		max         int
	}{
		{"display name", p.DisplayName, limits.MaxDisplayNameLength},
		{"pronouns", p.Pronouns, limits.MaxPronounsLength},
		{"status", p.StatusText, limits.MaxStatusTextLength},
		{"bio", p.Bio, limits.MaxBioLength},
		{"timezone", p.Timezone, limits.MaxTimezoneLength},
	} {
		if utf8.RuneCountInString(f.value) > f.max {
			return "FIELD_TOO_LONG", fmt.Sprintf("%s must be %d characters or fewer", f.name, f.max)
		}
		// Other users will see these fields in their terminals, where a control character such as ESC starts an escape sequence.
		if strings.ContainsFunc(f.value, unicode.IsControl) {
			return "INVALID_CHARACTERS", f.name + " must not contain control characters"
		}
	}

	if p.Color != "" && !hexColor.MatchString(p.Color) {
		return "INVALID_COLOR", "color must be a hex code like #ff8800"
	}

	// LoadLocation gives UTC for "", so an empty timezone is valid.
	if _, err := time.LoadLocation(p.Timezone); err != nil {
		return "INVALID_TIMEZONE", "timezone must be an IANA name like Europe/London"
	}

	return "", ""
}
