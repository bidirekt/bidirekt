package internal

import (
	"slices"

	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/components/bearer"
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	graphqlbreakreport "github.com/bidirekt/bidirekt/internal/components/breakreport/protocols/graphql"
	restbreakreport "github.com/bidirekt/bidirekt/internal/components/breakreport/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/violationreport"
	graphqlviolationreport "github.com/bidirekt/bidirekt/internal/components/violationreport/protocols/graphql"
	restviolationreport "github.com/bidirekt/bidirekt/internal/components/violationreport/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/contracts/compatibility_checker"
	"github.com/bidirekt/bidirekt/internal/contracts/contractfiles"
	"github.com/bidirekt/bidirekt/internal/contracts/protocol"
	graphqlcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/graphql"
	restcontracts "github.com/bidirekt/bidirekt/internal/contracts/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/contracts/protocols/rest/openapi"
	"github.com/bidirekt/bidirekt/internal/features/can_i_deploy"
	"github.com/bidirekt/bidirekt/internal/features/create_api_key"
	"github.com/bidirekt/bidirekt/internal/features/create_environment"
	"github.com/bidirekt/bidirekt/internal/features/create_participant"
	"github.com/bidirekt/bidirekt/internal/features/deactivate_user"
	"github.com/bidirekt/bidirekt/internal/features/decommission_participant"
	"github.com/bidirekt/bidirekt/internal/features/delete_environment"
	"github.com/bidirekt/bidirekt/internal/features/delete_participant"
	"github.com/bidirekt/bidirekt/internal/features/edit_user"
	"github.com/bidirekt/bidirekt/internal/features/generate_link"
	"github.com/bidirekt/bidirekt/internal/features/health"
	"github.com/bidirekt/bidirekt/internal/features/invite_user"
	"github.com/bidirekt/bidirekt/internal/features/issue_link"
	"github.com/bidirekt/bidirekt/internal/features/list_activity"
	"github.com/bidirekt/bidirekt/internal/features/list_environment_checks"
	"github.com/bidirekt/bidirekt/internal/features/list_environment_deployments"
	"github.com/bidirekt/bidirekt/internal/features/list_environment_pages"
	"github.com/bidirekt/bidirekt/internal/features/list_environments"
	"github.com/bidirekt/bidirekt/internal/features/list_participant_checks"
	"github.com/bidirekt/bidirekt/internal/features/list_participant_deployments"
	"github.com/bidirekt/bidirekt/internal/features/list_participant_pages"
	"github.com/bidirekt/bidirekt/internal/features/list_participants"
	"github.com/bidirekt/bidirekt/internal/features/list_user_api_keys"
	"github.com/bidirekt/bidirekt/internal/features/list_users"
	"github.com/bidirekt/bidirekt/internal/features/move_environment"
	"github.com/bidirekt/bidirekt/internal/features/publish_contract"
	"github.com/bidirekt/bidirekt/internal/features/reactivate_user"
	"github.com/bidirekt/bidirekt/internal/features/record_deployment"
	"github.com/bidirekt/bidirekt/internal/features/refresh_token"
	"github.com/bidirekt/bidirekt/internal/features/rename_environment"
	"github.com/bidirekt/bidirekt/internal/features/rename_participant"
	"github.com/bidirekt/bidirekt/internal/features/request_password_reset"
	"github.com/bidirekt/bidirekt/internal/features/revoke_api_key"
	"github.com/bidirekt/bidirekt/internal/features/revoke_user_api_key"
	"github.com/bidirekt/bidirekt/internal/features/set_initial_password"
	"github.com/bidirekt/bidirekt/internal/features/set_password"
	"github.com/bidirekt/bidirekt/internal/features/setup_admin"
	"github.com/bidirekt/bidirekt/internal/features/setup_tenant"
	"github.com/bidirekt/bidirekt/internal/features/show_check"
	"github.com/bidirekt/bidirekt/internal/features/show_compatibility"
	"github.com/bidirekt/bidirekt/internal/features/show_contract_version"
	"github.com/bidirekt/bidirekt/internal/features/show_environment"
	"github.com/bidirekt/bidirekt/internal/features/show_graph"
	"github.com/bidirekt/bidirekt/internal/features/show_overview"
	"github.com/bidirekt/bidirekt/internal/features/show_participant_overview"
	"github.com/bidirekt/bidirekt/internal/features/show_participant_versions"
	"github.com/bidirekt/bidirekt/internal/features/show_profile"
	"github.com/bidirekt/bidirekt/internal/features/show_publication"
	"github.com/bidirekt/bidirekt/internal/features/sign_in"
	"github.com/bidirekt/bidirekt/internal/features/sign_out"
	"github.com/bidirekt/bidirekt/internal/features/update_profile"
	"github.com/bidirekt/bidirekt/internal/features/validate_contract"
	"github.com/bidirekt/bidirekt/internal/repository"
	graphqlrepository "github.com/bidirekt/bidirekt/internal/repository/protocols/graphql"
	restrepository "github.com/bidirekt/bidirekt/internal/repository/protocols/rest"
	"github.com/gofiber/fiber/v3"
)

// Module is one protocol: the pieces every protocol has, and its optional ports, nil when it has none.
type Module struct {
	Protocol           protocol.Protocol
	Hooks              compatibility_checker.ProtocolHooks
	Table              repository.ProtocolTable
	Section            breakreport.ProtocolSection
	Violations         violationreport.ProtocolSentences
	FileFormat         contractfiles.FileFormat
	ContractExtensions repository.ContractExtensionStore
	ReservedNames      repository.ReservedNames
	Links              repository.Links
	// BindHooks stands in for Hooks when the protocol's hooks read the database, once it is open.
	BindHooks     func(kernel *components.Components, contracts *repository.ContractRepository) compatibility_checker.ProtocolHooks
	RegisterAPI   func(kernel *components.Components, contracts *repository.ContractRepository)
	RegisterPages func(kernel *components.Components, contracts *repository.ContractRepository)
}

func RESTModule() Module {
	plugin := restcontracts.New()

	return Module{
		Protocol:   plugin,
		Hooks:      plugin,
		Table:      restrepository.New(),
		Section:    restbreakreport.New(),
		Violations: restviolationreport.New(),
		FileFormat: openapi.NewFormat(),
	}
}

func GraphQLModule() Module {
	plugin := graphqlcontracts.New()
	store := graphqlrepository.New()

	return Module{
		Protocol:           plugin,
		Table:              store,
		Section:            graphqlbreakreport.New(),
		Violations:         graphqlviolationreport.New(),
		FileFormat:         graphqlcontracts.NewSDLFormat(),
		ContractExtensions: store,
		ReservedNames:      store,
		Links:              store,
		BindHooks: func(kernel *components.Components, contracts *repository.ContractRepository) compatibility_checker.ProtocolHooks {
			return graphqlcontracts.NewCheckerHooks(graphqlrepository.NewGraphLoader(kernel.Databases), contracts)
		},
		RegisterAPI:   show_graph.RegisterAPI,
		RegisterPages: show_graph.RegisterPages,
	}
}

var identityAPIPathsOutsideBearerDoor = []bearer.Exemption{
	{Path: "/api/sign-in", InvalidInput: sign_in.SignInInvalidInputMessage, NoTenant: sign_in.RespondInvalidCredentials},
	{Path: "/api/refresh-token", InvalidInput: refresh_token.RefreshTokenInvalidInputMessage, NoTenant: refresh_token.RespondRefreshTokenInvalid},
	{Path: "/api/sign-out", InvalidInput: sign_out.SignOutInvalidInputMessage, NoTenant: sign_out.RespondSignedOut},
	{Path: "/api/set-password", InvalidInput: set_password.SetPasswordInvalidInputMessage, NoTenant: set_password.RespondLinkInvalid},
}

var multiTenantAPIPathsOutsideBearerDoor = append(slices.Clone(identityAPIPathsOutsideBearerDoor), bearer.Exemption{
	Path: "/api/request-password-reset", InvalidInput: request_password_reset.RequestPasswordResetInvalidInputMessage, NoTenant: request_password_reset.RespondResetRequested,
})

var singleTenantAPIPathsOutsideBearerDoor = append(slices.Clone(identityAPIPathsOutsideBearerDoor), bearer.Exemption{
	Path: "/api/setup", InvalidInput: setup_admin.SetupAdminInvalidInputMessage,
})

var multiTenantAPIPathsBehindOwnDoor = []bearer.OwnDoor{
	{Path: "/api/setup-tenant", InvalidInput: setup_tenant.SetupTenantInvalidInputMessage},
	{Path: "/api/issue-link", InvalidInput: issue_link.IssueLinkInvalidInputMessage},
	{Path: "/api/set-initial-password", InvalidInput: set_initial_password.SetInitialPasswordInvalidInputMessage},
}

func Run() (*components.Components, error) {
	return RunWith([]Module{RESTModule(), GraphQLModule()})
}

func RunWith(modules []Module) (*components.Components, error) {
	var (
		plugins   []protocol.Protocol
		sentences []violationreport.ProtocolSentences
		hooks     []compatibility_checker.ProtocolHooks
		tables    []repository.ProtocolTable
		sections  []breakreport.ProtocolSection
		formats   []contractfiles.FileFormat
		stores    []repository.ContractExtensionStore
		reserved  []repository.ReservedNames
		links     []repository.Links
	)

	for _, module := range modules {
		plugins = append(plugins, module.Protocol)
		tables = append(tables, module.Table)
		sections = append(sections, module.Section)
		sentences = append(sentences, module.Violations)

		if module.FileFormat != nil {
			formats = append(formats, module.FileFormat)
		}

		if module.ContractExtensions != nil {
			stores = append(stores, module.ContractExtensions)
		}

		if module.ReservedNames != nil {
			reserved = append(reserved, module.ReservedNames)
		}

		if module.Links != nil {
			links = append(links, module.Links)
		}
	}

	settings, err := config.Read()
	if err != nil {
		return nil, err
	}

	multiTenant := settings.Tenancy == config.TenancyMulti
	apiPathsOutsideBearerDoor := singleTenantAPIPathsOutsideBearerDoor
	var apiPathsBehindOwnDoor []bearer.OwnDoor
	if multiTenant {
		apiPathsOutsideBearerDoor = multiTenantAPIPathsOutsideBearerDoor
		apiPathsBehindOwnDoor = multiTenantAPIPathsBehindOwnDoor
	}

	kernel, err := components.New(settings, apiPathsOutsideBearerDoor, apiPathsBehindOwnDoor)
	if err != nil {
		return nil, err
	}

	interpreter := contractfiles.NewInterpreter(protocol.NewRegistry(plugins), formats)
	reportReader := breakreport.NewReader(sections)
	violationReporter := violationreport.NewReporter(sentences)
	protocols := repository.Protocols{Tables: tables, Extensions: stores}
	contracts := repository.NewContractRepository(kernel.Databases, protocols)

	for _, module := range modules {
		if module.BindHooks != nil {
			hooks = append(hooks, module.BindHooks(kernel, contracts))
		} else {
			hooks = append(hooks, module.Hooks)
		}
	}

	signInLimiter := sign_in.NewSignInLimiter()
	var profileLimiter fiber.Handler
	if multiTenant {
		// the API-only broker draws no page, so the limiter never renders the profile
		profileLimiter = update_profile.NewUpdateProfileLimiter(nil)
		health.RegisterMultiTenant(kernel)
		request_password_reset.RegisterAPI(kernel)
		setup_tenant.RegisterAPI(kernel)
		issue_link.RegisterAPI(kernel)
		set_initial_password.RegisterAPI(kernel)
	} else {
		profileLimiter = registerPages(kernel, modules, contracts, reserved, reportReader, hooks, links, signInLimiter)
		health.Register(kernel)
		generate_link.RegisterAPI(kernel)
		setup_admin.RegisterAPI(kernel)
	}

	create_participant.RegisterAPI(kernel, reserved)
	decommission_participant.RegisterAPI(kernel, hooks)
	rename_participant.RegisterAPI(kernel, reserved)
	delete_participant.RegisterAPI(kernel, hooks, links)
	create_environment.RegisterAPI(kernel)
	publish_contract.Register(kernel, interpreter, protocols, violationReporter)
	validate_contract.Register(kernel, interpreter, protocols, hooks, reportReader, violationReporter)
	can_i_deploy.Register(kernel, protocols, hooks, reportReader)
	record_deployment.Register(kernel)
	rename_environment.RegisterAPI(kernel)
	delete_environment.RegisterAPI(kernel)
	move_environment.RegisterAPI(kernel)
	list_participants.Register(kernel)
	list_environments.Register(kernel)
	sign_in.RegisterAPI(kernel, signInLimiter)
	refresh_token.RegisterAPI(kernel)
	sign_out.RegisterAPI(kernel)
	show_profile.RegisterAPI(kernel)
	update_profile.RegisterAPI(kernel, profileLimiter)
	create_api_key.RegisterAPI(kernel)
	revoke_api_key.RegisterAPI(kernel)
	list_users.RegisterAPI(kernel)
	invite_user.RegisterAPI(kernel, !multiTenant)
	edit_user.RegisterAPI(kernel)
	list_user_api_keys.RegisterAPI(kernel)
	revoke_user_api_key.RegisterAPI(kernel)
	deactivate_user.RegisterAPI(kernel)
	reactivate_user.RegisterAPI(kernel)
	set_password.RegisterAPI(kernel)
	show_check.RegisterAPI(kernel, reportReader, links)
	list_participant_pages.RegisterAPI(kernel, links)
	show_participant_overview.RegisterAPI(kernel, links)
	show_participant_versions.RegisterAPI(kernel, links)
	list_participant_deployments.RegisterAPI(kernel, links)
	list_participant_checks.RegisterAPI(kernel, links)
	show_contract_version.RegisterAPI(kernel)
	show_publication.RegisterAPI(kernel)
	list_environment_pages.RegisterAPI(kernel)
	show_environment.RegisterAPI(kernel)
	list_environment_deployments.RegisterAPI(kernel)
	list_environment_checks.RegisterAPI(kernel)
	show_compatibility.RegisterAPI(kernel, reportReader)
	show_overview.RegisterAPI(kernel)
	list_activity.RegisterAPI(kernel)

	for _, module := range modules {
		if module.RegisterAPI != nil {
			module.RegisterAPI(kernel, contracts)
		}
	}

	return kernel, nil
}

func registerPages(
	kernel *components.Components,
	modules []Module,
	contracts *repository.ContractRepository,
	reserved []repository.ReservedNames,
	reportReader *breakreport.Reader,
	hooks []compatibility_checker.ProtocolHooks,
	links []repository.Links,
	signInLimiter *sign_in.SignInLimiter,
) (profileLimiter fiber.Handler) {
	// registers /participants/new-participant, which must precede show_participant_overview's /participants/:name
	create_participant.RegisterPages(kernel, reserved)
	// registers /environments/new-environment, which must precede show_environment's /environments/:id
	create_environment.RegisterPages(kernel)
	rename_environment.RegisterPages(kernel)
	delete_environment.RegisterPages(kernel)
	move_environment.RegisterPages(kernel)
	sign_in.RegisterPages(kernel, signInLimiter)
	sign_out.RegisterPages(kernel)
	renderProfile := show_profile.RegisterPages(kernel)
	profileLimiter = update_profile.NewUpdateProfileLimiter(renderProfile)
	update_profile.RegisterPages(kernel, profileLimiter, renderProfile)
	create_api_key.RegisterPages(kernel)
	revoke_api_key.RegisterPages(kernel)
	list_users.RegisterPages(kernel)
	invite_user.RegisterPages(kernel)
	edit_user.RegisterPages(kernel)
	generate_link.RegisterPages(kernel)
	list_user_api_keys.RegisterPages(kernel)
	revoke_user_api_key.RegisterPages(kernel)
	deactivate_user.RegisterPages(kernel)
	reactivate_user.RegisterPages(kernel)
	set_password.RegisterPages(kernel)
	setup_admin.RegisterPages(kernel)
	show_check.RegisterPages(kernel, reportReader, links)
	list_participant_pages.RegisterPages(kernel, links)
	show_participant_overview.RegisterPages(kernel, links)
	show_participant_versions.RegisterPages(kernel, links)
	list_participant_deployments.RegisterPages(kernel, links)
	list_participant_checks.RegisterPages(kernel, links)
	decommission_participant.RegisterPages(kernel, hooks)
	rename_participant.RegisterPages(kernel, reserved)
	delete_participant.RegisterPages(kernel, hooks, links)
	show_contract_version.RegisterPages(kernel)
	show_publication.RegisterPages(kernel)
	list_environment_pages.RegisterPages(kernel)
	show_environment.RegisterPages(kernel)
	list_environment_deployments.RegisterPages(kernel)
	list_environment_checks.RegisterPages(kernel)
	show_compatibility.RegisterPages(kernel, reportReader)
	show_overview.RegisterPages(kernel)
	list_activity.RegisterPages(kernel)

	for _, module := range modules {
		if module.RegisterPages != nil {
			module.RegisterPages(kernel, contracts)
		}
	}

	return profileLimiter
}

func Healthcheck() error {
	return health.Check(config.ListenAddr())
}
