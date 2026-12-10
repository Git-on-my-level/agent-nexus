// anx-core binary entrypoint: flag and environment wiring, server assembly,
// startup, and shutdown. Deployment defaults live in env_config.go.
// Support pieces live in scheduler.go,
// healthcheck_cli.go, storage_maintenance_cli.go, env_config.go, and dev_auth_bypass.go.

package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"agent-nexus-core/internal/actors"
	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/blob"
	"agent-nexus-core/internal/buildinfo"
	"agent-nexus-core/internal/commandcenter"
	"agent-nexus-core/internal/delivery"
	"agent-nexus-core/internal/heartbeat"
	"agent-nexus-core/internal/observation"
	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/requesttiming"
	"agent-nexus-core/internal/router"
	"agent-nexus-core/internal/runtimememory"
	"agent-nexus-core/internal/schema"
	"agent-nexus-core/internal/secrets"
	"agent-nexus-core/internal/series"
	"agent-nexus-core/internal/server"
	"agent-nexus-core/internal/sidecar"
	"agent-nexus-core/internal/storage"
	sqlite3 "modernc.org/sqlite/lib"
)

func run() (result error) {
	startupCtx := requesttiming.WithStartup(context.Background(), log.Printf)
	endConfig := requesttiming.StartupPhase(startupCtx, "configuration")
	pprofDiagnostics, pprofErr := runtimememory.StartPprof(envString("ANX_DEBUG_PPROF_ADDR", ""), envBool("ANX_DEBUG_PPROF_ALLOW_NON_LOOPBACK", false))
	if pprofErr != nil {
		return pprofErr
	}
	defer pprofDiagnostics.Close()
	runtimememory.Configure(os.Stderr)

	var (
		host                        = envString("ANX_HOST", defaultHost)
		port                        = envInt("ANX_PORT", defaultPort)
		listenAddress               = envString("ANX_LISTEN_ADDR", "")
		schemaPath                  = envString("ANX_SCHEMA_PATH", defaultSchemaPath)
		workspaceRoot               = envString("ANX_WORKSPACE_ROOT", defaultWorkspaceRoot)
		blobBackend                 = envString("ANX_BLOB_BACKEND", "filesystem")
		blobRoot                    = envString("ANX_BLOB_ROOT", "")
		blobS3Bucket                = envString("ANX_BLOB_S3_BUCKET", "")
		blobS3Prefix                = envString("ANX_BLOB_S3_PREFIX", "")
		blobS3Region                = envString("ANX_BLOB_S3_REGION", "")
		blobS3Endpoint              = envString("ANX_BLOB_S3_ENDPOINT", "")
		blobS3AccessKeyID           = envString("ANX_BLOB_S3_ACCESS_KEY_ID", "")
		blobS3SecretAccessKey       = envString("ANX_BLOB_S3_SECRET_ACCESS_KEY", "")
		blobS3SessionToken          = envString("ANX_BLOB_S3_SESSION_TOKEN", "")
		blobS3ForcePathStyle        = envBool("ANX_BLOB_S3_FORCE_PATH_STYLE", false)
		coreVersion                 = envString("ANX_CORE_VERSION", buildinfo.Current)
		coreBaseURL                 = envString("ANX_CORE_BASE_URL", "")
		publicWebUIWorkspaceURL     = envString("ANX_PUBLIC_WEB_UI_WORKSPACE_URL", "")
		webBaseURL                  = envString("ANX_WEB_BASE_URL", "")
		apiVersion                  = envString("ANX_API_VERSION", defaultAPIVersion)
		minCLIVersion               = envString("ANX_MIN_CLI_VERSION", buildinfo.MinCompatibleCLI)
		recommendedCLIVersion       = envString("ANX_RECOMMENDED_CLI_VERSION", buildinfo.Current)
		cliDownloadURL              = envString("ANX_CLI_DOWNLOAD_URL", "")
		coreInstanceID              = envString("ANX_CORE_INSTANCE_ID", defaultInstanceID)
		metaCommandsPath            = envString("ANX_META_COMMANDS_PATH", "")
		streamPollInterval          = envDuration("ANX_STREAM_POLL_INTERVAL", time.Second)
		projectionMode              = envString("ANX_PROJECTION_MODE", server.ProjectionModeBackground)
		projectionPollInterval      = envDuration("ANX_PROJECTION_MAINTENANCE_INTERVAL", 5*time.Second)
		compactAccessLegacyReads    = envBool("ANX_COMPACT_ACCESS_LEGACY_READS", false)
		scopedInboxReader           = envBool("ANX_SCOPED_INBOX_READER", false)
		projectionBatchSize         = envInt("ANX_PROJECTION_MAINTENANCE_BATCH_SIZE", 50)
		answerWakeQuietWindow       = envDuration("ANX_ANSWER_WAKE_QUIET_WINDOW", server.DefaultAnswerWakeQuietWindow)
		flushAnswerWakeWhenEmpty    = envBool("ANX_ANSWER_WAKE_FLUSH_WHEN_NO_OPEN_ASKS", true)
		devRegisterLinkedActors     = envBool("ANX_DEV_REGISTER_LINKED_ACTORS", false)
		allowPasskeyDevBypass       = envBool("ANX_ALLOW_PASSKEY_DEV_BYPASS", false)
		enableDevActorMode          = envBool("ANX_ENABLE_DEV_ACTOR_MODE", false)
		allowUnauthenticatedWrites  = envBool("ANX_ALLOW_UNAUTHENTICATED_WRITES", false)
		allowLoopbackVerifyReads    = envBool("ANX_ALLOW_LOOPBACK_VERIFICATION_READS", false)
		bootstrapToken              = envString("ANX_BOOTSTRAP_TOKEN", "")
		webAuthnRPID                = envString("ANX_WEBAUTHN_RPID", "")
		webAuthnOrigin              = envString("ANX_WEBAUTHN_ORIGIN", "")
		webAuthnAllowedOrigins      = envCSV("ANX_WEBAUTHN_ALLOWED_ORIGINS")
		webAuthnDisplayName         = envString("ANX_WEBAUTHN_RP_DISPLAY_NAME", "Agent Nexus")
		workspaceID                 = envString("ANX_WORKSPACE_ID", "")
		workspaceHumanGrantIssuer   = envString("ANX_WORKSPACE_HUMAN_GRANT_ISSUER", "")
		workspaceHumanGrantAudience = envString("ANX_WORKSPACE_HUMAN_GRANT_AUDIENCE", "")
		workspaceHumanGrantLeeway   = envDuration("ANX_WORKSPACE_HUMAN_GRANT_LEEWAY", auth.DefaultWorkspaceHumanGrantLeeway)
		secretsKey                  = envString("ANX_SECRETS_KEY", "")
		workspaceName               = envString("ANX_WORKSPACE_NAME", "Main")
		corsAllowedOrigins          = envString("ANX_CORS_ALLOWED_ORIGINS", "")
		sidecarRouterEnabled        = envBool("ANX_SIDECAR_ROUTER_ENABLED", true)
		sidecarRouterStatePath      = envString("ANX_SIDECAR_ROUTER_STATE_PATH", "")
		sidecarRouterPollInterval   = envDuration("ANX_SIDECAR_ROUTER_POLL_INTERVAL", time.Second)
		sidecarRouterCacheTTL       = envDuration("ANX_SIDECAR_ROUTER_PRINCIPAL_CACHE_TTL", time.Minute)
		shutdownTimeout             = envDuration("ANX_SHUTDOWN_TIMEOUT", 15*time.Second)
		enforceLocalQuotas          = localQuotaEnforcementEnabled()
		workspaceAccessMode         = envString("ANX_WORKSPACE_ACCESS_MODE", "")
		workspaceQuota              = primitives.WorkspaceQuota{
			MaxBlobBytes:   envInt64("ANX_WORKSPACE_MAX_BLOB_BYTES", defaultWorkspaceMaxBlobBytes),
			MaxArtifacts:   envInt64("ANX_WORKSPACE_MAX_ARTIFACTS", defaultWorkspaceMaxArtifacts),
			MaxDocuments:   envInt64("ANX_WORKSPACE_MAX_DOCUMENTS", defaultWorkspaceMaxDocuments),
			MaxRevisions:   envInt64("ANX_WORKSPACE_MAX_REVISIONS", defaultWorkspaceMaxRevisions),
			MaxUploadBytes: envInt64("ANX_WORKSPACE_MAX_UPLOAD_BYTES", defaultWorkspaceMaxUploadBytes),
		}
		requestBodyLimits = server.RequestBodyLimits{
			Default:    envInt64("ANX_REQUEST_BODY_LIMIT_BYTES", defaultRequestBodyLimit),
			Auth:       envInt64("ANX_AUTH_REQUEST_BODY_LIMIT_BYTES", defaultAuthRequestBodyLimit),
			Content:    envInt64("ANX_CONTENT_REQUEST_BODY_LIMIT_BYTES", defaultContentRequestBodyLimit),
			Attachment: envInt64("ANX_ATTACHMENT_MAX_UPLOAD_BYTES", primitives.DefaultAttachmentMaxUploadBytes),
		}
		routeRateLimits = server.RouteRateLimits{
			AuthRequestsPerMinute:  envInt("ANX_AUTH_ROUTE_RATE_LIMIT_PER_MINUTE", defaultAuthRouteRateLimitPerMinute),
			AuthBurst:              envInt("ANX_AUTH_ROUTE_RATE_BURST", defaultAuthRouteRateBurst),
			WriteRequestsPerMinute: envInt("ANX_WRITE_ROUTE_RATE_LIMIT_PER_MINUTE", defaultWriteRouteRateLimitPerMinute),
			WriteBurst:             envInt("ANX_WRITE_ROUTE_RATE_BURST", defaultWriteRouteRateBurst),
		}
	)

	flag.StringVar(&host, "host", host, "host interface to bind")
	flag.IntVar(&port, "port", port, "port to listen on")
	flag.StringVar(&listenAddress, "listen-addr", listenAddress, "full listen address host:port; overrides --host/--port")
	flag.StringVar(&schemaPath, "schema-path", schemaPath, "path to ../contracts/anx-schema.yaml")
	flag.StringVar(&workspaceRoot, "workspace-root", workspaceRoot, "root directory for sqlite/filesystem workspace")
	flag.StringVar(&blobBackend, "blob-backend", blobBackend, "blob storage backend (filesystem|object|s3)")
	flag.StringVar(&blobRoot, "blob-root", blobRoot, "root directory for filesystem/object blob storage (defaults to workspace artifacts/content)")
	flag.StringVar(&coreVersion, "core-version", coreVersion, "core version reported in handshake/version headers (defaults to repo VERSION)")
	flag.StringVar(&apiVersion, "api-version", apiVersion, "api version reported in handshake/version headers")
	flag.StringVar(&minCLIVersion, "min-cli-version", minCLIVersion, "minimum compatible CLI version (wire-compatibility floor; does not track every release)")
	flag.StringVar(&recommendedCLIVersion, "recommended-cli-version", recommendedCLIVersion, "recommended CLI version (defaults to this core release)")
	flag.StringVar(&cliDownloadURL, "cli-download-url", cliDownloadURL, "CLI download URL included in compatibility metadata")
	flag.StringVar(&publicWebUIWorkspaceURL, "public-web-ui-workspace-url", publicWebUIWorkspaceURL, "public workspace-scoped web UI URL used for host enrollment verification")
	flag.StringVar(&webBaseURL, "web-base-url", webBaseURL, "absolute URL of this workspace's web UI root, advertised as web_url for browser links (defaults to --public-web-ui-workspace-url)")
	flag.StringVar(&coreInstanceID, "core-instance-id", coreInstanceID, "stable core instance identifier for handshake metadata")
	flag.StringVar(&metaCommandsPath, "meta-commands-path", metaCommandsPath, "path to generated commands metadata JSON")
	flag.DurationVar(&streamPollInterval, "stream-poll-interval", streamPollInterval, "poll interval used by SSE stream endpoints")
	flag.StringVar(&projectionMode, "projection-mode", projectionMode, "projection maintenance mode (background|manual)")
	flag.DurationVar(&projectionPollInterval, "projection-maintenance-interval", projectionPollInterval, "poll interval used by background projection maintenance")
	flag.IntVar(&projectionBatchSize, "projection-maintenance-batch-size", projectionBatchSize, "max dirty thread projections refreshed per maintenance pass")
	flag.BoolVar(&compactAccessLegacyReads, "compact-access-legacy-reads", compactAccessLegacyReads, "force legacy authorization reads before migration 150 (no-op after 150)")
	flag.BoolVar(&scopedInboxReader, "scoped-inbox-reader", scopedInboxReader, "enable the scoped inbox index with legacy authorization and fallback")
	flag.BoolVar(&enforceLocalQuotas, "enforce-local-quotas", enforceLocalQuotas, "opt in to workspace capacity quotas (technical safety limits remain enabled)")
	flag.StringVar(&workspaceAccessMode, "workspace-access-mode", workspaceAccessMode, "workspace HTTP API mode: read_write or read_only (hosted quota enforcement)")
	flag.Parse()
	var diagnostics *runtimememory.Diagnostics
	if envBool("ANX_MEMORY_DIAGNOSTICS", false) {
		var diagnosticErr error
		diagnostics, diagnosticErr = runtimememory.StartDiagnostics(true, envInt("ANX_MEMORY_DIAGNOSTICS_PORT", 6061), os.Stderr)
		if diagnosticErr != nil {
			return fmt.Errorf("memory diagnostics: %w", diagnosticErr)
		}
	}
	defer diagnostics.Close()

	workspaceQuota = effectiveWorkspaceQuota(enforceLocalQuotas, workspaceQuota)

	parsedProjectionMode, err := server.ParseProjectionMode(projectionMode)
	if err != nil {
		return err
	}
	projectionMode = parsedProjectionMode

	normalizedWorkspaceAccessMode, err := server.NormalizeWorkspaceAccessMode(workspaceAccessMode)
	if err != nil {
		return err
	}
	workspaceAccessMode = normalizedWorkspaceAccessMode

	addr := listenAddress
	if addr == "" {
		addr = net.JoinHostPort(host, strconv.Itoa(port))
	}
	if err := validateDevAuthBypassConfig(addr, enableDevActorMode, allowUnauthenticatedWrites); err != nil {
		return err
	}

	if err := auth.ValidateBootstrapTokenForNonDevDeploy(bootstrapToken); err != nil {
		return err
	}
	verificationURL, err := server.HostEnrollmentVerificationURL(publicWebUIWorkspaceURL)
	if err != nil {
		return err
	}
	workspaceWebURL, err := server.WorkspaceWebURL(webBaseURL, publicWebUIWorkspaceURL)
	if err != nil {
		return err
	}

	// Parse remaining maintenance settings before opening the workspace.
	digestHour := envInt("ANX_DIGEST_HOUR_UTC", delivery.DefaultDigestHourUTC)
	personaSweep := personaArchiveSweepEnabled()
	heartbeatInterval := heartbeat.DefaultInterval
	if envString("ANX_HEARTBEAT_PUBLISHER_URL", "") != "" {
		heartbeatInterval = envDuration("ANX_HEARTBEAT_INTERVAL", heartbeatInterval)
	}
	endConfig()
	endTemp := requesttiming.StartupPhase(startupCtx, "temp_directory")
	tempLease, err := storage.PrepareSQLiteTempDirectory(storage.NewLayout(workspaceRoot).DatabasePath)
	if err != nil {
		return fmt.Errorf("failed to configure SQLite temp storage: %w", err)
	}
	endTemp()
	defer tempLease.Close()
	sqlite3.Xsqlite3_temp_directory = tempLease.NativePath
	workspace, err := storage.InitializeServingWorkspace(startupCtx, workspaceRoot)
	if err != nil {
		return fmt.Errorf("failed to initialize workspace storage: %w", err)
	}
	// Startup errors also unwind the workspace and its process lease.
	var stopDeadline time.Time
	defer func() {
		if stopDeadline.IsZero() {
			stopDeadline = time.Now().Add(shutdownTimeout)
		}
		ctx, cancel := context.WithDeadline(context.Background(), stopDeadline)
		defer cancel()
		result = errors.Join(result, workspace.CloseServing(ctx))
		if result == nil {
			fmt.Println("server stopped")
		}
	}()
	endDeps := requesttiming.StartupPhase(startupCtx, "service_dependencies")
	if err := workspace.SetCompactAccessLegacyReads(context.Background(), compactAccessLegacyReads); err != nil {
		return errors.New("failed to configure compact authorization fallback")
	}

	var secretsEncryptor *secrets.Encryptor
	if strings.TrimSpace(secretsKey) != "" {
		enc, err := secrets.NewEncryptor(secretsKey, "v1")
		if err != nil {
			return fmt.Errorf("invalid ANX_SECRETS_KEY: %w", err)
		}
		secretsEncryptor = enc
	}
	secretsStore := secrets.NewStore(workspace.DB(), secretsEncryptor)

	if secretsEncryptor == nil {
		hasSecrets, err := secretsStore.HasSecrets(context.Background())
		if err != nil {
			return fmt.Errorf("failed to check secrets table: %w", err)
		}
		if hasSecrets {
			return errors.New("error: secrets exist in the database but ANX_SECRETS_KEY is not set.\nSet ANX_SECRETS_KEY to the encryption key used when the secrets were created.\nRefusing to start — decryption would be impossible.")
		}
	}

	contract, err := schema.Load(schemaPath)
	if err != nil {
		return fmt.Errorf("failed to load schema: %w", err)
	}
	if strings.TrimSpace(apiVersion) == "" {
		apiVersion = defaultAPIVersion
	}
	if strings.TrimSpace(recommendedCLIVersion) == "" {
		recommendedCLIVersion = minCLIVersion
	}
	if strings.TrimSpace(coreInstanceID) == "" {
		coreInstanceID = defaultInstanceID
	}
	if streamPollInterval <= 0 {
		streamPollInterval = time.Second
	}
	if strings.TrimSpace(coreBaseURL) == "" {
		coreBaseURL = defaultCoreBaseURL(addr)
	}
	if strings.TrimSpace(workspaceID) == "" {
		workspaceID = "ws_main"
	}
	if strings.TrimSpace(workspaceName) == "" {
		workspaceName = "Main"
	}
	if workspaceHumanGrantLeeway <= 0 {
		workspaceHumanGrantLeeway = auth.DefaultWorkspaceHumanGrantLeeway
	}
	workspaceHumanGrantReplayRetention := auth.DefaultWorkspaceHumanGrantTTL + workspaceHumanGrantLeeway
	var workspaceHumanGrantVerifier auth.WorkspaceHumanGrantIdentityVerifier
	var workspaceManagedGrantVerifier auth.WorkspaceManagedAgentGrantIdentityVerifier
	if strings.TrimSpace(workspaceHumanGrantIssuer) != "" || strings.TrimSpace(workspaceHumanGrantAudience) != "" {
		if strings.TrimSpace(workspaceHumanGrantIssuer) == "" || strings.TrimSpace(workspaceHumanGrantAudience) == "" {
			return errors.New("both ANX_WORKSPACE_HUMAN_GRANT_ISSUER and ANX_WORKSPACE_HUMAN_GRANT_AUDIENCE are required to enable external workspace grants")
		}
		jwksURL, err := auth.WorkspaceHumanGrantJWKSURL(workspaceHumanGrantIssuer)
		if err != nil {
			return fmt.Errorf("invalid ANX_WORKSPACE_HUMAN_GRANT_ISSUER: %w", err)
		}
		jwksResolver, err := auth.NewWorkspaceHumanGrantJWKResolver(auth.WorkspaceHumanGrantJWKResolverConfig{
			JWKSURL: jwksURL,
		})
		if err != nil {
			return fmt.Errorf("failed to initialize workspace grant jwks resolver: %w", err)
		}
		workspaceHumanGrantVerifier, err = auth.NewWorkspaceHumanGrantVerifier(auth.WorkspaceHumanGrantVerifierConfig{
			Issuer:      workspaceHumanGrantIssuer,
			Audience:    workspaceHumanGrantAudience,
			WorkspaceID: workspaceID,
			Leeway:      workspaceHumanGrantLeeway,
			Resolver:    jwksResolver,
		})
		if err != nil {
			return fmt.Errorf("failed to initialize workspace human grant verifier: %w", err)
		}
		workspaceManagedGrantVerifier, err = auth.NewWorkspaceManagedAgentGrantVerifier(auth.WorkspaceManagedAgentGrantVerifierConfig{
			Issuer:      workspaceHumanGrantIssuer,
			Audience:    workspaceHumanGrantAudience,
			WorkspaceID: workspaceID,
			Leeway:      workspaceHumanGrantLeeway,
			Resolver:    jwksResolver,
		})
		if err != nil {
			return fmt.Errorf("failed to initialize workspace managed-agent grant verifier: %w", err)
		}
	}
	if strings.TrimSpace(sidecarRouterStatePath) == "" {
		sidecarRouterStatePath = filepath.Join(workspace.Layout().RootDir, "router", "router-state.json")
	}

	blobBackendImpl, effectiveBlobRoot, err := buildBlobBackend(context.Background(), workspace.Layout(), blobBackendConfig{
		Backend: blobBackend,
		Root:    blobRoot,
		S3: blob.S3BackendConfig{
			Bucket:          blobS3Bucket,
			Prefix:          blobS3Prefix,
			Region:          blobS3Region,
			Endpoint:        blobS3Endpoint,
			AccessKeyID:     blobS3AccessKeyID,
			SecretAccessKey: blobS3SecretAccessKey,
			SessionToken:    blobS3SessionToken,
			ForcePathStyle:  blobS3ForcePathStyle,
		},
	})
	if err != nil {
		return fmt.Errorf("invalid blob backend configuration: %w", err)
	}

	actorRegistry := actors.NewStore(workspace.DB())
	if _, err := actorRegistry.EnsureSystemActor(context.Background(), time.Now().UTC()); err != nil {
		return fmt.Errorf("failed to seed system actor: %w", err)
	}

	var accountStatusChecker auth.AccountStatusChecker
	accountStatusBase := auth.AccountStatusBaseURLFromEnv()
	if accountStatusBase != "" {
		serviceIdentityID := strings.TrimSpace(os.Getenv("ANX_WORKSPACE_SERVICE_ID"))
		serviceIdentityPrivateKeyB64 := strings.TrimSpace(os.Getenv("ANX_WORKSPACE_SERVICE_PRIVATE_KEY"))
		if serviceIdentityID == "" || serviceIdentityPrivateKeyB64 == "" {
			return errors.New("ANX_ACCOUNT_STATUS_URL is set but ANX_WORKSPACE_SERVICE_ID and ANX_WORKSPACE_SERVICE_PRIVATE_KEY are required for account status checks")
		}
		raw, err := base64.StdEncoding.DecodeString(serviceIdentityPrivateKeyB64)
		if err != nil {
			return fmt.Errorf("account status checker: invalid ANX_WORKSPACE_SERVICE_PRIVATE_KEY: %w", err)
		}
		if len(raw) != ed25519.PrivateKeySize {
			return fmt.Errorf("account status checker: invalid ANX_WORKSPACE_SERVICE_PRIVATE_KEY length %d (expected %d)", len(raw), ed25519.PrivateKeySize)
		}
		accountStatusAudience := envString("ANX_ACCOUNT_STATUS_AUDIENCE", auth.DefaultAccountStatusAudience)
		accountStatusPath := envString("ANX_ACCOUNT_STATUS_PATH", "v1/internal/accounts/status")
		signer := auth.NewEd25519WorkspaceServiceAssertionSigner(
			serviceIdentityID,
			ed25519.PrivateKey(raw),
			accountStatusAudience,
			workspaceID,
		)
		checker, err := auth.NewHTTPAccountStatusChecker(auth.HTTPAccountStatusCheckerConfig{
			BaseURL:      accountStatusBase,
			EndpointPath: accountStatusPath,
			WorkspaceID:  workspaceID,
			Signer:       signer,
		})
		if err != nil {
			return fmt.Errorf("account status checker: %w", err)
		}
		accountStatusChecker = checker
	}

	// Passkey dev bypass (synthetic human onboarding without WebAuthn) is a
	// local-only capability: it requires both the explicit env switch and a
	// marker file inside the workspace root, and it is only honored alongside
	// the loopback dev-mode gate below.
	passkeyDevBypassMarkerPath := filepath.Join(workspace.Layout().RootDir, devPasskeyBypassMarkerName)
	passkeyDevBypassMarkerPresent, err := fileExists(passkeyDevBypassMarkerPath)
	if err != nil {
		return fmt.Errorf("failed to check passkey dev bypass marker: %w", err)
	}
	passkeyDevBypassEffective := allowPasskeyDevBypass && passkeyDevBypassMarkerPresent && enableDevActorMode
	authStoreOpts := []auth.Option{
		auth.WithBootstrapToken(bootstrapToken),
		auth.WithAllowDevRegisterLinkedActor(devRegisterLinkedActors),
	}
	if accountStatusChecker != nil {
		authStoreOpts = append(authStoreOpts, auth.WithAccountStatusChecker(accountStatusChecker))
	}
	authStore := auth.NewStore(workspace.DB(), authStoreOpts...)
	passkeySessionStore := auth.NewPasskeySessionStore(auth.DefaultPasskeySessionTTL)
	defer passkeySessionStore.Close()
	primitiveStore := primitives.NewStore(
		workspace.DB(),
		blobBackendImpl,
		effectiveBlobRoot,
		primitives.WithWorkspaceQuota(workspaceQuota),
		primitives.WithAskWebhookEncryption(secretsEncryptor),
		primitives.WithAskDeliveryPolicy(strings.Split(os.Getenv("ANX_ASK_NEXT_ACTOR_ORDER"), ",")),
		primitives.WithAskWebhookAllowHosts(strings.FieldsFunc(os.Getenv("ANX_WEBHOOK_ALLOW_HOSTS"), func(r rune) bool { return r == ',' })),
		primitives.WithScopedInboxReader(scopedInboxReader),
		primitives.WithDatabasePath(workspace.Layout().DatabasePath),
	)
	projectionMaintainer := server.NewProjectionMaintainer(server.ProjectionMaintainerConfig{
		PrimitiveStore: primitiveStore,
		Contract:       contract,
		Mode:           projectionMode,
		PollInterval:   projectionPollInterval,
		DirtyBatchSize: projectionBatchSize,
		SystemActorID:  actors.SystemActorID,
	})
	answerWakeMaintainer := server.NewAnswerWakeMaintainer(server.AnswerWakeMaintainerConfig{
		PrimitiveStore:      primitiveStore,
		WorkspaceID:         workspaceID,
		WorkspaceName:       workspaceName,
		QuietWindow:         answerWakeQuietWindow,
		FlushWhenNoOpenAsks: flushAnswerWakeWhenEmpty,
		RecipientIsActive: func(ctx context.Context, actorID string) (bool, error) {
			principals, _, err := authStore.ListPrincipals(ctx, auth.AuthPrincipalListFilter{})
			if err != nil {
				return false, err
			}
			for _, principal := range principals {
				if principal.ActorID == actorID && !principal.Revoked && principal.PrincipalKind == string(auth.PrincipalKindAgent) {
					return true, nil
				}
			}
			return false, nil
		},
	})
	sidecarHost := sidecar.NewHost()
	if sidecarRouterEnabled {
		routerState, err := router.NewStateStore(sidecarRouterStatePath)
		if err != nil {
			return fmt.Errorf("failed to initialize router state: %w", err)
		}
		routerService := router.NewService(router.Config{
			BaseURL:           coreBaseURL,
			WorkspaceID:       workspaceID,
			WorkspaceName:     workspaceName,
			StatePath:         sidecarRouterStatePath,
			PrincipalCacheTTL: sidecarRouterCacheTTL,
			PollInterval:      sidecarRouterPollInterval,
			ActorID:           actors.SystemActorID,
		}, router.Dependencies{
			ListPrincipals: func(ctx context.Context, limit int) ([]auth.AuthPrincipalSummary, error) {
				filter := auth.AuthPrincipalListFilter{}
				if limit > 0 {
					filter.Limit = &limit
				}
				principals, _, err := authStore.ListPrincipals(ctx, filter)
				return principals, err
			},
			ListMessagePostedAfter: func(ctx context.Context, cursor primitives.EventCursor, limit int) ([]map[string]any, error) {
				return primitiveStore.ListEventsAfter(ctx, primitives.EventListFilter{Types: []string{router.MessagePostedEvent}}, cursor, limit)
			},
			GetEvent:  primitiveStore.GetEvent,
			GetThread: primitiveStore.GetThread,
			CreateArtifact: func(ctx context.Context, actorID string, artifact map[string]any, content any, contentType string) error {
				_, err := primitiveStore.CreateArtifact(ctx, actorID, artifact, content, contentType)
				return err
			},
			UpsertAgentWakeup: func(ctx context.Context, wakeup primitives.AgentWakeup) error {
				_, err := primitiveStore.UpsertAgentWakeup(ctx, wakeup)
				return err
			},
			AppendEvent: func(ctx context.Context, actorID string, event map[string]any) error {
				_, err := primitiveStore.AppendEvent(ctx, actorID, event)
				return err
			},
			MarkThreadDirty: func(ctx context.Context, threadID string, queuedAt time.Time) error {
				return primitiveStore.MarkTopicProjectionsDirty(ctx, []string{threadID}, queuedAt)
			},
		}, routerState)
		sidecarHost = sidecar.NewHost(sidecar.Registration{
			Service: routerService,
			Enabled: true,
		})
	}
	observationRuntime, err := server.LoadObservationRuntime(envString("ANX_OBSERVATION_CONFIG", ""), workspaceID, primitiveStore)
	if err != nil {
		return fmt.Errorf("failed to initialize observation runtime: %w", err)
	}
	if observationRuntime != nil {
		invStore, invErr := observation.NewInvestigationStore(workspace.DB(), func(_ context.Context, preset string) error {
			preset = strings.TrimSpace(preset)
			allowed := envString("ANX_INVESTIGATION_PRESET", "")
			if preset != "" && allowed != "" && preset == allowed {
				return nil
			}
			return fmt.Errorf("existing investigation preset is unavailable; no model fallback")
		})
		if invErr != nil {
			return fmt.Errorf("failed to initialize investigation runtime: %w", invErr)
		}
		invRuntime, invErr := observation.NewInvestigationRuntime(invStore)
		if invErr != nil {
			return fmt.Errorf("failed to initialize investigation runtime: %w", invErr)
		}
		observationRuntime.BindInvestigations(invRuntime)
	}
	streamCtx, cancelStreams := context.WithCancel(context.Background())
	defer cancelStreams()
	handler := server.NewHandler(
		contract.Version,
		server.WithHealthCheck(workspace.Ping),
		server.WithStreamShutdown(streamCtx),
		server.WithReadinessCheck("sidecars", "sidecar_unavailable", "sidecar readiness check failed", sidecarHost.Ready),
		server.WithActorRegistry(actorRegistry),
		server.WithAuthStore(authStore),
		server.WithSeriesStore(&series.Store{DB: workspace.DB(), Auth: authStore}),
		server.WithDeliveryStore(&delivery.Store{DB: workspace.DB(), AccessContext: server.DeliveryAccessContext, CanRead: server.NewEscalationReadCheck(primitiveStore)}),
		server.WithRunStore(commandcenter.NewStore(workspace.DB(), commandcenter.SQLIdentities{DB: workspace.DB()})),
		server.WithWorkspaceHumanGrantVerifier(workspaceHumanGrantVerifier),
		server.WithWorkspaceManagedAgentGrantVerifier(workspaceManagedGrantVerifier),
		server.WithPasskeySessionStore(passkeySessionStore),
		server.WithAllowPasskeyDevBypass(passkeyDevBypassEffective),
		server.WithPrimitiveStore(primitiveStore),
		server.WithObservationRuntime(observationRuntime),
		server.WithSchemaContract(contract),
		server.WithWebAuthnConfig(server.WebAuthnConfig{
			RPDisplayName:  webAuthnDisplayName,
			RPID:           webAuthnRPID,
			RPOrigin:       webAuthnOrigin,
			AllowedOrigins: webAuthnAllowedOrigins,
		}),
		server.WithWorkspaceID(workspaceID),
		server.WithAnswerWakeFlushWhenNoOpenAsks(flushAnswerWakeWhenEmpty),
		server.WithAnswerWakeQuietWindow(answerWakeQuietWindow),
		server.WithWorkspaceAccessMode(workspaceAccessMode),
		server.WithSecretsStore(secretsStore),
		server.WithEnableDevActorMode(enableDevActorMode),
		server.WithAllowUnauthenticatedWrites(allowUnauthenticatedWrites),
		server.WithAllowLoopbackVerificationReads(allowLoopbackVerifyReads),
		server.WithCoreVersion(coreVersion),
		server.WithAPIVersion(apiVersion),
		server.WithMinCLIVersion(minCLIVersion),
		server.WithRecommendedCLIVersion(recommendedCLIVersion),
		server.WithCLIDownloadURL(cliDownloadURL),
		server.WithHostEnrollmentVerificationURL(verificationURL),
		server.WithWebURL(workspaceWebURL),
		server.WithCoreInstanceID(coreInstanceID),
		server.WithMetaCommandsPath(metaCommandsPath),
		server.WithStreamPollInterval(streamPollInterval),
		server.WithCORSAllowedOrigins(corsAllowedOrigins),
		server.WithProjectionMaintainer(projectionMaintainer),
		server.WithOpsHealthSection("sidecars", sidecarHost.Snapshot),
		server.WithRequestBodyLimits(requestBodyLimits),
		server.WithRouteRateLimits(routeRateLimits),
	)
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	conns := trackConnections(httpServer)
	httpServer.RegisterOnShutdown(cancelStreams)
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(shutdown)

	serverErr := make(chan error, 1)
	maintenanceCtx, maintenanceCancel := context.WithCancel(context.Background())
	defer maintenanceCancel()
	// Do not allow background writers or HTTP admission to compete with install.
	endDeps()
	if err := requesttiming.StartupStep(startupCtx, "usage_tracking", func() error { return workspace.InitializeUsageTracking(maintenanceCtx) }); err != nil {
		return errors.New("failed to initialize usage tracking")
	}
	var workers sync.WaitGroup
	launch := func(f func()) { workers.Add(1); go func() { defer workers.Done(); f() }() }
	defer func() {
		maintenanceCancel()
		if stopDeadline.IsZero() {
			stopDeadline = time.Now().Add(shutdownTimeout)
		}
		ctx, cancel := context.WithDeadline(context.Background(), stopDeadline)
		defer cancel()
		done := make(chan struct{})
		go func() { workers.Wait(); sidecarHost.Wait(); close(done) }()
		select {
		case <-done:
		case <-ctx.Done():
			result = errors.Join(result, fmt.Errorf("maintenance shutdown: %w", ctx.Err()))
		}
	}()
	loops := maintenanceLoops{
		workspace:                          workspace,
		primitiveStore:                     primitiveStore,
		authStore:                          authStore,
		blobBackendImpl:                    blobBackendImpl,
		scopedInboxReader:                  scopedInboxReader,
		projectionMode:                     projectionMode,
		projectionMaintainer:               projectionMaintainer,
		answerWakeMaintainer:               answerWakeMaintainer,
		workspaceID:                        workspaceID,
		workspaceName:                      workspaceName,
		coreVersion:                        coreVersion,
		publicWebUIWorkspaceURL:            publicWebUIWorkspaceURL,
		digestHour:                         digestHour,
		personaSweep:                       personaSweep,
		sidecarHost:                        sidecarHost,
		observationRuntime:                 observationRuntime,
		heartbeatInterval:                  heartbeatInterval,
		workspaceHumanGrantReplayRetention: workspaceHumanGrantReplayRetention,
	}
	endLoops := requesttiming.StartupPhase(startupCtx, "maintenance_launch")
	if err := loops.start(maintenanceCtx, launch); err != nil {
		return err
	}
	endLoops()
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	requesttiming.StartupReady(startupCtx)
	go func() {
		humanAuthMode := auth.HumanAuthModeWorkspaceLocal
		if workspaceHumanGrantVerifier != nil {
			humanAuthMode = auth.HumanAuthModeExternalGrant
		}
		fmt.Printf("anx-core listening on http://%s\n", addr)
		fmt.Printf("  projection mode: %s\n", projectionMode)
		fmt.Printf("  sidecars: router=%t (workspace_id=%s, workspace_name=%s)\n", sidecarRouterEnabled, workspaceID, workspaceName)
		fmt.Printf("  human auth mode: %s\n", humanAuthMode)
		if enableDevActorMode {
			fmt.Println("  WARNING: dev actor mode enabled (unauthenticated reads; legacy POST /actors)")
			if passkeyDevBypassEffective {
				fmt.Printf("  WARNING: passkey dev bypass enabled (marker=%s)\n", passkeyDevBypassMarkerPath)
			} else if allowPasskeyDevBypass {
				fmt.Printf("  WARNING: passkey dev bypass requested but inactive (missing marker %s)\n", passkeyDevBypassMarkerPath)
			}
		}
		if allowUnauthenticatedWrites {
			fmt.Println("  WARNING: unauthenticated writes enabled (actor_id in body; local dev only)")
		}
		if allowLoopbackVerifyReads {
			fmt.Println("  WARNING: loopback verification reads enabled (read-only loopback bypass)")
		}
		if err := httpServer.Serve(listener); err != nil && err != http.ErrServerClosed {
			serverErr <- err
		}
		close(serverErr)
	}()
	select {
	case err := <-serverErr:
		return fmt.Errorf("server error: %w", err)
	case sig := <-shutdown:
		fmt.Printf("\nreceived %s, shutting down gracefully...\n", sig)
		stopDeadline = time.Now().Add(shutdownTimeout)
		return drainHTTP(httpServer, conns, stopDeadline)
	}
}
