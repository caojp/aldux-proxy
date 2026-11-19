package service

import (
	"aldux-proxy/manager/internal/model"
	"aldux-proxy/manager/internal/repository"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"golang.org/x/crypto/bcrypt"
)

// MockErrorLogRepo 模拟错误日志仓库
type MockErrorLogRepo struct {
	mock.Mock
}

func (m *MockErrorLogRepo) Create(log *model.ErrorLog) error {
	args := m.Called(log)
	return args.Error(0)
}

func (m *MockErrorLogRepo) BatchCreate(logs []*model.ErrorLog) error {
	args := m.Called(logs)
	return args.Error(0)
}

func (m *MockErrorLogRepo) List(page, pageSize int, level, username, nodeID, keyword string) ([]*model.ErrorLog, int64, error) {
	args := m.Called(page, pageSize, level, username, nodeID, keyword)
	return args.Get(0).([]*model.ErrorLog), args.Get(1).(int64), args.Error(2)
}

func (m *MockErrorLogRepo) GetRecentErrors(limit int) ([]*model.ErrorLog, error) {
	args := m.Called(limit)
	return args.Get(0).([]*model.ErrorLog), args.Error(1)
}

func (m *MockErrorLogRepo) CleanupOld(before time.Time) (int64, error) {
	args := m.Called(before)
	return args.Get(0).(int64), args.Error(1)
}

// MockNodeRepo 模拟节点仓库
type MockNodeRepo struct {
	mock.Mock
}

func (m *MockNodeRepo) Create(node *model.Node) error {
	args := m.Called(node)
	return args.Error(0)
}

func (m *MockNodeRepo) Update(node *model.Node) error {
	args := m.Called(node)
	return args.Error(0)
}

func (m *MockNodeRepo) Delete(id string) error {
	args := m.Called(id)
	return args.Error(0)
}

func (m *MockNodeRepo) GetByID(id string) (*model.Node, error) {
	args := m.Called(id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Node), args.Error(1)
}

func (m *MockNodeRepo) GetByName(name string) (*model.Node, error) {
	args := m.Called(name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Node), args.Error(1)
}

func (m *MockNodeRepo) List(page, pageSize int) ([]*model.Node, int64, error) {
	args := m.Called(page, pageSize)
	return args.Get(0).([]*model.Node), args.Get(1).(int64), args.Error(2)
}

func (m *MockNodeRepo) GetOnlineCount() (int64, error) {
	args := m.Called()
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockNodeRepo) UpdateHeartbeat(nodeID string, cpuUsage, memoryUsage, networkRX, networkTX int64, loadAverage float64, activeConnections int64) error {
	args := m.Called(nodeID, cpuUsage, memoryUsage, networkRX, networkTX, loadAverage, activeConnections)
	return args.Error(0)
}

func (m *MockNodeRepo) UpdateStatus(nodeID string, status string) error {
	args := m.Called(nodeID, status)
	return args.Error(0)
}

func (m *MockNodeRepo) UpdateTraffic(nodeID string, upload, download int64) error {
	args := m.Called(nodeID, upload, download)
	return args.Error(0)
}

func (m *MockNodeRepo) GetAll() ([]*model.Node, error) {
	args := m.Called()
	return args.Get(0).([]*model.Node), args.Error(1)
}

func (m *MockNodeRepo) GetOnlineNodes() ([]*model.Node, error) {
	args := m.Called()
	return args.Get(0).([]*model.Node), args.Error(1)
}

func (m *MockNodeRepo) SetNodeStatus(nodeID string, status string) error {
	args := m.Called(nodeID, status)
	return args.Error(0)
}

// MockTrafficRepo 模拟流量仓库
type MockTrafficRepo struct {
	mock.Mock
}

func (m *MockTrafficRepo) Create(log *model.TrafficLog) error {
	args := m.Called(log)
	return args.Error(0)
}

func (m *MockTrafficRepo) GetUserTraffic(userID uint, startTime, endTime time.Time) (int64, int64, error) {
	args := m.Called(userID, startTime, endTime)
	return args.Get(0).(int64), args.Get(1).(int64), args.Error(2)
}

func (m *MockTrafficRepo) GetNodeTraffic(nodeID string, startTime, endTime time.Time) (int64, int64, error) {
	args := m.Called(nodeID, startTime, endTime)
	return args.Get(0).(int64), args.Get(1).(int64), args.Error(2)
}

func (m *MockTrafficRepo) GetTrafficTrend(start time.Time, limit int) ([]repository.TrafficTrendPoint, error) {
	args := m.Called(start, limit)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]repository.TrafficTrendPoint), args.Error(1)
}

// MockUserRepo 模拟用户仓库
type MockUserRepo struct {
	mock.Mock
}

func (m *MockUserRepo) Create(user *model.User) error {
	args := m.Called(user)
	return args.Error(0)
}

func (m *MockUserRepo) Update(user *model.User) error {
	args := m.Called(user)
	return args.Error(0)
}

func (m *MockUserRepo) Delete(id uint) error {
	args := m.Called(id)
	return args.Error(0)
}

func (m *MockUserRepo) GetByUsername(username string) (*model.User, error) {
	args := m.Called(username)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.User), args.Error(1)
}

func (m *MockUserRepo) GetByID(id uint) (*model.User, error) {
	args := m.Called(id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.User), args.Error(1)
}

func (m *MockUserRepo) List(page, pageSize int) ([]*model.User, int64, error) {
	args := m.Called(page, pageSize)
	return args.Get(0).([]*model.User), args.Get(1).(int64), args.Error(2)
}

func (m *MockUserRepo) ListExpiringSoon(window time.Duration) ([]*model.User, error) {
	args := m.Called(window)
	return args.Get(0).([]*model.User), args.Error(1)
}

// MockConnRepo 模拟连接仓库
type MockConnRepo struct {
	mock.Mock
}

func (m *MockConnRepo) Create(conn *model.UserConnection) error {
	args := m.Called(conn)
	return args.Error(0)
}

func (m *MockConnRepo) Update(conn *model.UserConnection) error {
	args := m.Called(conn)
	return args.Error(0)
}

func (m *MockConnRepo) Delete(id uint) error {
	args := m.Called(id)
	return args.Error(0)
}

func (m *MockConnRepo) DeleteByUser(userID uint) error {
	args := m.Called(userID)
	return args.Error(0)
}

func (m *MockConnRepo) GetByUser(userID uint) ([]*model.UserConnection, error) {
	args := m.Called(userID)
	return args.Get(0).([]*model.UserConnection), args.Error(1)
}

func (m *MockConnRepo) GetActiveByUsername(username string) ([]*model.UserConnection, error) {
	args := m.Called(username)
	return args.Get(0).([]*model.UserConnection), args.Error(1)
}

func (m *MockConnRepo) GetCountByUser(userID uint) (int64, error) {
	args := m.Called(userID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockConnRepo) GetOnlineUsernames() ([]string, error) {
	args := m.Called()
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockConnRepo) List(page, pageSize int) ([]*model.UserConnection, int64, error) {
	args := m.Called(page, pageSize)
	return args.Get(0).([]*model.UserConnection), args.Get(1).(int64), args.Error(2)
}

func (m *MockConnRepo) UpdateTraffic(connectionID string, upload, download int64) error {
	args := m.Called(connectionID, upload, download)
	return args.Error(0)
}

func (m *MockConnRepo) CloseConnection(connectionID string) error {
	args := m.Called(connectionID)
	return args.Error(0)
}

func TestNodeService_RegisterNode_New(t *testing.T) {
	mockNodeRepo := new(MockNodeRepo)
	mockConnRepo := new(MockConnRepo)
	mockTrafficRepo := new(MockTrafficRepo)
	mockErrorLogRepo := new(MockErrorLogRepo)
	mockUserRepo := new(MockUserRepo)

	mockNodeRepo.On("GetByID", "node-001").Return(nil, assert.AnError)
	mockNodeRepo.On("Create", mock.AnythingOfType("*model.Node")).Return(nil)

	service := NewNodeService(mockNodeRepo, mockConnRepo, mockTrafficRepo, mockErrorLogRepo, mockUserRepo)

	node, nodeSecret, err := service.RegisterNode("node-001", "Test Node", "127.0.0.1", 8080, "Beijing", 1000, 1000000000, nil)

	assert.NoError(t, err)
	assert.NotNil(t, node)
	assert.NotEmpty(t, nodeSecret)
	assert.Equal(t, "node-001", node.ID)
	assert.Equal(t, "Test Node", node.Name)
	assert.Equal(t, "online", node.Status)
	mockNodeRepo.AssertExpectations(t)
}

func TestNodeService_RegisterNode_Update(t *testing.T) {
	mockNodeRepo := new(MockNodeRepo)
	mockConnRepo := new(MockConnRepo)
	mockTrafficRepo := new(MockTrafficRepo)
	mockErrorLogRepo := new(MockErrorLogRepo)
	mockUserRepo := new(MockUserRepo)

	existingNode := &model.Node{
		ID:   "node-001",
		Name: "Old Name",
	}

	mockNodeRepo.On("GetByID", "node-001").Return(existingNode, nil)
	mockNodeRepo.On("Update", mock.AnythingOfType("*model.Node")).Return(nil)

	service := NewNodeService(mockNodeRepo, mockConnRepo, mockTrafficRepo, mockErrorLogRepo, mockUserRepo)

	node, nodeSecret, err := service.RegisterNode("node-001", "New Name", "192.168.1.1", 9090, "Shanghai", 2000, 2000000000, nil)

	assert.NoError(t, err)
	assert.NotNil(t, node)
	assert.NotEmpty(t, nodeSecret)
	assert.Equal(t, "New Name", node.Name)
	assert.Equal(t, "192.168.1.1", node.Address)
	assert.Equal(t, 9090, node.Port)
	assert.Equal(t, "online", node.Status)
	mockNodeRepo.AssertExpectations(t)
}

func TestNodeService_UpdateNodeHeartbeat(t *testing.T) {
	mockNodeRepo := new(MockNodeRepo)
	mockConnRepo := new(MockConnRepo)
	mockTrafficRepo := new(MockTrafficRepo)
	mockErrorLogRepo := new(MockErrorLogRepo)
	mockUserRepo := new(MockUserRepo)

	mockNodeRepo.On("UpdateHeartbeat", "node-001", int64(50), int64(60), int64(1024), int64(2048), 1.5, int64(10)).Return(nil)

	service := NewNodeService(mockNodeRepo, mockConnRepo, mockTrafficRepo, mockErrorLogRepo, mockUserRepo)

	err := service.UpdateNodeHeartbeat("node-001", 50, 60, 1024, 2048, 1.5, 10)

	assert.NoError(t, err)
	mockNodeRepo.AssertExpectations(t)
}

func TestNodeService_GetNode(t *testing.T) {
	mockNodeRepo := new(MockNodeRepo)
	mockConnRepo := new(MockConnRepo)
	mockTrafficRepo := new(MockTrafficRepo)
	mockErrorLogRepo := new(MockErrorLogRepo)
	mockUserRepo := new(MockUserRepo)

	node := &model.Node{ID: "node-001", Name: "Test Node"}
	mockNodeRepo.On("GetByID", "node-001").Return(node, nil)

	service := NewNodeService(mockNodeRepo, mockConnRepo, mockTrafficRepo, mockErrorLogRepo, mockUserRepo)

	result, err := service.GetNode("node-001")

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, "node-001", result.ID)
	assert.Equal(t, "Test Node", result.Name)
	mockNodeRepo.AssertExpectations(t)
}

func TestNodeService_GetNode_NotFound(t *testing.T) {
	mockNodeRepo := new(MockNodeRepo)
	mockConnRepo := new(MockConnRepo)
	mockTrafficRepo := new(MockTrafficRepo)
	mockErrorLogRepo := new(MockErrorLogRepo)
	mockUserRepo := new(MockUserRepo)

	mockNodeRepo.On("GetByID", "node-999").Return(nil, assert.AnError)

	service := NewNodeService(mockNodeRepo, mockConnRepo, mockTrafficRepo, mockErrorLogRepo, mockUserRepo)

	result, err := service.GetNode("node-999")

	assert.Error(t, err)
	assert.Nil(t, result)
	mockNodeRepo.AssertExpectations(t)
}

func TestNodeService_DeleteNode(t *testing.T) {
	mockNodeRepo := new(MockNodeRepo)
	mockConnRepo := new(MockConnRepo)
	mockTrafficRepo := new(MockTrafficRepo)
	mockErrorLogRepo := new(MockErrorLogRepo)
	mockUserRepo := new(MockUserRepo)

	mockNodeRepo.On("Delete", "node-001").Return(nil)

	service := NewNodeService(mockNodeRepo, mockConnRepo, mockTrafficRepo, mockErrorLogRepo, mockUserRepo)

	err := service.DeleteNode("node-001")

	assert.NoError(t, err)
	mockNodeRepo.AssertExpectations(t)
}

func TestNodeService_ListNodes(t *testing.T) {
	mockNodeRepo := new(MockNodeRepo)
	mockConnRepo := new(MockConnRepo)
	mockTrafficRepo := new(MockTrafficRepo)
	mockErrorLogRepo := new(MockErrorLogRepo)
	mockUserRepo := new(MockUserRepo)

	nodes := []*model.Node{
		{ID: "node-001", Name: "Node 1"},
		{ID: "node-002", Name: "Node 2"},
	}
	mockNodeRepo.On("List", 1, 10).Return(nodes, int64(2), nil)

	service := NewNodeService(mockNodeRepo, mockConnRepo, mockTrafficRepo, mockErrorLogRepo, mockUserRepo)

	result, total, err := service.ListNodes(1, 10)

	assert.NoError(t, err)
	assert.Equal(t, int64(2), total)
	assert.Len(t, result, 2)
	mockNodeRepo.AssertExpectations(t)
}

func TestNodeService_GetOnlineCount(t *testing.T) {
	mockNodeRepo := new(MockNodeRepo)
	mockConnRepo := new(MockConnRepo)
	mockTrafficRepo := new(MockTrafficRepo)
	mockErrorLogRepo := new(MockErrorLogRepo)
	mockUserRepo := new(MockUserRepo)

	mockNodeRepo.On("GetOnlineCount").Return(int64(5), nil)

	service := NewNodeService(mockNodeRepo, mockConnRepo, mockTrafficRepo, mockErrorLogRepo, mockUserRepo)

	count, err := service.GetOnlineCount()

	assert.NoError(t, err)
	assert.Equal(t, int64(5), count)
	mockNodeRepo.AssertExpectations(t)
}

func TestGenerateNodeSecret(t *testing.T) {
	secret := generateNodeSecret()
	assert.NotEmpty(t, secret)
	assert.GreaterOrEqual(t, len(secret), 32) // 至少16字节 = 32个十六进制字符
}

func TestHashNodeSecret(t *testing.T) {
	secret := "test-secret-12345"
	hash := hashNodeSecret(secret)

	assert.NotEmpty(t, hash)
	assert.NotEqual(t, secret, hash)

	// 验证哈希值可以被 bcrypt 验证
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(secret))
	assert.NoError(t, err)
}

func TestNodeService_VerifyNodeSecret(t *testing.T) {
	mockNodeRepo := new(MockNodeRepo)
	mockConnRepo := new(MockConnRepo)
	mockTrafficRepo := new(MockTrafficRepo)
	mockErrorLogRepo := new(MockErrorLogRepo)
	mockUserRepo := new(MockUserRepo)

	nodeSecret := generateNodeSecret()
	hashedSecret := hashNodeSecret(nodeSecret)
	node := &model.Node{
		ID:         "node-001",
		NodeSecret: hashedSecret,
	}

	mockNodeRepo.On("GetByID", "node-001").Return(node, nil)

	service := NewNodeService(mockNodeRepo, mockConnRepo, mockTrafficRepo, mockErrorLogRepo, mockUserRepo)

	valid := service.VerifyNodeSecret("node-001", nodeSecret)
	assert.True(t, valid)

	invalid := service.VerifyNodeSecret("node-001", "wrong-secret")
	assert.False(t, invalid)
}

func TestNodeService_VerifyNodeSecret_NotFound(t *testing.T) {
	mockNodeRepo := new(MockNodeRepo)
	mockConnRepo := new(MockConnRepo)
	mockTrafficRepo := new(MockTrafficRepo)
	mockErrorLogRepo := new(MockErrorLogRepo)
	mockUserRepo := new(MockUserRepo)

	mockNodeRepo.On("GetByID", "node-999").Return(nil, assert.AnError)

	service := NewNodeService(mockNodeRepo, mockConnRepo, mockTrafficRepo, mockErrorLogRepo, mockUserRepo)

	valid := service.VerifyNodeSecret("node-999", "any-secret")
	assert.False(t, valid)
}

func TestNodeService_ProcessTrafficReport_AccumulatesUserTraffic(t *testing.T) {
	mockNodeRepo := new(MockNodeRepo)
	mockConnRepo := new(MockConnRepo)
	mockTrafficRepo := new(MockTrafficRepo)
	mockErrorLogRepo := new(MockErrorLogRepo)
	mockUserRepo := new(MockUserRepo)

	// 用户初始已用 1000 字节
	user := &model.User{Username: "aldux-test-user", TrafficUsed: 1000, TrafficTotal: 1000000}
	mockUserRepo.On("GetByUsername", "aldux-test-user").Return(user, nil)
	mockUserRepo.On("Update", mock.AnythingOfType("*model.User")).Return(nil)
	mockConnRepo.On("UpdateTraffic", "conn-1", int64(500), int64(700)).Return(nil)
	mockTrafficRepo.On("Create", mock.AnythingOfType("*model.TrafficLog")).Return(nil)

	service := NewNodeService(mockNodeRepo, mockConnRepo, mockTrafficRepo, mockErrorLogRepo, mockUserRepo)

	now := time.Now()
	connections := []*model.UserConnection{
		{Username: "aldux-test-user", ConnectionID: "conn-1", BytesUpload: 500, BytesDownload: 700},
	}
	err := service.ProcessTrafficReport("node-001", connections, 500, 700, now.Add(-30*time.Second), now)
	assert.NoError(t, err)

	// 1000 + 500(上行) + 700(下行) = 2200
	assert.Equal(t, int64(2200), user.TrafficUsed)
	mockUserRepo.AssertExpectations(t)
}

func TestNodeService_ProcessTrafficReport_SkipsEmptyConnections(t *testing.T) {
	mockNodeRepo := new(MockNodeRepo)
	mockConnRepo := new(MockConnRepo)
	mockTrafficRepo := new(MockTrafficRepo)
	mockErrorLogRepo := new(MockErrorLogRepo)
	mockUserRepo := new(MockUserRepo)

	// 会话流量为 0 时不触发用户累加
	mockConnRepo.On("UpdateTraffic", "conn-2", int64(0), int64(0)).Return(nil)
	mockTrafficRepo.On("Create", mock.AnythingOfType("*model.TrafficLog")).Return(nil)

	service := NewNodeService(mockNodeRepo, mockConnRepo, mockTrafficRepo, mockErrorLogRepo, mockUserRepo)

	now := time.Now()
	connections := []*model.UserConnection{
		{Username: "aldux-test-user", ConnectionID: "conn-2", BytesUpload: 0, BytesDownload: 0},
	}
	err := service.ProcessTrafficReport("node-001", connections, 0, 0, now.Add(-30*time.Second), now)
	assert.NoError(t, err)

	mockUserRepo.AssertNotCalled(t, "GetByUsername", "aldux-test-user")
}
