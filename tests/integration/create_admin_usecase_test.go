package integration_test

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/features/create_admin"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

const (
	createAdminUseCaseEmail        = "owner@acme.com"
	createAdminUseCaseOtherEmail   = "other@acme.com"
	createAdminUseCasePasswordHash = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$a2V5"
)

func (this *IntegrationSuite) createAdminUseCase() *create_admin.CreateAdminUseCase {
	return create_admin.NewCreateAdminUseCase(repository.NewUserRepository(this.Components.Databases))
}

func (this *IntegrationSuite) createAdminUseCaseExecute(email string) create_admin.CreateAdminOutput {
	return this.createAdminUseCase().Execute(context.Background(), create_admin.CreateAdminInput{
		Email:        email,
		PasswordHash: createAdminUseCasePasswordHash,
	})
}

func (this *IntegrationSuite) createAdminUseCaseCount(query string) int {
	var count int
	this.Require().NoError(this.Pool.QueryRow(context.Background(), query).Scan(&count))

	return count
}

func (this *IntegrationSuite) TestCreateAdminUseCase_CreatesTheAdminWithANewUUIDAndAUserCreatedEvent() {
	this.deleteSuiteAdmin()

	output := this.createAdminUseCaseExecute(createAdminUseCaseEmail)

	this.Require().Equal(create_admin.AdminCreated, output.Status)
	this.Equal(createAdminUseCaseEmail, output.User.Email)
	this.Equal(model.PermissionAdmin, output.User.Permission)
	this.NotEmpty(output.User.UUID)
	var uuid, storedHash string
	this.Require().NoError(this.Pool.QueryRow(context.Background(),
		`SELECT uuid::text, password_hash FROM users WHERE email = $1 AND permission = 'admin'`, createAdminUseCaseEmail,
	).Scan(&uuid, &storedHash))
	this.Equal(output.User.UUID, uuid)
	this.Equal(createAdminUseCasePasswordHash, storedHash)

	var eventType string
	var payload []byte
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT type, payload FROM outbox_events`).Scan(&eventType, &payload))
	this.Equal("user_created", eventType)
	this.JSONEq(fmt.Sprintf(`{"userUuid":%q,"email":%q,"permission":"admin"}`, uuid, createAdminUseCaseEmail), string(payload))
}

func (this *IntegrationSuite) TestCreateAdminUseCase_SameEmailAgainChangesNothing() {
	this.deleteSuiteAdmin()
	this.Require().Equal(create_admin.AdminCreated, this.createAdminUseCaseExecute(createAdminUseCaseEmail).Status)
	var before string
	this.Require().NoError(this.Pool.QueryRow(context.Background(),
		`SELECT row_to_json(users)::text FROM users WHERE permission = 'admin'`,
	).Scan(&before))

	output := this.createAdminUseCaseExecute(createAdminUseCaseEmail)

	this.Equal(create_admin.AdminAlreadyCreated, output.Status)
	this.Equal(createAdminUseCaseEmail, output.User.Email)
	var after string
	this.Require().NoError(this.Pool.QueryRow(context.Background(),
		`SELECT row_to_json(users)::text FROM users WHERE permission = 'admin'`,
	).Scan(&after))
	this.Equal(before, after)
	this.Equal(1, this.createAdminUseCaseCount(`SELECT count(*) FROM outbox_events`))
}

func (this *IntegrationSuite) TestCreateAdminUseCase_AnotherAdminIsRefused() {
	output := this.createAdminUseCaseExecute(createAdminUseCaseOtherEmail)

	this.Equal(create_admin.AnotherAdminExists, output.Status)
	this.Nil(output.User)
	this.Equal(1, this.createAdminUseCaseCount(`SELECT count(*) FROM users WHERE permission = 'admin'`))
	this.Equal(0, this.createAdminUseCaseCount(`SELECT count(*) FROM outbox_events`))
}

func (this *IntegrationSuite) TestCreateAdminUseCase_EmailOfAnotherUserIsRefused() {
	this.deleteSuiteAdmin()

	output := this.createAdminUseCaseExecute(suiteWriterEmail)

	this.Equal(create_admin.EmailTakenByAnotherUser, output.Status)
	this.Equal(0, this.createAdminUseCaseCount(`SELECT count(*) FROM users WHERE permission = 'admin'`))
}

func (this *IntegrationSuite) TestCreateAdminUseCase_InvalidEmailIsRefused() {
	this.deleteSuiteAdmin()

	output := this.createAdminUseCaseExecute("not-an-email")

	this.Equal(create_admin.EmailInvalid, output.Status)
	this.Equal(0, this.createAdminUseCaseCount(`SELECT count(*) FROM users WHERE permission = 'admin'`))
}

func (this *IntegrationSuite) TestCreateAdminUseCase_ConcurrentRunsWithDifferentEmailsCreateOneAdmin() {
	this.deleteSuiteAdmin()

	statuses := make(chan create_admin.CreateAdminStatus, 2)
	for _, email := range []string{createAdminUseCaseEmail, createAdminUseCaseOtherEmail} {
		go func() { statuses <- this.createAdminUseCaseExecute(email).Status }()
	}

	this.ElementsMatch(
		[]create_admin.CreateAdminStatus{create_admin.AdminCreated, create_admin.AnotherAdminExists},
		[]create_admin.CreateAdminStatus{<-statuses, <-statuses},
	)
	this.Equal(1, this.createAdminUseCaseCount(`SELECT count(*) FROM users WHERE permission = 'admin'`))
	this.Equal(1, this.createAdminUseCaseCount(`SELECT count(*) FROM outbox_events`))
}
