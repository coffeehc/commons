package cryptos

import (
	"crypto/aes"
	"errors"
)

// DataMasker 保留历史协议约定的外部变换。
type DataMasker interface {
	Mark([]byte)
	UnMark([]byte)
}

// DataEncode 写入旧格式，仅供现有协议迁移。
// Deprecated: 新业务使用受托管的密钥服务。
func DataEncode(data []byte, mask DataMasker) ([]byte, error) {
	key := GetRandBytes(16)
	vi := GetRandBytes(aes.BlockSize)
	dist, err := AesCBCEncrypt(data, key, vi, PKCS7_PADDING)
	if err != nil {
		return nil, err
	}
	if mask != nil {
		mask.Mark(key)
	}
	dist = append(vi, dist...)
	distLen := len(dist) / 2
	sourceData := make([]byte, 4+16+distLen*2)
	tokenData := sourceData[4:]
	copy(tokenData, key[:4])
	copy(tokenData[4:], dist[:distLen])
	copy(tokenData[4+distLen:], key[4:12])
	copy(tokenData[12+distLen:], dist[distLen:])
	copy(tokenData[12+distLen*2:], key[12:])
	return sourceData, nil
}

// DataDecode 仅读取旧协议，异常长度统一返回错误。
// Deprecated: 存量迁移完成后停用。
func DataDecode(sourceData []byte, mask DataMasker) ([]byte, error) {
	const overhead = 4 + 16 + aes.BlockSize
	if len(sourceData) < overhead+aes.BlockSize || (len(sourceData)-overhead)%aes.BlockSize != 0 {
		return nil, errLegacyData
	}
	dist := sourceData[4:]
	key := make([]byte, 16)
	data := make([]byte, len(dist)-16)
	dataLen := len(data) / 2
	copy(key, dist[:4])
	copy(key[4:], dist[4+dataLen:12+dataLen])
	copy(key[12:], dist[12+dataLen*2:])
	copy(data, dist[4:4+dataLen])
	copy(data[dataLen:], dist[12+dataLen:])
	if mask != nil {
		mask.UnMark(key)
	}

	data, err := AesCBCDecrypt(data[aes.BlockSize:], key, data[:aes.BlockSize], PKCS7_PADDING)
	if err != nil {
		return nil, errLegacyData
	}
	return data, nil
}

var errLegacyData = errors.New("历史数据格式无效")
