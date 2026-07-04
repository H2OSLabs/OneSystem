package sftp

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"

	"github.com/pkg/sftp"
)

// Server encapsulates the SFTP server logic.
type Server struct {
	rootPath string
}

// NewServer creates a new SFTP server instance serving the specified root path.
func NewServer(rootPath string) *Server {
	return &Server{
		rootPath: rootPath,
	}
}

// Serve handles a single connection (e.g., from an SSH reverse tunnel).
// It blocks until the connection is closed.
func (s *Server) Serve(conn io.ReadWriteCloser) error {
	workingDir := s.rootPath

	// Windows-specific handling: Map directory to a subst drive to simulate chroot
	if runtime.GOOS == "windows" && s.rootPath != "" {
		mapped := false
		for c := 'Z'; c >= 'E'; c-- {
			drive := string(c) + ":"
			// Try subst
			cmd := exec.Command("subst", drive, s.rootPath)
			if err := cmd.Run(); err == nil {
				fmt.Fprintf(os.Stderr, "SFTP Server: mapped %s to %s for isolation\n", s.rootPath, drive)
				workingDir = drive + "\\"
				defer func() {
					exec.Command("subst", "/d", drive).Run()
				}()
				mapped = true
				break
			}
		}
		if !mapped {
			fmt.Fprintf(os.Stderr, "SFTP Server: warning: could not map virtual drive for isolation\n")
		}
	}

	// Change working directory. This is critical so that relative paths work,
	// and on Windows with SUBST drive, "/" will resolve to the drive root.
	if workingDir != "" {
		if err := os.Chdir(workingDir); err != nil {
			fmt.Fprintf(os.Stderr, "SFTP Server: failed to chdir to %s: %v\n", workingDir, err)
			return fmt.Errorf("failed to chdir to %s: %v", workingDir, err)
		}
	}

	opts := []sftp.ServerOption{
		sftp.WithServerWorkingDirectory(workingDir),
	}

	server, err := sftp.NewServer(conn, opts...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "SFTP Server: failed to create server: %v\n", err)
		return fmt.Errorf("failed to create sftp server: %v", err)
	}
	defer server.Close()

	fmt.Fprintf(os.Stderr, "SFTP Server: serving connection...\n")
	if err := server.Serve(); err != nil {
		if err != io.EOF {
			fmt.Fprintf(os.Stderr, "SFTP Server: serve error: %v\n", err)
		}
		return err
	}
	return nil
}
