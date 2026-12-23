package tenancy

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	tenantPoolMaxConns        = 4
	tenantPoolMaxConnIdleTime = time.Minute
	tenantPoolConnectTimeout  = "5"
)

type connection struct {
	host     string
	port     string
	database string
	user     string
	password string
	sslmode  string
}

func connectionFromSecretData(data map[string]any) (connection, error) {
	fields := &secretFields{data: data}
	connection := connection{
		host:     fields.text("host"),
		port:     fields.port("port"),
		database: fields.text("database"),
		user:     fields.text("user"),
		password: fields.text("password"),
		sslmode:  fields.text("sslmode"),
	}
	if fields.err != nil {
		return connection, fields.err
	}

	return connection, nil
}

func (this connection) toPoolConfig(onAuthFailure func()) (*pgxpool.Config, error) {
	connectionURL := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(this.user, this.password),
		Host:     net.JoinHostPort(this.host, this.port),
		Path:     "/" + this.database,
		RawQuery: url.Values{"sslmode": {this.sslmode}, "connect_timeout": {tenantPoolConnectTimeout}}.Encode(),
	}

	poolConfig, err := pgxpool.ParseConfig(connectionURL.String())
	if err != nil {
		return nil, fmt.Errorf("invalid database connection: %w", err)
	}

	poolConfig.MinConns = 0
	poolConfig.MaxConns = tenantPoolMaxConns
	poolConfig.MaxConnIdleTime = tenantPoolMaxConnIdleTime
	poolConfig.ConnConfig.Tracer = authFailureTracer{onAuthFailure: onAuthFailure}

	return poolConfig, nil
}

// authFailureTracer sees every new connection of a pool, including those a query opens, which no pool hook does.
type authFailureTracer struct {
	onAuthFailure func()
}

func (this authFailureTracer) TraceConnectStart(ctx context.Context, _ pgx.TraceConnectStartData) context.Context {
	return ctx
}

func (this authFailureTracer) TraceConnectEnd(_ context.Context, data pgx.TraceConnectEndData) {
	if isAuthenticationFailure(data.Err) {
		this.onAuthFailure()
	}
}

func (this authFailureTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return ctx
}

func (this authFailureTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

type secretFields struct {
	data map[string]any
	err  error
}

func (this *secretFields) text(name string) string {
	value, isText := this.data[name].(string)
	if (!isText || value == "") && this.err == nil {
		this.err = fmt.Errorf("%s is missing or not text", name)
	}

	return value
}

func (this *secretFields) port(name string) string {
	var text string
	switch value := this.data[name].(type) {
	case string:
		text = value
	case json.Number:
		text = value.String()
	case float64:
		text = strconv.FormatFloat(value, 'f', -1, 64)
	}

	number, err := strconv.ParseUint(text, 10, 16)
	if (err != nil || number == 0) && this.err == nil {
		this.err = fmt.Errorf("%s must be a port from 1 to 65535", name)
	}

	return strconv.FormatUint(number, 10)
}
