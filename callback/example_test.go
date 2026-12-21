package callback_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/addcnos/youdu/v3/callback"
)

func ExampleNewAppMessageHandler() {
	codec, err := callback.New(buin, appID, aesKey, token)
	if err != nil {
		panic(err)
	}

	handler := callback.NewAppMessageHandler(codec)
	handler.Handle(callback.KindText, func(ctx context.Context, ev *callback.Event) (callback.Reply, error) {
		// In production, deduplicate and accept the notification before acknowledging it.
		fmt.Printf("package %s received (%d bytes)\n", ev.PackageID, len(ev.AppMessage.Content))
		return callback.Success(), nil
	})
	mux := http.NewServeMux()
	mux.Handle("/youdu", handler)

	w := httptest.NewRecorder()
	mux.ServeHTTP(w, exampleRequest())
	fmt.Println(w.Code)
	// Output:
	// package 9007199254740993 received (5 bytes)
	// 200
}

func ExampleParseAppMessage() {
	codec, err := callback.New(buin, appID, aesKey, token)
	if err != nil {
		panic(err)
	}
	query, envelope := fixture()
	event, err := codec.Parse(query, envelope)
	if err != nil {
		panic(err)
	}
	msg, err := callback.ParseAppMessage(event)
	if err != nil {
		panic(err)
	}
	fmt.Printf("package %s received (%d bytes)\n", event.PackageID, len(msg.Content))
	data, err := codec.Encode(callback.Success())
	if err != nil {
		panic(err)
	}
	fmt.Println(string(data))
	// Output:
	// package 9007199254740993 received (5 bytes)
	// {"errcode":0,"errmsg":"ok"}
}

// exampleRequest uses the signed test fixture instead of a live Youdu server.
func exampleRequest() *http.Request {
	query, envelope := fixture()
	data, err := json.Marshal(envelope)
	if err != nil {
		panic(err)
	}
	return httptest.NewRequest(http.MethodPost, "/youdu?"+query.Encode(), bytes.NewReader(data))
}
