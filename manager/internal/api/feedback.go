package api

import (
	"aldux-proxy/manager/internal/model"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

// 反馈附件限制：单文件 20MB、每条消息最多 6 个、整包上限 140MB。
const (
	feedbackMaxFiles    = 6
	feedbackMaxFileSize = 20 << 20
	feedbackMaxBodySize = 140 << 20
)

// feedbackAttachmentDTO 附件元信息（不包含 BLOB 内容）。
type feedbackAttachmentDTO struct {
	ID          uint      `json:"id"`
	FeedbackID  uint      `json:"feedback_id"`
	MessageID   uint      `json:"message_id"`
	FileName    string    `json:"file_name"`
	ContentType string    `json:"content_type"`
	FileSize    int64     `json:"file_size"`
	URL         string    `json:"url"`
	CreatedAt   time.Time `json:"created_at"`
}

// feedbackMessageDTO 消息 + 该消息的附件。
type feedbackMessageDTO struct {
	ID          uint                     `json:"id"`
	FeedbackID  uint                     `json:"feedback_id"`
	SenderRole  string                   `json:"sender_role"`
	SenderID    uint                     `json:"sender_id"`
	SenderName  string                   `json:"sender_name"`
	Content     string                   `json:"content"`
	CreatedAt   time.Time                `json:"created_at"`
	Attachments []*feedbackAttachmentDTO `json:"attachments"`
}

// feedbackDetailDTO 反馈详情。
type feedbackDetailDTO struct {
	model.Feedback
	Attachments []*feedbackAttachmentDTO `json:"attachments"`
	Messages    []*feedbackMessageDTO    `json:"messages"`
}

// attachmentDTO 把附件模型转换成对外 DTO。
func attachmentDTO(att *model.FeedbackAttachment) *feedbackAttachmentDTO {
	return &feedbackAttachmentDTO{
		ID:          att.ID,
		FeedbackID:  att.FeedbackID,
		MessageID:   att.MessageID,
		FileName:    att.FileName,
		ContentType: att.ContentType,
		FileSize:    att.FileSize,
		URL:         fmt.Sprintf("/api/v1/feedback/attachments/%d", att.ID),
		CreatedAt:   att.CreatedAt,
	}
}

// feedbackUpload 一次 multipart 提交解析出来的字段与附件。
type feedbackUpload struct {
	Title       string
	Content     string
	Attachments []*model.FeedbackAttachment
}

// parseFeedbackMultipart 解析反馈/回复的 multipart 请求。
// contentField 指定正文所在的表单字段（创建用 description，回复用 content）。
func (h *APIHandler) parseFeedbackMultipart(w http.ResponseWriter, r *http.Request, contentField string) (*feedbackUpload, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, feedbackMaxBodySize)
	if err := r.ParseMultipartForm(feedbackMaxBodySize); err != nil {
		h.writeError(w, "上传内容过大或格式不正确", http.StatusBadRequest)
		return nil, false
	}

	upload := &feedbackUpload{
		Title:   strings.TrimSpace(r.FormValue("title")),
		Content: strings.TrimSpace(r.FormValue(contentField)),
	}
	if upload.Content == "" {
		h.writeError(w, "反馈内容不能为空", http.StatusBadRequest)
		return nil, false
	}
	if len(upload.Content) > 5000 {
		h.writeError(w, "反馈内容过长（最多 5000 字）", http.StatusBadRequest)
		return nil, false
	}
	if len(upload.Title) > 128 {
		h.writeError(w, "标题过长（最多 128 字）", http.StatusBadRequest)
		return nil, false
	}

	if r.MultipartForm == nil {
		return upload, true
	}
	files := r.MultipartForm.File["attachments"]
	if len(files) > feedbackMaxFiles {
		h.writeError(w, fmt.Sprintf("附件数量超出限制（最多 %d 个）", feedbackMaxFiles), http.StatusBadRequest)
		return nil, false
	}

	for _, fh := range files {
		if fh.Size > feedbackMaxFileSize {
			h.writeError(w, fmt.Sprintf("附件 %s 超过 20MB 限制", fh.Filename), http.StatusBadRequest)
			return nil, false
		}
		file, err := fh.Open()
		if err != nil {
			h.writeError(w, "读取上传附件失败", http.StatusBadRequest)
			return nil, false
		}
		data, err := io.ReadAll(io.LimitReader(file, feedbackMaxFileSize+1))
		_ = file.Close()
		if err != nil {
			h.writeError(w, "读取上传附件失败", http.StatusBadRequest)
			return nil, false
		}
		if len(data) > feedbackMaxFileSize {
			h.writeError(w, fmt.Sprintf("附件 %s 超过 20MB 限制", fh.Filename), http.StatusBadRequest)
			return nil, false
		}

		contentType := fh.Header.Get("Content-Type")
		if contentType == "" || contentType == "application/octet-stream" {
			contentType = http.DetectContentType(data)
		}
		upload.Attachments = append(upload.Attachments, &model.FeedbackAttachment{
			FileName:    filepath.Base(fh.Filename),
			ContentType: contentType,
			FileSize:    int64(len(data)),
			Data:        data,
		})
	}

	return upload, true
}

// HandleFeedbackRoot 处理 /api/v1/feedback 根路径：GET 列表 / POST 创建。
func (h *APIHandler) HandleFeedbackRoot(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.ListMyFeedbacks(w, r)
	case http.MethodPost:
		h.CreateFeedback(w, r)
	default:
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// CreateFeedback 用户提交反馈（描述 + 图片/视频/文件）。
func (h *APIHandler) CreateFeedback(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "Feedback repository", h.feedbackRepo != nil) {
		return
	}
	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}
	upload, ok := h.parseFeedbackMultipart(w, r, "description")
	if !ok {
		return
	}

	feedback := &model.Feedback{
		UserID:      userID,
		Username:    h.getUsernameFromContext(r),
		Title:       upload.Title,
		Description: upload.Content,
		Status:      model.FeedbackStatusOpen,
	}
	if err := h.feedbackRepo.Create(feedback); err != nil {
		h.writeError(w, "提交反馈失败", http.StatusInternalServerError)
		return
	}

	if err := h.saveFeedbackMessage(feedback, model.FeedbackSenderUser, userID, upload.Content, upload.Attachments); err != nil {
		h.writeError(w, "保存反馈内容失败", http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, h.buildFeedbackDetail(feedback))
}

// ListMyFeedbacks 当前用户的反馈列表。
func (h *APIHandler) ListMyFeedbacks(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "Feedback repository", h.feedbackRepo != nil) {
		return
	}
	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}
	page, pageSize := pagination(r, DefaultPageSize, MaxPageSize)
	items, total, err := h.feedbackRepo.ListByUser(userID, page, pageSize)
	if err != nil {
		h.writeError(w, "获取反馈列表失败", http.StatusInternalServerError)
		return
	}
	h.writePage(w, items, total, page, pageSize, nil)
}

// HandleMyFeedback 处理 /api/v1/feedback/ 下的详情、回复与附件下载。
func (h *APIHandler) HandleMyFeedback(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "Feedback repository", h.feedbackRepo != nil) {
		return
	}
	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}

	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/feedback/")
	if strings.HasPrefix(rest, "attachments/") {
		h.downloadFeedbackAttachment(w, r, strings.TrimPrefix(rest, "attachments/"), userID)
		return
	}

	parts := strings.Split(strings.Trim(rest, "/"), "/")
	id, err := strconv.ParseUint(parts[0], 10, 32)
	if err != nil || id == 0 {
		h.writeError(w, "无效的反馈 ID", http.StatusBadRequest)
		return
	}

	if len(parts) == 2 && parts[1] == "reply" {
		if r.Method != http.MethodPost {
			h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h.replyFeedback(w, r, uint(id), userID, false)
		return
	}
	if len(parts) != 1 {
		h.writeError(w, "Not found", http.StatusNotFound)
		return
	}
	if r.Method != http.MethodGet {
		h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	h.getFeedbackDetail(w, uint(id), userID, false)
}

// AdminListFeedbacks 管理员查看全部反馈（含账户信息与时间）。
func (h *APIHandler) AdminListFeedbacks(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "Feedback repository", h.feedbackRepo != nil) {
		return
	}
	page, pageSize := pagination(r, DefaultPageSize, MaxPageSize)
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	keyword := strings.TrimSpace(r.URL.Query().Get("keyword"))
	items, total, err := h.feedbackRepo.ListAll(page, pageSize, status, keyword)
	if err != nil {
		h.writeError(w, "获取反馈列表失败", http.StatusInternalServerError)
		return
	}
	h.writePage(w, items, total, page, pageSize, map[string]interface{}{
		"status":  status,
		"keyword": keyword,
	})
}

// HandleAdminFeedback 处理 /api/v1/admin/feedback/ 下的详情、回复与状态更新。
func (h *APIHandler) HandleAdminFeedback(w http.ResponseWriter, r *http.Request) {
	if !h.requireEnabled(w, "Feedback repository", h.feedbackRepo != nil) {
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/admin/feedback/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	id, err := strconv.ParseUint(parts[0], 10, 32)
	if err != nil || id == 0 {
		h.writeError(w, "无效的反馈 ID", http.StatusBadRequest)
		return
	}

	switch {
	case len(parts) == 2 && parts[1] == "reply":
		if r.Method != http.MethodPost {
			h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h.replyFeedback(w, r, uint(id), h.getUserIDFromContext(r), true)
	case len(parts) == 2 && parts[1] == "status":
		if r.Method != http.MethodPut {
			h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h.updateFeedbackStatus(w, r, uint(id))
	case len(parts) == 1:
		if r.Method != http.MethodGet {
			h.writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h.getFeedbackDetail(w, uint(id), 0, true)
	default:
		h.writeError(w, "Not found", http.StatusNotFound)
	}
}

// saveFeedbackMessage 追加一条消息并保存其附件。
func (h *APIHandler) saveFeedbackMessage(
	feedback *model.Feedback,
	senderRole string,
	senderID uint,
	content string,
	attachments []*model.FeedbackAttachment,
) error {
	message := &model.FeedbackMessage{
		FeedbackID: feedback.ID,
		SenderRole: senderRole,
		SenderID:   senderID,
		SenderName: feedback.Username,
		Content:    content,
	}
	if senderRole == model.FeedbackSenderAdmin {
		message.SenderName = "管理员"
	}
	if err := h.feedbackRepo.AddMessage(message); err != nil {
		return err
	}
	for _, att := range attachments {
		att.FeedbackID = feedback.ID
		att.MessageID = message.ID
		if err := h.feedbackRepo.AddAttachment(att); err != nil {
			return err
		}
	}

	status := model.FeedbackStatusOpen
	if senderRole == model.FeedbackSenderAdmin {
		status = model.FeedbackStatusReplied
	}
	if err := h.feedbackRepo.Touch(feedback.ID, status); err != nil {
		return err
	}

	// 同步内存中的主体，保证本次响应返回最新状态与最近回复时间。
	now := time.Now()
	feedback.Status = status
	feedback.LastReplyAt = now
	feedback.UpdatedAt = now
	return nil
}

// replyFeedback 用户或管理员回复反馈。
func (h *APIHandler) replyFeedback(w http.ResponseWriter, r *http.Request, feedbackID, senderID uint, admin bool) {
	feedback, err := h.feedbackRepo.GetByID(feedbackID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			h.writeError(w, "反馈不存在", http.StatusNotFound)
			return
		}
		h.writeError(w, "获取反馈失败", http.StatusInternalServerError)
		return
	}

	if !admin {
		if feedback.UserID != senderID {
			h.writeError(w, "无权访问该反馈", http.StatusForbidden)
			return
		}
		if feedback.Status == model.FeedbackStatusClosed {
			h.writeError(w, "该反馈已关闭，无法继续回复", http.StatusBadRequest)
			return
		}
	}

	upload, ok := h.parseFeedbackMultipart(w, r, "content")
	if !ok {
		return
	}

	role := model.FeedbackSenderUser
	if admin {
		role = model.FeedbackSenderAdmin
	}
	if err := h.saveFeedbackMessage(feedback, role, senderID, upload.Content, upload.Attachments); err != nil {
		h.writeError(w, "保存回复失败", http.StatusInternalServerError)
		return
	}

	h.writeSuccess(w, h.buildFeedbackDetail(feedback))
}

// getFeedbackDetail 返回反馈详情；admin=false 时校验归属。
func (h *APIHandler) getFeedbackDetail(w http.ResponseWriter, id, userID uint, admin bool) {
	feedback, err := h.feedbackRepo.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			h.writeError(w, "反馈不存在", http.StatusNotFound)
			return
		}
		h.writeError(w, "获取反馈失败", http.StatusInternalServerError)
		return
	}
	if !admin && feedback.UserID != userID {
		h.writeError(w, "无权访问该反馈", http.StatusForbidden)
		return
	}
	h.writeSuccess(w, h.buildFeedbackDetail(feedback))
}

// buildFeedbackDetail 组装带消息与附件的详情。
func (h *APIHandler) buildFeedbackDetail(feedback *model.Feedback) *feedbackDetailDTO {
	detail := &feedbackDetailDTO{
		Feedback:    *feedback,
		Attachments: []*feedbackAttachmentDTO{},
		Messages:    []*feedbackMessageDTO{},
	}

	attachments, err := h.feedbackRepo.ListAttachmentMeta(feedback.ID)
	if err != nil {
		return detail
	}
	byMessage := make(map[uint][]*feedbackAttachmentDTO)
	for _, att := range attachments {
		dto := attachmentDTO(att)
		detail.Attachments = append(detail.Attachments, dto)
		byMessage[att.MessageID] = append(byMessage[att.MessageID], dto)
	}

	messages, err := h.feedbackRepo.ListMessages(feedback.ID)
	if err != nil {
		return detail
	}
	for _, msg := range messages {
		msgAtts := byMessage[msg.ID]
		if msgAtts == nil {
			msgAtts = []*feedbackAttachmentDTO{}
		}
		detail.Messages = append(detail.Messages, &feedbackMessageDTO{
			ID:          msg.ID,
			FeedbackID:  msg.FeedbackID,
			SenderRole:  msg.SenderRole,
			SenderID:    msg.SenderID,
			SenderName:  msg.SenderName,
			Content:     msg.Content,
			CreatedAt:   msg.CreatedAt,
			Attachments: msgAtts,
		})
	}
	return detail
}

// downloadFeedbackAttachment 下载附件；本人或反馈管理员可访问。
func (h *APIHandler) downloadFeedbackAttachment(w http.ResponseWriter, r *http.Request, rawID string, userID uint) {
	attachmentID, err := strconv.ParseUint(strings.Trim(rawID, "/"), 10, 32)
	if err != nil || attachmentID == 0 {
		h.writeError(w, "无效的附件 ID", http.StatusBadRequest)
		return
	}

	att, err := h.feedbackRepo.GetAttachment(uint(attachmentID))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			h.writeError(w, "附件不存在", http.StatusNotFound)
			return
		}
		h.writeError(w, "获取附件失败", http.StatusInternalServerError)
		return
	}

	feedback, err := h.feedbackRepo.GetByID(att.FeedbackID)
	if err != nil {
		h.writeError(w, "获取反馈失败", http.StatusInternalServerError)
		return
	}
	if feedback.UserID != userID && !model.HasPermission(r.Header.Get("X-User-Role"), model.PermFeedbackManage) {
		h.writeError(w, "无权访问该附件", http.StatusForbidden)
		return
	}

	contentType := att.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": att.FileName}))
	w.Header().Set("Content-Length", strconv.FormatInt(int64(len(att.Data)), 10))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(att.Data)
}

// updateFeedbackStatus 管理员更新反馈状态。
func (h *APIHandler) updateFeedbackStatus(w http.ResponseWriter, r *http.Request, feedbackID uint) {
	var req struct {
		Status string `json:"status"`
	}
	if !h.decodeJSON(w, r, &req, "Invalid request") {
		return
	}
	switch req.Status {
	case model.FeedbackStatusOpen, model.FeedbackStatusReplied, model.FeedbackStatusClosed:
	default:
		h.writeError(w, "无效的反馈状态", http.StatusBadRequest)
		return
	}

	if _, err := h.feedbackRepo.GetByID(feedbackID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			h.writeError(w, "反馈不存在", http.StatusNotFound)
			return
		}
		h.writeError(w, "获取反馈失败", http.StatusInternalServerError)
		return
	}
	if err := h.feedbackRepo.UpdateStatus(feedbackID, req.Status); err != nil {
		h.writeError(w, "更新状态失败", http.StatusInternalServerError)
		return
	}
	h.writeSuccess(w, map[string]string{"status": req.Status})
}
