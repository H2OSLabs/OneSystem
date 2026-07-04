package cli

import "github.com/stretchr/testify/mock"

// MockClient is a test helper implementation of ClientInterface.
type MockClient struct {
	mock.Mock
}

func (m *MockClient) GetResource(resource, name, namespace string) (map[string]interface{}, error) {
	args := m.Called(resource, name, namespace)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]interface{}), args.Error(1)
}

func (m *MockClient) CreateResource(resource string, body map[string]interface{}, namespace string) (map[string]interface{}, error) {
	args := m.Called(resource, body, namespace)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]interface{}), args.Error(1)
}

func (m *MockClient) UpdateResource(resource, name string, body map[string]interface{}, namespace string) (map[string]interface{}, error) {
	args := m.Called(resource, name, body, namespace)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]interface{}), args.Error(1)
}

func (m *MockClient) DeleteResource(resource, name, namespace string) error {
	args := m.Called(resource, name, namespace)
	return args.Error(0)
}

func (m *MockClient) ListResources(resource string, page, size int, namespace string) (map[string]interface{}, error) {
	args := m.Called(resource, page, size, namespace)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]interface{}), args.Error(1)
}

func (m *MockClient) SearchResources(resource, query string, page, size int, namespace string) (map[string]interface{}, error) {
	args := m.Called(resource, query, page, size, namespace)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]interface{}), args.Error(1)
}

func (m *MockClient) Logout(accessToken, refreshToken, sessionToken, clientId string) error {
	args := m.Called(accessToken, refreshToken, sessionToken, clientId)
	return args.Error(0)
}

func (m *MockClient) RequestSSHCert(node string, logins []string, ttl string) (*SSHCertResponse, error) {
	args := m.Called(node, logins, ttl)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*SSHCertResponse), args.Error(1)
}

func (m *MockClient) RequestSSHCACert(req SSHCACertRequest) (*SSHCACertResponse, error) {
	args := m.Called(req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*SSHCACertResponse), args.Error(1)
}
