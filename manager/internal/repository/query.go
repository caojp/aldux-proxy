package repository

import "gorm.io/gorm"

// 分页参数的边界。抽成常量后，各仓库不再各自处理非法入参。
const (
	// DefaultPageSize 未指定或非法时使用的每页条数
	DefaultPageSize = 20
	// MaxPageSize 单页条数上限，防止客户端传入超大 pageSize 拖垮数据库
	MaxPageSize = 200
)

// ListOptions 描述一次分页查询：页码、每页条数、排序与可选过滤条件。
//
// 各仓库的 List 方法原本各自手写 "count → offset → limit → find"，
// 差异只在排序和过滤上；把差异抽成这个结构体后，分页骨架只需实现一次。
type ListOptions struct {
	Page     int
	PageSize int
	// Order 例如 "created_at DESC"；为空表示不指定排序
	Order string
	// Filter 追加 WHERE 条件；为 nil 表示不过滤。
	// 计数与取数会各调用一次，因此必须是无副作用的纯函数。
	Filter func(*gorm.DB) *gorm.DB
}

// normalized 修正非法分页参数，保证 offset / limit 始终合法
func (o ListOptions) normalized() ListOptions {
	if o.Page < 1 {
		o.Page = 1
	}
	if o.PageSize < 1 {
		o.PageSize = DefaultPageSize
	}
	if o.PageSize > MaxPageSize {
		o.PageSize = MaxPageSize
	}
	return o
}

// offset 计算 SQL OFFSET
func (o ListOptions) offset() int {
	return (o.Page - 1) * o.PageSize
}

// Paginate 通用分页查询，消除各仓库中重复的分页模板。
//
// 计数与取数各自构建一次查询，避免复用同一个 *gorm.DB 造成条件污染
// （GORM 的 Count 会改写 statement，复用同一实例是有坑的）。
//
// T 为元素类型，调用方通常写成 *model.Xxx，以保持与既有方法签名一致。
func Paginate[T any](db *gorm.DB, model any, opts ListOptions) ([]T, int64, error) {
	opts = opts.normalized()

	countQuery := db.Model(model)
	if opts.Filter != nil {
		countQuery = opts.Filter(countQuery)
	}
	var total int64
	if err := countQuery.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	findQuery := db.Model(model)
	if opts.Filter != nil {
		findQuery = opts.Filter(findQuery)
	}
	if opts.Order != "" {
		findQuery = findQuery.Order(opts.Order)
	}

	var items []T
	if err := findQuery.Offset(opts.offset()).Limit(opts.PageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// findOne 执行"取一条记录"的查询，并把结果以指针返回。
//
// 消除各仓库里重复的：
//
//	var x model.T
//	err := ...First(&x).Error
//	if err != nil { return nil, err }
//	return &x, nil
//
// 传入的 q 必须是尚未终结的查询（例如 db.Where(...)），
// findOne 内部负责补上 First 并执行。
func findOne[T any](q *gorm.DB) (*T, error) {
	var item T
	if err := q.First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}
