package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/h2os/onesystem/internal/config"
	"github.com/h2os/onesystem/pkg/auth"
	"github.com/h2os/onesystem/pkg/controller"
	tpcontroller "github.com/h2os/onesystem/pkg/controller/teleport"
	"github.com/h2os/onesystem/pkg/db"
	"github.com/h2os/onesystem/pkg/drivers"
	"github.com/h2os/onesystem/pkg/drivers/aliyun"
	"github.com/h2os/onesystem/pkg/drivers/docker"
	"github.com/h2os/onesystem/pkg/drivers/incus"
	oneapidriver "github.com/h2os/onesystem/pkg/drivers/oneapi"
	"github.com/h2os/onesystem/pkg/eventbus"
	"github.com/h2os/onesystem/pkg/extension"
	"github.com/h2os/onesystem/pkg/handlers"
	"github.com/h2os/onesystem/pkg/middleware"
	"github.com/h2os/onesystem/pkg/policy"
	"github.com/h2os/onesystem/pkg/secret"
	"github.com/h2os/onesystem/pkg/sshca"
	"github.com/h2os/onesystem/pkg/teleport"
)

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	// Initialize database
	dbConfig := db.Config{
		Host:     cfg.Database.Host,
		Port:     cfg.Database.Port,
		User:     cfg.Database.User,
		Password: cfg.Database.Password,
		DBName:   cfg.Database.DBName,
		SSLMode:  cfg.Database.SSLMode,
	}

	if err := db.InitDB(dbConfig); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}

	// Run migrations
	if err := db.AutoMigrate(); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}

	// Initialize OneAuth client
	authClient := auth.NewClient(cfg.OneAuth.BaseURL)

	// Initialize Secret Manager (SOPS-based)
	var secretManager interface {
		Encrypt(plaintext string) (string, error)
		Decrypt(ciphertext string) (string, error)
		EncryptMap(data map[string]string) (map[string]interface{}, error)
		DecryptMap(data map[string]interface{}) (map[string]string, error)
		ProcessSecretResource(resource map[string]interface{}) error
		EncryptResourceFile(yamlContent []byte) ([]byte, error)
		DecryptResourceFile(yamlContent []byte) ([]byte, error)
	}

	// SOPS Manager uses environment variables for configuration
	if os.Getenv("SOPS_AGE_KEY") != "" || os.Getenv("SOPS_AGE_KEY_FILE") != "" ||
		os.Getenv("AWS_ACCESS_KEY_ID") != "" || os.Getenv("GOOGLE_APPLICATION_CREDENTIALS") != "" {
		secretManager, err = secret.NewManager()
		if err != nil {
			log.Printf("Warning: Failed to initialize SOPS secret manager: %v", err)
			log.Println("Using NoOp secret manager (NOT for production!)")
			secretManager = secret.NewNoOpManager()
		} else {
			log.Println("SOPS Secret Manager initialized successfully")
		}
	} else {
		log.Println("Warning: SOPS not configured (no SOPS_AGE_KEY or cloud credentials), using NoOp secret manager")
		log.Println("For production, set SOPS_AGE_KEY or configure cloud KMS")
		secretManager = secret.NewNoOpManager()
	}

	// Initialize Event Bus
	bus := eventbus.NewMemoryBus()

	// Initialize Database Repository
	repo := db.NewResourceRepository(db.DB)

	// Initialize Policy Engine
	policyEngine := policy.NewEngine(db.DB)

	// Initialize Controller Manager
	ctrlManager := controller.NewManager(bus, repo)

	// Initialize Docker Driver
	dockerDriver, err := docker.NewDriver(repo, secretManager)
	if err != nil {
		log.Printf("Warning: Failed to initialize Docker driver: %v", err)
	} else {
		ctrlManager.RegisterDriver(dockerDriver)
		log.Println("Docker driver registered")
	}

	// Initialize Incus Driver
	incusHost := os.Getenv("INCUS_HOST")
	incusCert := os.Getenv("INCUS_CLIENT_CERT")
	incusKey := os.Getenv("INCUS_CLIENT_KEY")
	var incusProvider *incus.IncusProvider
	if incusHost != "" && incusCert != "" && incusKey != "" {
		incusProvider, err = incus.NewIncusProvider(incusHost, incusCert, incusKey)
		if err != nil {
			log.Printf("Warning: Failed to initialize Incus driver: %v", err)
			incusProvider = nil
		} else {
			genericIncus := drivers.NewGenericDriver(incusProvider)
			ctrlManager.RegisterDriver(genericIncus)
			log.Printf("Incus driver registered (Remote: %s)", incusHost)
		}
	} else {
		log.Println("Incus driver not configured (missing INCUS_HOST, INCUS_CLIENT_CERT, or INCUS_CLIENT_KEY)")
	}

	// Initialize Aliyun Provider
	aliyunAK := os.Getenv("ALIYUN_ACCESS_KEY_ID")
	aliyunSK := os.Getenv("ALIYUN_ACCESS_KEY_SECRET")
	aliyunRegion := os.Getenv("ALIYUN_REGION")
	var aliyunProvider *aliyun.AliyunProvider
	if aliyunAK != "" && aliyunSK != "" {
		if aliyunRegion == "" {
			aliyunRegion = "cn-hangzhou"
		}
		aliyunProvider, err = aliyun.NewAliyunProvider(aliyunAK, aliyunSK, aliyunRegion)
		if err != nil {
			log.Printf("Warning: Failed to initialize Aliyun provider: %v", err)
			aliyunProvider = nil
		} else {
			genericAliyun := drivers.NewGenericDriver(aliyunProvider)
			ctrlManager.RegisterDriver(genericAliyun)
			log.Printf("Aliyun ECS provider registered (Region: %s)", aliyunRegion)
		}
	} else {
		log.Println("Aliyun provider not configured (missing ALIYUN_ACCESS_KEY_ID or ALIYUN_ACCESS_KEY_SECRET)")
	}

	// Initialize OneAPI Driver
	oneapiCfg := oneapidriver.LoadConfigFromEnv()
	var oneapiDriver *oneapidriver.Driver
	if oneapiCfg.BaseURL != "" && oneapiCfg.AdminToken != "" {
		oneapiDriver = oneapidriver.New(oneapiCfg)
		ctrlManager.RegisterDriver(oneapiDriver)
		log.Printf("OneAPI driver registered (URL: %s)", oneapiCfg.BaseURL)
	} else {
		log.Println("OneAPI driver not configured (missing ONEAPI_BASE_URL or ONEAPI_ADMIN_TOKEN)")
	}

	// Register EventBus Adapters (optional, decoupled from core)
	// Incus Adapter: syncs namespace → Incus project, resource lifecycle
	if incusProvider != nil {
		incusAdapter := extension.NewIncusAdapter(bus, incusProvider)
		if err := incusAdapter.Register(); err != nil {
			log.Printf("Warning: Failed to register Incus adapter: %v", err)
		}
	}

	// Teleport Adapter: syncs namespace → Teleport roles/labels
	teleportProxy := os.Getenv("TELEPORT_PROXY_ADDR")
	if teleportProxy != "" {
		tctlPath := os.Getenv("TCTL_PATH") // defaults to "tctl" if empty
		teleportCtrl := tpcontroller.NewController(tctlPath)
		teleportAdapter := extension.NewTeleportAdapter(bus, teleportCtrl)
		if err := teleportAdapter.Register(); err != nil {
			log.Printf("Warning: Failed to register Teleport adapter: %v", err)
		}
	}

	// OneAPI Adapter: handles AIToken expiry refund
	if oneapiDriver != nil {
		oneapiAdapter := extension.NewOneAPIAdapter(bus, oneapiDriver, repo)
		if err := oneapiAdapter.Register(); err != nil {
			log.Printf("Warning: Failed to register OneAPI adapter: %v", err)
		}
	}

	// Start Controller
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := ctrlManager.Start(ctx); err != nil {
		log.Fatalf("Failed to start controller manager: %v", err)
	}

	// Start Lease Expiry Checker (auto-releases expired allocations)
	leaseChecker := handlers.NewLeaseExpiryChecker(repo, bus, 2*time.Minute)
	go leaseChecker.Start(ctx)

	// Start Discovery Controller (auto-discovers resources from providers)
	discoveryCtrl := controller.NewDiscoveryController(repo, bus, 5*time.Minute)
	if incusProvider != nil {
		discoveryCtrl.RegisterProvider(incusProvider)
	}
	if aliyunProvider != nil {
		discoveryCtrl.RegisterProvider(aliyunProvider)
	}
	if oneapiDriver != nil {
		discoveryCtrl.RegisterProvider(oneapiDriver)
	}
	go discoveryCtrl.Start(ctx)

	// Register Audit Adapter (EventBus → audit_logs table)
	auditAdapter := extension.NewAuditAdapter(bus, db.DB)
	if err := auditAdapter.Register(); err != nil {
		log.Printf("Warning: Failed to register Audit adapter: %v", err)
	}

	// Initialize handlers
	nsRepo := db.NewNamespaceRepository(db.DB)
	resourceHandler := handlers.NewResourceHandler(repo, nsRepo, secretManager, bus)
	authHandler := handlers.NewAuthHandler(authClient)
	secretHandler := handlers.NewSecretHandler(secretManager)
	policyHandler := handlers.NewPolicyHandler(policyEngine)
	namespaceHandler := handlers.NewNamespaceHandler(db.DB, bus, repo)
	adminHandler := handlers.NewAdminHandler(repo, nsRepo, db.DB, bus)

	// Initialize Teleport Client (Certificate Bridge)
	var sshHandler *handlers.SSHHandler
	teleportAuthServer := os.Getenv("TELEPORT_AUTH_SERVER")
	teleportIdentityFile := os.Getenv("TELEPORT_BOT_IDENTITY_FILE")
	if teleportAuthServer != "" && teleportIdentityFile != "" {
		teleportClient, err := teleport.NewClient(ctx, teleport.Config{
			AuthServer:   teleportAuthServer,
			IdentityFile: teleportIdentityFile,
		})
		if err != nil {
			log.Printf("Warning: Failed to initialize Teleport client: %v", err)
		} else {
			sshHandler = handlers.NewSSHHandler(teleportClient)
			log.Printf("Teleport Certificate Bridge initialized (Auth: %s)", teleportAuthServer)
		}
	} else {
		log.Println("Teleport Certificate Bridge not configured (missing TELEPORT_AUTH_SERVER or TELEPORT_BOT_IDENTITY_FILE)")
	}

	// Initialize step-ca SSH CA (coexists with Teleport)
	var sshcaHandler *handlers.SSHCAHandler
	stepCAURL := os.Getenv("STEP_CA_URL")
	stepCAJWKKey := os.Getenv("STEP_CA_JWK_KEY_FILE")
	if stepCAURL != "" && stepCAJWKKey != "" {
		stepCAClient, err := sshca.NewStepCAClient(sshca.StepCAConfig{
			CAURL:          stepCAURL,
			CARootFile:     os.Getenv("STEP_CA_ROOT_FILE"),
			JWKKeyFile:     stepCAJWKKey,
			JWKKeyPassword: os.Getenv("STEP_CA_JWK_PASSWORD"),
			Provisioner:    os.Getenv("STEP_CA_PROVISIONER"),
		})
		if err != nil {
			log.Printf("Warning: Failed to initialize step-ca client: %v", err)
		} else {
			sshcaHandler = handlers.NewSSHCAHandler(stepCAClient, nsRepo, repo)
			log.Printf("step-ca SSH CA initialized (URL: %s)", stepCAURL)

			// Register SSHCAAdapter (EventBus, coexists with TeleportAdapter)
			sshcaAdapter := extension.NewSSHCAAdapter(bus, stepCAClient)
			if err := sshcaAdapter.Register(); err != nil {
				log.Printf("Warning: Failed to register SSHCA adapter: %v", err)
			}
		}
	} else {
		log.Println("step-ca SSH CA not configured (missing STEP_CA_URL or STEP_CA_JWK_KEY_FILE)")
	}

	// Initialize Session Repository (for SSH session recordings)
	sessionRepo := db.NewSessionRepository(db.DB)

	// Initialize Agent Handler (node agent management)
	var stepCA sshca.CertAuthority
	if sshcaHandler != nil {
		stepCA = sshcaHandler.GetCA()
	}
	agentHandler := handlers.NewAgentHandler(repo, nsRepo, bus, stepCA)

	// Start agent heartbeat monitor (marks nodes unreachable after 3min without heartbeat)
	agentHandler.StartHeartbeatMonitor(ctx)

	// Register AgentAdapter (EventBus: namespace member → agent ensure_user/delete_user tasks)
	agentAdapter := extension.NewAgentAdapter(bus, agentHandler.GetTaskStore(), repo)
	if err := agentAdapter.Register(); err != nil {
		log.Printf("Warning: Failed to register Agent adapter: %v", err)
	}

	// Wire agent task store to SSHCA handler for ensure_user on cert signing
	if sshcaHandler != nil {
		sshcaHandler.SetTaskStore(agentHandler.GetTaskStore())
	}

	// Initialize middleware
	authMiddleware := middleware.NewAuthMiddleware(authClient, repo)

	// Initialize SSH Session Handler
	var sessionHandler *handlers.SSHSessionHandler
	if sessionRepo != nil {
		sessionHandler = handlers.NewSSHSessionHandler(sessionRepo)
	}

	// Initialize agent auth middlewares
	bootstrapTokenMW := middleware.BootstrapTokenAuth(repo)
	machineTokenMW := middleware.MachineTokenAuth(repo)

	// Setup Gin router
	router := setupRouter(resourceHandler, authHandler, secretHandler, policyHandler, sshHandler, sshcaHandler, sessionHandler, namespaceHandler, adminHandler, agentHandler, authMiddleware, bootstrapTokenMW, machineTokenMW)

	// Wrap Gin with SPA handlers — intercept /admin and /console OUTSIDE Gin's router
	// so Gin's internal redirect logic never sees these paths.
	adminSPA := newAdminSPAHandler()
	consoleSPA := newConsoleSPAHandler()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/admin" || strings.HasPrefix(p, "/admin/") {
			adminSPA.ServeHTTP(w, r)
			return
		}
		if p == "/console" || strings.HasPrefix(p, "/console/") {
			consoleSPA.ServeHTTP(w, r)
			return
		}
		// Root → redirect to console
		if p == "/" {
			http.Redirect(w, r, "/console", http.StatusFound)
			return
		}
		router.ServeHTTP(w, r)
	})

	// Start server
	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	log.Printf("Starting OneSystem API Server on %s", addr)

	srv := &http.Server{Addr: addr, Handler: handler}
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	cancel() // Stop controllers
	if err := db.Close(); err != nil {
		log.Printf("Error closing database: %v", err)
	}
	if err := bus.Close(); err != nil {
		log.Printf("Error closing event bus: %v", err)
	}
	log.Println("Server stopped")
}

func setupRouter(
	resourceHandler *handlers.ResourceHandler,
	authHandler *handlers.AuthHandler,
	secretHandler *handlers.SecretHandler,
	policyHandler *handlers.PolicyHandler,
	sshHandler *handlers.SSHHandler,
	sshcaHandler *handlers.SSHCAHandler,
	sessionHandler *handlers.SSHSessionHandler,
	namespaceHandler *handlers.NamespaceHandler,
	adminHandler *handlers.AdminHandler,
	agentHandler *handlers.AgentHandler,
	authMiddleware *middleware.AuthMiddleware,
	bootstrapTokenMW gin.HandlerFunc,
	machineTokenMW gin.HandlerFunc,
) *gin.Engine {
	router := gin.Default()

	// Health check
	router.GET("/health", resourceHandler.HealthCheck)

	// API v1 routes
	v1 := router.Group("/api/v1")
	{
		// Auth endpoints (public)
		auth := v1.Group("/auth")
		{
			auth.POST("/login-native", authHandler.NativeLogin)
			auth.POST("/refresh", authHandler.RefreshToken)
			auth.POST("/logout", authHandler.Logout)
			auth.GET("/me", authMiddleware.RequireAuth(), authHandler.GetCurrentUser)
		}

		// Secret utility endpoints (authenticated)
		secrets := v1.Group("/secrets")
		secrets.Use(authMiddleware.RequireAuth())
		{
			secrets.POST("/encrypt", secretHandler.Encrypt)
			secrets.POST("/decrypt", secretHandler.Decrypt)
			secrets.POST("/generate-password", secretHandler.GeneratePassword)
			secrets.POST("/generate-keypair", secretHandler.GenerateKeyPair)
		}

		// SSH Certificate endpoints (authenticated, Teleport Certificate Bridge)
		if sshHandler != nil {
			ssh := v1.Group("/ssh")
			ssh.Use(authMiddleware.RequireAuth())
			{
				ssh.POST("/cert", sshHandler.GenerateCert)
				ssh.GET("/health", sshHandler.HealthCheck)
			}
		}

		// SSH CA endpoints (authenticated, step-ca — coexists with Teleport)
		if sshcaHandler != nil {
			sshcaGroup := v1.Group("/sshca")
			sshcaGroup.Use(authMiddleware.RequireAuth())
			{
				sshcaGroup.POST("/cert", sshcaHandler.GenerateCert)
				sshcaGroup.GET("/health", sshcaHandler.HealthCheck)
				sshcaGroup.GET("/ca-keys", sshcaHandler.GetCAKeys)
				sshcaGroup.GET("/principals/:login", sshcaHandler.GetPrincipals)
			}
		}

		// SSH Session recording endpoints
		if sessionHandler != nil {
			sessGroup := v1.Group("/sshca/sessions")
			sessGroup.Use(authMiddleware.RequireAuth())
			{
				sessGroup.POST("", sessionHandler.UploadSession)
				sessGroup.GET("", sessionHandler.ListSessions)
				sessGroup.GET("/:id", sessionHandler.GetSession)
				sessGroup.GET("/:id/replay", sessionHandler.ReplaySession)
				sessGroup.DELETE("/:id", sessionHandler.DeleteSession)
			}
		}

		// Resource search (require auth for security)
		v1.POST("/resources/search", authMiddleware.RequireAuth(), resourceHandler.SearchResources)

		// Resource CRUD (require authentication)
		resources := v1.Group("")
		resources.Use(authMiddleware.RequireAuth())
		{
			resources.POST("/:resource", resourceHandler.CreateResource)
			resources.GET("/:resource", resourceHandler.ListResources)
			resources.GET("/:resource/:name", resourceHandler.GetResource)
			resources.PUT("/:resource/:name", resourceHandler.UpdateResource)
			resources.DELETE("/:resource/:name", resourceHandler.DeleteResource)
			resources.POST("/:resource/:name/move", resourceHandler.MoveResource)
		}

		// Namespace management (authenticated)
		ns := v1.Group("/namespaces")
		ns.Use(authMiddleware.RequireAuth())
		{
			ns.POST("", namespaceHandler.CreateNamespace)
			ns.GET("", namespaceHandler.ListNamespaces)
			ns.GET("/:name", namespaceHandler.GetNamespace)
			ns.POST("/:name/members", namespaceHandler.AddMember)
			ns.DELETE("/:name/members/:userId", namespaceHandler.RemoveMember)
			ns.DELETE("/:name", namespaceHandler.DeleteNamespace)
		}
	}

	// Admin Dashboard APIs (require admin role)
	admin := v1.Group("/admin")
	admin.Use(authMiddleware.RequireAuth(), middleware.AdminOnly())
	{
		admin.GET("/stats", adminHandler.GetStats)
		admin.GET("/stats/capacity", adminHandler.GetCapacityStats)
		admin.GET("/stats/namespaces", adminHandler.GetNamespaceStats)
		admin.GET("/audit-logs", adminHandler.ListAuditLogs)
		admin.POST("/bulk/delete", adminHandler.BulkDelete)
		admin.POST("/bulk/move", adminHandler.BulkMove)
		admin.GET("/drivers", adminHandler.GetDriverStatus)
		admin.GET("/eventbus/stats", adminHandler.GetEventBusStats)
	}

	// Agent APIs
	if agentHandler != nil {
		agentGroup := v1.Group("/agent")
		{
			// Registration (bootstrap token auth)
			agentGroup.POST("/register", bootstrapTokenMW, agentHandler.Register)

			// Machine token authenticated endpoints
			agentMT := agentGroup.Group("")
			agentMT.Use(machineTokenMW)
			{
				agentMT.POST("/heartbeat", agentHandler.Heartbeat)
				agentMT.GET("/tasks", agentHandler.GetTasks)
				agentMT.POST("/tasks/:id/complete", agentHandler.CompleteTask)
				agentMT.POST("/sessions", agentHandler.UploadSession)
				agentMT.POST("/host-cert", agentHandler.SignHostCert)
			}

			// Bootstrap token management (user auth)
			agentGroup.POST("/tokens", authMiddleware.RequireAuth(), agentHandler.CreateBootstrapToken)

			// Remote command execution (user auth, not machine token)
			agentGroup.POST("/:node/exec", authMiddleware.RequireAuth(), agentHandler.ExecCommand)
		}
	}

	// Internal APIs (protected by network or separate auth, for now open/internal)
	internal := router.Group("/api/internal")
	{
		internal.POST("/policy/evaluate", policyHandler.Evaluate)
	}

	return router
}
