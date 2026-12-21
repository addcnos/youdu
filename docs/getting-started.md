# Send your first application message

[All guides](README.md) · [Client setup](client.md) · [Troubleshooting](errors.md)

This walk-through sends one text message to a single Youdu account. Use a test
application and an account you control. For a message from one employee to
another, see [session messages](session_message/sendSessionMessage.md).

## Try the local example

If you have the SDK repository, run this optional check from its root.
It uses an in-process HTTP server and synthetic credentials.

```sh
go test -count=1 -v -run '^ExampleClient_sendText$' .
```

A passing [example](../example_message_test.go) confirms that the SDK can get
a token and submit a message to the mock server. No Youdu account receives it.

## Install the SDK

Use Go 1.26.0 or later. In a new directory, run the following commands.
Skip the first command if you already have a Go module.

```sh
go mod init example.com/youdu-greeting
go get github.com/addcnos/youdu/v3
```

## Configure one application

Set these environment variables for the example process. Keep the AES key out
of source control and shell history.

| Variable | Value |
| --- | --- |
| `YOUDU_URL` | Server URL with scheme and any proxy prefix, such as `https://im.example.org/youdu` |
| `YOUDU_BUIN` | Positive numeric enterprise ID |
| `YOUDU_APP_ID` | ID of an application allowed to message the recipient |
| `YOUDU_AES_KEY` | Base64-encoded AES key for that application |
| `YOUDU_ACCOUNT` | Recipient account ID, including any leading zeros |

## Send a greeting

Save this program as `main.go`. Each run sends a real application message.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/addcnos/youdu/v3"
)

func main() {
	buin, err := strconv.Atoi(os.Getenv("YOUDU_BUIN"))
	if err != nil {
		log.Fatal("Set YOUDU_BUIN to your numeric enterprise ID")
	}

	client, err := youdu.NewClient(
		os.Getenv("YOUDU_URL"), buin,
		os.Getenv("YOUDU_APP_ID"), os.Getenv("YOUDU_AES_KEY"),
	)
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	to := youdu.ToUser(os.Getenv("YOUDU_ACCOUNT"))
	if err := client.Messages.Send(ctx, to, youdu.Text("Hello from Go!")); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Youdu accepted the message")
}
```

```sh
go run .
```

On success, open the application in Youdu as the recipient and look for
**Hello from Go!** A successful API response confirms acceptance. Check the
recipient's client to confirm delivery, especially before repeating a timed-out send.

## Use the examples in these guides

For a running service, create one `client` per application at startup. In code
fragments, `ctx` is the current request's `context.Context` with a deadline.
Unless a page says otherwise, each fragment belongs in a function that returns
`error`. Replace example IDs with your own values.

Next, [choose recipients and content](enterprise_application/enterpriseMessage.md) or [receive replies](callback/README.md#应用消息).
