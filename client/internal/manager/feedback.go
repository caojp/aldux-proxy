package manager

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// FeedbackAttachmentInfo 反馈附件元信息
type FeedbackAttachmentInfo struct {
	ID          uint   `json:"id"`
	FeedbackID  uint   `json:"feedback_id"`
	MessageID   uint   `json:"message_id"`
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"`
	FileSize    int64  `json:"file_size"`
	URL         string `json:"url"`
	CreatedAt   string `json:"created_at"`
}

// FeedbackMessageInfo 反馈消息
type FeedbackMessageInfo struct {
	ID          uint                      `json:"id"`
	FeedbackID  uint                      `json:"feedback_id"`
	SenderRole  string                    `json:"sender_role"`
	SenderID    uint                      `json:"sender_id"`
	SenderName  string                    `json:"sender_name"`
	Content     string                    `json:"content"`
	CreatedAt   string                    `json:"created_at"`
	Attachments []*FeedbackAttachmentInfo `json:"attachments"`
}

// FeedbackSummary 反馈概要
type FeedbackSummary struct {
	ID          uint   `json:"id"`
	UserID      uint   `json:"user_id"`
	Username    string `json:"username"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	LastReplyAt string `json:"last_reply_at"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// FeedbackDetail 反馈详情
type FeedbackDetail struct {
	FeedbackSummary
	Attachments []*FeedbackAttachmentInfo `json:"attachments"`
	Messages    []*FeedbackMessageInfo    `json:"messages"`
}

type apiEnvelope struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
	Total   int64           `json:"total"`
	Page    int             `json:"page"`
	Size    int             `json:"size"`
}

// feedbackMultipart 以流式方式构造 multipart 请求体，避免把附件整体读入内存。
func feedbackMultipart(fields map[string]string, filePaths []string) (io.ReadCloser, string, error) {
	pr, pw := io.Pipe()
	writer := multipart.NewWriter(pw)

	go func() {
		fail := func(err error) { _ = pw.CloseWithError(err) }

		for key, value := range fields {
			if value == "" {
				continue
			}
			if err := writer.WriteField(key, value); err != nil {
				fail(err)
				return
			}
		}

		for _, path := range filePaths {
			file, err := os.Open(path)
			if err != nil {
				fail(fmt.Errorf("open attachment %s failed: %w", path, err))
				return
			}
			part, err := writer.CreateFormFile("attachments", filepath.Base(path))
			if err != nil {
				_ = file.Close()
				fail(err)
				return
			}
			if _, err := io.Copy(part, file); err != nil {
				_ = file.Close()
				fail(err)
				return
			}
			_ = file.Close()
		}

		if err := writer.Close(); err != nil {
			fail(err)
			return
		}
		_ = pw.Close()
	}()

	return pr, writer.FormDataContentType(), nil
}

// feedbackHTTPClient 上传/下载附件耗时较长，使用独立的长超时客户端。
func (c *APIClient) feedbackHTTPClient() *http.Client {
	return &http.Client{
		Timeout:   5 * time.Minute,
		Transport: c.httpClient.Transport,
	}
}

// doFeedbackRequest 发送带鉴权的请求并解析统一响应包装。
func (c *APIClient) doFeedbackRequest(method, path string, body io.Reader, contentType string) (*apiEnvelope, error) {
	if c.config.Token == "" {
		return nil, fmt.Errorf("not logged in")
	}

	req, err := http.NewRequest(method, c.config.ManagerAddress+path, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Authorization", "Bearer "+c.config.Token)

	resp, err := c.feedbackHTTPClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("feedback request failed: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("read feedback response failed: %w", err)
	}

	var envelope apiEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("decode feedback response failed: %w", err)
	}
	if !envelope.Success {
		if envelope.Message == "" {
			envelope.Message = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("%s", envelope.Message)
	}
	return &envelope, nil
}

// CreateFeedback 提交反馈（描述 + 附件本地路径），返回创建后的详情。
func (c *APIClient) CreateFeedback(title, description string, filePaths []string) (*FeedbackDetail, error) {
	body, contentType, err := feedbackMultipart(map[string]string{
		"title":       title,
		"description": description,
	}, filePaths)
	if err != nil {
		return nil, err
	}
	defer body.Close()

	envelope, err := c.doFeedbackRequest(http.MethodPost, "/api/v1/feedback", body, contentType)
	if err != nil {
		return nil, err
	}
	var detail FeedbackDetail
	if err := json.Unmarshal(envelope.Data, &detail); err != nil {
		return nil, fmt.Errorf("decode feedback detail failed: %w", err)
	}
	return &detail, nil
}

// ListFeedbacks 获取当前用户的反馈列表。
func (c *APIClient) ListFeedbacks() ([]*FeedbackSummary, error) {
	envelope, err := c.doFeedbackRequest(http.MethodGet, "/api/v1/feedback?page=1&page_size=100", nil, "")
	if err != nil {
		return nil, err
	}
	var page struct {
		Items []*FeedbackSummary `json:"items"`
	}
	if err := json.Unmarshal(envelope.Data, &page); err != nil {
		return nil, fmt.Errorf("decode feedback list failed: %w", err)
	}
	if page.Items == nil {
		page.Items = []*FeedbackSummary{}
	}
	return page.Items, nil
}

// GetFeedback 获取反馈详情（含消息与附件元信息）。
func (c *APIClient) GetFeedback(id int64) (*FeedbackDetail, error) {
	envelope, err := c.doFeedbackRequest(http.MethodGet, fmt.Sprintf("/api/v1/feedback/%d", id), nil, "")
	if err != nil {
		return nil, err
	}
	var detail FeedbackDetail
	if err := json.Unmarshal(envelope.Data, &detail); err != nil {
		return nil, fmt.Errorf("decode feedback detail failed: %w", err)
	}
	return &detail, nil
}

// ReplyFeedback 回复自己的反馈（可带附件）。
func (c *APIClient) ReplyFeedback(id int64, content string, filePaths []string) (*FeedbackDetail, error) {
	body, contentType, err := feedbackMultipart(map[string]string{
		"content": content,
	}, filePaths)
	if err != nil {
		return nil, err
	}
	defer body.Close()

	envelope, err := c.doFeedbackRequest(
		http.MethodPost,
		fmt.Sprintf("/api/v1/feedback/%d/reply", id),
		body,
		contentType,
	)
	if err != nil {
		return nil, err
	}
	var detail FeedbackDetail
	if err := json.Unmarshal(envelope.Data, &detail); err != nil {
		return nil, fmt.Errorf("decode feedback detail failed: %w", err)
	}
	return &detail, nil
}

// DownloadFeedbackAttachment 下载附件到 destDir，返回本地文件路径。
func (c *APIClient) DownloadFeedbackAttachment(attachmentID int64, destDir string) (string, error) {
	if c.config.Token == "" {
		return "", fmt.Errorf("not logged in")
	}
	if destDir == "" {
		destDir = os.TempDir()
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}

	url := fmt.Sprintf("%s/api/v1/feedback/attachments/%d", c.config.ManagerAddress, attachmentID)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.config.Token)

	resp, err := c.feedbackHTTPClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("download attachment failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download attachment failed: HTTP %d", resp.StatusCode)
	}

	fileName := fmt.Sprintf("attachment-%d", attachmentID)
	if disposition := resp.Header.Get("Content-Disposition"); disposition != "" {
		if _, params, err := mime.ParseMediaType(disposition); err == nil && params["filename"] != "" {
			fileName = filepath.Base(params["filename"])
		}
	}

	destPath := filepath.Join(destDir, time.Now().Format("20060102-150405")+"-"+fileName)
	out, err := os.Create(destPath)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		_ = out.Close()
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	return destPath, nil
}

// FeedbackAttachmentURL 返回附件相对下载路径（供上层拼接展示）。
func FeedbackAttachmentURL(id uint) string {
	return "/api/v1/feedback/attachments/" + strconv.FormatUint(uint64(id), 10)
}

// HasToken 是否已登录（供移动端在调用前做快速判断）。
func (c *APIClient) HasToken() bool {
	return strings.TrimSpace(c.config.Token) != ""
}
