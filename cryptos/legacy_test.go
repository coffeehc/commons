package cryptos

import (
	"bytes"
	"testing"
)

func TestLegacyRead(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("历史数据"), make([]byte, 32)} {
		encoded, err := DataEncode(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DataDecode(encoded, nil)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatal(err)
		}
	}
	for n := 0; n < 52; n++ {
		if _, err := DataDecode(make([]byte, n), nil); err == nil {
			t.Fatal(n)
		}
	}
	for _, n := range []int{0, 3, 17} {
		if _, err := AesCBCDecrypt(make([]byte, n), make([]byte, 16), make([]byte, 16), PKCS5_PADDING); err == nil {
			t.Fatal(n)
		}
	}
}
