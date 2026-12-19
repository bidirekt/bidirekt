package internal

import (
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	graphqlbreakreport "github.com/bidirekt/bidirekt/internal/components/breakreport/protocols/graphql"
	restbreakreport "github.com/bidirekt/bidirekt/internal/components/breakreport/protocols/rest"
	"github.com/bidirekt/bidirekt/internal/components/config"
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
	"github.com/bidirekt/bidirekt/internal/features/edit_user"
	"github.com/bidirekt/bidirekt/internal/features/generate_link"
	"github.com/bidirekt/bidirekt/internal/features/health"
	"github.com/bidirekt/bidirekt/internal/features/invite_user"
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
	"github.com/bidirekt/bidirekt/internal/features/rename_environment"
	"github.com/bidirekt/bidirekt/internal/features/revoke_api_key"
	"github.com/bidirekt/bidirekt/internal/features/revoke_user_api_key"
	"github.com/bidirekt/bidirekt/internal/features/set_password"
	"github.com/bidirekt/bidirekt/internal/features/setup_admin"
	"github.com/bidirekt/bidirekt/internal/features/show_check"
	"github.com/bidirekt/bidirekt/internal/features/show_compatibility"
	"github.com/bidirekt/bidirekt/internal/features/show_contract_version"
	"github.com/bidirekt/bidirekt/internal/features/show_environment"
	"github.com/bidirekt/bidirekt/internal/features/show_graph"
	"github.com/bidirekt/bidirekt/internal/features/show_overview"
	"github.com/bidirekt/bidirekt/internal/features/show_participant_overview"
	"github.com/bidirekt/bidirekt/internal/features/show_participant_versions"
	"github.com/bidirekt/bidirekt/internal/features/sign_in"
	"github.com/bidirekt/bidirekt/internal/features/sign_out"
	"github.com/bidirekt/bidirekt/internal/features/update_profile"
	"github.com/bidirekt/bidirekt/internal/features/validate_contract"
	"github.com/bidirekt/bidirekt/internal/repository"
	graphqlrepository "github.com/bidirekt/bidirekt/internal/repository/protocols/graphql"
	restrepository "github.com/bidirekt/bidirekt/internal/repository/protocols/rest"
)

// Module is one protocol: the pieces every protocol has, and its optional ports, nil when it has none.
type Module struct {
	Protocol           protocol.Protocol
	Hooks              compatibility_checker.ProtocolHooks
	Table              repository.ProtocolTable
	Section            breakreport.ProtocolSection
	FileFormat         contractfiles.FileFormat
	ContractExtensions repository.ContractExtensionStore
	ReservedNames      repository.ReservedNames
	Links              repository.Links
	// BindHooks stands in for Hooks when the protocol's hooks read the database, once it is open.
	BindHooks      func(kernel *components.Components, contracts *repository.ContractRepository) compatibility_checker.ProtocolHooks
	RegisterRoutes func(kernel *components.Components, contracts *repository.ContractRepository)
}

func RESTModule() Module {
	plugin := restcontracts.New()

	return Module{
		Protocol:   plugin,
		Hooks:      plugin,
		Table:      restrepository.New(),
		Section:    restbreakreport.New(),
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
		FileFormat:         graphqlcontracts.NewSDLFormat(),
		ContractExtensions: store,
		ReservedNames:      store,
		Links:              store,
		BindHooks: func(kernel *components.Components, contracts *repository.ContractRepository) compatibility_checker.ProtocolHooks {
			return graphqlcontracts.NewCheckerHooks(graphqlrepository.NewGraphLoader(kernel.Databases), contracts)
		},
		RegisterRoutes: show_graph.Register,
	}
}

func Run() (*components.Components, error) {
	return RunWith([]Module{RESTModule(), GraphQLModule()})
}

func RunWith(modules []Module) (*components.Components, error) {
	var (
		plugins  []protocol.Protocol
		hooks    []compatibility_checker.ProtocolHooks
		tables   []repository.ProtocolTable
		sections []breakreport.ProtocolSection
		formats  []contractfiles.FileFormat
		stores   []repository.ContractExtensionStore
		reserved []repository.ReservedNames
		links    []repository.Links
	)

	for _, module := range modules {
		plugins = append(plugins, module.Protocol)
		tables = append(tables, module.Table)
		sections = append(sections, module.Section)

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

	kernel, err := components.New(sections)
	if err != nil {
		return nil, err
	}

	interpreter := contractfiles.NewInterpreter(protocol.NewRegistry(plugins), formats)
	reportReader := breakreport.NewReader(sections)
	protocols := repository.Protocols{Tables: tables, Extensions: stores}
	contracts := repository.NewContractRepository(kernel.Databases, protocols)

	for _, module := range modules {
		if module.BindHooks != nil {
			hooks = append(hooks, module.BindHooks(kernel, contracts))
		} else {
			hooks = append(hooks, module.Hooks)
		}
	}

	create_participant.RegisterAPI(kernel, reserved)
	// registers /participants/new-participant, which must precede show_participant_overview's /participants/:name
	create_participant.RegisterPages(kernel, reserved)
	create_environment.RegisterAPI(kernel)
	// registers /environments/new-environment, which must precede show_environment's /environments/:id
	create_environment.RegisterPages(kernel)
	publish_contract.Register(kernel, interpreter, protocols)
	validate_contract.Register(kernel, interpreter, protocols, hooks)
	can_i_deploy.Register(kernel, protocols, hooks)
	record_deployment.Register(kernel)
	rename_environment.RegisterAPI(kernel)
	rename_environment.RegisterPages(kernel)
	move_environment.Register(kernel)
	health.Register(kernel)
	list_participants.Register(kernel)
	list_environments.Register(kernel)
	signInLimiter := sign_in.NewSignInLimiter()
	sign_in.RegisterAPI(kernel, signInLimiter)
	sign_in.RegisterPages(kernel, signInLimiter)
	sign_out.Register(kernel)
	update_profile.Register(kernel)
	create_api_key.Register(kernel)
	revoke_api_key.Register(kernel)
	list_users.Register(kernel)
	invite_user.Register(kernel)
	edit_user.Register(kernel)
	generate_link.Register(kernel)
	list_user_api_keys.Register(kernel)
	revoke_user_api_key.Register(kernel)
	deactivate_user.Register(kernel)
	reactivate_user.Register(kernel)
	set_password.Register(kernel)
	setup_admin.Register(kernel)
	show_check.Register(kernel, reportReader, links)
	list_participant_pages.Register(kernel, links)
	show_participant_overview.Register(kernel, links)
	show_participant_versions.Register(kernel, links)
	list_participant_deployments.Register(kernel, links)
	list_participant_checks.Register(kernel, links)
	show_contract_version.Register(kernel)
	list_environment_pages.Register(kernel)
	show_environment.Register(kernel)
	list_environment_deployments.Register(kernel)
	list_environment_checks.Register(kernel)
	show_compatibility.Register(kernel, reportReader)
	show_overview.Register(kernel)
	list_activity.Register(kernel)

	for _, module := range modules {
		if module.RegisterRoutes != nil {
			module.RegisterRoutes(kernel, contracts)
		}
	}

	return kernel, nil
}

func Healthcheck() error {
	return health.Check(config.ListenAddr())
}
