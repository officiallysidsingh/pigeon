package core

import "time"

// Kind says which protocol a request uses.
type Kind string

// The request kinds.
const (
	KindREST Kind = "rest"
	KindGRPC Kind = "grpc"
)

// Pair is a named value that can be switched off without deleting it.
type Pair struct {
	Name, Value string
	Enabled     bool
}

// BodyType says how a REST body is encoded.
type BodyType string

// The REST body types.
const (
	BodyNone      BodyType = "none"
	BodyJSON      BodyType = "json"
	BodyText      BodyType = "text"
	BodyForm      BodyType = "form"
	BodyMultipart BodyType = "multipart"
	BodyFile      BodyType = "file"
)

// Part is one part of a multipart body: either a value or a file path.
type Part struct {
	Name, Value, File string
	Enabled           bool
}

// Body is the payload of a REST request. Which fields are used depends on Type.
type Body struct {
	Type    BodyType
	Content string
	Form    []Pair
	Parts   []Part
	File    string
}

// RESTSpec holds what is specific to a REST request.
type RESTSpec struct {
	Method, URL     string
	Params, Headers []Pair
	Body            Body
	Timeout         time.Duration
	FollowRedirects bool
	VerifyTLS       bool
}

// TLSMode says how a gRPC connection is secured.
type TLSMode string

// The gRPC transport security modes.
const (
	TLSPlaintext TLSMode = "plaintext"
	TLSOn        TLSMode = "tls"
	TLSInsecure  TLSMode = "tls_insecure"
)

// DiscoverySource says where a gRPC request learns its service definitions.
type DiscoverySource string

// The gRPC discovery sources.
const (
	DiscoveryReflection DiscoverySource = "reflection"
	DiscoveryProto      DiscoverySource = "proto"
)

// Discovery configures how service definitions are found.
type Discovery struct {
	Source      DiscoverySource
	ProtoFiles  []string
	ImportPaths []string
}

// GRPCSpec holds what is specific to a gRPC request.
type GRPCSpec struct {
	Target    string
	TLS       TLSMode
	Discovery Discovery
	Service   string
	Method    string
	Metadata  []Pair
	Message   string
	Timeout   time.Duration // 0 = unset
}

// AuthType says how a request authenticates.
type AuthType string

// The authentication types.
const (
	AuthInherit AuthType = "inherit"
	AuthNone    AuthType = "none"
	AuthBearer  AuthType = "bearer"
	AuthBasic   AuthType = "basic"
	AuthAPIKey  AuthType = "api_key"
)

// Auth is an authentication setting.
type Auth struct {
	Type                                               AuthType
	Token, Username, Password, HeaderName, HeaderValue string
}

// Variable is a named value defined by a collection.
type Variable struct {
	Name, Value string
	Secret      bool
}

// Request is one saved REST or gRPC request.
type Request struct {
	Name string
	Kind Kind
	REST *RESTSpec
	GRPC *GRPCSpec
	Auth Auth
}

// Collection is the metadata of a top-level collection.
type Collection struct {
	Name, Description string
	Auth              Auth
	Variables         []Variable
}

// Folder is the metadata of a folder inside a collection.
type Folder struct {
	Name, Description string
	Auth              Auth
}

// NewREST returns a GET request with a 30 second timeout, redirects followed,
// TLS verified and authentication inherited.
func NewREST(name string) Request {
	return Request{
		Name: name,
		Kind: KindREST,
		REST: &RESTSpec{
			Method:          "GET",
			Body:            Body{Type: BodyNone},
			Timeout:         30 * time.Second,
			FollowRedirects: true,
			VerifyTLS:       true,
		},
		Auth: Auth{Type: AuthInherit},
	}
}

// NewGRPC returns a plaintext gRPC request using reflection, with
// authentication inherited.
func NewGRPC(name string) Request {
	return Request{
		Name: name,
		Kind: KindGRPC,
		GRPC: &GRPCSpec{
			TLS:       TLSPlaintext,
			Discovery: Discovery{Source: DiscoveryReflection},
		},
		Auth: Auth{Type: AuthInherit},
	}
}
