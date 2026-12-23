package cryptos

import "crypto/rand"

// GetRandBytes 返回指定长度的随机字节，非正长度返回空切片。
func GetRandBytes(size int) []byte {
	data := make([]byte, max(0, size))
	rand.Read(data)
	return data
}
