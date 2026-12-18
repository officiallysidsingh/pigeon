package core

import "strings"

// secretNames are the names under which a value is taken for a secret,
// wherever a request names its values: a header, a query parameter, a form
// field, a text part or gRPC metadata. They are lower case, with "-"
// between words.
var secretNames = map[string]bool{
	"authorization": true, "proxy-authorization": true, "cookie": true,
	"x-api-key": true, "api-key": true, "apikey": true, "x-auth-token": true,
	"token": true, "access-token": true, "refresh-token": true, "id-token": true,
	"password": true, "passwd": true, "secret": true, "client-secret": true,
}

// IsSecretName reports whether name is one a secret is usually sent under,
// compared without case, with "_" read as "-" and the spaces around it
// ignored. Only the whole name counts: "tokens" is not one.
func IsSecretName(name string) bool {
	return secretNames[secretKey(name)]
}

// secretKey is name as secretNames spells it.
func secretKey(name string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), "_", "-")
}
