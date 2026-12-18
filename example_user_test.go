package youdu_test

import (
	"context"
	"fmt"

	"github.com/addcnos/youdu/v3"
)

func ExampleUserService_Get() {
	server, aesKey := mockMessageServer()
	defer server.Close()

	client, err := youdu.NewClient(server.URL, 123, "example", aesKey)
	if err != nil {
		panic(err)
	}

	ctx := context.Background()
	user, err := client.Users.Get(ctx, "10001", youdu.WithRequestHeader("X-Request-ID", "lookup"))
	if err != nil {
		panic(err)
	}

	if err := client.Messages.Send(ctx, youdu.ToUser(user.UserID), youdu.Text("你好")); err != nil {
		panic(err)
	}
	fmt.Println("sent")
	// Output: sent
}
