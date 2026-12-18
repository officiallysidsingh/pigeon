package core

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsSecretName(t *testing.T) {
	for _, n := range []string{"authorization", "proxy-authorization", "cookie", "x-api-key", "api-key", "apikey",
		"x-auth-token", "token", "access-token", "refresh-token", "id-token", "password", "passwd", "secret",
		"client-secret", "X_Api_Key", " Authorization ", "ACCESS_TOKEN", "Client_Secret", "Proxy_authorization"} {
		assert.True(t, IsSecretName(n), n)
	}
	for _, n := range []string{"", "tokens", "x-token-count", "secret-santa", "content-type", "set-cookie", "api key"} {
		assert.False(t, IsSecretName(n), n)
	}
}
