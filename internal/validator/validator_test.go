package validator

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

type TestRequest struct {
	Name  string `json:"name"  validate:"required,max=100"`
	Email string `json:"email" validate:"required,email"`
	Age   int    `json:"age"   validate:"min=0,max=120"`
}

func buildRequest(t *testing.T, body interface{}) *http.Request {
	b, err := json.Marshal(body)
	assert.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, "/", bytes.NewReader(b))
	assert.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	return req
}

func TestValidate_ValidRequest(t *testing.T) {
	w := httptest.NewRecorder()
	req := buildRequest(t, map[string]interface{}{
		"name":  "Moses",
		"email": "moses@example.com",
		"age":   30,
	})

	var dst TestRequest
	result := Validate(w, req, &dst)

	assert.True(t, result)
	assert.Equal(t, "Moses", dst.Name)
	assert.Equal(t, "moses@example.com", dst.Email)
	assert.Equal(t, 30, dst.Age)
}

func TestValidate_MissingRequiredFields(t *testing.T) {
	w := httptest.NewRecorder()
	req := buildRequest(t, map[string]interface{}{})

	var dst TestRequest
	result := Validate(w, req, &dst)

	assert.False(t, result)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)

	var response map[string][]ValidationError
	err := json.NewDecoder(w.Body).Decode(&response)
	assert.NoError(t, err)
	assert.Greater(t, len(response["errors"]), 0)
}

func TestValidate_InvalidEmail(t *testing.T) {
	w := httptest.NewRecorder()
	req := buildRequest(t, map[string]interface{}{
		"name":  "Moses",
		"email": "not-an-email",
		"age":   30,
	})

	var dst TestRequest
	result := Validate(w, req, &dst)

	assert.False(t, result)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)

	var response map[string][]ValidationError
	json.NewDecoder(w.Body).Decode(&response)

	found := false
	for _, e := range response["errors"] {
		if e.Field == "Email" {
			found = true
			assert.Contains(t, e.Message, "valid")
		}
	}
	assert.True(t, found, "expected email validation error")
}

func TestValidate_ExceedsMaxLength(t *testing.T) {
	w := httptest.NewRecorder()
	req := buildRequest(t, map[string]interface{}{
		"name":  string(make([]byte, 101)),
		"email": "moses@example.com",
		"age":   30,
	})

	var dst TestRequest
	result := Validate(w, req, &dst)

	assert.False(t, result)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)

	var response map[string][]ValidationError
	json.NewDecoder(w.Body).Decode(&response)

	found := false
	for _, e := range response["errors"] {
		if e.Field == "Name" {
			found = true
			assert.Contains(t, e.Message, "100")
		}
	}
	assert.True(t, found, "expected max length validation error")
}

func TestValidate_InvalidJSON(t *testing.T) {
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte("not json")))
	req.Header.Set("Content-Type", "application/json")

	var dst TestRequest
	result := Validate(w, req, &dst)

	assert.False(t, result)
	assert.Equal(t, http.StatusBadRequest, w.Code)

	var response map[string]string
	json.NewDecoder(w.Body).Decode(&response)
	assert.Equal(t, "invalid request body", response["error"])
}

func TestValidate_AgeBelowMin(t *testing.T) {
	w := httptest.NewRecorder()
	req := buildRequest(t, map[string]interface{}{
		"name":  "Moses",
		"email": "moses@example.com",
		"age":   -1,
	})

	var dst TestRequest
	result := Validate(w, req, &dst)

	assert.False(t, result)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)

	var response map[string][]ValidationError
	json.NewDecoder(w.Body).Decode(&response)

	found := false
	for _, e := range response["errors"] {
		if e.Field == "Age" {
			found = true
			assert.Contains(t, e.Message, "0")
		}
	}
	assert.True(t, found, "expected min validation error for age")
}