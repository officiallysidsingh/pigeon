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
	Name    string `json:"name"`
	Value   string `json:"value"`
	Enabled bool   `json:"enabled"`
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
	Name    string `json:"name"`
	Value   string `json:"value"`
	File    string `json:"file"`
	Enabled bool   `json:"enabled"`
}

// Body is the payload of a REST request. Which fields are used depends on Type.
type Body struct {
	Type    BodyType `json:"type"`
	Content string   `json:"content"`
	Form    []Pair   `json:"form"`
	Parts   []Part   `json:"parts"`
	File    string   `json:"file"`
}

// RESTSpec holds what is specific to a REST request.
type RESTSpec struct {
	Method          string        `json:"method"`
	URL             string        `json:"url"`
	Params          []Pair        `json:"params"`
	Headers         []Pair        `json:"headers"`
	Body            Body          `json:"body"`
	Timeout         time.Duration `json:"timeout_ns"`
	FollowRedirects bool          `json:"follow_redirects"`
	VerifyTLS       bool          `json:"verify_tls"`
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
	Source      DiscoverySource `json:"source"`
	ProtoFiles  []string        `json:"proto_files"`
	ImportPaths []string        `json:"import_paths"`
}

// GRPCSpec holds what is specific to a gRPC request.
type GRPCSpec struct {
	Target    string    `json:"target"`
	TLS       TLSMode   `json:"tls"`
	Discovery Discovery `json:"discovery"`
	Service   string    `json:"service"`
	Method    string    `json:"method"`
	Metadata  []Pair    `json:"metadata"`
	Message   string    `json:"message"`
	// Messages are sent, in order, to a method that takes a stream of
	// them; Message is then not used.
	Messages []string      `json:"messages,omitempty"`
	Timeout  time.Duration `json:"timeout_ns"` // 0 = unset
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
	Type        AuthType `json:"type"`
	Token       string   `json:"token"`
	Username    string   `json:"username"`
	Password    string   `json:"password"`
	HeaderName  string   `json:"header_name"`
	HeaderValue string   `json:"header_value"`
}

// Variable is a named value defined by a collection.
type Variable struct {
	Name, Value string
	Secret      bool
}

// Request is one saved REST or gRPC request.
type Request struct {
	Name string    `json:"name"`
	Kind Kind      `json:"kind"`
	REST *RESTSpec `json:"rest"`
	GRPC *GRPCSpec `json:"grpc"`
	Auth Auth      `json:"auth"`
	// Expect holds the checks of the response, and Capture the values kept
	// of it.
	Expect  []Check   `json:"expect,omitempty"`
	Capture []Capture `json:"capture,omitempty"`
}

// Collection is the metadata of a top-level collection.
type Collection struct {
	Name, Description string
	Auth              Auth
	Variables         []Variable
	// Order lists the requests and folders directly inside by file name,
	// without .yaml, in running order. Those it leaves out come after.
	Order []string
}

// Folder is the metadata of a folder inside a collection.
type Folder struct {
	Name, Description string
	Auth              Auth
	// Order is as in Collection.
	Order []string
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
