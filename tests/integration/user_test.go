package integration_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"base-project/internal/domain"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testTimeout = 10 * time.Second

func TestUserEndpoints(t *testing.T) {
	var createdUser domain.User

	t.Run("CreateUser", func(t *testing.T) { createdUser = testCreateUser(t) })
	t.Run("GetUser", func(t *testing.T) { testGetUser(t, createdUser) })
	t.Run("GetUsers", testGetUsers)
	t.Run("UpdateUser", func(t *testing.T) { testUpdateUser(t, createdUser) })
	t.Run("DeleteUser", func(t *testing.T) { testDeleteUser(t, createdUser) })
}

// testCreateUser creates a user via POST /user and returns the created user.
func testCreateUser(t *testing.T) domain.User {
	t.Helper()

	userData := domain.UserData{
		Name: "John",
	}

	resp := doRequest(t, http.MethodPost, "/user", userData)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var createdUser domain.User
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&createdUser))

	assert.NotEqual(t, uuid.Nil, createdUser.ID)
	assert.Equal(t, userData.Name, createdUser.Name)

	return createdUser
}

// testGetUser checks that GET /user/{id} returns the created user.
func testGetUser(t *testing.T, createdUser domain.User) {
	t.Helper()

	require.NotEqual(t, uuid.Nil, createdUser.ID, "CreateUser test must run first and successfully")

	resp := doRequest(t, http.MethodGet, "/user/"+createdUser.ID.String(), nil)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var user domain.User
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&user))

	assert.Equal(t, createdUser.ID, user.ID)
	assert.Equal(t, createdUser.Name, user.Name)
}

// testGetUsers checks that GET /user returns at least one user.
func testGetUsers(t *testing.T) {
	resp := doRequest(t, http.MethodGet, "/user", nil)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var users []domain.User
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&users))

	assert.GreaterOrEqual(t, len(users), 1)
}

// testUpdateUser checks that PUT /user/{id} changes the user name.
func testUpdateUser(t *testing.T, createdUser domain.User) {
	t.Helper()

	require.NotEqual(t, uuid.Nil, createdUser.ID, "CreateUser test must run first and successfully")

	updatedUserData := domain.UserData{
		Name: "Jane",
	}

	resp := doRequest(t, http.MethodPut, "/user/"+createdUser.ID.String(), updatedUserData)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var updatedUser domain.User
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&updatedUser))

	assert.Equal(t, createdUser.ID, updatedUser.ID)
	assert.Equal(t, updatedUserData.Name, updatedUser.Name)
}

// testDeleteUser checks that DELETE /user/{id} deletes the user: after deletion
// GET /user/{id} responds with 404 and the error title "Not found".
func testDeleteUser(t *testing.T, createdUser domain.User) {
	t.Helper()

	require.NotEqual(t, uuid.Nil, createdUser.ID, "CreateUser test must run first and successfully")

	resp := doRequest(t, http.MethodDelete, "/user/"+createdUser.ID.String(), nil)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	resp = doRequest(t, http.MethodGet, "/user/"+createdUser.ID.String(), nil)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	var errorResponse struct {
		Title string `json:"title"`
	}

	require.NoError(t, json.NewDecoder(resp.Body).Decode(&errorResponse), "failed to unmarshal error response")

	assert.Equal(t, "Not found", errorResponse.Title)
}

// doRequest sends a request to the test server and returns the response. If body is not nil,
// it is encoded as JSON and sent as the request body with the header Content-Type: application/json.
func doRequest(t *testing.T, method, path string, body any) *http.Response {
	t.Helper()

	var reader io.Reader

	if body != nil {
		data, err := json.Marshal(body)
		require.NoError(t, err)

		reader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, reader)
	require.NoError(t, err)

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	client := &http.Client{Timeout: testTimeout}

	resp, err := client.Do(req)
	require.NoError(t, err)

	return resp
}
