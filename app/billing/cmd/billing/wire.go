//go:build wireinject
// +build wireinject

package main

import (
	"context"
	"fmt"
	authz "micro-one-api/platform/authz"
	"micro-one-api/platform/database/xdb"
	"micro-one-api/platform/security/serviceidentity"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-kratos/kratos/v3"
	kregistry "github.com/go-kratos/kratos/v3/registry"
	"github.com/google/wire"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	channelv1 "micro-one-api/api/channel/v1"
	identityv1 "micro-one-api/api/identity/v1"
	notifyv1 "micro-one-api/api/notify/v1"
	"micro-one-api/app/billing/internal/biz"
	"micro-one-api/app/billing/internal/data"
	"micro-one-api/app/billing/internal/server"
	"micro-one-api/app/billing/internal/service"
	subscriptionbiz "micro-one-api/domain/subscription/biz"
	subscriptiondata "micro-one-api/domain/subscription/data"
	grpcauth "micro-one-api/platform/grpc"
	"micro-one-api/platform/grpc/xgrpc"
	applogger "micro-one-api/platform/logging"
	appregistry "micro-one-api/platform/registry"
	"micro-one-api/platform/routingclient"

	grpcx "github.com/go-kratos/kratos/v3/transport/grpc"
	httpx "github.com/go-kratos/kratos/v3/transport/http"
)

var ProviderSet = wire.NewSet(
	newData,
	provideRegistrar,
)

func newData(cfg *Config) (*data.Data, error) {
	return data.NewData(cfg.Bootstrap.Data.Database.Driver, cfg.Bootstrap.Data.Database.Source, cfg.Bootstrap.Data.Database.Schema)
}

type registrarResult struct {
	Registrar kregistry.Registrar
}

func provideRegistrar(cfg *Config) registrarResult {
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

func newApp(cfg *Config, d *data.Data, reg registrarResult) (*kratos.App, func()) {
	if cfg.Bootstrap == nil {
		panic("config bootstrap is nil")
	}

	paymentCfg := biz.PaymentConfig{}
	if cfg.Bootstrap.Payment != nil {
		paymentCfg = cfg.Bootstrap.Payment.ToPaymentConfig()
	}
	wechatProvider, err := data.NewWechatPaymentProvider(paymentCfg.Wechat)
	if err != nil {
		panic(fmt.Errorf("wechat payment config: %w", err))
	}
	paymentProvider := biz.NewConfiguredPaymentProvider(paymentCfg, wechatProvider)

	// Build pricing config with nil-safe defaults.
	pricing := biz.PricingConfig{
		PricingStore: d.PricingConfigStore(),
	}
	if cfg.Bootstrap.Billing != nil {
		pricing.GroupRatios = cfg.Bootstrap.Billing.GroupRatios
		pricing.ModelRatios = cfg.Bootstrap.Billing.ModelRatios
		pricing.CompletionRatios = cfg.Bootstrap.Billing.CompletionRatios
	}
	if len(pricing.GroupRatios) == 0 {
		pricing.GroupRatios = biz.DefaultGroupRatios()
	}

	subscriptionRepo := subscriptiondata.NewRepository(d.DB(), d.Redis())
	closeEntitlements := func() {}
	if subscriptionbiz.EntitlementsEnabled() {
		closeEntitlements = subscriptionRepo.StartEntitlementOutbox()
	}
	subscriptionUc := subscriptionbiz.NewSubscriptionUsecase(subscriptionRepo, subscriptionRepo)
	uc := biz.NewBillingUsecaseWithPricing(
		d.AccountRepo(),
		d.ReservationRepo(),
		d.LedgerRepo(),
		d.RedeemRepo(),
		pricing,
	)
	uc.SetSubscriptionPrimatives(subscriptionUc)
	if subscriptionbiz.EntitlementsEnabled() {
		uc.SetRoutingPolicyRepo(data.NewRoutingPolicyRepo(d))
		uc.SetUserPriceOverrideRepo(data.NewUserPriceOverrideRepo(d))
	}
	subscriptionUc.SetContractGroupReader(uc)
	uc.SetTxRunner(data.NewTxRunner(d))
	uc.SetReceivableRepo(d.ReceivableRepo())
	uc.SetPricingSnapshotRepo(d.PricingSnapshotRepo())
	uc.SetVendorReconciliationRepo(data.NewVendorReconciliationRepo(d))
	// Read-only resource_write_audits projection for the admin audit
	// console aggregation (admin-only system capability in the registry).
	uc.SetWriteAuditRepo(data.NewWriteAuditRepo(d))
	// The settlement status query refines live reservation states with the
	// async task position; it degrades to the reservation row alone when
	// the store is unavailable.
	uc.SetSettlementTaskStore(d.SettlementTaskStore())
	closeRouting := func() {}
	if biz.RequestSnapshotsEnabled() {
		reader, cleanup, err := routingclient.Dial(os.Getenv("CHANNEL_GRPC_ENDPOINT"))
		if err != nil {
			panic(err)
		}
		uc.SetRoutingGroupReader(reader)
		closeRouting = cleanup
	}

	reconUc := biz.NewReconciliationUsecase(
		d.AccountRepo(),
		d.ReservationRepo(),
		d.ReconciliationRepo(),
		d.ReconciliationRunStore(),
	)

	paymentAssetIssuer := biz.NewPaymentAssetIssuer(uc)
	paymentSubscriptionAssigner := biz.NewPaymentSubscriptionAssigner(subscriptionUc, subscriptionRepo, subscriptionRepo)
	planSnapshotter := biz.NewPaymentPlanSnapshotter(subscriptionRepo, uc)
	paymentUc := biz.NewPaymentUsecaseWithAssignerAndSnapshotter(d.PaymentRepo(), paymentProvider, paymentAssetIssuer, paymentSubscriptionAssigner, planSnapshotter)
	paymentUc.SetSubscriptionPurchaseValidator(subscriptionUc)

	var alipayVerifier biz.PaymentNotifyVerifier
	var configuredAlipayAppID string
	if cfg.Bootstrap.Payment != nil && cfg.Bootstrap.Payment.Alipay != nil {
		alipayCfg := cfg.Bootstrap.Payment.ToPaymentConfig().Alipay
		configuredAlipayAppID = alipayCfg.AppID
		alipayVerifier = biz.NewAlipayPaymentProvider(alipayCfg)
	} else {
		alipayVerifier = biz.NewAlipayPaymentProvider(biz.AlipayConfig{})
	}
	ownerAuth, _ := authz.FromEnvironment("billing")
	uc.SetAuthorization(ownerAuth)
	paymentUc.SetAuthorization(ownerAuth)
	svc := service.NewBillingService(uc, reconUc, paymentUc, alipayVerifier)
	// Code-review 2026-07-30 billing-L5: wire the configured merchant app id
	// so HandleAlipayNotify can cross-check the app_id in the verified notify
	// params before marking a local order paid.
	svc.SetOwnerAuthorization(ownerAuth)
	svc.SetExpectedAlipayAppID(configuredAlipayAppID)
	svc.SetWechatVerifier(wechatProvider)

	// Phase 2: refund/reversal coordinator. The subscription reverter delegates
	// to the subscription usecase so revoke/shorten mutations land on the same
	// row the assigner created. The operational report builder aggregates
	// payment_orders + user_subscriptions so the dashboard never samples.
	refundUc := biz.NewRefundUsecase(d.PaymentRepo(), d.AccountRepo(), d.LedgerRepo(), subscriptionUc)
	refundUc.SetAuthorization(ownerAuth)
	svc.SetRefundUsecase(refundUc)
	reportUc := biz.NewSubscriptionReportUsecase(data.NewOperationReportRepo(d))
	svc.SetSubscriptionReportUsecase(reportUc)
	svc.SetSubscriptionCommerce(biz.NewSubscriptionCommerce(uc, subscriptionUc, subscriptionRepo, data.NewSubscriptionCommerceRepo(d)))

	// Code-review 2026-07-30 billing-C1: route expired-reservation cleanup
	// through the billing usecase's atomic CAS release pipeline so the wallet
	// refund + ledger entry + status transition commit atomically and refund
	// the wallet-side BalanceAmount instead of the full Amount (which
	// minted money on dual-track reservations whose cost was fully absorbed by
	// the subscription). uc (BillingUsecase) satisfies the ReservationReleaser
	// seam declared by ReconciliationUsecase.
	reconUc.SetReservationReleaser(uc)

	// Phase 2.1: wire the async billing coordinator into the service so
	// CommitQuota can enqueue settlement and return a provisional response
	// when cfg.Billing.Async.Enabled. asyncBilling is nil when disabled.
	var reporter biz.SettlementSideEffectReporter
	var channelConn *grpc.ClientConn
	if cfg.Bootstrap.Clients != nil && cfg.Bootstrap.Clients.Channel != nil && cfg.Bootstrap.Clients.Channel.Endpoint != "" {
		var err error
		channelConn, err = grpc.NewClient(cfg.Bootstrap.Clients.Channel.Endpoint, grpc.WithStatsHandler(xgrpc.ClientStatsHandler()), grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithPerRPCCredentials(grpcauth.NewInsecureTokenAuth(serviceidentity.ClientToken())))
		if err != nil {
			applogger.Log.Error("dial channel endpoint", zap.Error(err))
		} else {
			reporter = service.NewChannelSettlementReporter(channelv1.NewChannelServiceClient(channelConn))
		}
	}

	var asyncBilling *biz.AsyncBillingUsecase
	if cfg.Bootstrap.Billing != nil && cfg.Bootstrap.Billing.Async != nil && cfg.Bootstrap.Billing.Async.Enabled {
		asyncCfg := cfg.Bootstrap.Billing.Async
		if reporter == nil || d.SettlementTaskStore() == nil {
			applogger.Log.Error("async settlement requires a task store and Channel reporter; using synchronous settlement")
		} else {
			asyncBilling = biz.NewAsyncBillingUsecase(
				uc,
				d.Redis(),
				defaultInt(int(asyncCfg.QueueSize), 1000),
				defaultInt(int(asyncCfg.BatchSize), 100),
				parseDurationOrDefault(asyncCfg.BatchInterval, 5*time.Second),
				d.SettlementTaskStore(), reporter,
			)
		}
	}

	svc.SetSettlementSideEffectReporter(reporter)
	svc.SetAsyncBillingUsecase(asyncBilling)

	identityEndpoint := os.Getenv("IDENTITY_GRPC_ENDPOINT")
	if identityEndpoint == "" {
		identityEndpoint = "identity-service:9001"
	}
	identityConn, err := grpc.NewClient(identityEndpoint, grpc.WithStatsHandler(xgrpc.ClientStatsHandler()), grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithPerRPCCredentials(grpcauth.NewInsecureTokenAuth(serviceidentity.ClientToken())))
	if err != nil {
		panic(err)
	}
	writebackCtx, cancelWritebacks := context.WithCancel(context.Background())
	writebackRedis := xdb.NewRedisClient(os.Getenv("REDIS_ADDR"), os.Getenv("REDIS_PASSWORD"))
	quotaDelivery := service.NewQuotaWritebackDelivery(identityv1.NewIdentityServiceClient(identityConn), writebackRedis)
	writebacks := biz.NewQuotaWritebackWorker(data.NewQuotaWritebackRepo(d), quotaDelivery)
	writebacks.Start(writebackCtx)
	svc.EnableDurableQuotaWritebacks()

	// Build the optional notify-worker gRPC client. When the endpoint is empty
	// or alerts are disabled, leave the notifier nil so no notification is
	// created and no downstream "sent" state can be inferred.
	var notifyConn *grpc.ClientConn
	var notifier biz.Notifier
	interval := 1 * time.Hour
	recipients := []string{""}
	if cfg.Bootstrap.Recon != nil && cfg.Bootstrap.Recon.Enabled {
		if cfg.Bootstrap.Recon.Interval != "" {
			if d, parseErr := time.ParseDuration(cfg.Bootstrap.Recon.Interval); parseErr == nil && d > 0 {
				interval = d
			}
		}
		if len(cfg.Bootstrap.Recon.Recipients) > 0 {
			recipients = cfg.Bootstrap.Recon.Recipients
		}
		if cfg.Bootstrap.Clients != nil && cfg.Bootstrap.Clients.Notify != nil && cfg.Bootstrap.Clients.Notify.Endpoint != "" {
			var err error
			notifyConn, err = grpc.NewClient(cfg.Bootstrap.Clients.Notify.Endpoint, grpc.WithStatsHandler(xgrpc.ClientStatsHandler()),
				grpc.WithTransportCredentials(insecure.NewCredentials()),
				grpc.WithPerRPCCredentials(grpcauth.NewInsecureTokenAuth(serviceidentity.ClientToken())),
				grpc.WithChainUnaryInterceptor(xgrpc.UnaryClientMetricsInterceptor("notify-worker")))
			if err != nil {
				applogger.Log.Error("dial notify endpoint", zap.Error(err))
			} else {
				client := notifyv1.NewNotifyServiceClient(notifyConn)
				notifyType := ""
				if cfg.Bootstrap.Clients.Notify != nil {
					notifyType = cfg.Bootstrap.Clients.Notify.NotifyType
				}
				notifier = newGRPCNotifier(client, notifyType)
			}
		}
	}

	var grpcSrv *grpcx.Server = nil
	var httpSrv *httpx.Server = nil
	if cfg.Bootstrap.Server != nil {
		if cfg.Bootstrap.Server.Grpc != nil {
			grpcSrv = server.NewGRPCServer(cfg.Bootstrap.Server.Grpc.Addr, svc)
		}
		if cfg.Bootstrap.Server.Http != nil {
			httpSrv = server.NewHTTPServer(cfg.Bootstrap.Server.Http.Addr, svc)
		}
	}

	opts := []kratos.Option{
		kratos.Name("billing-service"),
	}
	if grpcSrv != nil {
		opts = append(opts, kratos.Server(grpcSrv))
	}
	if httpSrv != nil {
		if grpcSrv == nil {
			opts = append(opts, kratos.Server(httpSrv))
		} else {
			opts[len(opts)-1] = kratos.Server(grpcSrv, httpSrv)
		}
	}
	if reg.Registrar != nil {
		opts = append(opts, kratos.Registrar(reg.Registrar))
	}
	app := kratos.New(opts...)

	ctx, cancel := context.WithCancel(context.Background())
	cleanupJob := biz.NewCleanupJob(uc, 1*time.Minute)
	reconJobOpts := []biz.JobOption{biz.WithRecipients(recipients)}
	if os.Getenv("BILLING_VENDOR_REPORT_MONITOR_V1") == "true" {
		reconJobOpts = append(reconJobOpts, biz.WithVendorReportMonitoring(data.NewVendorReconciliationRepo(d)))
		expectations, err := biz.DecodeVendorReportExpectations([]byte(os.Getenv("BILLING_VENDOR_REPORT_EXPECTATIONS_JSON")))
		if err != nil {
			applogger.Log.Error("vendor report expectations are missing or invalid")
		} else {
			reconJobOpts = append(reconJobOpts, biz.WithVendorReportExpectations(expectations))
		}
	}
	if notifier != nil {
		reconJobOpts = append(reconJobOpts, biz.WithNotifier(notifier))
	}
	if cfg.Bootstrap.Clients != nil && cfg.Bootstrap.Clients.Notify != nil {
		reconJobOpts = append(reconJobOpts, biz.WithNotifyType(cfg.Bootstrap.Clients.Notify.NotifyType))
	}
	reconJob := biz.NewReconciliationJob(reconUc, interval, reconJobOpts...)
	paymentReconcileJob := biz.NewPaymentReconcileJob(paymentUc, 1*time.Minute)
	// Code-review 2026-07-30 domain-C1: the SubscriptionExpiryChecker is the
	// ONLY component that flips an active subscription's status to expired.
	// Without it, subscriptions continue to absorb quota and serve relay
	// traffic indefinitely after expires_at. Wire it as a long-running
	// background goroutine bound to the same ctx/cancel as the other jobs so
	// it starts with the app, ticks hourly, and stops cleanly on shutdown.
	expiryChecker := subscriptionbiz.NewSubscriptionExpiryChecker(subscriptionRepo)
	if notifier != nil {
		expiryChecker.SetNotifier(expiryNotifier{notifier: notifier})
	}
	go expiryChecker.Run(ctx)
	go cleanupJob.Start(ctx)
	go reconJob.Start(ctx)
	go paymentReconcileJob.Start(ctx)
	partitionStop := startPartitionMaintenance(ctx, d.DB(), cfg.Bootstrap.Partition)
	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		cancel()
		cleanupJob.Stop()
		reconJob.Stop()
		if partitionStop != nil {
			partitionStop()
		}
	}()

	_ = fmt.Sprintf // keep fmt import used; the real error paths are handled above
	return app, func() {
		cancelWritebacks()
		writebacks.Wait()
		if writebackRedis != nil {
			_ = writebackRedis.Close()
		}
		_ = identityConn.Close()
		_ = ownerAuth.Close()
		cancel()
		// Drain accepted settlements while their database and pricing evidence
		// are still available, then close long-lived dependencies.
		if asyncBilling != nil {
			_ = asyncBilling.Close()
		}
		if partitionStop != nil {
			partitionStop()
		}
		closeEntitlements()
		closeRouting()
		d.Close()
		if notifyConn != nil {
			_ = notifyConn.Close()
		}
		if channelConn != nil {
			_ = channelConn.Close()
		}
	}
}
