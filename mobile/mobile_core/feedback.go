package mobile_core

import (
	"encoding/json"
	"fmt"

	"aldux-proxy/client/internal/manager"
)

// feedbackClientLocked 返回已登录的 API 客户端（调用方需持有读锁或确保 apiClient 已初始化）。
func (c *CoreClient) feedbackClient() (*manager.APIClient, error) {
	c.mu.RLock()
	api := c.apiClient
	c.mu.RUnlock()
	if api == nil {
		return nil, fmt.Errorf("not logged in")
	}
	return api, nil
}

// parseFilePaths 解析 Flutter 传入的 JSON 数组（null / 空串视为无附件）。
func parseFilePaths(raw string) []string {
	if raw == "" {
		return nil
	}
	var paths []string
	if err := json.Unmarshal([]byte(raw), &paths); err != nil {
		return nil
	}
	return paths
}

// marshalFeedback 把反馈结构序列化为 JSON 字符串返回给 Flutter。
func marshalFeedback(v interface{}) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// CreateFeedback 提交反馈（标题、描述、附件本地路径 JSON 数组），返回详情 JSON。
func (c *CoreClient) CreateFeedback(title, description, filePathsJSON string) (string, error) {
	api, err := c.feedbackClient()
	if err != nil {
		return "", err
	}
	detail, err := api.CreateFeedback(title, description, parseFilePaths(filePathsJSON))
	if err != nil {
		c.log("ERROR", "提交反馈失败: %v", err)
		return "", err
	}
	c.log("INFO", "反馈已提交，编号 %d", detail.ID)
	return marshalFeedback(detail)
}

// ListFeedbacks 获取我的反馈列表，返回 JSON 数组。
func (c *CoreClient) ListFeedbacks() (string, error) {
	api, err := c.feedbackClient()
	if err != nil {
		return "", err
	}
	items, err := api.ListFeedbacks()
	if err != nil {
		c.log("ERROR", "获取反馈列表失败: %v", err)
		return "", err
	}
	return marshalFeedback(items)
}

// GetFeedback 获取反馈详情（含消息与附件），返回 JSON。
func (c *CoreClient) GetFeedback(id int64) (string, error) {
	api, err := c.feedbackClient()
	if err != nil {
		return "", err
	}
	detail, err := api.GetFeedback(id)
	if err != nil {
		c.log("ERROR", "获取反馈详情失败: %v", err)
		return "", err
	}
	return marshalFeedback(detail)
}

// ReplyFeedback 回复自己的反馈（可带附件），返回更新后的详情 JSON。
func (c *CoreClient) ReplyFeedback(id int64, content, filePathsJSON string) (string, error) {
	api, err := c.feedbackClient()
	if err != nil {
		return "", err
	}
	detail, err := api.ReplyFeedback(id, content, parseFilePaths(filePathsJSON))
	if err != nil {
		c.log("ERROR", "回复反馈失败: %v", err)
		return "", err
	}
	return marshalFeedback(detail)
}

// DownloadFeedbackAttachment 下载反馈附件到 destDir，返回本地文件路径。
func (c *CoreClient) DownloadFeedbackAttachment(id int64, destDir string) (string, error) {
	api, err := c.feedbackClient()
	if err != nil {
		return "", err
	}
	path, err := api.DownloadFeedbackAttachment(id, destDir)
	if err != nil {
		c.log("ERROR", "下载附件失败: %v", err)
		return "", err
	}
	return path, nil
}
