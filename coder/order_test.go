package coder

import (
	"bytes"
	"testing"
)

func TestIntegerWireOrder(t *testing.T) {
	for _, tc := range []struct {
		codec Coder
		want  []byte
	}{{Int64Coder, []byte{1, 2, 3, 4, 5, 6, 7, 8}}, {Int64LECoder, []byte{8, 7, 6, 5, 4, 3, 2, 1}}} {
		const x = int64(0x0102030405060708)
		data, err := tc.codec.Marshal(x)
		if err != nil || !bytes.Equal(data, tc.want) {
			t.Fatal(data, err)
		}
		var n int64
		if err := tc.codec.Unmarshal(tc.want, &n); err != nil || n != x {
			t.Fatal(n, err)
		}
	}
}
