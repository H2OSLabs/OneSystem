package commands

import (
	"github.com/h2os/onesystem/pkg/cli"
)

// ClientFactory is a function that creates a ClientInterface
// It can be swapped out for testing
var ClientFactory = func(server, token string) cli.ClientInterface {
	return cli.NewClient(server, token)
}
