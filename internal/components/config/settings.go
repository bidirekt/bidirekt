package config

import (
	"encoding/base64"
	"errors"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unicode"
)

const defaultListenAddr = ":8080"

func ListenAddr() string {
	if listenAddr := os.Getenv("BIDIREKT_LISTEN_ADDR"); listenAddr != "" {
		return listenAddr
	}

	return defaultListenAddr
}

type Database struct {
	URL             string
	ConnectAttempts int
}

func ReadDatabase() (Database, error) {
	url, err := databaseURL()
	if err != nil {
		return Database{}, err
	}

	attempts, err := databaseConnectAttempts()
	if err != nil {
		return Database{}, err
	}

	return Database{URL: url, ConnectAttempts: attempts}, nil
}

func databaseURL() (string, error) {
	value := os.Getenv("BIDIREKT_DATABASE_URL")
	if value == "" {
		return "", errors.New("BIDIREKT_DATABASE_URL is required")
	}

	return value, nil
}

const defaultDatabaseConnectAttempts = 10

func databaseConnectAttempts() (int, error) {
	value := os.Getenv("BIDIREKT_DATABASE_CONNECT_RETRIES")
	if value == "" {
		return defaultDatabaseConnectAttempts, nil
	}

	attempts, err := strconv.Atoi(value)
	if err != nil || attempts < 1 {
		return 0, errors.New("BIDIREKT_DATABASE_CONNECT_RETRIES must be a positive integer")
	}

	return attempts, nil
}

type Tenancy string

const (
	TenancySingle Tenancy = "single"
	TenancyMulti  Tenancy = "multi"
)

type OpenBao struct {
	Addr     string
	RoleID   string
	SecretID string
}

type Accounts struct {
	Issuer  string
	JWKSURL string
}

type MultiTenant struct {
	OpenBao  OpenBao
	Accounts Accounts
}

type Settings struct {
	Tenancy         Tenancy
	PublicURL       string
	TrustedProxies  []string
	TokenSigningKey []byte
	Database        Database
	MultiTenant     MultiTenant
}

func Read() (Settings, error) {
	tenancy, err := tenancy()
	if err != nil {
		return Settings{}, err
	}

	publicURL, err := publicURL()
	if err != nil {
		return Settings{}, err
	}

	trustedProxies, err := trustedProxies()
	if err != nil {
		return Settings{}, err
	}

	tokenSigningKey, err := tokenSigningKey()
	if err != nil {
		return Settings{}, err
	}

	settings := Settings{
		Tenancy:         tenancy,
		PublicURL:       publicURL,
		TrustedProxies:  trustedProxies,
		TokenSigningKey: tokenSigningKey,
	}

	if tenancy == TenancyMulti {
		settings.MultiTenant, err = readMultiTenant(settings)
	} else {
		settings.Database, err = ReadDatabase()
	}
	if err != nil {
		return Settings{}, err
	}

	return settings, nil
}

func tenancy() (Tenancy, error) {
	switch value := Tenancy(os.Getenv("BIDIREKT_TENANCY")); value {
	case "", TenancySingle:
		return TenancySingle, nil
	case TenancyMulti:
		return TenancyMulti, nil
	default:
		return "", errors.New("BIDIREKT_TENANCY must be single or multi")
	}
}

func readMultiTenant(settings Settings) (MultiTenant, error) {
	if len(settings.TrustedProxies) == 0 {
		return MultiTenant{}, errors.New("BIDIREKT_TRUSTED_PROXIES is required in multi-tenant mode")
	}

	if os.Getenv("BIDIREKT_DATABASE_URL") != "" {
		return MultiTenant{}, errors.New("BIDIREKT_DATABASE_URL is not used in multi-tenant mode")
	}

	multiTenant := MultiTenant{
		OpenBao: OpenBao{
			Addr:     os.Getenv("BIDIREKT_OPENBAO_ADDR"),
			RoleID:   os.Getenv("BIDIREKT_OPENBAO_ROLE_ID"),
			SecretID: os.Getenv("BIDIREKT_OPENBAO_SECRET_ID"),
		},
		Accounts: Accounts{
			Issuer:  os.Getenv("BIDIREKT_ACCOUNTS_ISSUER"),
			JWKSURL: os.Getenv("BIDIREKT_ACCOUNTS_JWKS_URL"),
		},
	}
	for _, required := range []struct{ name, value string }{
		{"BIDIREKT_OPENBAO_ADDR", multiTenant.OpenBao.Addr},
		{"BIDIREKT_OPENBAO_ROLE_ID", multiTenant.OpenBao.RoleID},
		{"BIDIREKT_OPENBAO_SECRET_ID", multiTenant.OpenBao.SecretID},
		{"BIDIREKT_ACCOUNTS_ISSUER", multiTenant.Accounts.Issuer},
		{"BIDIREKT_ACCOUNTS_JWKS_URL", multiTenant.Accounts.JWKSURL},
	} {
		if required.value == "" {
			return MultiTenant{}, errors.New(required.name + " is required in multi-tenant mode")
		}
	}

	for _, address := range []struct{ name, value string }{
		{"BIDIREKT_OPENBAO_ADDR", multiTenant.OpenBao.Addr},
		{"BIDIREKT_ACCOUNTS_JWKS_URL", multiTenant.Accounts.JWKSURL},
	} {
		if !isHTTPURL(address.value) {
			return MultiTenant{}, errors.New(address.name + " must be an http or https URL")
		}
	}

	return multiTenant, nil
}

func isHTTPURL(value string) bool {
	parsed, err := url.Parse(value)

	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != ""
}

var defaultPorts = map[string]string{"https": "443", "http": "80"}

func publicURL() (string, error) {
	value := os.Getenv("BIDIREKT_PUBLIC_URL")
	if value == "" {
		return "", errors.New("BIDIREKT_PUBLIC_URL is required")
	}

	if !strings.HasPrefix(value, "https://") && !strings.HasPrefix(value, "http://") {
		return "", errors.New("BIDIREKT_PUBLIC_URL must use https, or http on localhost or 127.0.0.1")
	}

	parsed, err := url.Parse(value)
	if err != nil || parsed.Hostname() == "" || strings.HasSuffix(parsed.Host, ":") || parsed.Scheme+"://"+parsed.Host != value {
		return "", errors.New("BIDIREKT_PUBLIC_URL must be an origin (scheme://host[:port]) without a path, query, fragment or userinfo")
	}

	if strings.ContainsFunc(parsed.Host, func(character rune) bool { return character > unicode.MaxASCII }) {
		return "", errors.New("BIDIREKT_PUBLIC_URL must have an ASCII host (write an international name in its xn-- form)")
	}

	if parsed.Host != strings.ToLower(parsed.Host) {
		return "", errors.New("BIDIREKT_PUBLIC_URL must have a lower-case host")
	}

	if port := parsed.Port(); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || strconv.Itoa(number) != port || number < 1 || number > 65535 {
			return "", errors.New("BIDIREKT_PUBLIC_URL must have a port from 1 to 65535 without leading zeros")
		}

		if port == defaultPorts[parsed.Scheme] {
			return "", errors.New("BIDIREKT_PUBLIC_URL must not write out the default port")
		}
	}

	if parsed.Scheme == "http" && parsed.Hostname() != "localhost" && parsed.Hostname() != "127.0.0.1" {
		return "", errors.New("BIDIREKT_PUBLIC_URL must use https, or http on localhost or 127.0.0.1")
	}

	return value, nil
}

func trustedProxies() ([]string, error) {
	value := os.Getenv("BIDIREKT_TRUSTED_PROXIES")
	if value == "" {
		return nil, nil
	}

	entries := strings.Split(value, ",")
	for _, entry := range entries {
		if !isIPOrCIDR(entry) {
			return nil, errors.New("BIDIREKT_TRUSTED_PROXIES must be a comma-separated list of IPs or CIDRs, without spaces or empty entries")
		}
	}

	return entries, nil
}

// parsed the way fiber parses TrustProxyConfig.Proxies, which only logs the entries it cannot parse
func isIPOrCIDR(entry string) bool {
	if strings.Contains(entry, "/") {
		_, _, err := net.ParseCIDR(entry)
		return err == nil
	}

	return net.ParseIP(entry) != nil
}

func tokenSigningKey() ([]byte, error) {
	value := os.Getenv("BIDIREKT_TOKEN_SIGNING_KEY")
	if value == "" {
		return nil, errors.New("BIDIREKT_TOKEN_SIGNING_KEY is required")
	}

	key, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(key) < 32 {
		return nil, errors.New("BIDIREKT_TOKEN_SIGNING_KEY must be base64 of at least 32 bytes, such as the output of openssl rand -base64 32")
	}

	return key, nil
}
