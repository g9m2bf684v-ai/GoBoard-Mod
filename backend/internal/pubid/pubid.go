// Package pubid 生成公开的用户 ID。它只在 User/Staff API 中出现，Admin 和内部
// 关联仍使用 user.id。值是随机 31 位正整数，范围可安全放在 JavaScript number 中。
package pubid

import (
	"crypto/rand"
	"errors"
	"math/big"
)

const Max = int64(1<<31 - 1)

// New 返回 1..Max 的随机值。调用方仍需在唯一索引冲突时重试。
func New() (int64, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(Max))
	if err != nil {
		return 0, err
	}
	v := n.Int64() + 1
	if v < 1 || v > Max {
		return 0, errors.New("公开 ID 超出范围")
	}
	return v, nil
}
