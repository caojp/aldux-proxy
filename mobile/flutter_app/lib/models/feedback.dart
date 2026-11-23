import 'dart:convert';

/// 反馈状态
enum FeedbackStatus {
  open,
  replied,
  closed;

  String get label => switch (this) {
        FeedbackStatus.open => '待处理',
        FeedbackStatus.replied => '已回复',
        FeedbackStatus.closed => '已关闭',
      };

  static FeedbackStatus parse(String? raw) => switch (raw) {
        'replied' => FeedbackStatus.replied,
        'closed' => FeedbackStatus.closed,
        _ => FeedbackStatus.open,
      };
}

/// 解析后端时间字符串；Go 零值时间返回 null。
DateTime? parseFeedbackTime(String? raw) {
  if (raw == null || raw.isEmpty) return null;
  final parsed = DateTime.tryParse(raw);
  if (parsed == null || parsed.year <= 1970) return null;
  return parsed.toLocal();
}

/// 反馈附件
class FeedbackAttachment {
  const FeedbackAttachment({
    required this.id,
    required this.feedbackId,
    required this.messageId,
    required this.fileName,
    required this.contentType,
    required this.fileSize,
    required this.createdAt,
  });

  final int id;
  final int feedbackId;
  final int messageId;
  final String fileName;
  final String contentType;
  final int fileSize;
  final DateTime? createdAt;

  bool get isImage => contentType.startsWith('image/');
  bool get isVideo => contentType.startsWith('video/');

  factory FeedbackAttachment.fromMap(Map<String, dynamic> map) {
    return FeedbackAttachment(
      id: _asInt(map['id']),
      feedbackId: _asInt(map['feedback_id']),
      messageId: _asInt(map['message_id']),
      fileName: map['file_name']?.toString() ?? '附件',
      contentType: map['content_type']?.toString() ?? '',
      fileSize: _asInt(map['file_size']),
      createdAt: parseFeedbackTime(map['created_at']?.toString()),
    );
  }
}

/// 反馈消息
class FeedbackMessage {
  const FeedbackMessage({
    required this.id,
    required this.senderRole,
    required this.senderName,
    required this.content,
    required this.createdAt,
    required this.attachments,
  });

  final int id;
  final String senderRole; // user / admin
  final String senderName;
  final String content;
  final DateTime? createdAt;
  final List<FeedbackAttachment> attachments;

  bool get isAdmin => senderRole == 'admin';

  factory FeedbackMessage.fromMap(Map<String, dynamic> map) {
    final rawAttachments = map['attachments'];
    return FeedbackMessage(
      id: _asInt(map['id']),
      senderRole: map['sender_role']?.toString() ?? 'user',
      senderName: map['sender_name']?.toString() ?? '',
      content: map['content']?.toString() ?? '',
      createdAt: parseFeedbackTime(map['created_at']?.toString()),
      attachments: rawAttachments is List
          ? rawAttachments
              .whereType<Map>()
              .map((e) => FeedbackAttachment.fromMap(e.cast<String, dynamic>()))
              .toList()
          : const [],
    );
  }
}

/// 反馈概要（列表用）
class FeedbackSummary {
  const FeedbackSummary({
    required this.id,
    required this.userId,
    required this.username,
    required this.title,
    required this.description,
    required this.status,
    required this.lastReplyAt,
    required this.createdAt,
    required this.updatedAt,
  });

  final int id;
  final int userId;
  final String username;
  final String title;
  final String description;
  final FeedbackStatus status;
  final DateTime? lastReplyAt;
  final DateTime? createdAt;
  final DateTime? updatedAt;

  String get displayTitle => title.isNotEmpty ? title : '反馈 #$id';

  factory FeedbackSummary.fromMap(Map<String, dynamic> map) {
    return FeedbackSummary(
      id: _asInt(map['id']),
      userId: _asInt(map['user_id']),
      username: map['username']?.toString() ?? '',
      title: map['title']?.toString() ?? '',
      description: map['description']?.toString() ?? '',
      status: FeedbackStatus.parse(map['status']?.toString()),
      lastReplyAt: parseFeedbackTime(map['last_reply_at']?.toString()),
      createdAt: parseFeedbackTime(map['created_at']?.toString()),
      updatedAt: parseFeedbackTime(map['updated_at']?.toString()),
    );
  }
}

/// 反馈详情（含消息时间线）
class FeedbackDetail extends FeedbackSummary {
  const FeedbackDetail({
    required super.id,
    required super.userId,
    required super.username,
    required super.title,
    required super.description,
    required super.status,
    required super.lastReplyAt,
    required super.createdAt,
    required super.updatedAt,
    required this.attachments,
    required this.messages,
  });

  final List<FeedbackAttachment> attachments;
  final List<FeedbackMessage> messages;

  factory FeedbackDetail.fromMap(Map<String, dynamic> map) {
    final rawAttachments = map['attachments'];
    final rawMessages = map['messages'];
    return FeedbackDetail(
      id: _asInt(map['id']),
      userId: _asInt(map['user_id']),
      username: map['username']?.toString() ?? '',
      title: map['title']?.toString() ?? '',
      description: map['description']?.toString() ?? '',
      status: FeedbackStatus.parse(map['status']?.toString()),
      lastReplyAt: parseFeedbackTime(map['last_reply_at']?.toString()),
      createdAt: parseFeedbackTime(map['created_at']?.toString()),
      updatedAt: parseFeedbackTime(map['updated_at']?.toString()),
      attachments: rawAttachments is List
          ? rawAttachments
              .whereType<Map>()
              .map((e) => FeedbackAttachment.fromMap(e.cast<String, dynamic>()))
              .toList()
          : const [],
      messages: rawMessages is List
          ? rawMessages
              .whereType<Map>()
              .map((e) => FeedbackMessage.fromMap(e.cast<String, dynamic>()))
              .toList()
          : const [],
    );
  }

  static FeedbackDetail fromJson(String raw) {
    final decoded = jsonDecode(raw);
    if (decoded is! Map) {
      throw const FormatException('反馈详情格式不正确');
    }
    return FeedbackDetail.fromMap(decoded.cast<String, dynamic>());
  }

  static List<FeedbackSummary> listFromJson(String raw) {
    final decoded = jsonDecode(raw);
    if (decoded is! List) return const [];
    return decoded
        .whereType<Map>()
        .map((e) => FeedbackSummary.fromMap(e.cast<String, dynamic>()))
        .toList();
  }
}

int _asInt(dynamic value) {
  if (value is int) return value;
  if (value is num) return value.toInt();
  return int.tryParse(value?.toString() ?? '') ?? 0;
}
