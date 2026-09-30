package tunnel

import (
	"crypto/rand"
	"encoding/json"
	"math/big"
)

// 本文件集中放置混淆层反复用到的随机数 / 序列化小工具。
//
// 这些操作此前在各处内联展开，并且外面普遍套了一层多余的互斥锁：
// 锁保护的只是「取一个随机数」本身，既无共享状态需要保护，
// 又会把全进程的随机取数串行化。

// randIndex 返回 [0, n) 内的密码学安全随机下标；n <= 0 时返回 0。
//
// 调用点此前普遍写成
//
//	mu.Lock()
//	idx, _ := rand.Int(rand.Reader, big.NewInt(int64(n)))
//	mu.Unlock()
//
// 但 crypto/rand.Reader 本身并发安全，big.NewInt 也是局部值，
// 那把锁保护不了任何东西，只会把全进程的随机取数串行化。
func randIndex(n int) int {
	if n <= 0 {
		return 0
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

// randBytes 返回 n 字节密码学安全随机数据。
func randBytes(n int) ([]byte, error) {
	if n <= 0 {
		return []byte{}, nil
	}
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, nil
}

// mustMarshalJSON 把值序列化为 JSON；失败时返回 nil。
//
// 这些值都是 map / 基础类型的组合，Marshal 实际不会失败，
// 但多个生成函数此前各写了一遍 `data, _ := json.Marshal(v)`。
func mustMarshalJSON(v interface{}) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return data
}

// pick 从候选列表中随机取一项；列表为空时返回零值。
func pick[T any](items []T) T {
	var zero T
	if len(items) == 0 {
		return zero
	}
	return items[randIndex(len(items))]
}
