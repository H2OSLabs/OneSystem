package sftp

import (
	"io/ioutil"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/pkg/sftp"
	"github.com/stretchr/testify/assert"
)

func TestServer_Serve(t *testing.T) {
	// 1. Setup temporary directory for testing
	tmpDir, err := ioutil.TempDir("", "sftp_test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	testFileName := "hello.txt"
	testContent := "Hello, SFTP!"
	err = ioutil.WriteFile(filepath.Join(tmpDir, testFileName), []byte(testContent), 0644)
	if err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// 2. Create in-memory pipe to simulate network connection
	serverConn, clientConn := net.Pipe()

	// 3. Start Server in goroutine
	srv := NewServer(tmpDir)
	go func() {
		defer serverConn.Close()
		if err := srv.Serve(serverConn); err != nil {
			// Serve returns error on close, usually ignore in test unless generic
			t.Logf("Server done: %v", err)
		}
	}()

	// 4. Create SFTP Client
	sftpClient, err := sftp.NewClientPipe(clientConn, clientConn)
	if err != nil {
		t.Fatalf("Failed to create sftp client: %v", err)
	}
	defer sftpClient.Close()

	// 5. Verify Operations

	// List Directory
	// Note: sftp server defaults to process CWD if not restricted,
	// but NewServer(tmpDir) in our implementation does `os.Chdir(rootPath)`.
	// Let's verify we see the file.
	files, err := sftpClient.ReadDir(".")
	assert.NoError(t, err)

	found := false
	for _, f := range files {
		if f.Name() == testFileName {
			found = true
			break
		}
	}
	assert.True(t, found, "Test file not found in directory listing")

	// Read File
	remoteFile, err := sftpClient.Open(testFileName)
	assert.NoError(t, err)
	defer remoteFile.Close()

	content, err := ioutil.ReadAll(remoteFile)
	assert.NoError(t, err)
	assert.Equal(t, testContent, string(content))
}
