package protocol

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/addcnos/youdu/v3/internal/crypto"
)

func TestEnvelope(t *testing.T) {
	const appID = "app"
	codec, err := crypto.New(base64.StdEncoding.EncodeToString(make([]byte, 32)), appID)
	require.NoError(t, err)

	t.Run("encrypted JSON", func(t *testing.T) {
		data, err := Encode(codec, 123, appID, map[string]string{"name": "example"})
		require.NoError(t, err)
		var req Request
		require.NoError(t, json.Unmarshal(data, &req))
		assert.Equal(t, 123, req.Buin)
		assert.Equal(t, appID, req.AppID)
		envelope, err := json.Marshal(map[string]any{"errcode": 0, "encrypt": req.Encrypt})
		require.NoError(t, err)
		resp, err := Decode(bytes.NewReader(envelope))
		require.NoError(t, err)
		var result map[string]string
		require.NoError(t, resp.Decrypt(codec, &result))
		assert.True(t, result["name"] == "example")
	})

	t.Run("malformed envelope", func(t *testing.T) {
		for _, input := range []string{`{"errcode":`, `{"errcode":null}`, `{"errcode":0}{}`} {
			_, err := Decode(strings.NewReader(input))
			assert.Error(t, err)
		}
	})
	t.Run("invalid decrypted value", func(t *testing.T) {
		for _, input := range []string{" null ", `{"name":`} {
			cipher, err := codec.Encrypt([]byte(input))
			require.NoError(t, err)
			value, err := json.Marshal(cipher)
			require.NoError(t, err)
			resp := Response{Encrypt: value}
			var result map[string]string
			assert.Error(t, resp.Decrypt(codec, &result))
			assert.Nil(t, result)
		}
	})
}
