package cryptos

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"errors"
)

const PKCS5_PADDING = "PKCS5"
const PKCS7_PADDING = "PKCS7"

// AesCBCEncrypt 仅写入已有系统使用的两种历史填充格式。
func AesCBCEncrypt(src, key, iv []byte, padding string) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(iv) != aes.BlockSize || (padding != PKCS5_PADDING && padding != PKCS7_PADDING) {
		return nil, errors.New("无效的 CBC 参数")
	}
	n := aes.BlockSize - len(src)%aes.BlockSize
	dst := make([]byte, len(src)+n)
	copy(dst, src)
	copy(dst[len(src):], bytes.Repeat([]byte{byte(n)}, n))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(dst, dst)
	return dst, nil
}

// AesCBCDecrypt 读取历史数据。拒绝不完整的输入和不符合约定的填充。
func AesCBCDecrypt(src, key, iv []byte, padding string) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(iv) != aes.BlockSize || len(src) == 0 || len(src)%aes.BlockSize != 0 || (padding != PKCS5_PADDING && padding != PKCS7_PADDING) {
		return nil, errLegacyData
	}
	dst := make([]byte, len(src))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(dst, src)
	n := int(dst[len(dst)-1])
	if n == 0 || n > aes.BlockSize || !bytes.Equal(dst[len(dst)-n:], bytes.Repeat([]byte{byte(n)}, n)) {
		return nil, errLegacyData
	}
	return dst[:len(dst)-n], nil
}
