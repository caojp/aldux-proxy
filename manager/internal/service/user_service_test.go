package service

import (
	"aldux-proxy/manager/internal/model"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"golang.org/x/crypto/bcrypt"
)

// MockUserRepository 模拟用户仓库
type MockUserRepository struct {
	mock.Mock
}

func (m *MockUserRepository) Create(user *model.User) error {
	args := m.Called(user)
	return args.Error(0)
}

func (m *MockUserRepository) Update(user *model.User) error {
	args := m.Called(user)
	return args.Error(0)
}

func (m *MockUserRepository) Delete(id uint) error {
	args := m.Called(id)
	return args.Error(0)
}

func (m *MockUserRepository) GetByUsername(username string) (*model.User, error) {
	args := m.Called(username)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.User), args.Error(1)
}

func (m *MockUserRepository) GetByID(id uint) (*model.User, error) {
	args := m.Called(id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.User), args.Error(1)
}

func (m *MockUserRepository) List(page, pageSize int) ([]*model.User, int64, error) {
	args := m.Called(page, pageSize)
	return args.Get(0).([]*model.User), args.Get(1).(int64), args.Error(2)
}

func (m *MockUserRepository) ListExpiringSoon(window time.Duration) ([]*model.User, error) {
	args := m.Called(window)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.User), args.Error(1)
}

// MockConnectionRepository 模拟连接仓库
type MockConnectionRepository struct {
	mock.Mock
}

func (m *MockConnectionRepository) Create(conn *model.UserConnection) error {
	args := m.Called(conn)
	return args.Error(0)
}

func (m *MockConnectionRepository) Update(conn *model.UserConnection) error {
	args := m.Called(conn)
	return args.Error(0)
}

func (m *MockConnectionRepository) Delete(id uint) error {
	args := m.Called(id)
	return args.Error(0)
}

func (m *MockConnectionRepository) DeleteByUser(userID uint) error {
	args := m.Called(userID)
	return args.Error(0)
}

func (m *MockConnectionRepository) GetByUser(userID uint) ([]*model.UserConnection, error) {
	args := m.Called(userID)
	return args.Get(0).([]*model.UserConnection), args.Error(1)
}

func (m *MockConnectionRepository) GetActiveByUsername(username string) ([]*model.UserConnection, error) {
	args := m.Called(username)
	return args.Get(0).([]*model.UserConnection), args.Error(1)
}

func (m *MockConnectionRepository) GetCountByUser(userID uint) (int64, error) {
	args := m.Called(userID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockConnectionRepository) GetOnlineUsernames() ([]string, error) {
	args := m.Called()
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockConnectionRepository) List(page, pageSize int) ([]*model.UserConnection, int64, error) {
	args := m.Called(page, pageSize)
	return args.Get(0).([]*model.UserConnection), args.Get(1).(int64), args.Error(2)
}

func (m *MockConnectionRepository) UpdateTraffic(connectionID string, upload, download int64) error {
	args := m.Called(connectionID, upload, download)
	return args.Error(0)
}

func (m *MockConnectionRepository) CloseConnection(connectionID string) error {
	args := m.Called(connectionID)
	return args.Error(0)
}

// MockNodeRepository 模拟节点仓库
type MockNodeRepository struct {
	mock.Mock
}

func (m *MockNodeRepository) Create(node *model.Node) error {
	args := m.Called(node)
	return args.Error(0)
}

func (m *MockNodeRepository) Update(node *model.Node) error {
	args := m.Called(node)
	return args.Error(0)
}

func (m *MockNodeRepository) Delete(id string) error {
	args := m.Called(id)
	return args.Error(0)
}

func (m *MockNodeRepository) GetByID(id string) (*model.Node, error) {
	args := m.Called(id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Node), args.Error(1)
}

func (m *MockNodeRepository) GetByName(name string) (*model.Node, error) {
	args := m.Called(name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Node), args.Error(1)
}

func (m *MockNodeRepository) List(page, pageSize int) ([]*model.Node, int64, error) {
	args := m.Called(page, pageSize)
	return args.Get(0).([]*model.Node), args.Get(1).(int64), args.Error(2)
}

func (m *MockNodeRepository) GetOnlineCount() (int64, error) {
	args := m.Called()
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockNodeRepository) UpdateHeartbeat(nodeID string, cpuUsage, memoryUsage, networkRX, networkTX int64, loadAverage float64, activeConnections int64) error {
	args := m.Called(nodeID, cpuUsage, memoryUsage, networkRX, networkTX, loadAverage, activeConnections)
	return args.Error(0)
}

func (m *MockNodeRepository) UpdateStatus(nodeID string, status string) error {
	args := m.Called(nodeID, status)
	return args.Error(0)
}

func (m *MockNodeRepository) UpdateTraffic(nodeID string, upload, download int64) error {
	args := m.Called(nodeID, upload, download)
	return args.Error(0)
}

func (m *MockNodeRepository) GetAll() ([]*model.Node, error) {
	args := m.Called()
	return args.Get(0).([]*model.Node), args.Error(1)
}

func (m *MockNodeRepository) GetOnlineNodes() ([]*model.Node, error) {
	args := m.Called()
	return args.Get(0).([]*model.Node), args.Error(1)
}

func (m *MockNodeRepository) SetNodeStatus(nodeID string, status string) error {
	args := m.Called(nodeID, status)
	return args.Error(0)
}

func TestUserService_CreateUser_Success(t *testing.T) {
	mockUserRepo := new(MockUserRepository)
	mockConnRepo := new(MockConnectionRepository)
	mockNodeRepo := new(MockNodeRepository)

	mockUserRepo.On("GetByUsername", "testuser").Return(nil, errors.New("not found"))
	mockUserRepo.On("Create", mock.AnythingOfType("*model.User")).Return(nil)

	service := NewUserService(mockUserRepo, mockConnRepo, mockNodeRepo)
	expiresAt := time.Now().Add(24 * time.Hour)

	user, err := service.CreateUser("testuser", "password123", 1073741824, expiresAt)

	assert.NoError(t, err)
	assert.NotNil(t, user)
	assert.Equal(t, "testuser", user.Username)
	assert.NotEmpty(t, user.PasswordHash)
	assert.Equal(t, int64(1073741824), user.TrafficTotal)
	assert.Equal(t, int64(0), user.TrafficUsed)
	assert.True(t, user.Enabled)
	mockUserRepo.AssertExpectations(t)
}

func TestUserService_CreateUser_UsernameExists(t *testing.T) {
	mockUserRepo := new(MockUserRepository)
	mockConnRepo := new(MockConnectionRepository)
	mockNodeRepo := new(MockNodeRepository)

	existingUser := &model.User{Username: "testuser"}
	mockUserRepo.On("GetByUsername", "testuser").Return(existingUser, nil)

	service := NewUserService(mockUserRepo, mockConnRepo, mockNodeRepo)
	expiresAt := time.Now().Add(24 * time.Hour)

	user, err := service.CreateUser("testuser", "password123", 1073741824, expiresAt)

	assert.Error(t, err)
	assert.Nil(t, user)
	assert.Equal(t, "用户名已存在", err.Error())
	mockUserRepo.AssertExpectations(t)
}

func TestUserService_VerifyPassword_Success(t *testing.T) {
	mockUserRepo := new(MockUserRepository)
	mockConnRepo := new(MockConnectionRepository)
	mockNodeRepo := new(MockNodeRepository)

	passwordHash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
	user := &model.User{
		Username:     "testuser",
		PasswordHash: string(passwordHash),
		Enabled:      true,
	}

	mockUserRepo.On("GetByUsername", "testuser").Return(user, nil)

	service := NewUserService(mockUserRepo, mockConnRepo, mockNodeRepo)

	result, err := service.VerifyPassword("testuser", "password123")

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "testuser", result.Username)
	mockUserRepo.AssertExpectations(t)
}

func TestUserService_VerifyPassword_WrongPassword(t *testing.T) {
	mockUserRepo := new(MockUserRepository)
	mockConnRepo := new(MockConnectionRepository)
	mockNodeRepo := new(MockNodeRepository)

	passwordHash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
	user := &model.User{
		Username:     "testuser",
		PasswordHash: string(passwordHash),
		Enabled:      true,
	}

	mockUserRepo.On("GetByUsername", "testuser").Return(user, nil)

	service := NewUserService(mockUserRepo, mockConnRepo, mockNodeRepo)

	result, err := service.VerifyPassword("testuser", "wrongpassword")

	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Equal(t, "密码错误", err.Error())
	mockUserRepo.AssertExpectations(t)
}

func TestUserService_VerifyPassword_UserDisabled(t *testing.T) {
	mockUserRepo := new(MockUserRepository)
	mockConnRepo := new(MockConnectionRepository)
	mockNodeRepo := new(MockNodeRepository)

	passwordHash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
	user := &model.User{
		Username:     "testuser",
		PasswordHash: string(passwordHash),
		Enabled:      false,
	}

	mockUserRepo.On("GetByUsername", "testuser").Return(user, nil)

	service := NewUserService(mockUserRepo, mockConnRepo, mockNodeRepo)

	result, err := service.VerifyPassword("testuser", "password123")

	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Equal(t, "用户已被禁用", err.Error())
	mockUserRepo.AssertExpectations(t)
}

func TestUserService_VerifyPassword_UserNotFound(t *testing.T) {
	mockUserRepo := new(MockUserRepository)
	mockConnRepo := new(MockConnectionRepository)
	mockNodeRepo := new(MockNodeRepository)

	mockUserRepo.On("GetByUsername", "nonexistent").Return(nil, errors.New("not found"))

	service := NewUserService(mockUserRepo, mockConnRepo, mockNodeRepo)

	result, err := service.VerifyPassword("nonexistent", "password123")

	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Equal(t, "用户不存在", err.Error())
	mockUserRepo.AssertExpectations(t)
}

func TestUserService_ChangePassword_Success(t *testing.T) {
	mockUserRepo := new(MockUserRepository)
	mockConnRepo := new(MockConnectionRepository)
	mockNodeRepo := new(MockNodeRepository)

	passwordHash, _ := bcrypt.GenerateFromPassword([]byte("oldpassword"), bcrypt.DefaultCost)
	user := &model.User{
		ID:           1,
		Username:     "testuser",
		PasswordHash: string(passwordHash),
		Enabled:      true,
	}

	mockUserRepo.On("GetByUsername", "testuser").Return(user, nil)
	mockUserRepo.On("Update", mock.AnythingOfType("*model.User")).Return(nil)

	service := NewUserService(mockUserRepo, mockConnRepo, mockNodeRepo)

	err := service.ChangePassword("testuser", "oldpassword", "newpassword123")

	assert.NoError(t, err)
	mockUserRepo.AssertExpectations(t)
}

func TestUserService_GetUserByID(t *testing.T) {
	mockUserRepo := new(MockUserRepository)
	mockConnRepo := new(MockConnectionRepository)
	mockNodeRepo := new(MockNodeRepository)

	user := &model.User{ID: 1, Username: "testuser"}
	mockUserRepo.On("GetByID", uint(1)).Return(user, nil)

	service := NewUserService(mockUserRepo, mockConnRepo, mockNodeRepo)

	result, err := service.GetUserByID(1)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, uint(1), result.ID)
	assert.Equal(t, "testuser", result.Username)
	mockUserRepo.AssertExpectations(t)
}

func TestUserService_DeleteUser(t *testing.T) {
	mockUserRepo := new(MockUserRepository)
	mockConnRepo := new(MockConnectionRepository)
	mockNodeRepo := new(MockNodeRepository)

	mockUserRepo.On("Delete", uint(1)).Return(nil)

	service := NewUserService(mockUserRepo, mockConnRepo, mockNodeRepo)

	err := service.DeleteUser(1)

	assert.NoError(t, err)
	mockUserRepo.AssertExpectations(t)
}

func TestUserService_ListUsers(t *testing.T) {
	mockUserRepo := new(MockUserRepository)
	mockConnRepo := new(MockConnectionRepository)
	mockNodeRepo := new(MockNodeRepository)

	users := []*model.User{
		{ID: 1, Username: "user1"},
		{ID: 2, Username: "user2"},
	}
	mockUserRepo.On("List", 1, 10).Return(users, int64(2), nil)

	service := NewUserService(mockUserRepo, mockConnRepo, mockNodeRepo)

	result, total, err := service.ListUsers(1, 10)

	assert.NoError(t, err)
	assert.Equal(t, int64(2), total)
	assert.Len(t, result, 2)
	mockUserRepo.AssertExpectations(t)
}
