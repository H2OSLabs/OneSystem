package cli

// ClientInterface defines the methods used by the CLI to interact with the server.
// All resource-type parameters use the lowercase resource name (e.g. "secrets", "vms").
// The namespace parameter scopes the operation; pass "" to use the server default (personal namespace).
type ClientInterface interface {
	GetResource(resource, name, namespace string) (map[string]interface{}, error)
	CreateResource(resource string, body map[string]interface{}, namespace string) (map[string]interface{}, error)
	UpdateResource(resource, name string, body map[string]interface{}, namespace string) (map[string]interface{}, error)
	DeleteResource(resource, name, namespace string) error
	ListResources(resource string, page, size int, namespace string) (map[string]interface{}, error)
	SearchResources(resource, query string, page, size int, namespace string) (map[string]interface{}, error)
	Logout(accessToken, refreshToken, sessionToken, clientId string) error
	RequestSSHCert(node string, logins []string, ttl string) (*SSHCertResponse, error)
	RequestSSHCACert(req SSHCACertRequest) (*SSHCACertResponse, error)
}

// Ensure implementation
var _ ClientInterface = (*Client)(nil)
