package repository

import (
	"testing"
	"time"

	"aldux-proxy/manager/internal/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// newTestDB 建一个内存库并迁移本包用到的表。
// SQLite 内存库在多连接下不共享状态，因此限制为单连接。
func newTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)

	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.Node{},
		&model.UserPreference{},
		&model.ErrorLog{},
	))
	t.Cleanup(func() { _ = sqlDB.Close() })

	return db
}

func seedUsers(t *testing.T, db *gorm.DB, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		require.NoError(t, db.Create(&model.User{
			Username: "user" + string(rune('a'+i)),
			Email:    "u@example.com",
			Role:     "user",
			Enabled:  true,
		}).Error)
	}
}

func TestPaginate_SlicesAndCounts(t *testing.T) {
	db := newTestDB(t)
	seedUsers(t, db, 5)
	repo := NewUserRepository(db)

	page1, total, err := repo.List(1, 2)
	require.NoError(t, err)
	assert.EqualValues(t, 5, total, "总数应是全部记录数，而不是当前页条数")
	assert.Len(t, page1, 2)

	page3, total3, err := repo.List(3, 2)
	require.NoError(t, err)
	assert.EqualValues(t, 5, total3)
	assert.Len(t, page3, 1, "第 3 页只剩 1 条")

	// 超出范围的页码应返回空结果而不是报错
	page9, _, err := repo.List(9, 2)
	require.NoError(t, err)
	assert.Empty(t, page9)
}

func TestPaginate_NormalizesIllegalPaging(t *testing.T) {
	db := newTestDB(t)
	seedUsers(t, db, 3)
	repo := NewUserRepository(db)

	// 原来的实现用 (page-1)*pageSize 直接算 offset，传 0 或负数会产生负 OFFSET
	for _, tc := range []struct{ page, size int }{
		{0, 10}, {-5, 10}, {1, 0}, {1, -1},
	} {
		got, total, err := repo.List(tc.page, tc.size)
		require.NoErrorf(t, err, "page=%d size=%d 不应报错", tc.page, tc.size)
		assert.EqualValues(t, 3, total)
		assert.NotEmptyf(t, got, "page=%d size=%d 应退化为合法的第一页", tc.page, tc.size)
	}

	// pageSize 超过上限时被截断
	_, _, err := repo.List(1, MaxPageSize*10)
	require.NoError(t, err)
}

func TestPaginate_AppliesFilterAndOrder(t *testing.T) {
	db := newTestDB(t)
	require.NoError(t, db.Create(&model.ErrorLog{Level: "error", Username: "a", NodeID: "n1"}).Error)
	require.NoError(t, db.Create(&model.ErrorLog{Level: "warn", Username: "a", NodeID: "n1"}).Error)
	require.NoError(t, db.Create(&model.ErrorLog{Level: "error", Username: "b", NodeID: "n2"}).Error)

	// 只按 level 过滤
	filtered := func(q *gorm.DB) *gorm.DB { return q.Where("level = ?", "error") }
	logs, total, err := Paginate[*model.ErrorLog](db, &model.ErrorLog{}, ListOptions{
		Page: 1, PageSize: 10, Filter: filtered,
	})
	require.NoError(t, err)
	assert.EqualValues(t, 2, total, "total 必须反映过滤后的数量")
	assert.Len(t, logs, 2)

	// 过滤条件必须同时作用于计数与取数：两者不一致会导致分页错乱
	_, totalAll, err := Paginate[*model.ErrorLog](db, &model.ErrorLog{}, ListOptions{Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.EqualValues(t, 3, totalAll)
}

func TestFindOne(t *testing.T) {
	db := newTestDB(t)
	require.NoError(t, db.Create(&model.User{Username: "alice", Email: "a@example.com"}).Error)

	got, err := findOne[model.User](db.Where("username = ?", "alice"))
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "alice", got.Username)

	_, err = findOne[model.User](db.Where("username = ?", "nobody"))
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound, "查不到时应原样透出 ErrRecordNotFound")
}

func TestUserPreference_UpdateCreatesThenUpdates(t *testing.T) {
	db := newTestDB(t)
	repo := NewUserPreferenceRepository(db)

	// 记录不存在 → 按入参新建
	require.NoError(t, repo.Update(7, map[string]interface{}{
		"remember_password": true,
		"auto_login":        true,
		"preferred_node":    "node-1",
	}))

	pref, err := repo.GetByUser(7)
	require.NoError(t, err)
	assert.True(t, pref.RememberPassword)
	assert.True(t, pref.AutoLogin)
	assert.False(t, pref.AutoConnect, "未提供的字段应保持默认值")
	assert.Equal(t, "node-1", pref.PreferredNode)

	// 记录已存在 → 就地更新，且不产生第二条
	require.NoError(t, repo.Update(7, map[string]interface{}{
		"auto_connect":   true,
		"preferred_node": "node-2",
	}))

	var count int64
	require.NoError(t, db.Model(&model.UserPreference{}).Where("user_id = ?", 7).Count(&count).Error)
	assert.EqualValues(t, 1, count, "user_id 唯一，不应产生重复记录")

	pref, err = repo.GetByUser(7)
	require.NoError(t, err)
	assert.True(t, pref.AutoConnect)
	assert.Equal(t, "node-2", pref.PreferredNode)
	assert.True(t, pref.RememberPassword, "未在本次更新中出现的字段不应被重置")
}

func TestUserPreference_UpdateDoesNotMutateCallerMap(t *testing.T) {
	db := newTestDB(t)
	repo := NewUserPreferenceRepository(db)

	updates := map[string]interface{}{"auto_login": true}
	require.NoError(t, repo.Update(1, updates))

	_, injected := updates["updated_at"]
	assert.False(t, injected, "Update 不应往调用方传入的 map 里塞 updated_at")
	assert.Len(t, updates, 1)
}

func TestUserPreference_UpdateIgnoresUnknownColumns(t *testing.T) {
	db := newTestDB(t)
	repo := NewUserPreferenceRepository(db)

	require.NoError(t, repo.Update(1, map[string]interface{}{
		"auto_login": true,
		"id":         uint(999), // 不应被写入
		"user_id":    uint(999), // 不应被写入
	}))

	pref, err := repo.GetByUser(1)
	require.NoError(t, err)
	assert.EqualValues(t, 1, pref.UserID, "user_id 不应被调用方覆盖")
	assert.True(t, pref.AutoLogin)
}

func TestUserPreference_GetByUserReturnsDefaultWhenMissing(t *testing.T) {
	db := newTestDB(t)
	repo := NewUserPreferenceRepository(db)

	pref, err := repo.GetByUser(42)
	require.NoError(t, err, "没有记录时应返回默认值而不是 ErrRecordNotFound")
	require.NotNil(t, pref)
	assert.EqualValues(t, 42, pref.UserID)
	assert.False(t, pref.RememberPassword)
	assert.Empty(t, pref.PreferredNode)
}

func TestOnlineNodeScope(t *testing.T) {
	db := newTestDB(t)
	repo := NewNodeRepository(db)

	require.NoError(t, db.Create(&model.Node{
		ID: "fresh", Name: "fresh", Address: "a", Port: 1,
		Status: "online", LastHeartbeat: time.Now(),
	}).Error)
	require.NoError(t, db.Create(&model.Node{
		ID: "stale", Name: "stale", Address: "b", Port: 2,
		Status: "online", LastHeartbeat: time.Now().Add(-30 * time.Minute),
	}).Error)
	require.NoError(t, db.Create(&model.Node{
		ID: "offline", Name: "offline", Address: "c", Port: 3,
		Status: "offline", LastHeartbeat: time.Now(),
	}).Error)

	// 心跳过期的"online"节点不应算在线 —— 计数与列表必须用同一套判定
	count, err := repo.GetOnlineCount()
	require.NoError(t, err)
	assert.EqualValues(t, 1, count)

	nodes, err := repo.GetOnlineNodes()
	require.NoError(t, err)
	require.Len(t, nodes, 1)
	assert.Equal(t, "fresh", nodes[0].ID)
}
