//go:build wireinject
// +build wireinject

package main

import (
	"context"
	authz "micro-one-api/platform/authz"
	"os"
	"sync"
	"time"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/registry"
	"github.com/google/wire"

	"micro-one-api/app/channel/internal/biz"
	"micro-one-api/app/channel/internal/data"
	"micro-one-api/app/channel/internal/server"
	"micro-one-api/app/channel/internal/service"

	"micro-one-api/platform/events"
	appregistry "micro-one-api/platform/registry"
)

var ProviderSet = wire.NewSet(
	newRepo,
	newEventBus,
	biz.NewChannelUsecase,
	biz.NewModelUsecase,
	biz.NewModelRoutingUsecase,
	data.NewRoutingGroupRepo,
	biz.NewRoutingGroupUsecase,
	data.NewWriteAuditRepo,
	biz.NewWriteAuditUsecase,
	service.NewChannelService,
	server.NewGRPCServer,
	server.NewHTTPServer,
	provideRegistrar,
	wire.Bind(new(biz.ChannelRepo), new(*data.Repository)),
	wire.Bind(new(biz.ModelRepo), new(*data.Repository)),
	wire.Bind(new(biz.ModelRoutingRepo), new(*data.Repository)),
)

func newRepo(cfg *Config) (*data.Repository, error) {
	return data.NewRepositoryFromEnv(cfg.Data.Database.Driver, cfg.Data.Database.Source, cfg.Data.Database.Schema)
}

func newEventBus(repo *data.Repository) events.EventBus {
	if envBool("SUBSCRIPTION_ACCOUNT_OPS_WORKER_ONLY", false) {
		return events.NewMemoryEventBus()
	}
	return events.NewConfiguredEventBus(repo.Redis(), "channel-service")
}

type registrarResult struct {
	Registrar registry.Registrar
}

func provideRegistrar(cfg *Config) registrarResult {
	if envBool("SUBSCRIPTION_ACCOUNT_OPS_WORKER_ONLY", false) {
		return registrarResult{}
	}
	registrar, err := appregistry.NewRegistrar(cfg.Registry())
	if err != nil {
		return registrarResult{}
	}
	return registrarResult{Registrar: registrar}
}

func InitApp(confPath string) (*kratos.App, func(), error) {
	panic(wire.Build(
		loadConfig,
		ProviderSet,
		newApp,
	))
}

func newApp(
	cfg *Config,
	repo *data.Repository,
	eventBus events.EventBus,
	uc *biz.ChannelUsecase,
	modelUC *biz.ModelUsecase,
	routingUC *biz.ModelRoutingUsecase,
	groupUC *biz.RoutingGroupUsecase,
	writeAuditUC *biz.WriteAuditUsecase,
	svc *service.ChannelService,
	reg registrarResult,
) (*kratos.App, func()) {
	if envBool("SUBSCRIPTION_ACCOUNT_OPS_WORKER_ONLY", false) {
		return newAccountOpsApp(cfg, repo, uc)
	}
	ownerAuth, _ := authz.FromEnvironment("channel")
	svc.SetResourceAuthorization(ownerAuth)
	closeOutbox := func() {}
	if os.Getenv("CHANNEL_ROUTING_GROUP_DUAL_WRITE") == "true" {
		closeOutbox = repo.StartRoutingOutbox()
	}
	svc.SetModelUsecase(modelUC)
	svc.SetModelRoutingUsecase(routingUC)
	svc.SetRoutingGroupUsecase(groupUC)
	svc.SetWriteAuditUsecase(writeAuditUC)
	routingUC.SetCacheInvalidator(uc)
	uc.SetModelRoutingRepo(repo)
	// Phase D #12: wire the cross-replica in-flight oracle so the
	// subscription-account selector de-rates saturated accounts across all
	// relay-gateway replicas, not just this process. Built from the same
	// Redis the relay-gateway writes its per-account ZSet into.
	uc.SetLoadOracle(data.NewRedisLoadOracle(repo.Redis()))
	// model registry/mapping mutations now drop the ChannelUsecase
	// /v1/models L1 cache immediately so admin edits converge without
	// waiting for the 15s TTL.
	modelUC.SetCacheInvalidator(uc)
	grpcSrv := server.NewGRPCServer(cfg.Server.Grpc.Addr, svc)
	httpSrv := server.NewHTTPServerWithOAuthSessions(cfg.Server.Http.Addr, svc.Usecase(), data.NewOAuthSessionRepo(repo))

	var modelProbe *service.CodexModelProbeService
	if probe := service.NewCodexModelProbeService(repo); probe != nil {
		probe.SetModelUsecase(modelUC)
		// Route domestic Anthropic-compatible Coding Plan platforms
		// (zhipu/minimax/kimi) to the Messages-API prober so newly added
		// accounts get their supported-model list refreshed too. Previously
		// only codex accounts were probed, leaving the domestic three stuck
		// with whatever models were typed at creation time.
		probe.SetAnthropicProber(service.NewAnthropicModelProbeService())
		modelProbe = probe
		eventBus.Subscribe(events.TopicChannelChanged, probe.HandleSubscriptionAccountEvent)
	}
	var quotaProbe *service.CodingPlanQuotaProbeService
	if probe := service.NewCodingPlanQuotaProbeService(repo, service.CodingPlanQuotaProbeConfig{
		Enabled:  envBool("CODING_PLAN_QUOTA_PROBE_ENABLED", false),
		Interval: parseDurationEnv("CODING_PLAN_QUOTA_PROBE_INTERVAL", 5*time.Minute),
		Timeout:  parseDurationEnv("CODING_PLAN_QUOTA_PROBE_TIMEOUT", 30*time.Second),
		PageSize: 200,
	}); probe != nil {
		quotaProbe = probe
	}
	notifyConn, err := configureHealthAlert(uc)
	if err != nil {
		// In production this would abort; for wire we just proceed.
		_ = err
	}
	stopOpsAutomation := startAccountOpsAutomation(uc, repo, notifyConn, modelProbe, quotaProbe)

	backfillCtx, cancelBackfill := context.WithCancel(context.Background())
	var backfill sync.WaitGroup

	opts := []kratos.Option{
		kratos.Name("channel-service"),
		kratos.Server(grpcSrv, httpSrv),
		kratos.AfterStart(func(context.Context) error {
			backfill.Go(func() {
				svc.SyncExistingChannelModels(backfillCtx)
				if modelProbe != nil {
					modelProbe.SyncExistingCodexAccounts(backfillCtx, repo)
				}
			})
			return nil
		}),
		kratos.BeforeStop(func(context.Context) error {
			cancelBackfill()
			return nil
		}),
	}
	if reg.Registrar != nil {
		opts = append(opts, kratos.Registrar(reg.Registrar))
	}
	app := kratos.New(opts...)

	return app, func() {
		cancelBackfill()
		backfill.Wait()
		_ = ownerAuth.Close()
		closeOutbox()
		if stopOpsAutomation != nil {
			stopOpsAutomation()
		}
		if notifyConn != nil {
			_ = notifyConn.Close()
		}
	}
}
