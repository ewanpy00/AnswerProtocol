package dispatch

import "strings"

func handleConnect(c *connection, args string) (string, error) {
	if args == "" || strings.Contains(args, " ") {
		return "", ErrBadSyntax
	}
	if err := c.session.Authenticate(args); err != nil {
		return "", err
	}
	c.router.log.Info("player_authenticated", c.fields("players", c.router.players.Count())...)
	return "connected", nil
}

// handleQuit frees the name before the response is sent, so that the player can
// reconnect as soon as they read it.
func handleQuit(c *connection, args string) (string, error) {
	if args != "" {
		return "", ErrBadSyntax
	}
	c.session.Terminate()
	return "bye", nil
}

func handleNotImplemented(*connection, string) (string, error) {
	return "", ErrNotImplemented
}
