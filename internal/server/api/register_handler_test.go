package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mocks "github.com/EwanGreer/chatatui/internal/server/api/_mocks"
	"github.com/EwanGreer/chatatui/internal/service"
	"github.com/stretchr/testify/assert"
)

func register(h *RegisterHandler, name string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.Handle(w, httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(`{"name":"`+name+`"}`)))
	return w
}

func TestRegister(t *testing.T) {
	users := mocks.NewMockUserService(t)
	users.EXPECT().Register("Ewan_G-2").Return("the-key", nil)

	w := register(NewRegisterHandler(users), "Ewan_G-2")

	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"api_key":"the-key"}`, w.Body.String())
}

func TestRegister_RejectsInvalidName(t *testing.T) {
	for _, name := range []string{"ab", "has space", strings.Repeat("a", 25), "ewan!"} {
		t.Run(name, func(t *testing.T) {
			w := register(NewRegisterHandler(nil), name)

			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.Equal(t, "INVALID_NAME", parseErrorResponse(t, w.Body.Bytes()).Code)
		})
	}
}

func TestRegister_NameTaken(t *testing.T) {
	users := mocks.NewMockUserService(t)
	users.EXPECT().Register("ewan").Return("", service.ErrNameTaken)

	w := register(NewRegisterHandler(users), "ewan")

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "NAME_TAKEN", parseErrorResponse(t, w.Body.Bytes()).Code)
}
