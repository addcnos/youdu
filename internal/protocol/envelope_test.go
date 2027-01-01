package protocol

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"testing/iotest"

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

	t.Run("end of stream", func(t *testing.T) {
		resp, err := Decode(iotest.DataErrReader(strings.NewReader(`{"errcode":0}` + " \n\t")))
		require.NoError(t, err)
		require.NotNil(t, resp.Code)
		assert.Zero(t, *resp.Code)
	})
	t.Run("malformed envelope", func(t *testing.T) {
		for _, input := range []string{
			"", "{", `["private"]`, `{"errcode":`, `{"errcode":null}`, `{"errcode":0`,
			`{"errmsg":"private`, `{"errcode":0}{}`, `{"errcode":0}private`, `{"errcode":0}"private`,
		} {
			_, err := Decode(strings.NewReader(input))
			require.Error(t, err)
			assert.NotErrorIs(t, err, io.EOF)
			assert.NotErrorIs(t, err, io.ErrUnexpectedEOF)
			assert.NotContains(t, err.Error(), "private")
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

func TestDecodeReadError(t *testing.T) {
	const success = `{"errcode":0}`
	for _, tc := range []struct {
		name string
		body io.Reader
		want error
	}{
		{"before object", iotest.ErrReader(io.ErrUnexpectedEOF), io.ErrUnexpectedEOF},
		{"after opening brace", iotest.TimeoutReader(strings.NewReader("{")), iotest.ErrTimeout},
		{"after object", io.MultiReader(strings.NewReader(success),
			iotest.ErrReader(io.ErrUnexpectedEOF)), io.ErrUnexpectedEOF},
		{"with final bytes", iotest.DataErrReader(iotest.TimeoutReader(strings.NewReader(success))), iotest.ErrTimeout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Decode(tc.body)
			assert.ErrorIs(t, err, tc.want)
		})
	}
	t.Run("extra object before read error", func(t *testing.T) {
		body := iotest.DataErrReader(iotest.TimeoutReader(strings.NewReader(success + "{}")))
		_, err := Decode(body)
		require.Error(t, err)
		assert.NotErrorIs(t, err, iotest.ErrTimeout)
	})
}
