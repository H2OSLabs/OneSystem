package commands

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/h2os/onesystem/pkg/cli"
	"github.com/h2os/onesystem/pkg/sftp"
	"github.com/spf13/cobra"
	"golang.org/x/crypto/ssh"
	"golang.org/x/term"
)

func NewSSHCommand() *cobra.Command {
	var hostOverride string
	var exposeFS bool
	var remotePort int
	var localDir string
	var useTeleport bool
	var useCert bool
	var certNamespace string

	var cmd = &cobra.Command{
		Use:   "ssh [type] [name]",
		Short: "SSH into a resource (Container or Node) with optional SFTP reverse tunnel",
		Long: `SSH into a resource managed by OneSystem.

Authentication modes:
  Default:    Password-based (from Secret resource)
  --teleport: Certificate-based via Teleport Certificate Bridge
  --cert:     Certificate-based via step-ca SSH CA (recommended)

Examples:
  one ssh node-name                       # Direct SSH with password
  one ssh --teleport node-name            # SSH with Teleport certificate
  one ssh --cert node-name                # SSH with step-ca certificate
  one ssh --cert --ns team-a node-name    # SSH with step-ca, specify namespace
  one ssh --expose-fs node-name           # SSH with SFTP reverse tunnel
  one ssh container container-name        # SSH to container`,
		Args: cobra.RangeArgs(1, 2),
		Run: func(cmd *cobra.Command, args []string) {
			kind := ""
			resource := ""
			name := args[0]
			if len(args) == 2 {
				kind = args[0]
				var err error
				resource, err = resolveResource(args[0])
				if err != nil {
					fmt.Fprintf(cmd.OutOrStderr(), "Unknown resource type: %s\n", args[0])
					os.Exit(1)
				}
				name = args[1]
			}

			// Load config
			config, err := cli.LoadConfig()
			if err != nil {
				fmt.Fprintf(cmd.OutOrStderr(), "Failed to load config: %v\n", err)
				os.Exit(1)
			}

			ctx, err := config.GetCurrentContext()
			if err != nil {
				fmt.Fprintf(cmd.OutOrStderr(), "Failed to get current context: %v\n", err)
				os.Exit(1)
			}

			client := ClientFactory(ctx.Server, ctx.AccessToken)
			activeNS := resolveActiveNamespace(ctx)
			if certNamespace != "" {
				activeNS = certNamespace
			}

			// Smart Resolve: If kind is not specified, try to auto-detect
			if kind == "" {
				// Try GetResource with namespace — Container first, then BareMetalServer
				if _, err := client.GetResource("containers", name, activeNS); err == nil {
					kind = "Container"
					resource = "containers"
				}
				if kind == "" {
					if _, err := client.GetResource("baremetalservers", name, activeNS); err == nil {
						kind = "BareMetalServer"
						resource = "baremetalservers"
					}
				}
				if kind == "" {
					// Default to Container if neither found
					kind = "Container"
					resource = "containers"
				}
			}

			// Resolve local directory
			if localDir == "." {
				wd, _ := os.Getwd()
				localDir = wd
			}
			localDir, _ = filepath.Abs(localDir)

			// Reconnection Loop
			for {
				var sessionErr error
				if useCert {
					sessionErr = runStepCASSHSession(cmd, client, resource, kind, name, activeNS, certNamespace, hostOverride, exposeFS, remotePort, localDir)
				} else if useTeleport {
					sessionErr = runTeleportSSHSession(cmd, client, resource, kind, name, activeNS, hostOverride, exposeFS, remotePort, localDir)
				} else {
					sessionErr = runSSHSessionOnResource(cmd, client, resource, kind, name, activeNS, hostOverride, exposeFS, remotePort, localDir)
				}
				if sessionErr == nil {
					// Clean exit
					break
				}
				// If remote process exited (e.g. user typed 'exit'), do not reconnect.
				if exitErr, ok := sessionErr.(*ssh.ExitError); ok {
					os.Exit(exitErr.ExitStatus())
				}

				fmt.Fprintf(cmd.OutOrStderr(), "Connection lost: %v. Reconnecting in 3 seconds...\n", sessionErr)
				time.Sleep(3 * time.Second)
			}
		},
	}
	cmd.Flags().StringVar(&hostOverride, "host", "localhost", "Target host IP or hostname override")
	cmd.Flags().BoolVar(&exposeFS, "expose-fs", false, "Expose local filesystem to remote via reverse SFTP tunnel")
	cmd.Flags().IntVar(&remotePort, "remote-port", 22022, "Remote port to listen on for SFTP reverse tunnel")
	cmd.Flags().StringVar(&localDir, "local-dir", ".", "Local directory to expose via SFTP")
	cmd.Flags().BoolVar(&useTeleport, "teleport", false, "Use Teleport Certificate Bridge for authentication (requires 'one login')")
	cmd.Flags().BoolVar(&useCert, "cert", false, "Use step-ca SSH CA for certificate-based authentication")
	cmd.Flags().StringVarP(&certNamespace, "namespace", "n", "", "Target namespace (overrides active namespace, also used for cert principal resolution)")
	return cmd
}

// runTeleportSSHSession runs an SSH session using Teleport certificate-based auth.
// Flow: CLI → API (get cert) → direct SSH to node:3022 using cert
func runTeleportSSHSession(cmd *cobra.Command, client cli.ClientInterface, resource, kind, name, namespace, hostOverride string, exposeFS bool, remotePort int, localDir string) error {
	// 1. Get resource to resolve target host
	resMap, err := client.GetResource(resource, name, namespace)
	if err != nil {
		return fmt.Errorf("error getting resource: %v", err)
	}

	// Resolve target host
	var targetHost string
	spec := getSpec(resMap)
	if spec != nil {
		if h, ok := spec["hostname"].(string); ok {
			targetHost = h
		}
	}
	if hostOverride != "" && hostOverride != "localhost" {
		targetHost = hostOverride
	}
	if targetHost == "" {
		return fmt.Errorf("could not resolve target hostname for %s/%s", kind, name)
	}

	// Teleport SSH service listens on port 3022
	targetPort := "3022"

	fmt.Fprintf(cmd.OutOrStdout(), "🔐 Requesting Teleport certificate...\n")

	// 2. Request SSH certificate from Certificate Bridge
	certResp, err := client.RequestSSHCert(name, []string{"root", "ubuntu"}, "8h")
	if err != nil {
		return fmt.Errorf("failed to get Teleport certificate: %v", err)
	}

	fmt.Fprintf(cmd.OutOrStdout(), "✅ Certificate issued for user: %s (expires: %s)\n", certResp.Username, certResp.ExpiresAt)

	// 3. Decode certificate and private key
	privateKeyBytes, err := base64.StdEncoding.DecodeString(certResp.PrivateKey)
	if err != nil {
		return fmt.Errorf("failed to decode private key: %v", err)
	}

	certBytes, err := base64.StdEncoding.DecodeString(certResp.Cert)
	if err != nil {
		return fmt.Errorf("failed to decode certificate: %v", err)
	}

	// 4. Parse SSH key + certificate for auth
	signer, err := ssh.ParsePrivateKey(privateKeyBytes)
	if err != nil {
		return fmt.Errorf("failed to parse private key: %v", err)
	}

	// Parse the certificate
	pubKey, _, _, _, err := ssh.ParseAuthorizedKey(certBytes)
	if err != nil {
		return fmt.Errorf("failed to parse certificate: %v", err)
	}

	cert, ok := pubKey.(*ssh.Certificate)
	if !ok {
		return fmt.Errorf("parsed key is not an SSH certificate")
	}

	// Create certificate signer
	certSigner, err := ssh.NewCertSigner(cert, signer)
	if err != nil {
		return fmt.Errorf("failed to create cert signer: %v", err)
	}

	// Use the certificate's principal as the login user
	targetUser := "root"
	if len(cert.ValidPrincipals) > 0 {
		targetUser = cert.ValidPrincipals[0]
	}

	fmt.Fprintf(cmd.OutOrStdout(), "Connecting to %s@%s:%s (Teleport cert auth)...\n", targetUser, targetHost, targetPort)

	// 5. Connect via crypto/ssh with certificate auth
	sshConfig := &ssh.ClientConfig{
		User:            targetUser,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(certSigner)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}

	conn, err := ssh.Dial("tcp", fmt.Sprintf("%s:%s", targetHost, targetPort), sshConfig)
	if err != nil {
		return fmt.Errorf("failed to dial: %v", err)
	}
	defer conn.Close()

	// From here, everything is the same as regular SSH session
	return runSSHSessionOnConn(cmd, conn, exposeFS, remotePort, localDir)
}

// runStepCASSHSession runs an SSH session using step-ca certificate-based auth.
// Flow: CLI → API (get cert via step-ca) → direct SSH to node:22 using cert
func runStepCASSHSession(cmd *cobra.Command, client cli.ClientInterface, resource, kind, name, namespace, certNamespace, hostOverride string, exposeFS bool, remotePort int, localDir string) error {
	// 1. Get resource to resolve target host
	// Use certNamespace for resource lookup if namespace is empty
	lookupNS := namespace
	if lookupNS == "" && certNamespace != "" {
		lookupNS = certNamespace
	}
	resMap, err := client.GetResource(resource, name, lookupNS)
	if err != nil {
		return fmt.Errorf("error getting resource: %v", err)
	}

	var targetHost string
	spec := getSpec(resMap)
	if spec != nil {
		if h, ok := spec["hostname"].(string); ok {
			targetHost = h
		}
	}
	if hostOverride != "" && hostOverride != "localhost" {
		targetHost = hostOverride
	}
	if targetHost == "" {
		return fmt.Errorf("could not resolve target hostname for %s/%s", kind, name)
	}

	// step-ca uses standard SSH port 22 (not Teleport's 3022)
	targetPort := "22"

	// Determine target login user from resource spec
	targetUser := "root"
	if spec != nil {
		if u, ok := spec["user"].(string); ok && u != "" {
			targetUser = u
		}
	}

	fmt.Fprintf(cmd.OutOrStdout(), "Requesting step-ca certificate...\n")

	// 2. Request SSH certificate from step-ca
	// Include target user + root as logins so cert has both principals
	logins := []string{"root"}
	if targetUser != "root" {
		logins = []string{targetUser, "root"}
	}
	certResp, err := client.RequestSSHCACert(cli.SSHCACertRequest{
		Node:      name,
		Namespace: certNamespace,
		Logins:    logins,
		TTL:       "8h",
	})
	if err != nil {
		return fmt.Errorf("failed to get step-ca certificate: %v", err)
	}

	fmt.Fprintf(cmd.OutOrStdout(), "Certificate issued for user: %s (expires: %s)\n", certResp.Username, certResp.ExpiresAt)

	// 3. Decode certificate and private key
	privateKeyBytes, err := base64.StdEncoding.DecodeString(certResp.PrivateKey)
	if err != nil {
		return fmt.Errorf("failed to decode private key: %v", err)
	}

	certBytes, err := base64.StdEncoding.DecodeString(certResp.Cert)
	if err != nil {
		return fmt.Errorf("failed to decode certificate: %v", err)
	}

	// 4. Parse SSH key + certificate
	signer, err := ssh.ParsePrivateKey(privateKeyBytes)
	if err != nil {
		return fmt.Errorf("failed to parse private key: %v", err)
	}

	pubKey, _, _, _, err := ssh.ParseAuthorizedKey(certBytes)
	if err != nil {
		return fmt.Errorf("failed to parse certificate: %v", err)
	}

	cert, ok := pubKey.(*ssh.Certificate)
	if !ok {
		return fmt.Errorf("parsed key is not an SSH certificate")
	}

	certSigner, err := ssh.NewCertSigner(cert, signer)
	if err != nil {
		return fmt.Errorf("failed to create cert signer: %v", err)
	}

	// 5. Connect via SSH with certificate auth
	// User creation is handled by the Agent (ensure_user task dispatched by SSHCAHandler)
	fmt.Fprintf(cmd.OutOrStdout(), "Connecting to %s@%s:%s (step-ca cert auth)...\n", targetUser, targetHost, targetPort)
	sshConfig := &ssh.ClientConfig{
		User:            targetUser,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(certSigner)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}

	conn, err := ssh.Dial("tcp", fmt.Sprintf("%s:%s", targetHost, targetPort), sshConfig)
	if err != nil {
		return fmt.Errorf("failed to dial: %v", err)
	}
	defer conn.Close()

	return runSSHSessionOnConn(cmd, conn, exposeFS, remotePort, localDir)
}

func runSSHSessionOnResource(cmd *cobra.Command, client cli.ClientInterface, resource, kind, name, namespace, hostOverride string, exposeFS bool, remotePort int, localDir string) error {
	// 1. Get Target Resource
	resMap, err := client.GetResource(resource, name, namespace)
	if err != nil {
		return fmt.Errorf("error getting resource: %v", err)
	}

	// Helper functions for map extraction
	getSpecFn := func(m map[string]interface{}) map[string]interface{} {
		if s, ok := m["spec"].(map[string]interface{}); ok {
			return s
		}
		return nil
	}
	getStatus := func(m map[string]interface{}) map[string]interface{} {
		if s, ok := m["status"].(map[string]interface{}); ok {
			return s
		}
		return nil
	}

	// 2. Resolve Connection Details
	var targetHost, targetPort, targetUser, targetPass string
	spec := getSpecFn(resMap)
	status := getStatus(resMap)

	if kind == "Node" || kind == "BareMetalServer" {
		if spec != nil {
			if h, ok := spec["hostname"].(string); ok {
				targetHost = h
			}
			if p, ok := spec["sshPort"].(float64); ok {
				targetPort = fmt.Sprintf("%d", int(p))
			} else if p, ok := spec["sshPort"].(string); ok {
				targetPort = p
			} else {
				targetPort = "22"
			}
			if u, ok := spec["user"].(string); ok {
				targetUser = u
			} else {
				targetUser = "root"
			}

			// Fetch Secret if present (with decrypt=true to get plaintext password)
			if auth, ok := spec["auth"].(map[string]interface{}); ok {
				if secretRef, ok := auth["secretRef"].(string); ok {
					// Build secret name with decrypt query param
					// GetResource builds: /api/v1/secrets/<name>?namespace=<ns>
					// We piggyback decrypt=true via the namespace param
					secretNS := namespace
					if secretNS != "" {
						secretNS += "&decrypt=true"
					} else {
						// Force non-empty so GetResource adds ?namespace=, then append decrypt
						secretNS = "&decrypt=true"
					}
					secMap, err := client.GetResource("secrets", secretRef, secretNS)
					if err == nil {
						if data, ok := secMap["data"].(map[string]interface{}); ok {
							if passStr, ok := data["password"].(string); ok {
								targetPass = passStr
							}
						}
					}
				}
			}
		}
	} else {
		// Container Logic
		targetUser = "root"
		targetPass = ""

		if hostOverride != "" && hostOverride != "localhost" {
			targetHost = hostOverride
		} else {
			if labels := getLabels(resMap); labels != nil {
				if nodeName, ok := labels["node"].(string); ok {
					nodeMap, err := client.GetResource("machines", nodeName, namespace)
					if err == nil {
						if nodeSpec := getSpecFn(nodeMap); nodeSpec != nil {
							if h, ok := nodeSpec["hostname"].(string); ok {
								targetHost = h
							}
						}
					}
				}
			}
			if targetHost == "" {
				targetHost = "localhost"
			}
		}

		if status != nil {
			if port, ok := status["sshPort"].(string); ok {
				targetPort = port
			}
		}
		if targetPort == "" {
			return fmt.Errorf("SSH port not available in Container status")
		}
	}

	if hostOverride != "" && hostOverride != "localhost" {
		targetHost = hostOverride
	}

	fmt.Fprintf(cmd.OutOrStdout(), "Connecting to %s@%s:%s...\n", targetUser, targetHost, targetPort)

	// 3. Connect via crypto/ssh
	authMethods := []ssh.AuthMethod{}
	if targetPass != "" {
		authMethods = append(authMethods, ssh.Password(targetPass))
	} else {
		authMethods = append(authMethods, ssh.Password(""))
	}

	sshConfig := &ssh.ClientConfig{
		User:            targetUser,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}

	conn, err := ssh.Dial("tcp", fmt.Sprintf("%s:%s", targetHost, targetPort), sshConfig)
	if err != nil {
		return fmt.Errorf("failed to dial: %v", err)
	}
	defer conn.Close()

	return runSSHSessionOnConn(cmd, conn, exposeFS, remotePort, localDir)
}

// runSSHSessionOnConn handles the SSH session after connection is established.
// This is shared between password-based and Teleport certificate-based connections.
func runSSHSessionOnConn(cmd *cobra.Command, conn *ssh.Client, exposeFS bool, remotePort int, localDir string) error {
	// KeepAlive Loop
	stopKeepAlive := make(chan struct{})
	defer close(stopKeepAlive)
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				_, _, err := conn.SendRequest("keepalive@openssh.com", true, nil)
				if err != nil {
					// Assuming connection died, logic elsewhere will catch it
					return
				}
			case <-stopKeepAlive:
				return
			}
		}
	}()

	// Reverse SFTP Tunnel
	if exposeFS {
		listener, err := conn.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", remotePort))
		if err != nil {
			fmt.Fprintf(cmd.OutOrStderr(), "\n[!] ERROR: Failed to start remote listener on 127.0.0.1:%d: %v\n", remotePort, err)
			fmt.Fprintf(cmd.OutOrStderr(), "    This usually means the port is already in use by another session.\n")
			fmt.Fprintf(cmd.OutOrStderr(), "    Try killing other 'one ssh' sessions or use --remote-port to specify a different port.\n\n")
		} else {
			fmt.Fprintf(cmd.OutOrStdout(), "SFTP Listening on remote: 127.0.0.1:%d (Mapped to %s)\n", remotePort, localDir)

			// Generate ephemeral host key for the embedded SSH server
			key, err := rsa.GenerateKey(rand.Reader, 2048)
			if err != nil {
				fmt.Fprintf(cmd.OutOrStderr(), "Warning: Failed to generate host key: %v\n", err)
				return nil
			}
			signer, err := ssh.NewSignerFromKey(key)
			if err != nil {
				fmt.Fprintf(cmd.OutOrStderr(), "Warning: Failed to create signer: %v\n", err)
				return nil
			}

			serverConfig := &ssh.ServerConfig{
				NoClientAuth: true, // Allow any user to connect without auth
			}
			serverConfig.AddHostKey(signer)

			go func() {
				defer listener.Close()
				sftpSrv := sftp.NewServer(localDir)
				for {
					c, err := listener.Accept()
					if err != nil {
						return
					}

					// Handle SSH handshake in a goroutine
					go func(conn net.Conn) {
						// Upgrade to SSH
						_, chans, reqs, err := ssh.NewServerConn(conn, serverConfig)
						if err != nil {
							fmt.Fprintf(cmd.OutOrStderr(), "SSH Server: handshake failed: %v\n", err)
							return
						}
						// Discard global requests
						go ssh.DiscardRequests(reqs)

						// Handle channels
						for newChannel := range chans {
							if newChannel.ChannelType() != "session" {
								newChannel.Reject(ssh.UnknownChannelType, "unknown channel type")
								continue
							}
							channel, requests, err := newChannel.Accept()
							if err != nil {
								continue
							}

							// Handle requests (specifically subsystem sftp)
							go func(in <-chan *ssh.Request) {
								for req := range in {
									if req.Type == "subsystem" && string(req.Payload[4:]) == "sftp" {
										req.Reply(true, nil)
										// Serve SFTP on this channel
										// Provide the channel (Reader/Writer) to sftp server
										if err := sftpSrv.Serve(channel); err != nil {
											fmt.Fprintf(cmd.OutOrStderr(), "SFTP Serve error: %v\n", err)
										}
										return // Close channel after sftp session ends
									}
									req.Reply(false, nil)
								}
							}(requests)
						}
					}(c)
				}
			}()
		}
	}

	session, err := conn.NewSession()
	if err != nil {
		return fmt.Errorf("failed to create session: %v", err)
	}
	defer session.Close()

	// Setup PTY
	fd := int(os.Stdin.Fd())
	state, err := term.MakeRaw(fd)
	if err == nil {
		defer term.Restore(fd, state)
	}

	w, h, _ := term.GetSize(fd)
	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := session.RequestPty("xterm", h, w, modes); err != nil {
		// Fallback ignored
	}

	// Handle Window Resize (Removed SIGWINCH for Windows compatibility)

	session.Stdout = os.Stdout
	session.Stderr = os.Stderr
	session.Stdin = os.Stdin

	if err := session.Shell(); err != nil {
		return fmt.Errorf("failed to start shell: %v", err)
	}

	// Handle signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sigChan
		session.Close()
	}()

	return session.Wait()
}

func getSpec(m map[string]interface{}) map[string]interface{} {
	if s, ok := m["spec"].(map[string]interface{}); ok {
		return s
	}
	return nil
}

func getMetadata(m map[string]interface{}) map[string]interface{} {
	if s, ok := m["metadata"].(map[string]interface{}); ok {
		return s
	}
	return nil
}

func getLabels(m map[string]interface{}) map[string]interface{} {
	if meta := getMetadata(m); meta != nil {
		if l, ok := meta["labels"].(map[string]interface{}); ok {
			return l
		}
	}
	return nil
}
